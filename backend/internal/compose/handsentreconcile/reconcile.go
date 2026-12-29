// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package handsentreconcile settles which waiting message a captured copy
// repeats: a scheduled one, which activities owns, or a delivery, which comms owns.
package handsentreconcile

import (
	"context"
	"log/slog"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/handsent"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Reconciler joins the two owners of a waiting message.
type Reconciler struct {
	Scheduled  *activities.Store
	Deliveries *comms.Store
	// HoldScope is the system scope a hold on this seat's message runs under.
	HoldScope func(ctx context.Context, seat ids.UUID) context.Context
}

// Reconcile holds or stops the message the captured copy repeats, when exactly
// one could be meant.
func (r Reconciler) Reconcile(ctx context.Context, tx pgx.Tx, sentCopy handsent.Copy) error {
	holding := r.HoldScope(ctx, sentCopy.Seat)
	if trace, ok := principal.CorrelationID(ctx); ok {
		holding = principal.WithCorrelationID(holding, trace)
	}
	// Scheduled rows lock first, as the fire locks them. A fire that wins the
	// lock has then staged the delivery the next read finds.
	matches, err := r.Scheduled.HandSentMatchesTx(holding, tx, sentCopy)
	if err != nil {
		return err
	}
	if len(matches) == 0 {
		return r.Deliveries.AdoptHandSentTx(ctx, tx, sentCopy)
	}
	rivals, err := r.Deliveries.HandSentRivalsTx(holding, tx, sentCopy)
	if err != nil {
		return err
	}
	// A held message sends nothing by itself, so it makes no other ambiguous.
	meant := slices.DeleteFunc(slices.Clone(matches), func(m activities.HandSentMatch) bool { return !m.Waiting })
	if len(meant) == 0 {
		if rivals.Pending+rivals.GivenUp > 0 {
			return r.Deliveries.AdoptHandSentTx(ctx, tx, sentCopy)
		}
		meant = matches
	}
	if rivals.Pending > 0 || len(meant) > 1 {
		slog.WarnContext(ctx, "ambiguous hand-sent match", "scheduled", len(meant), "deliveries", rivals.Pending)
		return nil
	}
	return r.Scheduled.HoldHandSentTx(holding, tx, meant[0], sentCopy)
}
