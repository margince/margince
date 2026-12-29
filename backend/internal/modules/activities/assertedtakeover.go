// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/mailquote"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// TakeOverAssertedActivityTx writes a connector's own reading of a message over
// a row a caller ASSERTED, and restamps the provenance to name the connector
// that read it.
//
// An import states what its source system remembered about a message; a
// connector read the message itself. When both describe one Message-ID the read
// copy is the better one — an exporting CRM stores its own rendering, with the
// HTML stripped, the quoted history rewritten and inline images dropped.
//
// It lives here rather than in capture because `activity` is this module's
// table to write. Capture decides that a take-over is due and calls through the
// seam compose injects, the same shape RecomputeAudienceTx travels.
//
// Only the fields a connector observes directly are written. The row's links,
// its participants and its audience are left as they are: they were decided
// when the row was created, other records point at them, and a capture arriving
// second has nothing better to say about who the message is filed against.
//
// `version` is not written: trg_activity_updated bumps it on every UPDATE of
// this table, so naming it would advance it twice and make one take-over look
// like two edits to a reader comparing versions.
// `wasCapturedBy` is the provenance being replaced, supplied by the caller
// because the caller has already read it to decide the row was asserted at all.
// Reading it again here would be a second reader of an audience-bearing row for
// a value this call already holds.
//
// The ROW-level authority is established BEFORE this is reached, and it is
// ResolveBindableIdentity: capture holds this row's id only because that
// function answered with it. Capture enforces that by calling this only for an
// id the resolve returned — a natural-key collision reaches
// replayClaimIsProvenTx instead, because that id was never vetted against a
// seat.
//
// The resolve says yes two ways. The SAME SEAT captured the row, and then
// restamping captured_by costs that seat nothing, which is what makes the
// rewrite safe rather than merely authorized: every scope clause reading the
// column matches on the trailing user id (auth/activitywritescope.go,
// auth/inheritedscope.go), so `human:<seat>` becoming `connector:gmail:<seat>`
// keeps the same seat's read and write authority over their own row. Or the row
// is an IMPORT naming an address the arriving seat has proven is theirs, which
// ResolveBindableIdentityProving admits and compose injects on the capture door
// only. That arm does move authority between seats, which is why the proof
// behind it is deliberately narrow — provider-attested labels alone, stated in
// SeatProvedAddressTx.
//
// Two gates that look right here are deliberately not used:
//
//   - EnsureActivityVisible admits any row the caller can merely DISCOVER, and
//     a link-less activity is discoverable by every seat in the workspace.
//     Discovery must never authorize a rewrite.
//   - EnsureActivityWritable asks whether the ROW is the caller's to change —
//     captured_by, assignee, host, or a writable link. A connector satisfies
//     captured_by only AFTER the restamp this function performs, so it would
//     refuse every legitimate take-over, which is the whole feature.
func TakeOverAssertedActivityTx(
	ctx context.Context, tx pgx.Tx, activityID ids.ActivityID, subject, body, wasCapturedBy, capturedBy string,
	senderIsMachine bool,
) error {
	// The OBJECT permission still binds, and is this function's own to ask. A
	// connector acts with the permissions of the human who granted it, so an
	// ordinary member's mailbox passes and a create-only passport does not.
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return err
	}
	// The liveness refusal, and the reason it is a lock rather than a
	// predicate: an archived row may have been archived by ERASURE, and
	// writing a message back over it would restore content retention
	// destroyed. LiveOnly answers ErrNotFound for an archived row, which the
	// caller reads as "nothing to take over".
	//
	// ResolveBindableIdentity already refused an archived holder, so this
	// closes the window between that read and this write rather than repeating
	// it.
	//
	// This is also the statutory-hold refusal, so no `restricted_at IS NULL`
	// predicate follows it. The activity_restricted_is_archived CHECK makes
	// held-but-live a state the table cannot hold. Every held row is archived and
	// LiveOnly refuses it. Both writers that place a hold (privacy.PinToFloor and
	// the erasure's restrict arm) archive in the same statement for that reason.
	// The predicate would be an unreachable fourth refusal, and a reader would
	// take it for the one doing the work.
	// TestAMessageUnderAStatutoryHoldIsNotTakenOver holds the outcome.
	if _, err := storekit.LockRow(ctx, tx, "activity", activityID.UUID, storekit.LiveOnly); err != nil {
		return err
	}
	ownEnd, err := takenOverOwnEnd(ctx, tx, activityID, subject, body)
	if err != nil {
		return err
	}
	// COALESCE on subject and body: a connector that reads a message with no
	// subject supplies an empty one. Letting that blank the import's subject
	// would lose the only description the row carries. The read
	// message's sender stamp only adds: the import's own From may have proved
	// it already.
	tag, err := tx.Exec(ctx, `
		UPDATE activity
		   SET subject           = COALESCE(NULLIF($2, ''), subject),
		       body              = COALESCE(NULLIF($3, ''), body),
		       body_own_end      = CASE WHEN $2 = '' AND $3 = '' THEN body_own_end ELSE $6::int END,
		       closes_thread     = CASE WHEN $2 = '' AND $3 = '' THEN closes_thread END,
		       captured_by       = $4,
		       sender_is_machine = sender_is_machine OR $5
		 WHERE id = $1`,
		activityID, subject, body, capturedBy, senderIsMachine, ownEnd)
	if err != nil {
		return fmt.Errorf("activities: writing the read message over %s: %w", activityID, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("activities: the asserted row %s vanished under the take-over", activityID)
	}
	before := map[string]any{"captured_by": wasCapturedBy}
	after := map[string]any{"captured_by": capturedBy}
	auditID, err := storekit.Audit(ctx, tx, "update", "activity", activityID.UUID, before, after)
	if err != nil {
		return fmt.Errorf("activities: auditing the take-over of %s: %w", activityID, err)
	}
	// The body is announced as a presence flag, which is all this event carries
	// for it: a subscriber that must know re-reads the row under its own
	// audience rather than receiving content on the wire.
	touched := true
	if err := storekit.EmitEvent(ctx, tx, auditID, activityID.UUID, eventsapi.PublicEventActivityUpdated{
		ChangedFields: eventsapi.PublicEventActivityChangedFields{Body: &touched},
	}); err != nil {
		return fmt.Errorf("activities: emitting the take-over of %s: %w", activityID, err)
	}
	return nil
}

