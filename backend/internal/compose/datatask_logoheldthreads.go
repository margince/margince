// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// logoHeldThreadsDataTask opens the stored mail a signature logo alone kept
// private. It asks no model: it applies the answer each thread already has.
func logoHeldThreadsDataTask(pool *pgxpool.Pool) datatask.Task {
	threads := capture.NewThreadVerdictStore(InstallationDB(pool))
	return datatask.Task{
		ID: "core/1798856329_logo_held_threads_open", Version: 1,
		Title:    systemtext.Literal("datatask.title.core.1798856329_logo_held_threads_open"),
		Requires: []string{"core/1798456024"},
		Steps: []datatask.Step{{
			Name: "open_logo_held_threads", Limit: 50, MinLimit: 5,
			Audit:    datatask.AuditPolicy{PerRecord: true},
			Estimate: capture.EstimateLogoHeldThreads(logoHeldRule()),
			Batch:    openLogoHeldThreadsBatch(threads),
		}},
	}
}

// logoHeldRule is the verdict engine's own opening rule. No lane is asked here,
// so a mail must fit the smallest window a supported lane declares.
func logoHeldRule() capture.LogoHeldRule {
	return capture.LogoHeldRule{
		Kind: confidentialityOrdinary, Floor: confidentialityFloor,
		Admits: func(row capture.PendingThread) bool {
			_, held := heldWithoutAModel(row)
			// The question listed each image as a file it could not read.
			asked := row
			for _, name := range row.Attachments {
				asked.Documents = append(asked.Documents, capture.ThreadDocument{Filename: name, Unreadable: true})
			}
			return !held && !capture.ExplicitlyConfidential(row.Subject) &&
				confidentialityRequestBytes(asked) <= runner.MinimumPromptWindow
		},
	}
}

func openLogoHeldThreadsBatch(threads *capture.ThreadVerdictStore) func(context.Context, pgx.Tx, datatask.BatchIn) (datatask.BatchOut, error) {
	return func(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
		if err := auth.RequireSystem(ctx); err != nil {
			return datatask.BatchOut{}, err
		}
		after, err := datatask.UUIDCursor(in.Cursor)
		if err != nil {
			return datatask.BatchOut{}, err
		}
		rule := logoHeldRule()
		candidates, err := capture.LogoHeldThreadsTx(ctx, tx, rule, after, in.Limit)
		if err != nil {
			return datatask.BatchOut{}, err
		}
		keys := make([]string, 0, len(candidates))
		for _, candidate := range candidates {
			keys = append(keys, candidate.ThreadKey)
		}
		if err := storekit.WaitThreadKeysTx(ctx, tx, keys); err != nil {
			return datatask.BatchOut{}, err
		}
		scanned := make([]ids.UUID, 0, len(candidates))
		var touched []ids.UUID
		changed := 0
		for _, candidate := range candidates {
			scanned = append(scanned, candidate.ID)
			messages, err := threads.OpenLogoHeldThreadTx(ctx, tx, rule, candidate)
			if err != nil {
				return datatask.BatchOut{}, err
			}
			if len(messages) > 0 {
				touched = append(touched, messages...)
				changed++
			}
		}
		if err := activities.RecomputeAudiencesTx(ctx, tx, asActivityIDs(touched)); err != nil {
			return datatask.BatchOut{}, err
		}
		return datatask.AdvanceUUID(in, scanned, changed)
	}
}
