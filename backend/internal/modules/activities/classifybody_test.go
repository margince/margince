// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"strings"
	"testing"
	"unicode/utf8"
)

const quotedRefusal = "On Mon, 10 Nov 2026 at 09:00, Anna Berg <anna@example.test> wrote:\n> We will not go ahead with this project."

func TestTheClassifyPassReadsOnlyTheSendersCurrentMessage(t *testing.T) {
	reply := "Thanks, we will wait for your answer."
	if got := ClassifyBody(kindEmail, reply+"\n\n"+quotedRefusal, 1500); got != reply {
		t.Fatalf("classify body = %q, want the reply alone", got)
	}
	if got := ClassifyBody(kindEmail, quotedRefusal, 1500); got != "" {
		t.Fatalf("classify body of a mail that is only a quote = %q, want empty", got)
	}
}

func TestTheClassifyLimitAppliesToTheCurrentMessage(t *testing.T) {
	reply := strings.Repeat("a", 20)
	got := ClassifyBody(kindEmail, strings.Repeat("b", 3000)+"\n"+reply, 1500)
	if n := utf8.RuneCountInString(got); n != 1500 {
		t.Fatalf("classify body holds %d runes, want 1500", n)
	}
	if got := ClassifyBody(kindEmail, reply+"\n\n"+quotedRefusal+strings.Repeat(" more", 1000), 1500); got != reply {
		t.Fatalf("a long quote under a short reply left %q, want the reply alone", got)
	}
}

func TestClassifyBodySpendsItsBudgetOnCurrentWords(t *testing.T) {
	const envelope = "From: Pat <pat@example.test>\nTo: Alex <alex@example.test>\n\n"
	const link = "https://example.test/accounts/secret?code=opaque"
	const ask = "Können Sie bitte das Angebot bestätigen?"
	body := envelope + "Hello.\nOn Friday Pat wrote:\n> Please cancel the order.\n" + ask + "\nSee " + link + "\n-- \nOffice address"
	got := ClassifyBody(kindEmail, body, 1500)
	if want := "Hello.\n…\n" + ask + "\nSee [link]"; got != want {
		t.Fatalf("sender evidence = %q, want %q", got, want)
	}
	for _, quoted := range []string{envelope, envelope + quotedRefusal, envelope + "-----Original Message-----\nPlease sign."} {
		if got := ClassifyBody(kindEmail, quoted, 1500); got != "" {
			t.Errorf("attributed someone else's text to the sender: %q", got)
		}
	}
	if got := ClassifyBody(KindMessage, link, 1500); got != link {
		t.Errorf("chat changed to %q", got)
	}
}

func TestClassifyBodyPreservesMiddleAndClosingRequests(t *testing.T) {
	filler := strings.Repeat("Überblick ", 300)
	for _, ask := range []string{"Could you please approve the proposal by Friday?", "I will send the invoice next week.", "Passt Ihnen Mittwoch?"} {
		for _, body := range []string{filler + ask + filler, filler + ask} {
			got := ClassifyBody(kindEmail, body, 1500)
			if !utf8.ValidString(got) || utf8.RuneCountInString(got) > 1500 || !strings.Contains(got, ask) || !strings.Contains(got, "…") {
				t.Errorf("lost %q or exceeded the limit", ask)
			}
		}
	}
	if got := ClassifyBody(kindEmail, filler, 0); got != "" {
		t.Fatal("zero budget sent text")
	}
}

func TestInlineAnswersRequireMatchingVisibleOutbound(t *testing.T) {
	const intro = "See my answers below."
	const ask = "100 seats. Can you send an updated quote?"
	msg := OwedCandidate{Kind: kindEmail, Body: intro + "\n\nFrom: Sales <sales@example.test>\nSent: Monday\nSubject: Quote\n\nWhat volume?\n" + ask}
	if got := msg.classifierBody(1500, 400); got != intro {
		t.Fatalf("unverified quote leaked: %q", got)
	}
	msg.PriorOutbound = &PriorOutbound{Body: "What volume?"}
	if got := msg.classifierBody(1500, 400); got != intro+"\n"+ask {
		t.Fatalf("inline evidence: %q", got)
	}
}

func TestOnlyInterleavedAnswersSurviveACompleteOutlookQuote(t *testing.T) {
	const prior = "What volume?\r\n\r\nWhen?"
	const body = "See below.\n\nFrom: Sales\nSent: Friday\nSubject: Offer\n\nWhat volume?\n100 seats.\n\nWhen?\nJune 15."
	msg := OwedCandidate{Kind: kindEmail, Body: body, PriorOutbound: &PriorOutbound{Body: prior}}
	if got := msg.classifierBody(1500, 400); got != "See below.\n100 seats.\nJune 15." {
		t.Fatalf("inline answers: %q", got)
	}
	msg.PriorOutbound.Body = "What volume?"
	if got := msg.classifierBody(1500, 12); got != "See below." {
		t.Fatalf("truncated quote: %q", got)
	}
}
