// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// A guest's first meeting is the one booking with something to do before it.
// No meeting with their record comes before it, whoever held that meeting. It
// files a task for the host, due when the meeting starts. A move carries the
// open task to the new start, and a cancel closes it, wherever the change was
// made. A repeat meeting files nothing, so the Worklist stays quiet.

// keepFirstMeetingPrepTx files, moves or closes the host's preparation task
// for the meeting row holds.
func (s *Store) keepFirstMeetingPrepTx(ctx context.Context, tx pgx.Tx, row invitationRow, change string) error {
	switch change {
	case GuestBooked:
		return s.fileFirstMeetingPrepTx(ctx, tx, row)
	case GuestMoved, GuestCanceled:
		return s.followFirstMeetingPrepTx(ctx, tx, row, change)
	default:
		return nil
	}
}

func (s *Store) fileFirstMeetingPrepTx(ctx context.Context, tx pgx.Tx, row invitationRow) error {
	if invitationSource(ctx) != publicBookingSource {
		return nil
	}
	guest, booked := bookerOf(row.Appointment)
	target, known := linkTargetOf(guest.Basis)
	if !booked || !known || guest.ID.IsZero() {
		return nil
	}
	first, err := firstMeetingWith(ctx, tx, target, guest.ID, row)
	if err != nil || !first {
		return err
	}
	name := strings.TrimSpace(guest.Name)
	if name == "" {
		name = guest.Address
	}
	title := systemtext.Sentence("booking.first_meeting_prep", systemtext.Label(name))
	// A captured contact's name is not held to the form's length, so the
	// subject is fitted to one line like a notice's.
	text, subject, _ := systemtext.FitForWrite(ctx, &systemtext.Message{Version: 1, Subject: title},
		systemtext.Canonical(title, textlang.English), "", values.TextLineCharacters, 0)
	source, key, meeting := provenance.FirstMeetingPrepSource, row.ID.String(), row.ID
	due, assignee := row.Appointment.Start, row.Host
	_, _, err = s.LogActivityTx(ctx, tx, LogActivityInput{
		SystemText: text,
		Kind:       string(crmcontracts.ActivityKindTask), Subject: &subject, OccurredAt: &due, DueAt: &due, DueHasTime: true,
		TaskType:     new(crmcontracts.TaskTypeDo),
		SourceSystem: &source, SourceID: &key, SourceActivityID: &meeting,
		Links:      []ActivityLinkInput{{EntityType: guest.Basis, EntityID: guest.ID}},
		Source:     provenance.RecordSourceAutomation,
		Origin:     OriginSystemRemediation,
		AssigneeID: &assignee,
	})
	return err
}

// firstMeetingWith says no meeting with the guest's record starts before this
// one and still stands. A booked meeting starts when its appointment now says,
// even while a move is still on its way to the calendar. A meeting being
// canceled no longer stands, even when that cancel waits on attention.
func firstMeetingWith(ctx context.Context, tx pgx.Tx, target linkTarget, record ids.UUID, row invitationRow) (bool, error) {
	var met bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM activity_link l JOIN activity e ON e.id = l.activity_id
		LEFT JOIN meeting_invitation i ON i.activity_id = e.id
		WHERE `+target.linkedSQL("l", 1)+` AND e.id <> $2 AND e.kind = $3 AND e.archived_at IS NULL
		  AND e.meeting_status IS DISTINCT FROM $4
		  AND CASE WHEN i.activity_id IS NULL THEN `+occurredday.BeforeSQL("e", "$5")+`
		      ELSE i.status <> ALL($6) AND i.command <> $7 AND (i.appointment->>'Start')::timestamptz < $5 END)`,
		record, row.ID, KindMeeting, invitationCanceled, row.Appointment.Start,
		[]string{invitationCanceling, invitationCanceled, invitationErased}, invitationCancel).Scan(&met)
	if err != nil {
		return false, fmt.Errorf("activities: reading earlier meetings with the guest: %w", err)
	}
	return !met, nil
}

// firstMeetingPrepActor writes the task's follow: whoever moved or canceled the
// meeting may hold no right to a task that was given to a colleague.
const firstMeetingPrepActor = "system:first-meeting-prep"

// followFirstMeetingPrepTx moves the open preparation task to the meeting's
// new start, or closes it once the meeting is canceled. A start outside the
// window a task may be due in leaves the task where it was.
func (s *Store) followFirstMeetingPrepTx(ctx context.Context, tx pgx.Tx, row invitationRow, change string) error {
	var id ids.UUID
	var version int64
	err := tx.QueryRow(ctx, `SELECT id, version FROM activity
		WHERE source_system = $1 AND source_id = $2 AND kind = $3 AND NOT is_done AND archived_at IS NULL
		FOR UPDATE`, provenance.FirstMeetingPrepSource, row.ID.String(), crmcontracts.ActivityKindTask).Scan(&id, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("activities: reading the first meeting's preparation task: %w", err)
	}
	at := s.now()
	in := UpdateActivityInput{IfVersion: &version, recordedAt: &at, recordZone: s.recordZone}
	switch {
	case change == GuestCanceled:
		in.IsDone = new(true)
	case values.DueInWindow(row.Appointment.Start, at):
		in.DueAt, in.DueHasTime = new(row.Appointment.Start), new(true)
	default:
		return nil
	}
	ctx = principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalSystem, ID: firstMeetingPrepActor})
	_, err = updateActivityInTx(ctx, tx, ids.From[ids.ActivityKind](id), in)
	return err
}
