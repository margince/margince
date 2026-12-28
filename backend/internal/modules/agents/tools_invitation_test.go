// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import (
	"context"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// fixedRoster answers the roster delivery would resolve, a true boundary here.
type fixedRoster []connector.CalendarAttendee

func (r fixedRoster) InvitationRoster(context.Context, activitiesapi.MeetingInvitationRequest) ([]connector.CalendarAttendee, error) {
	return r, nil
}

// The approver reads every recipient, and an address no record the host can
// read stands behind is marked as entered. A hidden contact's address is marked
// as an unknown one is, so the summary says nothing about hidden records.
func TestTheStagedInvitationMarksEveryAddressNoVisibleRecordStandsBehind(t *testing.T) {
	contact := ids.NewV7()
	start := time.Date(2026, 8, 3, 9, 0, 0, 0, time.UTC)
	further := []openapi_types.Email{"stranger@elsewhere.test", "hidden@buyer.test", "rep@ours.test"}
	in := activitiesapi.MeetingInvitationRequest{
		ContactId: commonapi.Id(contact), AttendeeEmail: "buyer@buyer.test", AttendeeEmails: &further,
		Start: start, End: start.Add(30 * time.Minute), Subject: "Review",
	}
	roster := fixedRoster{
		{Address: "buyer@buyer.test", Basis: connector.AttendeeContact, ID: contact, AskConsent: true},
		{Address: "stranger@elsewhere.test", Basis: connector.AttendeeHostNamed},
		{Address: "hidden@buyer.test", Basis: connector.AttendeeHostNamed, AskConsent: true},
		{Address: "rep@ours.test", Basis: connector.AttendeeColleague, ID: ids.NewV7()},
	}

	staged, err := StageSubject(context.Background(), NewMeetingInvitationCall(&multiLinkProvider{}, nil, roster, in))
	if err != nil {
		t.Fatal(err)
	}
	want := "→ buyer@buyer.test, stranger@elsewhere.test (entered address), hidden@buyer.test (entered address), rep@ours.test ·"
	if !strings.Contains(staged.Summary, want) {
		t.Errorf("staged %q, want it to carry %q", staged.Summary, want)
	}

	plain, err := StageSubject(context.Background(), NewMeetingInvitationCall(&multiLinkProvider{}, nil, nil, in))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plain.Summary, "→ buyer@buyer.test, stranger@elsewhere.test, hidden@buyer.test, rep@ours.test ·") {
		t.Errorf("without a roster the summary reads %q, want the plain list", plain.Summary)
	}
}
