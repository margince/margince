// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Why a row pointing at a retired calendar copy stays on it.
const (
	keptByRetirement = "the retirement moves or re-derives it"
	keptAsCopyState  = "state of the copy's own sync or delivery, which the booking has its own of"
	keptAsProvenance = "names where a fact came from, and the archived copy still answers that"
)

// copyKeptReferences names the foreign keys to activity(id) whose rows stay on
// a retired calendar copy. TestEveryCopyReferenceHasOnePolicy holds this map,
// copyMovedReferences and copyBlockingReferences to the catalog.
var copyKeptReferences = map[string]string{
	"capture_sync_state.last_failed_media_activity_id":       keptAsProvenance,
	"capture_thread_verdict.first_activity_id":               keptAsProvenance,
	"communication_basis.source_activity_id":                 keptAsProvenance,
	"company_profile_field_legacy.source_activity_id":        keptAsProvenance,
	"contact.created_from_activity_id":                       keptAsProvenance,
	"contact_signature_enrich_state.activity_id":             keptAsProvenance,
	"contact_signature_enrich_state.retry_activity_id":       keptAsProvenance,
	"deal_suggestion_evidence.activity_id":                   keptAsProvenance,
	"field_provenance.source_activity_id":                    keptAsProvenance,
	"intro_request.source_activity_id":                       keptAsProvenance,
	"deal_correction.note_activity_id":                       keptAsProvenance,
	"transcript_read.activity_id":                            keptAsProvenance,
	"activity_identity.activity_id":                          keptByRetirement,
	"activity_link.activity_id":                              keptByRetirement,
	"activity_participant.activity_id":                       keptByRetirement,
	"activity_participant_replay.activity_id":                keptByRetirement,
	"attachment.owner_activity_id":                           keptByRetirement,
	"capture_import.activity_id":                             keptByRetirement,
	"capture_chat_notice.activity_id":                        keptAsProvenance,
	"capture_party_source.activity_id":                       keptByRetirement,
	"capture_party_source_replay.activity_id":                keptByRetirement,
	"capture_pending_counterparty.activity_id":               keptByRetirement,
	"activity_audience_member.activity_id":                   keptAsCopyState,
	"activity_calendar_method_backfill.activity_id":          keptAsCopyState,
	"activity_link_suggestion.activity_id":                   keptAsCopyState,
	"activity_meeting_attendee_repair.activity_id":           keptAsCopyState,
	"activity_meeting_history.activity_id":                   keptAsCopyState,
	"activity_meeting_rsvp_backfill.activity_id":             keptAsCopyState,
	"activity_reader_state.activity_id":                      keptAsCopyState,
	"activity_reminder_delivery.activity_id":                 keptAsCopyState,
	"activity_retention_evidence.activity_id":                keptAsCopyState,
	"meeting_invitation.activity_id":                         keptAsCopyState,
	"meeting_proposal.activity_id":                           keptAsCopyState,
	"meeting_readiness.activity_id":                          keptAsCopyState,
	"scheduled_send.activity_id":                             keptAsCopyState,
	"scheduled_send.anchor_activity_id":                      keptAsCopyState,
	"tag_interest_read.activity_id":                          keptAsCopyState,
	"tag_suggestion_evidence.activity_id":                    keptAsCopyState,
	"activity_mail_reference.activity_id":                    keptAsCopyState,
	"activity_own_sent_mail_repair.activity_id":              keptAsCopyState,
	"activity_reply_verdict_history.activity_id":             keptAsCopyState,
	"activity_request_settlement.request_activity_id":        keptAsCopyState,
	"activity_request_settlement.judged_through_activity_id": keptAsCopyState,
	"activity_review_response.activity_id":                   keptAsCopyState,
}

// copyMovedReferences are the keys the activities module re-points itself,
// because it owns the table and can audit and announce each row.
var copyMovedReferences = map[string]string{
	"activity.source_activity_id": "transcripts and tasks filed from the meeting",
}

const queuedAgainstMeeting = "a message queued against the meeting"

// copyBlockingReferences are the keys whose owner is another module and whose
// rows carry an open obligation. A copy with such a row stays live, because
// archiving it would leave the obligation on a hidden meeting.
var copyBlockingReferences = map[string]string{
	"activity_commitment_admission.renewed_by":         "a commitment admitted from the meeting",
	"activity_commitment_admission.source_activity_id": "a commitment admitted from the meeting",
	"assurance_exception.task_activity_id":             "an assurance task",
	"assurance_task_item.task_activity_id":             "an assurance task",
	"chat_root.activity_id":                            "a chat thread rooted on the meeting",
	"comms_outbound.activity_id":                       queuedAgainstMeeting,
	"comms_outbound.answers_activity_id":               queuedAgainstMeeting,
	"comms_outbound.sent_by_hand_activity_id":          queuedAgainstMeeting,
	"conversation_claim.source_activity_id":            "a claim taken from the meeting",
	"conversation_claim.task_activity_id":              "a claim taken from the meeting",
	"task_explanation.activity_id":                     "a task's explanation kept per reader",
}

// splitReference splits a "table.column" key of the maps above.
func splitReference(key string) (table, column string) {
	table, column, _ = strings.Cut(key, ".")
	return table, column
}

// copyHoldsBlockingRowsTx answers whether any row of another module's table
// still points at the copy, or a held activity row names it as its source.
// Both stop the fold before anything is written.
func copyHoldsBlockingRowsTx(ctx context.Context, tx pgx.Tx, duplicate ids.ActivityID) (bool, error) {
	keys := make([]string, 0, len(copyBlockingReferences))
	for key := range copyBlockingReferences {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		table, column := splitReference(key)
		var found bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+pgx.Identifier{table}.Sanitize()+` WHERE `+pgx.Identifier{column}.Sanitize()+` = $1)`, duplicate).Scan(&found); err != nil {
			return false, fmt.Errorf("activities: looking for rows on %s that point at a calendar copy: %w", key, err)
		}
		if found {
			return true, nil
		}
	}
	var held bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM activity WHERE source_activity_id = $1 AND restricted_at IS NOT NULL)`, duplicate).Scan(&held); err != nil {
		return false, fmt.Errorf("activities: looking for held rows filed from a calendar copy: %w", err)
	}
	return held, nil
}

// repointMeetingReferencesTx points the transcripts and tasks filed from the
// copy at the booking. Each row is audited and announced as an update of its
// own, and the answer is how many moved.
func repointMeetingReferencesTx(ctx context.Context, tx pgx.Tx, duplicate, survivor ids.ActivityID) (int, error) {
	rows, err := tx.Query(ctx, `UPDATE activity SET source_activity_id = $2 WHERE source_activity_id = $1 AND restricted_at IS NULL RETURNING id`, duplicate, survivor)
	if err != nil {
		return 0, fmt.Errorf("activities: moving the rows filed from a calendar copy: %w", err)
	}
	moved, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return 0, fmt.Errorf("activities: moving the rows filed from a calendar copy: %w", err)
	}
	for _, id := range moved {
		auditID, err := storekit.AuditEventWithEvidence(ctx, tx, "update", "activity", id,
			map[string]any{"meeting_work_carried": true},
			map[string]any{meetingCopyFoldedFromKey: duplicate.String(), "column": "source_activity_id"})
		if err != nil {
			return 0, fmt.Errorf("activities: auditing a row moved off a calendar copy: %w", err)
		}
		if err := storekit.EmitEvent(ctx, tx, auditID, id, eventsapi.PublicEventActivityUpdated{}); err != nil {
			return 0, err
		}
	}
	return len(moved), nil
}
