// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// StandingActivities answers which of these activities still stand for THIS
// caller: live, and within the caller's own discover scope. Ids that are
// archived, outside that scope, or gone are simply absent from the set.
//
// It exists for advice that was STORED and is replayed later. A suggestion
// written days ago cites records that can be archived afterwards, and a
// finding whose record is gone is a card quoting something the reader can no
// longer open. Answering that needs a question about the ROW — is it still
// there — and nothing about its content.
//
// The gate is the discover gate, deliberately, and this is the whole
// reason the probe is separate from EmailSummariesByIDBatch. That reader is
// narrower twice over: it admits only `kind = 'email'`, and it takes the
// content gate because it prints a subject and a body preview. A
// caller asking "does this row still stand" through it would read a live
// MEETING as gone, and a live email whose CONTENT this reader may not see as
// gone too — retracting advice that is perfectly valid. Existence is the
// discover question, so it takes the discover gate.
func StandingActivities(
	ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID,
) (map[ids.UUID]bool, error) {
	return citedActivitiesAdmittedBy(ctx, tx, activityIDs, true, auth.ActivityDiscoverSubset)
}

// ReadableActivityContent answers which of these activities THIS caller may
// read the WORDS of: live, and within the caller's own content scope. Ids that
// are archived, outside that scope, or gone are simply absent from the set.
//
// The third of the batch probes over one cited list, and the three differ only
// in which question they ask. StandingActivities asks whether the ROW still
// stands, under the discover gate. EmailSummariesByIDBatch asks for the email
// row itself, under the content gate and only for `kind = 'email'`. This asks
// the content question alone, of any kind.
//
// That last difference is the whole reason it exists. Advice that was STORED
// quotes a message verbatim, and an audience narrowed after the write leaves
// those words readable on every replay. The summary reader cannot answer for
// them: its silence means "not an email, or not yours", so blanking on it would
// also blank a meeting's own title from a reader entitled to it.
func ReadableActivityContent(
	ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID,
) (map[ids.UUID]bool, error) {
	return citedActivitiesAdmittedBy(ctx, tx, activityIDs, true, auth.ActivityContentSubset)
}

// CitedActivityContent is ReadableActivityContent with archived activities
// included: a stored card may go on naming one that the reader can still open.
func CitedActivityContent(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID) (map[ids.UUID]bool, error) {
	return citedActivitiesAdmittedBy(ctx, tx, activityIDs, false, auth.ActivityContentSubset)
}

// citedActivitiesAdmittedBy asks one access question about a cited list. An id
// the caller may not reach is absent and never an error. A seat with no
// activity.read reaches none of them, and the caller's page still renders.
func citedActivitiesAdmittedBy(
	ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID, live bool,
	admitted func(context.Context, pgx.Tx, []ids.UUID, bool) (map[ids.UUID]bool, error),
) (map[ids.UUID]bool, error) {
	err := auth.Require(ctx, "activity", principal.ActionRead)
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return map[ids.UUID]bool{}, nil
	}
	if err != nil {
		return nil, err
	}
	return admitted(ctx, tx, activityIDs, live)
}
