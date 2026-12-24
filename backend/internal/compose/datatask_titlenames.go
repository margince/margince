// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// titleNamesDataTask empties the first name of a contact capture named by a
// title ("Dr" for "Prof Dr Weiss"). It reads the name again from the stored
// originals of the mails that created the contact. Without one, the name stays.
func titleNamesDataTask() datatask.Task {
	return datatask.Task{
		ID: "core/1798107514_title_first_names", Version: 1,
		Title: systemtext.Literal("datatask.title.core.1798107514_title_first_names"),
		Steps: []datatask.Step{{
			Name: "contacts", Limit: 200, MinLimit: 10,
			Audit:    datatask.AuditPolicy{PerRecord: true},
			Estimate: estimateInitialsNames, Batch: repairTitleNamesBatch,
		}},
	}
}

func repairTitleNamesBatch(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return datatask.BatchOut{}, err
	}
	after, err := datatask.UUIDCursor(in.Cursor)
	if err != nil {
		return datatask.BatchOut{}, err
	}
	page, err := contacts.TitleNamePageTx(ctx, tx, after, in.Limit)
	if err != nil {
		return datatask.BatchOut{}, err
	}
	changed := 0
	for _, candidate := range page.Candidates {
		headers, err := headerNamesOf(ctx, tx, candidate)
		if err != nil {
			return datatask.BatchOut{}, err
		}
		moved, err := contacts.RepairTitleNameTx(ctx, tx, candidate, headers)
		if err != nil {
			return datatask.BatchOut{}, err
		}
		if moved {
			changed++
		}
	}
	return datatask.AdvanceUUID(in, page.Scanned, changed)
}
