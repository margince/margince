// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// WithCounterpart folds the lead attendee's own 360 read into the brief's
// input. A row outside this caller's audience must never reach Recent at
// all: Recent is marshalled straight into the model's prompt, and a citation
// to a withheld conversation sends the reader to a record they cannot open,
// so the one place this is enforced is here, at the fold, rather than
// trusted downstream in every section that reads Recent.

import (
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestWithCounterpartExcludesAWithheldActivity(t *testing.T) {
	withheld := commonapi.ActivityContentStateWithheld
	available := commonapi.ActivityContentStateAvailable
	view := contactsapi.Contact360{
		Activities: &struct {
			Data []commonapi.Activity `json:"data"`
			Page commonapi.PageInfo   `json:"page"`
		}{
			Data: []commonapi.Activity{
				{
					Id:           openapi_types.UUID(ids.NewV7()),
					Kind:         commonapi.ActivityKindEmail,
					OccurredAt:   at(9),
					ContentState: &withheld,
				},
				{
					Id:           openapi_types.UUID(ids.NewV7()),
					Kind:         commonapi.ActivityKindEmail,
					OccurredAt:   at(7),
					Subject:      new("Contract redlines"),
					ContentState: &available,
				},
				// content_state carries only two known values today, but the
				// exclusion is spelled as an allow-list precisely so a third
				// one nobody has written a case for yet is excluded too — this
				// row carries no content_state at all, the shape a future
				// unnamed state (or a stale caller) would also produce.
				{
					Id:         openapi_types.UUID(ids.NewV7()),
					Kind:       commonapi.ActivityKindEmail,
					OccurredAt: at(6),
					Subject:    new("No content_state at all"),
				},
			},
		},
	}
	in := &Input{}
	WithCounterpart(in, view)
	if len(in.Recent) != 1 {
		t.Fatalf("recent = %d, want 1 — only the row explicitly marked available may reach Recent", len(in.Recent))
	}
	if in.Recent[0].Subject != "Contract redlines" {
		t.Errorf("recent[0] = %+v, want the readable conversation, not the withheld or unmarked one", in.Recent[0])
	}
}

// A withheld row must not cost a readable one its slot: recentCap bounds what
// the reader actually sees, and a withheld row contributes nothing to see. A
// count-only check would pass even if the withheld row displaced the LAST
// readable one rather than being skipped outright, so this also names which
// one made it in.
func TestAWithheldActivityDoesNotSpendARecentSlot(t *testing.T) {
	data := make([]commonapi.Activity, 0, recentCap+1)
	withheld := commonapi.ActivityContentStateWithheld
	available := commonapi.ActivityContentStateAvailable
	data = append(data, commonapi.Activity{
		Id: openapi_types.UUID(ids.NewV7()), Kind: commonapi.ActivityKindEmail,
		OccurredAt: at(20), ContentState: &withheld,
	})
	lastReadableID := openapi_types.UUID(ids.NewV7())
	for i := range recentCap {
		id := openapi_types.UUID(ids.NewV7())
		if i == recentCap-1 {
			id = lastReadableID
		}
		data = append(data, commonapi.Activity{
			Id: id, Kind: commonapi.ActivityKindEmail, OccurredAt: at(10 - i),
			ContentState: &available,
		})
	}
	view := contactsapi.Contact360{
		Activities: &struct {
			Data []commonapi.Activity `json:"data"`
			Page commonapi.PageInfo   `json:"page"`
		}{Data: data},
	}
	in := &Input{}
	WithCounterpart(in, view)
	if len(in.Recent) != recentCap {
		t.Fatalf("recent = %d, want %d readable conversations, none of them spent on the withheld one", len(in.Recent), recentCap)
	}
	if got, want := in.Recent[recentCap-1].ID, ids.UUID(lastReadableID).String(); got != want {
		t.Errorf("last recent id = %s, want %s — the withheld row displaced the last readable one instead of being skipped", got, want)
	}
}

// A stakeholder role is free text. The brief names a built-in role in the
// reader's language and leaves a typed one out, both on the line and in the
// prompt input.
func TestAttendeeRoleIsShownOnlyWhenBuiltIn(t *testing.T) {
	cases := []struct {
		stored, language, wantInput, wantLine string
	}{
		{"contact", "en", "", "Anna Berg, CFO"},
		{"Key contact", "de", "", "Anna Berg, CFO"},
		{" Champion ", "de", "champion", "Anna Berg, CFO, Champion"},
		{"economic_buyer", "en", "economic_buyer", "Anna Berg, CFO, economic buyer"},
	}
	for _, c := range cases {
		room := meeting{ID: ids.MustParse(meetingID), StartsAt: at(12)}
		room.Attendees = []attendeeRow{{ContactID: ids.NewV7(), FullName: "Anna Berg", Title: "CFO", DealRole: c.stored}}
		in := FromMeeting(room, nil, at(10))
		line := briefCopyFor(c.language).attendeeLine(in.Attendees[0], at(10), time.UTC)
		if !strings.HasPrefix(line, c.wantLine+" ") && !strings.HasPrefix(line, c.wantLine+":") {
			t.Errorf("%q/%s: line = %q, want it to start with %q", c.stored, c.language, line, c.wantLine)
		}
		if want := `"DealRole":"` + c.wantInput + `"`; !strings.Contains(encodeInput(in), want) {
			t.Errorf("%q: prompt input lacks %s", c.stored, want)
		}
	}
}