// takenOverOwnEnd is the stored end of the text a take-over leaves. An empty
// field keeps the stored one, and a forward subject moves the end, so both are
// read under the row lock the caller holds.
func takenOverOwnEnd(ctx context.Context, tx pgx.Tx, activityID ids.ActivityID, subject, body string) (*int, error) {
	var kind string
	var storedSubject, storedBody *string
	if err := tx.QueryRow(ctx, `SELECT kind, subject, body FROM activity WHERE id = $1 AND archived_at IS NULL`, activityID).
		Scan(&kind, &storedSubject, &storedBody); err != nil {
		return nil, fmt.Errorf("activities: reading the asserted row %s for its own text: %w", activityID, err)
	}
	if subject == "" {
		subject = optional.OrEmpty(storedSubject)
	}
	if body != "" {
		storedBody = &body
	}
	return mailquote.OwnEnd(kind, subject, storedBody), nil
}

// AssertedMailTakenOverTx identifies a live mail this installation restamped.
// The caller has resolved the row under its own authority. Capture supplies
// the expected connector stamp, so a different mailbox cannot repair it.
// A repair holds the row live through its writes to prevent restoring erased content.
func AssertedMailTakenOverTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID, expected string, hold bool) (bool, error) {
	if hold {
		if _, err := storekit.LockRow(ctx, tx, "activity", id.UUID, storekit.LiveOnly); err != nil {
			if errors.Is(err, apperrors.ErrNotFound) {
				return false, nil
			}
			return false, err
		}
	}
	var taken bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM activity a JOIN audit_log l ON l.entity_type = 'activity' AND l.entity_id = a.id
		WHERE a.id = @id AND a.kind = 'email' AND a.archived_at IS NULL
		  AND (@expected = '' OR a.captured_by = @expected)
		  AND l.action = 'update' AND starts_with(l.before->>'captured_by', 'human:')
		  AND starts_with(a.captured_by, 'connector:') AND l.after->>'captured_by' = a.captured_by)`, pgx.StrictNamedArgs{
		"id": id, "expected": expected,
	}).Scan(&taken)
	if err != nil {
		return false, fmt.Errorf("activities: checking whether a mailbox took over this message: %w", err)
	}
	return taken, nil
}
