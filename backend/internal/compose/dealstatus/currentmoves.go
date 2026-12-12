// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// CurrentMoves chooses from batched owning reads, without model calls or cached operands.
func (s *Service) CurrentMoves(ctx context.Context, dealIDs []ids.UUID) (map[ids.UUID]crmcontracts.DealStatusCardMove, error) {
	moves, _, err := s.readCurrent(ctx, dealIDs, false)
	return moves, err
}

// CurrentStandings gives every readable deal its standing, a waiting one too.
// It applies the set-aside and reader-access rules of CurrentMoves to each
// deal's move, and keeps the deal when its move is dropped.
func (s *Service) CurrentStandings(ctx context.Context, dealIDs []ids.UUID) (map[ids.UUID]Standing, error) {
	moves, standings, err := s.readCurrent(ctx, dealIDs, true)
	if err != nil {
		return nil, err
	}
	for id, standing := range standings {
		if move, kept := moves[id]; kept {
			standing.Move = move
		} else if standing.Move.Action != ActionNone {
			standing.Move, standing.MoveWithheld = crmcontracts.DealStatusCardMove{Action: ActionNone}, true
		}
		standings[id] = standing
	}
	return standings, nil
}

func (s *Service) readCurrent(ctx context.Context, dealIDs []ids.UUID, withStandings bool) (map[ids.UUID]crmcontracts.DealStatusCardMove, map[ids.UUID]Standing, error) {
	out := make(map[ids.UUID]crmcontracts.DealStatusCardMove, len(dealIDs))
	standings := make(map[ids.UUID]Standing, len(dealIDs))
	if len(dealIDs) == 0 {
		return out, standings, nil
	}
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, nil, err
	}
	user, err := actingUser(ctx)
	if err != nil {
		return nil, nil, err
	}
	err = database.WithSnapshot(ctx, s.pool, func(ctx context.Context) error {
		return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
			current, err := s.currentMoveFacts(ctx, tx, dealIDs)
			if err != nil {
				return err
			}
			var extras map[ids.UUID]standingExtras
			if withStandings {
				if extras, err = s.standingExtrasOf(ctx, tx, user, current); err != nil {
					return err
				}
			}
			if err := chooseMoves(current, extras, withStandings, out, standings); err != nil {
				return err
			}
			if err := s.withManagerMoves(ctx, tx, current, out); err != nil {
				return err
			}
			return admitCurrentMoves(ctx, tx, out)
		})
	})
	if err != nil {
		return nil, nil, fmt.Errorf("check the current deal moves: %w", err)
	}
	s.refreshMoveCoverage(ctx, out)
	return out, standings, nil
}

// chooseMoves decides each deal's move into out. With standings, each deal's
// standing goes into standings and focuses the facts its move is chosen from.
func chooseMoves(current map[ids.UUID]facts, extras map[ids.UUID]standingExtras, withStandings bool,
	out map[ids.UUID]crmcontracts.DealStatusCardMove, standings map[ids.UUID]Standing,
) error {
	for id, facts := range current {
		var standing Standing
		if withStandings {
			standing = standingOf(facts, extras[id])
			var cited bool
			if facts, cited = focusedFacts(facts, extras[id], standing); !cited {
				standing.Move = crmcontracts.DealStatusCardMove{Action: ActionNone}
				standings[id] = standing
				continue
			}
		}
		move, err := assessMove(facts, decideMove(facts))
		if err != nil {
			return err
		}
		if withStandings {
			standing.Move = move
			standings[id] = standing
		}
		if move.Action != ActionNone {
			out[id] = move
		}
	}
	return nil
}

func admitCurrentMoves(ctx context.Context, tx pgx.Tx, moves map[ids.UUID]crmcontracts.DealStatusCardMove) error {
	readable, err := readableActivities(ctx, tx, namedActivities(moves))
	if err != nil {
		return err
	}
	contacts, err := contactsStillFileable(ctx, tx, contactsAcrossMoves(moves))
	if err != nil {
		return err
	}
	setAside, err := MovesSetAside(ctx, tx, moves)
	if err != nil {
		return err
	}
	for id, move := range moves {
		activity, named := NamedActivity(move)
		if (named && !readable[activity]) || !everyNamedContactStillFileable(move, contacts) || setAside[id] {
			delete(moves, id)
		}
	}
	return nil
}
