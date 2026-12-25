// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// PriorityOrderTx can recover the reader's choices after the publication
// has been scrubbed. It never grants a worker access to a previous run.
func PriorityOrderTx(ctx context.Context, tx pgx.Tx, now time.Time) (homereview.Result, error) {
	var out homereview.Result
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalHuman || actor.Areas.Limited || actor.UserID.IsZero() {
		return out, nil
	}
	var choices []struct {
		Refs              []string
		Version, Evidence string
	}
	var at time.Time
	var revision ids.UUID
	err := tx.QueryRow(ctx, `SELECT o.revision,o.reviewed_at,o.choices FROM home_priority_order o
 JOIN agent_standing_grant g ON g.id=o.grant_id AND g.user_id=o.user_id
 JOIN passport p ON p.id=g.passport_id AND p.on_behalf_of=g.user_id
 WHERE o.user_id=@seller AND g.agent_spec='home_review' AND g.state='granted'
 AND p.revoked_at IS NULL AND 'read'=ANY(p.scopes)`, pgx.NamedArgs{"seller": actor.UserID}).Scan(&revision, &at, &choices)
	if errors.Is(err, pgx.ErrNoRows) {
		return legacyOrder(ctx, tx, now)
	}
	if err != nil {
		return out, err
	}
	proof := continuity{Items: make(map[string][]string)}
	for _, choice := range choices {
		refs := choice.Refs
		if len(refs) > 0 {
			proof.Items[refs[0]] = refs
		}
	}
	allowed, err := proof.visible(ctx, tx, actor.UserID)
	if err != nil {
		return out, err
	}
	out = homereview.Result{Reader: actor.UserID.String(), Revision: revision.String(), At: at, Partial: true, WorkVersions: map[string]string{}}
	why := datedWords.Priority.In(identity.ReaderLanguageForRecord(ctx, tx))
	for _, choice := range choices {
		refs := choice.Refs
		if len(refs) == 0 || !allowed[refs[0]] {
			continue
		}
		if out.First == "" {
			out.First = refs[0]
		}
		out.WorkVersions[refs[0]] = choice.Version
		out.Decisions = append(out.Decisions, homereview.Decision{ID: refs[0], Action: "check", PriorityOnly: true, Why: why, Evidence: choice.Evidence})
	}
	return out, nil
}

func legacyOrder(ctx context.Context, tx pgx.Tx, now time.Time) (homereview.Result, error) {
	// An existing publication may predate the separate order. Its proof
	// is usable before the first worker confirmation writes that order.
	read, readErr := HomeReviewTx(ctx, tx, now)
	if readErr != nil || !read.Granted() || len(read.body) == 0 {
		return homereview.Result{}, readErr
	}
	result, found, readErr := read.dated(ctx, tx)
	if !found {
		return homereview.Result{}, readErr
	}
	return result, readErr
}
