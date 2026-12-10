// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestAFiredMessageIsStoppedOnlyWhileItsDeliveryWaitsAndHasNotBegunTheHandover(t *testing.T) {
	t.Parallel()
	waiting := ScheduledSend{Status: ScheduledStatusReleased, DeliveryStatus: "in_progress", PrincipalKind: "human"}
	agentWrote := waiting
	agentWrote.PrincipalKind = "agent"
	handedOver := waiting
	handedOver.DeliveryHandoverStarted = true
	channelReply := waiting
	channelReply.frozen.ChannelProvider = "zalo"
	for name, tc := range map[string]struct {
		row  ScheduledSend
		want error
	}{
		"a delivery that waits for another attempt": {waiting, nil},
		"an attempt began the handover":             {handedOver, ErrSendOnItsWay},
		"the provider confirmed it":                 {ScheduledSend{Status: ScheduledStatusSent, DeliveryStatus: "sent"}, ErrSendNotWaiting},
		"the delivery gave up":                      {ScheduledSend{Status: ScheduledStatusReleased, DeliveryStatus: "parked"}, ErrSendNotWaiting},
		"the sender already stopped it":             {ScheduledSend{Status: ScheduledStatusCancelled, DeliveryStatus: "in_progress"}, ErrSendNotWaiting},
		"it has not fired":                          {ScheduledSend{Status: ScheduledStatusScheduled}, ErrSendNotWaiting},
		"a channel reply":                           {channelReply, ErrSendNotWaiting},
		"a message an agent wrote":                  {agentWrote, ErrSendNotWaiting},
	} {
		if got := waitingRefusal(tc.row); !errors.Is(got, tc.want) {
			t.Errorf("%s: refusal = %v, want %v", name, got, tc.want)
		}
		if offered := ScheduledSendResponse(tc.row).CanChangeDelivery; offered == nil || *offered != (tc.want == nil) {
			t.Errorf("%s: can_change_delivery = %v, want %v", name, offered, tc.want == nil)
		}
	}
}

func TestADeliveryRefusalAnswersConflictWithItsSentence(t *testing.T) {
	t.Parallel()
	code, message := ErrSendOnItsWay.MessageFault()
	if code != "send_on_its_way" || message != "This message is on its way and can no longer be stopped." {
		t.Errorf("fault = %q %q, want the plain on-its-way sentence", code, message)
	}
}

func TestAFrozenMessageComesBackAsADraftOfItsAnchor(t *testing.T) {
	t.Parallel()
	row := ScheduledSend{
		OriginKind: "reply", Subject: "Quote", Body: "Words", Recipients: []string{"to@x.test", "cc@x.test"},
		Cc: []string{"cc@x.test"},
	}
	row.frozen.HTMLBody = "<p>Words</p>"
	content, err := frozenDraftContent(row)
	if err != nil {
		t.Fatalf("frozenDraftContent: %v", err)
	}
	if len(content.To) != 1 || content.To[0] != "to@x.test" || content.Subject != "Quote" || content.HTMLBody != "<p>Words</p>" {
		t.Errorf("draft content = %+v, want the To line without the cc, and the subject and markup kept", content)
	}
	if _, ok := draftPlaceOf(row); ok {
		t.Error("a reply with no anchor named a place for its draft")
	}
}

func senderCtx() context.Context {
	return principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:rep", UserID: ids.NewV7(),
		Permissions: principal.Permissions{RoleKeys: []string{"rep"}, Objects: map[string]principal.ObjectGrant{
			"activity": {Read: true, Update: true},
		}, RowScope: principal.RowScopeAll},
	})
}

