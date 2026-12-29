// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/buyerreadiness"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type readinessSender struct {
	role    string
	address string
	seat    bool
	contact bool
}

// readinessThread is one message with the given participants. The returned
// refs are each participant's ref, in order.
func readinessThread(direction, body string, senders ...readinessSender) (settledThread, ids.UUID, []string) {
	id := ids.NewV7()
	var parties []commitmentParty
	var refs []string
	for _, s := range senders {
		party := commitmentParty{Role: s.role, Address: s.address}
		other := ids.NewV7()
		switch {
		case s.seat:
			party.Seat, party.Ref = &other, "seat:"+other.String()
		case s.contact:
			party.Contact, party.Ref = &other, "contact:"+other.String()
		}
		parties = append(parties, party)
		refs = append(refs, party.Ref)
	}
	msg := threadMessage{ID: id, Direction: direction, Subject: "Re: Offer", Body: body, Parties: parties}
	return settledThread{Messages: []threadMessage{msg}}, id, refs
}

var buyerFrom = readinessSender{role: "from", address: "otis@birch.test", contact: true}

func TestAReadinessEventHoldsToTheBuyersOwnWords(t *testing.T) {
	budget := "Good news: finance approved the budget this morning."
	for name, c := range map[string]struct {
		direction, quote, kind string
		want                   string
	}{
		"a quoted inbound passage is kept":  {"inbound", "finance approved the budget", buyerreadiness.BudgetConfirmed, ""},
		"an unknown kind is refused":        {"inbound", "finance approved the budget", "room_download", "not one this site records"},
		"our own message is refused":        {"outbound", "finance approved the budget", buyerreadiness.BudgetConfirmed, "must be inbound"},
		"a passage not in the mail refused": {"inbound", "legal has no comments", buyerreadiness.BudgetConfirmed, "did not write"},
		"no quote is refused":               {"inbound", "", buyerreadiness.BudgetConfirmed, "one clause"},
	} {
		thread, id, refs := readinessThread(c.direction, budget, buyerFrom)
		event := extractedEvent{Kind: extractKindReadiness, MessageID: id.String(), Quote: c.quote, ReadinessKind: c.kind, Summary: "Budget approved", BuyerRef: refs[0]}
		got := validateReadinessEvidence(event, thread)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want it to contain %q", name, got, c.want)
		}
	}
}

func TestReadinessNeedsTheVerifiedOutsideSenderAsBuyer(t *testing.T) {
	const refused = "buyer_ref"
	quote := "what is the notice period"
	body := "Hi, what is the notice period?\n"
	seatFrom := readinessSender{role: "from", address: "linh@seller.test", seat: true}
	ccBuyer := readinessSender{role: "cc", address: "ccd@birch.test", contact: true}
	unverified := readinessSender{role: "from", address: "x@birch.test"}
	machine := readinessSender{role: "from", address: "noreply@birch.test", contact: true}
	forwarded := "FYI\n\n---------- Forwarded message ---------\nFrom: Dana <dana@other.test>\n\nHi, what is the notice period?\n"
	quotedHistory := "Thanks.\n\nOn Mon, 7 Sep 2026, Linh wrote:\n> Hi, what is the notice period?\n"
	for name, c := range map[string]struct {
		senders []readinessSender
		pick    int
		blank   bool
		machine bool
		body    string
		want    string
	}{
		"the From contact is kept":                 {[]readinessSender{buyerFrom, ccBuyer}, 0, false, false, body, ""},
		"no buyer_ref is refused":                  {[]readinessSender{buyerFrom}, 0, true, false, body, refused},
		"a copied participant as buyer is refused": {[]readinessSender{buyerFrom, ccBuyer}, 1, false, false, body, refused},
		"an own seat as sender is refused":         {[]readinessSender{seatFrom}, 0, false, false, body, refused},
		"an unverified sender is refused":          {[]readinessSender{unverified}, 0, false, false, body, refused},
		"a sending-system address is refused":      {[]readinessSender{machine}, 0, false, false, body, refused},
		"a message stamped machine is refused":     {[]readinessSender{buyerFrom}, 0, false, true, body, "sending system"},
		"a question inside a forward is refused":   {[]readinessSender{buyerFrom}, 0, false, false, forwarded, "did not write"},
		"a question in quoted history is refused":  {[]readinessSender{buyerFrom}, 0, false, false, quotedHistory, "did not write"},
	} {
		thread, id, refs := readinessThread("inbound", c.body, c.senders...)
		thread.Messages[0].Machine = c.machine
		event := extractedEvent{Kind: extractKindReadiness, MessageID: id.String(), Quote: quote, ReadinessKind: buyerreadiness.ContractTermsAsked, BuyerRef: refs[c.pick]}
		if c.blank {
			event.BuyerRef = ""
		}
		got := validateReadinessEvidence(event, thread)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want it to contain %q", name, got, c.want)
		}
	}
}

func TestAMessageOnTwoOpenDealsGivesNoSignalAndOneDealKeepsIt(t *testing.T) {
	one, two := ids.NewV7(), ids.NewV7()
	if _, tied := readinessDeals([]ids.UUID{one, two}); tied {
		t.Error("a message filed on two open deals was tied to one of them")
	}
	if got, tied := readinessDeals([]ids.UUID{one}); !tied || len(got) != 1 || got[0] != one {
		t.Errorf("one open deal = %v %v, want that deal", got, tied)
	}
	if got, tied := readinessDeals(nil); !tied || len(got) != 1 || !got[0].IsZero() {
		t.Errorf("no open deal = %v %v, want the account signal", got, tied)
	}
}

func TestAReadinessEventIsOnlyForTheReadinessKind(t *testing.T) {
	thread, id, _ := readinessThread("inbound", "We will not be renewing.")
	event := extractedEvent{Kind: "contract_ended", MessageID: id.String()}
	if got := validateReadinessEvidence(event, thread); got != "" {
		t.Fatalf("a contract ending was held to the readiness rules: %q", got)
	}
}

func TestTheExtractSchemaAndPromptCarryTheReadinessKinds(t *testing.T) {
	thread, _, _ := readinessThread("inbound", "x")
	schemaText := string(extractSchema(thread))
	if !strings.Contains(schemaText, extractKindReadiness) || !strings.Contains(schemaText, "readiness_kind") {
		t.Fatalf("the reply schema does not name the readiness event: %s", schemaText)
	}
	prompt := extractSystem
	for _, kind := range buyerreadiness.Kinds {
		if !strings.Contains(schemaText, kind) || !strings.Contains(prompt, kind) {
			t.Errorf("readiness kind %q is missing from the schema or the prompt", kind)
		}
	}
	if _, known := extractKinds[extractKindReadiness]; !known {
		t.Fatal("the readiness event is not in the closed set of kinds")
	}
}
