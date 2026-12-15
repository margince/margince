// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// OverruledNotesReader answers which of these notes report a change that no
// longer stands. Compose binds the deals module's read, because a timeline
// reader has no store to carry it and activities may not import deals.
type OverruledNotesReader func(ctx context.Context, tx pgx.Tx, notes []ids.UUID) (map[ids.UUID]bool, error)

var boundOverruledNotes atomic.Pointer[OverruledNotesReader]

// UseOverruledNotes binds the reader behind Activity.change_overruled. Compose
// calls it once; nil unbinds. Unbound, no note reads as overruled.
func UseOverruledNotes(read OverruledNotesReader) {
	if read == nil {
		boundOverruledNotes.Store(nil)
		return
	}
	boundOverruledNotes.Store(&read)
}

// stampChangeOverruled runs first in WithEmailRowFacts, which every list path
// calls, so no path skips it. It sets change_overruled on the readable notes of a page
// with one query for the page. A withheld row carries no flag, since it would
// tell a reader who cannot open the note that a change was made.
func stampChangeOverruled(ctx context.Context, tx pgx.Tx, page []crmcontracts.Activity) error {
	read := boundOverruledNotes.Load()
	if read == nil {
		return nil
	}
	var notes []ids.UUID
	for i := range page {
		readable := page[i].ContentState == nil || *page[i].ContentState == crmcontracts.ActivityContentStateAvailable
		if page[i].Kind == crmcontracts.ActivityKindNote && readable {
			notes = append(notes, ids.UUID(page[i].Id))
		}
	}
	if len(notes) == 0 {
		return nil
	}
	overruled, err := (*read)(ctx, tx, notes)
	if err != nil {
		return fmt.Errorf("activities: reading which notes report an overruled change: %w", err)
	}
	for i := range page {
		if overruled[ids.UUID(page[i].Id)] {
			page[i].ChangeOverruled = new(true)
		}
	}
	return nil
}

// ChangeOverruled is whether the row is a note of a Margince change that no
// longer holds. A reader that builds text from the newest rows leaves it out.
func ChangeOverruled(a crmcontracts.Activity) bool {
	return a.ChangeOverruled != nil && *a.ChangeOverruled
}
