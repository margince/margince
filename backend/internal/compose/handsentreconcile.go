// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// A captured copy of a mail may repeat a message its author still has waiting:
// a scheduled one, which activities owns, or a staged delivery, which comms owns.

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/handsent"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// NewHandSentReconcile holds or stops the message a captured copy repeats, when
// exactly one could be meant. Exported so the integration suite drives the
// hook production composes.
func NewHandSentReconcile(pool *pgxpool.Pool) capture.HandSentReconcile {
	deliveries := comms.NewStore(InstallationDB(pool), time.Now, sentIdentity(InstallationDB(pool)))
	scheduled := sendStore(pool, SendPath{})
	return func(ctx context.Context, tx pgx.Tx, sentCopy handsent.Copy) error {
		holding := onTraceOf(holdScopeFor(ctx, sentCopy.Seat), ctx)
		// Scheduled rows lock first, as the fire locks them. A fire that wins the
		// lock has then staged the delivery the read below finds.
		matches, err := scheduled.HandSentMatchesTx(holding, tx, sentCopy)
		if err != nil {
			return err
		}
		if len(matches) == 0 {
			return deliveries.AdoptHandSentTx(ctx, tx, sentCopy)
		}
		rivals, err := deliveries.HandSentRivalsTx(holding, tx, sentCopy)
		if err != nil {
			return err
		}
		// A message already held sends nothing by itself, so it does not make a
		// message that will go out ambiguous.
		meant := slices.DeleteFunc(slices.Clone(matches), func(m activities.HandSentMatch) bool { return !m.Waiting })
		if len(meant) == 0 {
			if rivals > 0 {
				return deliveries.AdoptHandSentTx(ctx, tx, sentCopy)
			}
			meant = matches
		}
		if rivals > 0 || len(meant) > 1 {
			slog.WarnContext(ctx, "ambiguous hand-sent match", "scheduled", len(meant), "deliveries", rivals)
			return nil
		}
		return scheduled.HoldHandSentTx(holding, tx, meant[0], sentCopy)
	}
}

// onTraceOf keeps a system scope on the trace of the work that caused it.
func onTraceOf(scope, cause context.Context) context.Context {
	if trace, ok := principal.CorrelationID(cause); ok {
		return principal.WithCorrelationID(scope, trace)
	}
	return scope
}
