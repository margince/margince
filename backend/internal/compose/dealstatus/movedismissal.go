// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

// The deal card's "Not now": one reader setting the card's move aside.
//
// The contact and company cards follow the same rule. It is per reader: a
// rep's own day must not change a colleague's card. It lifts by itself when
// the card names a different move. It is view state, so like the other two
// stores it writes no audit row and emits no event. It does queue a recompute
// of the deal's stored standing, in the same transaction.

import (
	"context"
	"fmt"
	"net/http"
	"regexp"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/owedwork"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// DismissDealMove implements POST /deals/{id}/move/dismiss.
func (h Handlers) DismissDealMove(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var body dealsapi.DismissDealMoveRequest
	if !httperr.Decode(w, r, &body) {
		return
	}
	reason := ""
	if body.Reason != nil {
		reason = string(*body.Reason)
	}
	if err := h.svc.DismissMove(r.Context(), ids.From[ids.DealKind](ids.UUID(id)), body.Fingerprint, reason); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RestoreDealMove implements DELETE /deals/{id}/move/dismiss.
func (h Handlers) RestoreDealMove(w http.ResponseWriter, r *http.Request, id commonapi.Id, params dealsapi.RestoreDealMoveParams) {
	if err := h.svc.RestoreMove(r.Context(), ids.From[ids.DealKind](ids.UUID(id)), params.Fingerprint); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DismissMove records that this reader has set the deal's move aside.
//
// The fingerprint is not checked against the card the deal would draw now:
// that would mean assembling the card, model call included, for a click. The
// table stays bounded anyway, at one row per reader and deal, and a digest
// that matches no move hides nothing.
func (s *Service) DismissMove(ctx context.Context, dealID ids.DealID, fingerprint, reason string) error {
	if reason != "" {
		if !ValidNotRightReason(reason) {
			return httperr.Validation("reason", "unknown",
				"the reason is one of wrong_contact, already_done, too_early or not_a_request")
		}
		if err := s.requireCurrentAdvice(ctx, dealID, fingerprint); err != nil {
			return err
		}
	}
	return s.setAside(ctx, dealID, fingerprint, `
		INSERT INTO deal_move_dismissal (user_id, deal_id, fingerprint, reason, reason_fingerprint)
		VALUES ($1, $2, $3, NULLIF($4, ''), CASE WHEN $4 = '' THEN NULL ELSE $3 END)
		ON CONFLICT (user_id, deal_id)
		DO UPDATE SET dismissed_at = EXCLUDED.dismissed_at, fingerprint = EXCLUDED.fingerprint, reason = EXCLUDED.reason,
		              reason_fingerprint = EXCLUDED.reason_fingerprint`, reason)
}

// requireCurrentAdvice refuses a reason given for advice the deal no longer
// gives. The screen the reader clicked on may be stale, and a reason stored for
// advice nobody sees would be counted and would hold nothing.
func (s *Service) requireCurrentAdvice(ctx context.Context, dealID ids.DealID, fingerprint string) error {
	if s.homeRow == nil {
		return httperr.Validation("reason", "unavailable", "the advice cannot be checked here, so no reason is taken")
	}
	row, err := s.homeRow(ctx, dealID.UUID)
	if err != nil {
		return err
	}
	if row == nil || row.RecommendationId == nil || *row.RecommendationId != fingerprint {
		return &httperr.DetailedError{
			Status: http.StatusConflict, Code: "advice_changed",
			Detail: "The advice for this deal has changed since the screen loaded. Reload it and choose again.",
		}
	}
	return nil
}

// RestoreMove clears this reader's set-aside of the move with this digest:
// the undo behind "Not now". A newer set-aside of a different move stays.
func (s *Service) RestoreMove(ctx context.Context, dealID ids.DealID, fingerprint string) error {
	return s.setAside(ctx, dealID, fingerprint, `
		DELETE FROM deal_move_dismissal
		WHERE user_id = $1 AND deal_id = $2 AND fingerprint = $3`)
}

// setAside runs one write of the set-aside behind the gates both verbs share.
// So the readers who may set a move aside are the ones who may undo it.
func (s *Service) setAside(ctx context.Context, dealID ids.DealID, fingerprint, statement string, more ...any) error {
	// The user, or their agent at their word, sets the move aside; automatic
	// work with no passport would hide a move nobody saw.
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return err
	}
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return err
	}
	userID, err := actingUser(ctx)
	if err != nil {
		return err
	}
	return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		// Setting aside a move on a deal the caller cannot read would confirm
		// the deal exists, so the row gate comes first.
		if err := auth.EnsureVisible(ctx, tx, "deal", dealID.UUID); err != nil {
			return err
		}
		if !moveFingerprintPattern.MatchString(fingerprint) {
			return httperr.Validation("fingerprint", "malformed",
				"name the move by the fingerprint the card served it with, unchanged")
		}
		if _, err := tx.Exec(ctx, statement, append([]any{userID, dealID, fingerprint}, more...)...); err != nil {
			return fmt.Errorf("write the deal move set-aside: %w", err)
		}
		// The stored standing drops a move its owner set aside, so the change
		// owes the deal a recompute. The set-aside writes no event to carry it.
		if s.queueStanding != nil {
			return s.queueStanding(ctx, tx, dealID.UUID)
		}
		return nil
	})
}

