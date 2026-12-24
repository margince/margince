// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/meetingoutcome"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// bookedCopyShape is what the two rows of a booked pair say about each other.
type bookedCopyShape struct {
	CopyStatus, BookingStatus *string
	CopyNotes, BookingNotes   *string
	SameAudience              bool
	WidensReaders             bool
	BookedPair                bool
	BookingLinks, LinksToAdd  int
	Start                     time.Time
	Precision                 string
}

// readBookedCopyShape reads the pair after both rows are locked. BookedPair
// holds when the survivor is a booking and the copy is not.
func readBookedCopyShape(ctx context.Context, tx pgx.Tx, duplicate, survivor ids.ActivityID) (bookedCopyShape, error) {
	const sameLink = `(s.entity_type, s.contact_id, s.company_id, s.deal_id, s.lead_id, s.project_id)
		IS NOT DISTINCT FROM (l.entity_type, l.contact_id, l.company_id, l.deal_id, l.lead_id, l.project_id)`
	const audienceOf = `(SELECT coalesce(array_agg(m.subject_type || ':' || m.subject_id::text ORDER BY m.subject_type, m.subject_id), '{}')
		FROM activity_audience_member m WHERE m.activity_id = %s.id)`
	var shape bookedCopyShape
	err := tx.QueryRow(ctx, `
		SELECT d.meeting_status, s.meeting_status,
		       (`+meetingoutcome.RecordBodySQL("d")+`), (`+meetingoutcome.RecordBodySQL("s")+`),
		       d.audience = s.audience AND `+sprintf(audienceOf, "d")+` = `+sprintf(audienceOf, "s")+`,
		       (`+readersWidenedBy(true)+`),
		       EXISTS (SELECT 1 FROM meeting_invitation i WHERE i.activity_id = s.id)
		         AND NOT EXISTS (SELECT 1 FROM meeting_invitation i WHERE i.activity_id = d.id),
		       (SELECT count(*) FROM activity_link a WHERE a.activity_id = s.id),
		       (SELECT count(*) FROM activity_link l WHERE l.activity_id = d.id AND NOT EXISTS (
		          SELECT 1 FROM activity_link s WHERE s.activity_id = $2 AND `+sameLink+`)),
		       s.occurred_at, s.occurred_precision
		  FROM activity d, activity s WHERE d.id = $1 AND s.id = $2
		   AND d.restricted_at IS NULL AND s.restricted_at IS NULL`, duplicate, survivor).Scan(
		&shape.CopyStatus, &shape.BookingStatus, &shape.CopyNotes, &shape.BookingNotes, &shape.SameAudience, &shape.WidensReaders,
		&shape.BookedPair, &shape.BookingLinks, &shape.LinksToAdd, &shape.Start, &shape.Precision)
	if errors.Is(err, pgx.ErrNoRows) {
		return bookedCopyShape{}, nil
	}
	if err != nil {
		return shape, fmt.Errorf("activities: reading a booked meeting beside its calendar copy: %w", err)
	}
	return shape, nil
}

// outcomeToCarry answers the outcome the booking takes from the copy, and
// whether the two outcomes allow the pair to merge at all. A booking that was
// canceled keeps its status, so a copy's outcome cannot land on it.
func (b bookedCopyShape) outcomeToCarry() (carry *string, mergeable bool) {
	if !isMeetingOutcome(b.CopyStatus) {
		return nil, true
	}
	if isMeetingOutcome(b.BookingStatus) {
		return nil, *b.CopyStatus == *b.BookingStatus
	}
	open := b.BookingStatus == nil || *b.BookingStatus == string(commonapi.ActivityMeetingStatusBooked)
	return b.CopyStatus, open
}

// notesToCarry is outcomeToCarry for the internal notes.
func (b bookedCopyShape) notesToCarry() (carry *string, mergeable bool) {
	if b.CopyNotes == nil {
		return nil, true
	}
	if b.BookingNotes != nil {
		return nil, *b.CopyNotes == *b.BookingNotes
	}
	return b.CopyNotes, true
}

