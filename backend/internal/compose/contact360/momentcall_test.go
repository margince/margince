// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contact360

import (
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestAPromiseFiledFromACallLeadsWithTheCall(t *testing.T) {
	number := []commonapi.ContactPhone{{Phone: "+493012345678", IsPrimary: true}}
	call := commonapi.ActivityReplyChannelCall
	email := commonapi.ActivityReplyChannelEmail
	archived := at(1)
	cases := []struct {
		name     string
		channel  *commonapi.ActivityReplyChannel
		phones   *[]commonapi.ContactPhone
		archived *time.Time
		due      *time.Time
		wantCall bool
	}{
		{"an open promise from a call, number on file", &call, &number, nil, nil, true},
		{"a late promise from a call, number on file", &call, &number, nil, new(now.Add(-48 * time.Hour)), true},
		{"a promise from a call, no number", &call, nil, nil, nil, false},
		{"a promise from a call, blank number", &call, &[]commonapi.ContactPhone{{Phone: ""}}, nil, nil, false},
		{"a promise from a call, archived contact", &call, &number, &archived, nil, false},
		{"a promise from an email", &email, &number, nil, nil, false},
		{"a promise typed by hand", nil, &number, nil, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			task := commonapi.Activity{
				Id: openapi_types.UUID(ids.NewV7()), Kind: commonapi.ActivityKindTask,
				OccurredAt: at(3), Subject: new("Call Dana back"), DueAt: tc.due, ReplyChannel: tc.channel,
			}
			page := &contactsapi.Contact360{
				Contact: commonapi.Contact{Phones: tc.phones, ArchivedAt: tc.archived},
				NextSteps: &struct {
					Data []commonapi.Activity `json:"data"`
					Page commonapi.PageInfo   `json:"page"`
				}{Data: []commonapi.Activity{task}},
			}

			got := momentCopyFor("en").deriveMoment(readerCtx(), now, page)

			lead := got.RecommendedAction
			if !tc.wantCall {
				if lead.Kind != commonapi.ContactMomentActionKindDraftReply || got.SecondaryActions != nil {
					t.Fatalf("lead = %q with second %v, want the plain write", lead.Kind, got.SecondaryActions)
				}
				return
			}
			if lead.Kind != commonapi.ContactMomentActionKindCall || lead.State != commonapi.ContactMomentActionStateAvailable {
				t.Fatalf("lead = %q (%q), want an available call", lead.Kind, lead.State)
			}
			if lead.Label != "Call them" {
				t.Errorf("label = %q", lead.Label)
			}
			if d := lead.Destination; d == nil || d.Surface != commonapi.ContactMomentDestinationSurfaceActivityLog {
				t.Errorf("destination = %v, want the log form an older client can follow", d)
			}
			if got.SecondaryActions == nil || len(*got.SecondaryActions) != 1 ||
				(*got.SecondaryActions)[0].Kind != commonapi.ContactMomentActionKindDraftReply {
				t.Fatalf("second = %v, want writing kept reachable", got.SecondaryActions)
			}
		})
	}
}

func TestTheCallLabelIsSpokenInEveryLanguage(t *testing.T) {
	for language, want := range map[string]string{"en": "Call them", "de": "Anrufen", "vi": "Gọi cho họ"} {
		if got := momentCopyFor(language).Say(momentWords.Call); got != want {
			t.Errorf("%s = %q, want %q", language, got, want)
		}
	}
}
