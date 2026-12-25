// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func meetingRow(source briefapi.WorklistItemSource, meeting, calendarSeat ids.UUID) briefapi.WorklistItem {
	seat := briefapi.WorklistOwner{Kind: briefapi.WorklistOwnerKindWorklistOwnerUser, Id: idPtr(calendarSeat)}
	host := seat
	return briefapi.WorklistItem{
		Source:  source,
		Subject: &commonapi.AttentionSubject{Type: commonapi.AttentionSubjectTypeActivity, Id: openapi_types.UUID(meeting)},
		Owner:   &seat,
		Host:    &host,
	}
}

// A meeting an invited colleague's calendar stored first is hosted by the
// colleague who organized it. The row's owner stays the calendar's seat.
func TestAMeetingRowIsHostedByTheColleagueWhoOrganizedIt(t *testing.T) {
	t.Parallel()
	organizer, invitee := ids.NewV7(), ids.NewV7()
	organized, outsider := ids.NewV7(), ids.NewV7()
	svc := (&Service{}).WithRowBatch(func(_ context.Context, want RowRequest) (RowFacts, error) {
		if !want.Owners || len(want.Meetings) != 3 {
			t.Fatalf("missing meetings or owners: %+v", want)
		}
		return RowFacts{Organizers: map[ids.UUID]ids.UUID{organized: organizer}, Owners: map[ids.UUID]string{organizer: "Ana Organizer", invitee: "Ben Invitee"}}, nil
	})
	rows := []briefapi.WorklistItem{
		meetingRow(sourceMeeting, organized, invitee),
		meetingRow(sourceMeetingOutcome, organized, invitee),
		meetingRow(sourceMeeting, outsider, invitee),
	}
	if err := svc.nameRows(context.Background(), rows, nil); err != nil {
		t.Fatalf("naming the rows: %v", err)
	}
	for i, want := range []ids.UUID{organizer, organizer, invitee} {
		host := rows[i].Host
		if host == nil || host.Id == nil || ids.UUID(*host.Id) != want {
			t.Errorf("row %d: host = %+v, want %v", i, host, want)
		}
		if rows[i].Owner == nil || ids.UUID(*rows[i].Owner.Id) != invitee {
			t.Errorf("row %d: owner = %+v, want the calendar's seat %v unchanged", i, rows[i].Owner, invitee)
		}
	}
	if label := rows[0].Host.Label; label == nil || *label != "Ana Organizer" {
		t.Errorf("the organizer's host label = %v, want Ana Organizer", label)
	}
}

// A row about something other than a meeting is not asked about.
func TestOnlyAMeetingRowAsksWhoOrganizedIt(t *testing.T) {
	t.Parallel()
	task := ids.NewV7()
	svc := (&Service{}).WithRowBatch(func(_ context.Context, want RowRequest) (RowFacts, error) {
		if len(want.Meetings) != 0 {
			t.Error("asked for the organizer of a task")
		}
		return RowFacts{}, nil
	})
	rows := []briefapi.WorklistItem{{
		Source:  "task",
		Subject: &commonapi.AttentionSubject{Type: commonapi.AttentionSubjectTypeActivity, Id: openapi_types.UUID(task)},
	}}
	if err := svc.nameRows(context.Background(), rows, nil); err != nil {
		t.Fatalf("naming the organizers: %v", err)
	}
	if rows[0].Host != nil {
		t.Errorf("a task row was given a host: %+v", rows[0].Host)
	}
}