// CarryBookedCopyTx moves what a calendar copy holds onto the booking it
// duplicates, so the copy retires with nothing lost. It carries the outcome,
// notes and record links the booking lacks, and every row that points at the
// copy (see repointMeetingReferencesTx).
// It answers false, and writes nothing, in four cases. The pair is not a
// booking and a copy. The two hold different outcomes or notes. Other readers
// may see each. The carry needs a write only a system job may make.
// The caller holds both row locks.
func (s *Store) CarryBookedCopyTx(ctx context.Context, tx pgx.Tx, duplicate, survivor ids.ActivityID) (bool, error) {
	if err := requireFoldActor(ctx, "carries a calendar copy's work onto its booking"); err != nil {
		return false, err
	}
	shape, err := readBookedCopyShape(ctx, tx, duplicate, survivor)
	if err != nil || !shape.BookedPair || !shape.SameAudience || shape.WidensReaders {
		return false, err
	}
	if blocked, err := copyHoldsBlockingRowsTx(ctx, tx, duplicate); err != nil || blocked {
		return false, err
	}
	status, notes, fits, err := s.carryPlan(ctx, tx, shape)
	if err != nil || !fits {
		return false, err
	}
	return true, s.carryBookedCopy(ctx, tx, duplicate, survivor, status, notes, shape)
}

// carryPlan answers the outcome and notes the booking takes, and whether the carry fits.
// It fits when both sides agree, links stay capped, the outcome is due and the actor may write it.
func (s *Store) carryPlan(ctx context.Context, tx pgx.Tx, shape bookedCopyShape) (status, notes *string, fits bool, err error) {
	status, statusFits := shape.outcomeToCarry()
	notes, notesFit := shape.notesToCarry()
	if !statusFits || !notesFit || shape.BookingLinks+shape.LinksToAdd > maxActivityLinks {
		return nil, nil, false, nil
	}
	if status != nil {
		if err := refuseOutcomeAt(ctx, tx, status, &shape.Start, shape.Precision, new(s.now())); err != nil {
			if _, early := errors.AsType[*MeetingNotTakenPlaceError](err); early {
				return nil, nil, false, nil
			}
			return nil, nil, false, err
		}
	}
	if actor, _ := principal.Actor(ctx); actor.Type != principal.PrincipalSystem && (status != nil || notes != nil || shape.LinksToAdd > 0) {
		return nil, nil, false, nil
	}
	return status, notes, true, nil
}

// carryBookedCopy writes the carry once CarryBookedCopyTx has judged it to fit,
// and audits the booking with the copy the work came from.
func (s *Store) carryBookedCopy(
	ctx context.Context, tx pgx.Tx, duplicate, survivor ids.ActivityID, status, notes *string, shape bookedCopyShape,
) error {
	lock, err := storekit.LockRow(ctx, tx, "activity", survivor.UUID, storekit.LiveOnly)
	if err != nil {
		return fmt.Errorf("activities: locking a booked meeting: %w", err)
	}
	patch := storekit.NewPatch()
	if status != nil {
		patch.Set("meeting_status", shape.BookingStatus, *status)
	}
	if notes != nil {
		patch.Set("meeting_notes", shape.BookingNotes, *notes)
	}
	if !patch.Empty() {
		if err := patch.ApplyLocked(ctx, tx, lock); err != nil {
			return fmt.Errorf("activities: carrying a calendar copy's outcome and notes: %w", err)
		}
	}
	if status != nil {
		if err := s.carryMeetingTransitionTx(ctx, tx, duplicate, survivor, *status, shape); err != nil {
			return err
		}
	}
	links, err := carryMissingLinksTx(ctx, tx, duplicate, survivor)
	if err != nil {
		return err
	}
	moved, err := repointMeetingReferencesTx(ctx, tx, duplicate, survivor)
	if err != nil {
		return err
	}
	if patch.Empty() && len(links) == 0 && moved == 0 {
		return nil
	}
	evidence := map[string]any{meetingCopyFoldedFromKey: duplicate.String(), "links_added": links, "references_moved": moved}
	return auditCarry(ctx, tx, survivor, patch, evidence)
}

