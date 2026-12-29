// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/migration"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/recordarchive"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Undoing a csv import: archiving what one landed, through each object's own
// archive path. Kept apart from the landing itself because reversing a run is
// its own act — it runs on a later request, on its own approval, and it must be
// idempotent in a way the landing is not.

var _ migration.UndoWriters = (*csvWriters)(nil)

// Reverse archives the native row a csv import created (IEM-WIRE-9), through
// each object's existing archive path — soft-delete only, per the contract's
// own convention, never a hard delete. Idempotent: a resumed undo may replay
// a row whose archive committed but whose checkpoint advance did not, and an
// already-archived row is left exactly as it is rather than re-archived (or
// erroring on a live-only read that no longer finds it).
func (w *csvWriters) Reverse(
	ctx context.Context, object string, nativeID ids.UUID, importedAt time.Time,
) error {
	// The precondition each archive re-asks under its own row lock. The undo's
	// page-level check already skipped the rows it found touched; this is what
	// puts the question in the same transaction as the write, since that check
	// and this write are different transactions and a human can act between them.
	untouched := contacts.NotTouchedByHumanSince(importedAt)
	archived, err := w.isArchived(ctx, object, nativeID)
	if err != nil {
		return fmt.Errorf("import undo: reading %s %s: %w", object, nativeID, err)
	}
	if archived {
		return nil
	}
	ctx = recordarchive.ForgettingTag(ctx, w.contextTag)
	switch object {
	case migration.ObjectLead:
		// The retired lead gives its ref back, so the same file imports again.
		_, err = w.contacts.DisqualifyLead(ctx, ids.From[ids.LeadKind](nativeID), contacts.DisqualifyLeadInput{}, untouched, contacts.ReleasingSourceKey())
	case migration.ObjectCompany:
		// A live deal or contact that still names the company keeps it.
		// Archiving would leave that record pointing at a hidden company.
		_, err = w.contacts.ArchiveCompany(ctx, ids.From[ids.CompanyKind](nativeID), nil, untouched, contacts.KeepWhileReferenced())
	case migration.ObjectContact:
		// The archive cascades to the contact's addresses, numbers and
		// relationships, so the child rows this run created go with it.
		_, err = w.contacts.ArchiveContact(ctx, ids.From[ids.ContactKind](nativeID), nil, untouched)
	case migration.ObjectDeal:
		// The archive takes the deal's stakeholder edges with it, so the edges
		// this run seated go too.
		_, err = w.deals.ArchiveDeal(ctx, ids.From[ids.DealKind](nativeID), nil, deals.NotTouchedByHumanSince(importedAt))
	case migration.ObjectActivity:
		// The archive takes the activity's links with it, so the contact's last
		// activity falls back to what was there before the import.
		_, err = w.activities.ArchiveActivity(ctx, ids.From[ids.ActivityKind](nativeID), nil, activities.NotTouchedByHumanSince(importedAt))
	case migration.ObjectProject, migration.ObjectProduct:
		err = w.record.Undo(ctx, nativeID, importedAt)
	default:
		return fmt.Errorf("import undo: %q is not a reversible object: %w", object, apperrors.ErrConflict)
	}
	if err != nil {
		return fmt.Errorf("import undo: reversing %s %s: %w", object, nativeID, keptCause(err))
	}
	return nil
}

// keptCause answers a refusal that leaves a row in place as a kept row with
// its reason, and any other error as it is.
func keptCause(err error) error {
	if wrapsA[*contacts.HumanTouchedError](err) || wrapsA[*deals.HumanTouchedError](err) ||
		wrapsA[*activities.HumanTouchedError](err) || wrapsA[*storekit.HumanTouchedError](err) {
		return &migration.KeptError{Why: migration.Why(migration.ReasonUndoEdited)}
	}
	if still, ok := errors.AsType[*contacts.StillReferencedError](err); ok {
		return &migration.KeptError{Why: migration.Why(migration.ReasonUndoStillReferenced,
			"deals", strconv.Itoa(still.Deals), "contacts", strconv.Itoa(still.Contacts))}
	}
	return err
}
