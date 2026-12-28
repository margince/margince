// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"errors"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestAPastInvitationCanBeCalledOffWithoutContactingItsGuest(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	meeting := f.book(t)
	f.now = monday(12)
	id := ids.From[ids.ActivityKind](ids.UUID(meeting.Id))
	saved, err := f.store.UpdateActivity(f.ctx, id, UpdateActivityInput{MeetingStatus: new("canceled"), MeetingCanceledBy: new("them")})
	if err != nil {
		t.Fatal(err)
	}
	if saved.MeetingCanceledBy == nil || string(*saved.MeetingCanceledBy) != "them" || saved.MeetingStatus == nil || *saved.MeetingStatus != "canceled" || (saved.AwaitingOutcome != nil && *saved.AwaitingOutcome) {
		t.Fatalf("cancelled meeting = %+v", saved)
	}
	invitation, err := f.store.Invitation(f.ctx, ids.UUID(meeting.Id))
	if err != nil {
		t.Fatal(err)
	}
	if invitation.Status != "canceled" {
		t.Fatalf("invitation status = %s", invitation.Status)
	}
	var command string
	if err := f.env.owner.QueryRow(f.ctx, `SELECT command FROM meeting_invitation WHERE activity_id=$1`, meeting.Id).Scan(&command); err != nil {
		t.Fatal(err)
	}
	if command != "none" {
		t.Fatalf("cancellation owes provider command %q", command)
	}
	if err := f.store.DeliverInvitations(f.ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.calendar.requests) != 1 || f.calendar.canceled != 0 {
		t.Fatal("recording a past cancellation contacted the calendar")
	}
	var transitions int
	if err := f.env.owner.QueryRow(f.ctx, `SELECT count(*) FROM activity_meeting_history WHERE activity_id=$1 AND status='canceled'`, meeting.Id).Scan(&transitions); err != nil {
		t.Fatal(err)
	}
	if transitions != 1 {
		t.Fatalf("cancellation history rows = %d", transitions)
	}
}

func TestAFutureInvitationStillRequiresItsCalendarCancellation(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	meeting := f.book(t)
	_, err := f.store.UpdateActivity(f.ctx, ids.From[ids.ActivityKind](ids.UUID(meeting.Id)), UpdateActivityInput{MeetingStatus: new("canceled")})
	var argument *SchedulingArgumentError
	if !errors.As(err, &argument) || argument.Code != "calendar_managed" {
		t.Fatalf("future cancellation = %v", err)
	}
}

func TestARescheduledPastInvitationBooksTheSameMeetingAtItsNewTime(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	meeting := f.book(t)
	f.now = monday(12)
	id := ids.From[ids.ActivityKind](ids.UUID(meeting.Id))
	saved, err := f.store.UpdateActivity(f.ctx, id, UpdateActivityInput{MeetingStatus: new("rescheduled")})
	if err != nil {
		t.Fatal(err)
	}
	if (saved.AwaitingOutcome != nil && *saved.AwaitingOutcome) || saved.MeetingStatus == nil || *saved.MeetingStatus != "rescheduled" {
		t.Fatalf("rescheduled outcome = %+v", saved)
	}
	start, end := monday(15), monday(16)
	if _, err := f.store.ChangeInvitation(f.ctx, ids.UUID(meeting.Id), commonapi.MeetingInvitationChange{Action: "reschedule", Version: meeting.Version, Start: &start, End: &end}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.DeliverInvitations(f.ctx); err != nil {
		t.Fatal(err)
	}
	moved, err := f.store.GetActivity(f.ctx, id, storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	if moved.MeetingStatus == nil || *moved.MeetingStatus != "booked" || !moved.OccurredAt.Equal(start) || (moved.AwaitingOutcome != nil && *moved.AwaitingOutcome) {
		t.Fatalf("moved meeting = %+v", moved)
	}
}