// carryMeetingTransitionTx gives the booking the copy's own transition into
// status, with the time, actor, eligibility and credit it was recorded with.
// A report as of an earlier week then still counts the meeting where it was held.
// The booking's host takes the credit. Without such a row the booking records
// the transition now.
func (s *Store) carryMeetingTransitionTx(ctx context.Context, tx pgx.Tx, duplicate, survivor ids.ActivityID, status string, shape bookedCopyShape) error {
	scheduled := scheduledAs(shape.Start, shape.Precision)
	var start *time.Time
	var precision *string
	if scheduled != nil {
		start, precision = &scheduled.At, new(scheduledPrecision(*scheduled))
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO activity_meeting_history
		  (activity_id,status,scheduled_start,scheduled_precision,actor,host_id_at_change,effective_at,customer_eligible_at_change,credited_seats_at_change,partial_pre_history)
		SELECT $2,h.status,$4,$5,h.actor,a.host_user_id,h.effective_at,h.customer_eligible_at_change,h.credited_seats_at_change,h.partial_pre_history
		  FROM activity_meeting_history h, activity a
		 WHERE h.activity_id = $1 AND h.status = $3 AND a.id = $2 AND a.restricted_at IS NULL
		 ORDER BY h.effective_at DESC, h.created_at DESC LIMIT 1`, duplicate, survivor, status, start, precision)
	if err != nil {
		return fmt.Errorf("activities: carrying a calendar copy's meeting history: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	at := s.now()
	return recordMeetingTransition(ctx, tx, meetingTransition{RecordedAt: &at, ActivityID: survivor, Status: status, Scheduled: scheduled})
}

// auditCarry records what the booking gained and announces it. The outcome and
// notes are field images; links and moved rows ride in the evidence beside the
// copy's id.
func auditCarry(ctx context.Context, tx pgx.Tx, survivor ids.ActivityID, patch *storekit.Patch, evidence map[string]any) error {
	var auditID ids.UUID
	var err error
	if patch.Empty() {
		auditID, err = storekit.AuditEventWithEvidence(ctx, tx, "update", "activity", survivor.UUID, map[string]any{"meeting_work_carried": true}, evidence)
	} else {
		auditID, err = storekit.AuditWithEvidence(ctx, tx, "update", "activity", survivor.UUID, patch.Before(), patch.After(), evidence)
	}
	if err != nil {
		return fmt.Errorf("activities: auditing the work a booking took from its calendar copy: %w", err)
	}
	return storekit.EmitEvent(ctx, tx, auditID, survivor.UUID, eventsapi.PublicEventActivityUpdated{})
}

// carryMissingLinksTx files the booking under every record the copy is filed
// under and the booking is not. It answers the record type of each link written.
func carryMissingLinksTx(ctx context.Context, tx pgx.Tx, duplicate, survivor ids.ActivityID) ([]string, error) {
	rows, err := tx.Query(ctx, `
		INSERT INTO activity_link (activity_id, entity_type, contact_id, company_id, deal_id, lead_id, project_id,
		                           deal_relevance, relevance_source, work_given_by)
		SELECT $2, l.entity_type, l.contact_id, l.company_id, l.deal_id, l.lead_id, l.project_id,
		       l.deal_relevance, l.relevance_source, l.work_given_by
		  FROM activity_link l
		 WHERE l.activity_id = $1
		   AND EXISTS (SELECT 1 FROM activity c WHERE c.id = l.activity_id AND c.restricted_at IS NULL)
		   AND NOT EXISTS (
		       SELECT 1 FROM activity_link s WHERE s.activity_id = $2
		          AND (s.entity_type, s.contact_id, s.company_id, s.deal_id, s.lead_id, s.project_id)
		              IS NOT DISTINCT FROM (l.entity_type, l.contact_id, l.company_id, l.deal_id, l.lead_id, l.project_id))
		ON CONFLICT DO NOTHING
		RETURNING entity_type`, duplicate, survivor)
	if err != nil {
		return nil, fmt.Errorf("activities: carrying a calendar copy's record links: %w", err)
	}
	links, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("activities: carrying a calendar copy's record links: %w", err)
	}
	return links, nil
}