// moveFingerprintPattern is the shape moveFingerprint produces: a sha256
// digest in lowercase hex. A malformed value is a stated 422 rather than a
// row the check constraint refuses with a 500.
var moveFingerprintPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// withSetAside drops the card's move when this reader set that very move
// aside. It asks withheldMoves, the question the Worklist's deal rows ask.
func (s *Service) withSetAside(
	ctx context.Context, dealID ids.DealID, card dealsapi.DealStatusCard,
) (dealsapi.DealStatusCard, error) {
	if card.Next == nil || card.Next.Action == ActionNone {
		return card, nil
	}
	next := *card.Next
	if next.Fingerprint == nil {
		// A card cached before moves were stamped is digested as it is served.
		digest := moveFingerprint(next)
		next.Fingerprint = &digest
	}
	card.Next = &next
	var setAside map[ids.UUID]bool
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		setAside, err = withheldMoves(ctx, tx, map[ids.UUID]dealsapi.DealStatusCardMove{dealID.UUID: next}, true)
		return err
	})
	if err != nil {
		return dealsapi.DealStatusCard{}, err
	}
	if setAside[dealID.UUID] {
		card.Next = nil
	}
	return card, nil
}

// withheldMoves runs on cache hits, batch reads and inside the task writer.
// Manual task creation has no recommendation and does not go through this path.
func withheldMoves(
	ctx context.Context, tx pgx.Tx, moves map[ids.UUID]dealsapi.DealStatusCardMove, personal bool,
) (map[ids.UUID]bool, error) {
	out := map[ids.UUID]bool{}
	if len(moves) == 0 {
		return out, nil
	}
	dealIDs := make([]ids.UUID, 0, len(moves))
	for id := range moves {
		dealIDs = append(dealIDs, id)
	}
	marks, reviewed, err := MovePreferencesTx(ctx, tx, dealIDs)
	if err != nil {
		return nil, err
	}
	for id, move := range moves {
		mark, held := marks[id]
		if personal && reviewed && CommercialMove(move.Action, move.Arguments) || held && mark.Fingerprint == fingerprintOf(move) {
			out[id] = true
		}
	}
	return out, nil
}

// fingerprintOf is the digest a move is set aside by. It is the one stamped
// when the rules chose it. A card cached before stamping is digested now.
func fingerprintOf(move dealsapi.DealStatusCardMove) string {
	if move.Fingerprint != nil {
		return *move.Fingerprint
	}
	return moveFingerprint(move)
}

// moveFingerprint digests what the move names: its verb, its operands and the
// records it rests on. The rule that chose it may add marks of its own. The
// reason is left out: it counts days, and a model may rewrite it.
func moveFingerprint(move dealsapi.DealStatusCardMove, extra ...owedwork.Mark) string {
	operands := "{}"
	if move.Arguments != nil {
		// %v prints map keys in sorted order, so the same operands always
		// spell the same, whether built here or decoded from the cache.
		operands = fmt.Sprintf("%v", semanticArguments(*move.Arguments))
	}
	marks := []owedwork.Mark{{Kind: move.Action, ID: operands}}
	for _, evidence := range move.Evidence {
		mark := owedwork.Mark{Kind: "evidence", ID: evidence.Text}
		if evidence.ActivityId != nil {
			mark.ID = evidence.ActivityId.String()
		}
		marks = append(marks, mark)
	}
	return owedwork.Fingerprint(append(marks, extra...))
}

// stamped is the move with the digest a reader sets it aside by. It is taken
// from the rules' own move, before a model may rewrite its reason or citations.
// So the digest names what clicking does, not how it was explained.
func stamped(move dealsapi.DealStatusCardMove, extra ...owedwork.Mark) dealsapi.DealStatusCardMove {
	if move.Action == ActionNone {
		return move
	}
	digest := moveFingerprint(move, extra...)
	move.Fingerprint = &digest
	return move
}

// CommercialMove distinguishes proposed outreach from an actual request,
// meeting or task. Shared standings don't belong to any one reader.
func CommercialMove(action string, args *map[string]any) bool {
	switch action {
	case ActionBringInManager:
		return true
	case ActionCreateTask, ActionDraftEmail:
		_, named := NamedActivity(dealsapi.DealStatusCardMove{Arguments: args})
		return !named
	}
	return false
}
