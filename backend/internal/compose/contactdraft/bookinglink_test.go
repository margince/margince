// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactdraft_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/contactdraft"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const bookingLinkOfSender = "https://app.example.test/book/anna"

type viewWithMeeting struct {
	contact commonapi.Contact
	meeting *commonapi.Contact360NextMeeting
}

func (v viewWithMeeting) AssembleScoped(context.Context, ids.ContactID, contact360.AssembleOptions) (contactsapi.Contact360, error) {
	return contactsapi.Contact360{Contact: v.contact, NextMeeting: v.meeting}, nil
}

func requestSentFor(t *testing.T, meeting func(contact commonapi.Contact, now time.Time) *commonapi.Contact360NextMeeting) string {
	t.Helper()
	now := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	pathID, contact := contactAt("sarah@glazedfrog.example")
	resolver := draftfloor.NewResolver().SetClock(func() time.Time { return now }).
		WithBookingLink(func(context.Context) string { return bookingLinkOfSender })
	lane := &recordingLane{}
	svc := contactdraft.NewService(viewWithMeeting{contact, meeting(contact, now)}, lane).WithEnvelope(resolver)
	if _, _, err := svc.Draft(humanCaller(), pathID, contactdraft.Request{Intent: "suggest a call"}); err != nil {
		t.Fatalf("draft: %v", err)
	}
	if len(lane.asked) == 0 {
		t.Fatal("the writer was never asked")
	}
	return fmt.Sprint(lane.asked[0].Messages)
}

func TestTheBookingLinkOfTheSenderIsInWhatTheWriterIsSent(t *testing.T) {
	t.Parallel()
	sent := requestSentFor(t, func(commonapi.Contact, time.Time) *commonapi.Contact360NextMeeting { return nil })
	if !strings.Contains(sent, `"booking_link":"`+bookingLinkOfSender+`"`) {
		t.Errorf("the writer was not given the booking link: %s", sent)
	}
}

func TestAContactWithABookedMeetingIsNotOfferedTheBookingLink(t *testing.T) {
	t.Parallel()
	sent := requestSentFor(t, func(contact commonapi.Contact, now time.Time) *commonapi.Contact360NextMeeting {
		return &commonapi.Contact360NextMeeting{
			StartsAt: now.Add(72 * time.Hour),
			Participants: &[]struct {
				ContactId openapi_types.UUID `json:"contact_id"` //nolint:staticcheck // mirrors the generated inline struct, whose field is spelled ContactId
				FullName  string             `json:"full_name"`
			}{{ContactId: contact.Id, FullName: contact.FullName}},
		}
	})
	if strings.Contains(sent, "booking_link") || strings.Contains(sent, bookingLinkOfSender) {
		t.Errorf("a contact with a meeting was offered the booking link: %s", sent)
	}
}
