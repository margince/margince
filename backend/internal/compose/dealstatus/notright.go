// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

// "Not right" on a Home deal row: the reader says Margince's advice was wrong
// and why. It rides on the reader's existing set-aside of the deal
// (deal_move_dismissal), which holds one row per reader and deal against the
// advice's fingerprint. The advice a Home row gives is named by its
// recommendation id, a digest of the state and the passages it rests on.
// The set-aside ends by itself when new evidence changes the advice.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The four reasons a reader may give, as the contract spells them.
const (
	ReasonWrongContact = "wrong_contact"
	ReasonAlreadyDone  = "already_done"
	ReasonTooEarly     = "too_early"
	ReasonNotRequest   = "not_a_request"
)

// NotRightReasons lists the reasons in the order the screen offers them.
var NotRightReasons = []string{ReasonWrongContact, ReasonAlreadyDone, ReasonTooEarly, ReasonNotRequest}

// ValidNotRightReason reports whether a reason is one of the four.
func ValidNotRightReason(reason string) bool { return slices.Contains(NotRightReasons, reason) }

// SetAsideMark is what one reader holds against one deal: the fingerprint of
// the advice set aside and, for a "Not right", the reason.
type SetAsideMark struct {
	Fingerprint string
	Reason      string
}

const activeDismissalSQL = ` AND NOT (m.reason IS NOT DISTINCT FROM '` + ReasonTooEarly + `' AND m.reason_fingerprint IS NOT DISTINCT FROM m.fingerprint
 AND m.dismissed_at <= now() - interval '7 days')`

// MovePreferencesTx keeps the answer after a grant ends so stale cards cannot revive outreach.
func MovePreferencesTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (map[ids.UUID]SetAsideMark, bool, error) {
	out := map[ids.UUID]SetAsideMark{}
	if len(dealIDs) == 0 {
		return out, false, nil
	}
	userID, ok, err := setAsideReader(ctx)
	if err != nil || !ok {
		return out, err != nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT p.answered, m.deal_id, coalesce(m.fingerprint,''),
		       CASE WHEN m.reason_fingerprint=m.fingerprint THEN coalesce(m.reason, '') ELSE '' END
		FROM (SELECT EXISTS (SELECT 1 FROM agent_standing_grant WHERE user_id=$1 AND agent_spec=$3) AS answered) p
		LEFT JOIN deal_move_dismissal m ON m.user_id=$1 AND m.deal_id=ANY($2)
 `+activeDismissalSQL, userID, dealIDs, runner.HomeReviewSpec().Name)
	if err != nil {
		return nil, true, fmt.Errorf("read deal preferences: %w", err)
	}
	defer rows.Close()
	var answered bool
	for rows.Next() {
		var deal *ids.UUID
		var mark SetAsideMark
		if err := rows.Scan(&answered, &deal, &mark.Fingerprint, &mark.Reason); err != nil {
			return nil, true, fmt.Errorf("read deal preferences: %w", err)
		}
		if deal != nil {
			out[*deal] = mark
		}
	}
	if err := rows.Err(); err != nil {
		return nil, true, fmt.Errorf("read deal preferences: %w", err)
	}
	return out, answered, nil
}

// ReasonCountsTx counts the "Not right" marks readers hold now, by reason. The
// workspace's own scrape reads it, so it ignores the caller's row scope.
func ReasonCountsTx(ctx context.Context, tx pgx.Tx) (map[string]int64, error) {
	rows, err := tx.Query(ctx, `
		SELECT reason, count(*) FROM deal_move_dismissal m
		WHERE reason IS NOT NULL AND reason_fingerprint = fingerprint `+activeDismissalSQL+` GROUP BY reason`)
	if err != nil {
		return nil, fmt.Errorf("count the not-right reasons: %w", err)
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var reason string
		var n int64
		if err := rows.Scan(&reason, &n); err != nil {
			return nil, fmt.Errorf("count the not-right reasons: %w", err)
		}
		out[reason] = n
	}
	return out, rows.Err()
}

// setAsideReader is the user whose set-asides apply, and false for passportless
// work, which has none. The user, or their agent at their word, holds them.
func setAsideReader(ctx context.Context) (ids.UserID, bool, error) {
	if actor, ok := principal.Actor(ctx); ok && actor.Type == principal.PrincipalSystem {
		return ids.UserID{}, false, nil
	}
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return ids.UserID{}, false, nil
		}
		return ids.UserID{}, false, err
	}
	userID, err := actingUser(ctx)
	return userID, err == nil, err
}
