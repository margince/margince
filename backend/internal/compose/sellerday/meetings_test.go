// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func TestOnlyALaterCalendarEntryWithTheSameVisibleSenderQualifiesTheAdvice(t *testing.T) {
	mailAt := time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC)
	contact := openapi_types.UUID(ids.NewV7())
	email := crmcontracts.Activity{Id: openapi_types.UUID(ids.NewV7()), Kind: crmcontracts.ActivityKindEmail, OccurredAt: mailAt, Direction: new(crmcontracts.ActivityDirectionInbound), EmailSummary: &crmcontracts.EmailSummary{CounterpartyContactId: &contact}}
	link := crmcontracts.ActivityLink{EntityType: crmcontracts.ActivityLinkEntityTypeContact, EntityId: contact}
	meeting := crmcontracts.Activity{Id: openapi_types.UUID(ids.NewV7()), Kind: crmcontracts.ActivityKindMeeting, OccurredAt: mailAt.AddDate(0, 0, 2), Links: &[]crmcontracts.ActivityLink{link}, Subject: new("private subject"), Body: new("private body")}
	sameDay := meeting
	sameDay.OccurredPrecision = crmcontracts.OccurredPrecisionOccurredPrecisionDay
	sameDay.OccurredAt = mailAt.Add(2 * time.Hour)
	timed := meeting
	timed.OccurredAt = mailAt.Add(time.Hour)
	for _, rows := range [][]crmcontracts.Activity{{sameDay, timed}, {timed, sameDay}} {
		if got := contactMeetings(rows, time.UTC)[ids.UUID(contact)]; got.OccurredAt != timed.OccurredAt {
			t.Fatal("date-only meeting hid a later timed entry")
		}
	}
	meeting.OccurredPrecision = crmcontracts.OccurredPrecisionOccurredPrecisionDay
	older := meeting
	older.OccurredAt = mailAt.AddDate(0, 0, -2)
	other := meeting
	other.Links = &[]crmcontracts.ActivityLink{{EntityType: crmcontracts.ActivityLinkEntityTypeContact, EntityId: openapi_types.UUID(ids.NewV7())}}
	filed := meeting
	filed.Links = &[]crmcontracts.ActivityLink{link, {EntityType: crmcontracts.ActivityLinkEntityTypeDeal, EntityId: openapi_types.UUID(ids.NewV7())}}
	hidden := meeting
	hidden.ContentState = new(crmcontracts.ActivityContentStateWithheld)
	cancelled := meeting
	cancelled.MeetingStatus = new(crmcontracts.ActivityMeetingStatusCanceled)
	for _, row := range []crmcontracts.Activity{older, other, filed, hidden, sameDay, cancelled} {
		in := homereview.Input{Subjects: &model.Subjects{}}
		var f homereview.Fact
		addLaterMeeting(&in, &f, []crmcontracts.Activity{email}, contactMeetings([]crmcontracts.Activity{row}, time.UTC), time.UTC)
		if f.Summary != "" || len(in.Subjects.Activities) > 0 || len(in.Subjects.Contacts) > 0 {
			t.Fatal("unrelated evidence", f.Summary)
		}
	}
	in := homereview.Input{Subjects: &model.Subjects{}}
	var f homereview.Fact
	addLaterMeeting(&in, &f, []crmcontracts.Activity{email}, contactMeetings([]crmcontracts.Activity{meeting, older}, time.UTC), time.UTC)
	if !strings.Contains(f.Summary, "2026-01-07") || !strings.Contains(f.Summary, "Context only") || strings.Contains(f.Summary, "private") || f.Obligation || f.Due != "" {
		t.Fatal(f)
	}
	if len(in.Subjects.Activities) != 1 || in.Subjects.Activities[0] != ids.UUID(meeting.Id) || len(in.Subjects.Contacts) != 1 || in.Subjects.Contacts[0] != ids.UUID(contact) {
		t.Fatalf("subjects %+v", in.Subjects)
	}
}

func TestAPastForecastIsEvidenceWithoutAnObligation(t *testing.T) {
	reader := ids.NewV7()
	today := time.Date(2026, 1, 5, 0, 0, 0, 0, time.FixedZone("reader", 7*3600))
	for offset := -1; offset <= 1; offset++ {
		date := today.AddDate(0, 0, offset)
		f := reviewDeal(deals.HomeDeal{ForecastClose: &date, OwnerID: &reader}, reader, today, nil, nil, nil, nil, time.UTC, today.Location())
		if strings.Contains(f.Summary, "[past forecast]") != (offset < 0) || f.Obligation || f.Due != "" {
			t.Fatalf("offset %d: %+v", offset, f)
		}
	}
}
