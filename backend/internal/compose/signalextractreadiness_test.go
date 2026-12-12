// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/buyerreadiness"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func readinessThread(direction, body string) (settledThread, ids.UUID) {
	id := ids.NewV7()
	return settledThread{Messages: []threadMessage{{ID: id, Direction: direction, Subject: "Re: Offer", Body: body}}}, id
}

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
		thread, id := readinessThread(c.direction, budget)
		event := extractedEvent{Kind: extractKindReadiness, MessageID: id.String(), Quote: c.quote, ReadinessKind: c.kind, Summary: "Budget approved"}
		got := validateReadinessEvidence(event, thread)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want it to contain %q", name, got, c.want)
		}
	}
}

func TestAReadinessEventIsOnlyForTheReadinessKind(t *testing.T) {
	thread, id := readinessThread("inbound", "We will not be renewing.")
	event := extractedEvent{Kind: "contract_ended", MessageID: id.String()}
	if got := validateReadinessEvidence(event, thread); got != "" {
		t.Fatalf("a contract ending was held to the readiness rules: %q", got)
	}
}

func TestTheExtractSchemaAndPromptCarryTheReadinessKinds(t *testing.T) {
	thread, _ := readinessThread("inbound", "x")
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
