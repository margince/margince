// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package runner

// What happens to a standing answer after it was given: its credential is
// replaced, or the answer ends with the credential or the member.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// RenewGrantTx names the credential that replaces the one the acting rep's yes
// lost. The date and the origin of the answer stay, since the rep gave no new one.
func RenewGrantTx(ctx context.Context, tx pgx.Tx, spec string, passportID ids.PassportID) error {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return apperrors.ErrPermissionDenied
	}
	userID := ids.From[ids.UserKind](actor.UserID)
	if err := refuseBorrowedCredential(ctx, tx, userID, passportID); err != nil {
		return err
	}
	before, existed, err := grantImageTx(ctx, tx, userID, spec)
	if err != nil {
		return err
	}
	if !existed || before[auditFieldState] != GrantStateGranted {
		return errors.New("agents: only a standing yes takes a new credential")
	}
	var id ids.UUID
	var defaulted bool
	if err := tx.QueryRow(ctx, `
		UPDATE agent_standing_grant SET passport_id = $3
		 WHERE user_id = $1 AND agent_spec = $2
		RETURNING id, defaulted`, userID, spec, passportID).Scan(&id, &defaulted); err != nil {
		return fmt.Errorf("renew the rep's standing grant: %w", err)
	}
	return auditDecision(ctx, tx, id, spec, before, grantImage(spec, GrantStateGranted, &passportID, defaulted), true)
}

// DeclineGrantsNamingTx turns off what the acting rep allowed with one of their
// own credentials. A colleague's answer is never touched.
func DeclineGrantsNamingTx(ctx context.Context, tx pgx.Tx, passportID ids.PassportID) error {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return apperrors.ErrPermissionDenied
	}
	return endGrantsTx(ctx, tx, ids.From[ids.UserKind](actor.UserID), &passportID)
}

// WithdrawMemberGrantsTx turns off every standing yes of a member who leaves.
// It can only take a yes away, so it is the one write here that names a member.
func WithdrawMemberGrantsTx(ctx context.Context, tx pgx.Tx, member ids.UserID) error {
	return endGrantsTx(ctx, tx, member, nil)
}

// endGrantsTx declines the member's granted answers, or only those naming one
// credential.
func endGrantsTx(ctx context.Context, tx pgx.Tx, member ids.UserID, naming *ids.PassportID) error {
	rows, err := tx.Query(ctx, `
		SELECT agent_spec FROM agent_standing_grant
		 WHERE user_id = $1 AND state = $2 AND ($3::uuid IS NULL OR passport_id = $3)
		 ORDER BY agent_spec`, member, GrantStateGranted, naming)
	if err != nil {
		return fmt.Errorf("read the standing grants that end: %w", err)
	}
	specs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("read the standing grants that end: %w", err)
	}
	for _, spec := range specs {
		before, _, err := grantImageTx(ctx, tx, member, spec)
		if err != nil {
			return err
		}
		var id ids.UUID
		if err := tx.QueryRow(ctx, `
			UPDATE agent_standing_grant
			   SET state = $3, passport_id = NULL, defaulted = false, decided_at = now()
			 WHERE user_id = $1 AND agent_spec = $2
			RETURNING id`, member, spec, GrantStateDeclined).Scan(&id); err != nil {
			return fmt.Errorf("end a standing grant: %w", err)
		}
		if err := auditDecision(ctx, tx, id, spec, before, grantImage(spec, GrantStateDeclined, nil, false), true); err != nil {
			return err
		}
	}
	return nil
}

// Why a standing answer stopped working.
const (
	StopRanOut        = "ran_out"
	StopSignInChanged = "sign_in_changed"
	StopEndedByAdmin  = "ended_by_admin"
)

// StoppedGrant is one standing yes whose credential no longer works.
type StoppedGrant struct {
	Spec string
	At   time.Time
	Why  string
	// Told says the member knows of this stop, not of an earlier one.
	Told bool
}

// untoldStopSQL picks the stopped yeses whose member has not heard of this stop.
// Stopping, starting again and stopping later are two stops.
const untoldStopSQL = `g.state = '` + GrantStateGranted + `' AND ` + stoppedAtSQL + ` IS NOT NULL
	AND (g.stop_told_at IS NULL OR g.stop_told_at < ` + stoppedAtSQL + `)`

// MembersWithUntoldStops lists who has a stop to be told of, among these agents.
func (s *Store) MembersWithUntoldStops(ctx context.Context, specs []string) ([]ids.UserID, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	var members []ids.UserID
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT DISTINCT g.user_id FROM agent_standing_grant g JOIN passport p ON p.id = g.passport_id
			 WHERE g.agent_spec = ANY($1) AND `+untoldStopSQL+` ORDER BY g.user_id`, specs)
		if err != nil {
			return err
		}
		members, err = pgx.CollectRows(rows, pgx.RowTo[ids.UserID])
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read who has not heard of a stop: %w", err)
	}
	return members, nil
}

// StoppedGrantsTx reads what stopped for one member, the earliest stop first.
// Every writer of an answer holds the member's own row, so a caller that holds
// it too reads what no sign-in is about to change.
func StoppedGrantsTx(ctx context.Context, tx pgx.Tx, member ids.UserID, specs []string) ([]StoppedGrant, error) {
	rows, err := tx.Query(ctx, `
		SELECT g.agent_spec, `+stoppedAtSQL+` AS at,
		       CASE WHEN p.revoked_at IS NULL OR p.expires_at < p.revoked_at THEN '`+StopRanOut+`'
		            WHEN p.revoked_with_credentials THEN '`+StopSignInChanged+`' ELSE '`+StopEndedByAdmin+`' END AS why,
		       NOT (`+untoldStopSQL+`) AS told
		  FROM agent_standing_grant g JOIN passport p ON p.id = g.passport_id
		 WHERE g.user_id = $1 AND g.agent_spec = ANY($2) AND g.state = $3 AND `+stoppedAtSQL+` IS NOT NULL
		 ORDER BY at, g.agent_spec`, member, specs, GrantStateGranted)
	if err != nil {
		return nil, fmt.Errorf("read what stopped for a member: %w", err)
	}
	stopped, err := pgx.CollectRows(rows, pgx.RowToStructByPos[StoppedGrant])
	if err != nil {
		return nil, fmt.Errorf("read what stopped for a member: %w", err)
	}
	return stopped, nil
}

// StopToldTx records that the member has now been told of every stop of theirs.
// It is a delivery mark and no part of the answer. So it leaves no audit row of
// its own. The notice written beside it does.
func StopToldTx(ctx context.Context, tx pgx.Tx, member ids.UserID, specs []string) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE agent_standing_grant SET stop_told_at = now()
		 WHERE user_id = $1 AND agent_spec = ANY($2) AND state = $3`, member, specs, GrantStateGranted); err != nil {
		return fmt.Errorf("record that a member was told of a stop: %w", err)
	}
	return nil
}
