// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package connector

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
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

func TestAReplyIntoARetainedForwardIsRefusedWhoeverSendsIt(t *testing.T) {
	t.Parallel()
	reader := SendStanding{SenderIsHuman: true, SenderReadsAccount: true, AccountLive: true, AccountMayReply: true, WindowOpen: true}
	for provider, thread := range map[string]string{
		"whatsapp": "biz:109:4915112345678:9",
		"zalo_oa":  "biz:55:7001:9",
		"telegram": "77:biz:8800:5001:9",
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

func TestAReplyIntoAColleaguesOwnChatIsRefusedAsReadOnlyWhoeverSendsIt(t *testing.T) {
	t.Parallel()
	colleague := SendStanding{CustomerIsMember: true, SenderIsHuman: true, SenderReadsAccount: true, AccountLive: true, AccountMayReply: true, WindowOpen: true}
	for provider, thread := range map[string]string{
		"telegram": "telegram:biz:8800:5001",
		"whatsapp": "whatsapp:biz:109:4915112345678",
		"zalo_oa":  "zalo_oa:biz:55:7001",
	} {
		for _, standing := range []SendStanding{colleague, {CustomerIsMember: true}} {
			var refused *CaptureOnlyConversationError
			if err := AllowChannelSend(PurposeReply, provider, thread, standing); !errors.As(err, &refused) {
				t.Errorf("reply on %s with %+v = %v, want a capture-only refusal", thread, standing, err)
			}
		}
	}
}

func TestAForwardsThreadIsItsOwnAndTakesNoReply(t *testing.T) {
	t.Parallel()
	const chat = "whatsapp:biz:109:4915112345678"
	first, second := ForwardThreadKey("whatsapp", chat, "biz:109:4915112345678:m1"), ForwardThreadKey("whatsapp", chat, "biz:109:4915112345678:m2")
	if first == second || first == chat {
		t.Fatalf("two forwards from one chat are on %q and %q, want a thread each", first, second)
	}
	if again := ForwardThreadKey("whatsapp", first, "biz:109:4915112345678:m1"); again != first {
		t.Errorf("a forward on its own thread %q moved to %q", first, again)
	}
	if !IsCaptureOnlyThread("whatsapp", first) || RepliesIntoBusinessChat("whatsapp", first) {
		t.Errorf("thread %q is not a read-only business conversation", first)
	}
	if got := ForwardThreadKey("telegram", "telegram:42:5001", "42:5001:m1"); got != "42:5001:m1" {
		t.Errorf("a forward to the workspace's own bot is on %q, want its source id", got)
	}
}

func TestABusinessReplyGoesOnlyFromAReaderWhileTheLinkAndWindowTakeIt(t *testing.T) {
	t.Parallel()
	threads := map[string]string{
		"telegram": "telegram:biz:8800:5001",
		"whatsapp": "whatsapp:biz:109:4915112345678",
		"zalo_oa":  "zalo_oa:biz:55:7001",
	}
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
	for provider, thread := range threads {
		for _, c := range cases {
			err := AllowChannelSend(PurposeReply, provider, thread, c.standing)
			var refused *BusinessReplyRefusedError
			switch {
			case c.want == "" && err != nil:
				t.Errorf("%s %+v = %v, want the reply allowed", provider, c.standing, err)
			case c.want != "" && (!errors.As(err, &refused) || refused.Reason != c.want):
				t.Errorf("%s %+v = %v, want refusal %s", provider, c.standing, err, c.want)
			}
		}
	}
}

func TestOnlyANetworkWithAReplyWindowTakesABusinessReply(t *testing.T) {
	t.Parallel()
	for provider, want := range map[string]time.Duration{"telegram": 24 * time.Hour, "whatsapp": 24 * time.Hour, "zalo_oa": 48 * time.Hour, "line": 0} {
		if got := BusinessReplyWindow(provider); got != want {
			t.Errorf("%s window = %s, want %s", provider, got, want)
		}
		if takes := RepliesIntoBusinessChat(provider, provider+":biz:8800:5001"); takes != (want > 0) {
			t.Errorf("%s takes a business reply = %v, want %v", provider, takes, want > 0)
		}
	}
}

func TestTheReplyWindowClosesAtItsEndAndStaysShutWithoutACustomerMessage(t *testing.T) {
	t.Parallel()
	wrote := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
	for at, want := range map[time.Time]bool{wrote.Add(48*time.Hour - time.Second): true, wrote.Add(48 * time.Hour): false} {
		if open := BusinessReplyWindowOpen("zalo_oa", &wrote, at); open != want {
			t.Errorf("window open at %s = %v, want %v", at, open, want)
		}
	}
	if BusinessReplyWindowOpen("zalo_oa", nil, wrote) {
		t.Error("a conversation the customer never wrote into opened the window")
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
