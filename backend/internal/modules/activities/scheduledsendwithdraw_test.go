// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"errors"
	"testing"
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