// The store here has no database: the draft a withdrawal files is resolved
// before the withdrawal's transaction opens, so it needs none.
func TestAWithdrawnDraftIsResolvedWithoutATransaction(t *testing.T) {
	t.Parallel()
	anchor := ids.NewV7()
	row := ScheduledSend{
		ID: ids.NewV7(), Status: ScheduledStatusReleased, DeliveryStatus: "in_progress", PrincipalKind: "human",
		OriginKind: originKindReply, Anchor: ids.ActivityID{UUID: anchor}, Subject: "Quote", Recipients: []string{"to@x.test"},
	}
	draft, err := (&Store{}).PrepareWithdrawal(senderCtx(), row)
	if err != nil {
		t.Fatalf("PrepareWithdrawal: %v", err)
	}
	if draft.send != row.ID || draft.anchor.ID != anchor || draft.content.Subject != "Quote" {
		t.Errorf("draft = %+v, want the reply's anchor and subject under the message's id", draft)
	}
	agentWrote := row
	agentWrote.PrincipalKind = "agent"
	if _, err := (&Store{}).PrepareWithdrawal(senderCtx(), agentWrote); !errors.Is(err, ErrSendNotWaiting) {
		t.Errorf("PrepareWithdrawal of an agent's message = %v, want the not-waiting refusal", err)
	}
}

// ownMailboxes answers the send's mailbox question for a sender who may send
// from the listed mailboxes only, the way the connection registry does.
type ownMailboxes struct{ sendable []ids.UUID }

func (ownMailboxes) SendCapable(context.Context, string) (bool, error) { return true, nil }

func (m ownMailboxes) SendableMailbox(_ context.Context, from ids.UUID, _ ids.ActivityID) (string, ids.UUID, error) {
	if len(m.sendable) == 0 {
		return "", ids.Nil, &MailboxNotConnectedError{}
	}
	if from.IsZero() {
		return DefaultSendProvider, m.sendable[0], nil
	}
	if slices.Contains(m.sendable, from) {
		return DefaultSendProvider, from, nil
	}
	return "", ids.Nil, nil
}

func TestAFrozenMessageComesBackFromTheMailboxItsSenderChose(t *testing.T) {
	t.Parallel()
	chosen := ids.NewV7()
	row := ScheduledSend{OriginKind: "reply", Subject: "Quote", Recipients: []string{"to@x.test"}}
	automatic, err := frozenDraftContent(row)
	if err != nil || !automatic.FromConnection.IsZero() {
		t.Errorf("a message with no chosen mailbox came back from %v (%v), want the automatic choice", automatic.FromConnection, err)
	}
	row.frozen.FromConnection = chosen.String()
	picked, err := frozenDraftContent(row)
	if err != nil || picked.FromConnection != chosen {
		t.Errorf("a message sent from %v came back from %v (%v)", chosen, picked.FromConnection, err)
	}
}

func TestAWithdrawnDraftKeepsItsMailboxOnlyWhileTheSenderMaySendFromIt(t *testing.T) {
	t.Parallel()
	chosen, other := ids.NewV7(), ids.NewV7()
	row := ScheduledSend{
		ID: ids.NewV7(), Status: ScheduledStatusReleased, DeliveryStatus: "in_progress", PrincipalKind: "human",
		OriginKind: originKindReply, Anchor: ids.ActivityID{UUID: ids.NewV7()}, Subject: "Quote", Recipients: []string{"to@x.test"},
	}
	row.frozen.FromConnection = chosen.String()
	for name, tc := range map[string]struct {
		authority SendAuthority
		want      ids.UUID
	}{
		"the mailbox still sends":            {ownMailboxes{sendable: []ids.UUID{other, chosen}}, chosen},
		"the mailbox was removed":            {ownMailboxes{sendable: []ids.UUID{other}}, ids.UUID{}},
		"the sender holds no mailbox at all": {ownMailboxes{}, ids.UUID{}},
		"no send authority is composed":      {nil, ids.UUID{}},
	} {
		draft, err := (&Store{sendAuthority: tc.authority}).PrepareWithdrawal(senderCtx(), row)
		if err != nil {
			t.Fatalf("%s: PrepareWithdrawal: %v", name, err)
		}
		if draft.content.FromConnection != tc.want {
			t.Errorf("%s: draft goes out from %v, want %v", name, draft.content.FromConnection, tc.want)
		}
	}
}
