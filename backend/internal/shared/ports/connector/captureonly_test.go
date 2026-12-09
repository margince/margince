// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package connector

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

func TestAClarificationGoesOnlyToAVerifiedColleagueOnAnyThread(t *testing.T) {
	t.Parallel()
	for _, thread := range []string{"telegram:123:456", "telegram:biz:8800:5001", "whatsapp:biz:109:4915112345678"} {
		if err := AllowChannelSend(PurposeClarification, "telegram", thread, SendStanding{}); !errors.Is(err, ErrClarificationRecipient) {
			t.Errorf("a question to an unverified recipient on %s = %v, want it refused", thread, err)
		}
		if err := AllowChannelSend(PurposeClarification, "telegram", thread, SendStanding{RecipientIsVerifiedMember: true}); err != nil {
			t.Errorf("a question to a verified colleague on %s = %v", thread, err)
		}
	}
}

func TestAReplyIntoAWhatsAppOrZaloBusinessConversationIsRefusedWhoeverSendsIt(t *testing.T) {
	t.Parallel()
	reader := SendStanding{SenderIsHuman: true, SenderReadsAccount: true}
	for provider, thread := range map[string]string{
		"whatsapp": "whatsapp:biz:109:4915112345678",
		"zalo_oa":  "zalo_oa:biz:55:7001",
	} {
		var refused *CaptureOnlyConversationError
		if err := AllowChannelSend(PurposeReply, provider, thread, reader); !errors.As(err, &refused) {
			t.Errorf("reply on %s = %v, want a capture-only refusal", thread, err)
		}
	}
	if err := AllowChannelSend(PurposeReply, "telegram", "telegram:123:456", SendStanding{}); err != nil {
		t.Fatalf("a reply on an ordinary thread = %v", err)
	}
}

func TestATelegramBusinessReplyGoesOnlyFromAReaderWhileTheLinkAndWindowTakeIt(t *testing.T) {
	t.Parallel()
	const thread = "telegram:biz:8800:5001"
	open := SendStanding{SenderIsHuman: true, SenderReadsAccount: true, AccountLive: true, AccountMayReply: true, WindowOpen: true}
	without := func(change func(*SendStanding)) SendStanding {
		s := open
		change(&s)
		return s
	}
	cases := []struct {
		standing SendStanding
		want     BusinessReplyRefusal
	}{
		{open, ""},
		{without(func(s *SendStanding) { s.SenderReadsAccount = false }), BusinessReplyNotReader},
		{without(func(s *SendStanding) { s.SenderIsHuman = false }), BusinessReplyNeedsHuman},
		{without(func(s *SendStanding) { s.AccountLive = false }), BusinessReplyAccountOffline},
		{without(func(s *SendStanding) { s.AccountMayReply = false }), BusinessReplyNoReplyRight},
		{without(func(s *SendStanding) { s.WindowOpen = false }), BusinessReplyWindowClosed},
		{SendStanding{}, BusinessReplyNeedsHuman},
	}
	for _, c := range cases {
		err := AllowChannelSend(PurposeReply, "telegram", thread, c.standing)
		var refused *BusinessReplyRefusedError
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%+v = %v, want the reply allowed", c.standing, err)
		case c.want != "" && (!errors.As(err, &refused) || refused.Reason != c.want):
			t.Errorf("%+v = %v, want refusal %s", c.standing, err, c.want)
		}
	}
}

func TestABusinessReplyRefusalNamesItsCodeAndSaysWhy(t *testing.T) {
	t.Parallel()
	for _, reason := range []BusinessReplyRefusal{
		BusinessReplyNotReader, BusinessReplyNeedsHuman, BusinessReplyNoReplyRight,
		BusinessReplyWindowClosed, BusinessReplyAccountOffline,
	} {
		field, code, message := (&BusinessReplyRefusedError{Reason: reason}).FieldFault()
		if field != "id" || code != "business_reply_"+string(reason) || message == "" {
			t.Errorf("%s fault = %q %q %q", reason, field, code, message)
		}
	}
}

func TestABusinessThreadSplitsIntoAccountAndConversation(t *testing.T) {
	t.Parallel()
	account, conversation, ok := BusinessConversation("telegram", "telegram:biz:8800:5001")
	if !ok || account != "8800" || conversation != "5001" {
		t.Fatalf("split = %q %q %v", account, conversation, ok)
	}
	for _, thread := range []string{"telegram:8800:5001", "77:biz:8800:5001:9", "telegram:biz:8800", "telegram:biz::5001", "telegram:biz:8800:5001:9"} {
		if _, _, ok := BusinessConversation("telegram", thread); ok {
			t.Errorf("%s split as a business conversation", thread)
		}
	}
}

func TestReplyPolicySharesItsThreadContractWithTheComposer(t *testing.T) {
	payload, err := os.ReadFile("testdata/capture-only-threads.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Provider      string
		Thread        string
		CaptureOnly   bool
		BusinessReply bool
	}
	if err := json.Unmarshal(payload, &cases); err != nil {
		t.Fatal(err)
	}
	reader := SendStanding{SenderIsHuman: true, SenderReadsAccount: true, AccountLive: true, AccountMayReply: true, WindowOpen: true}
	for _, item := range cases {
		if IsCaptureOnlyThread(item.Provider, item.Thread) != item.CaptureOnly {
			t.Errorf("capture-only for %s/%s disagrees with the fixture", item.Provider, item.Thread)
		}
		err := AllowChannelSend(PurposeReply, item.Provider, item.Thread, reader)
		if allowed := err == nil; allowed != (!item.CaptureOnly || item.BusinessReply) {
			t.Errorf("reply policy for %s/%s = %v", item.Provider, item.Thread, err)
		}
	}
}
