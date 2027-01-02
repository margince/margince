// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestAReplyPicksAListedNumberOrAsksForANewContactInAnyLanguage(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		pick  int
		fresh bool
	}{
		"1": {pick: 1}, " 3. ": {pick: 3}, "4": {}, "0": {}, "-1": {}, "one": {},
		"NEW": {fresh: true}, "new!": {fresh: true}, "Neu": {fresh: true}, "MỚI": {fresh: true}, "moi": {fresh: true},
		"new contact": {}, "": {}, "1 2": {},
	}
	for reply, want := range cases {
		pick, fresh := parseChoice(reply, 3)
		if pick != want.pick || fresh != want.fresh {
			t.Errorf("parseChoice(%q, 3) = %d, %v; want %d, %v", reply, pick, fresh, want.pick, want.fresh)
		}
	}
}

func TestOneNamesakeIsAskedAboutByName(t *testing.T) {
	t.Parallel()
	a := ids.NewV7()
	seen := map[ids.UUID]ContactChoice{a: {Name: "James Example", Title: "COO", Company: "Company A"}}
	want := "I know 1 contact with this name: James Example, COO at Company A. Is it them? Reply 1, or NEW for a new contact."
	if got := chooseQuestion(wordsFor("en"), false, "James Example", []ids.UUID{a}, seen, noLink); got != want {
		t.Fatalf("question = %q\nwant       %q", got, want)
	}
}

func TestSeveralNamesakesAreNumberedAndKeepTheirNumberWhenOneIsHidden(t *testing.T) {
	t.Parallel()
	a, hidden, c := ids.NewV7(), ids.NewV7(), ids.NewV7()
	seen := map[ids.UUID]ContactChoice{a: {Name: "James Example", Title: "COO"}, c: {Name: "James Example", Company: "Company C"}}
	want := "I know these contacts named James Example:\n1. James Example, COO\n3. James Example, Company C\n" +
		"Reply with the number of the one who wrote the messages, or NEW for a new contact."
	if got := chooseQuestion(wordsFor("en"), false, "James Example", []ids.UUID{a, hidden, c}, seen, noLink); got != want {
		t.Fatalf("question = %q\nwant       %q", got, want)
	}
}

func TestTheRepeatOpensWithTheRequestToChooseAndAllHiddenAsksNothing(t *testing.T) {
	t.Parallel()
	a := ids.NewV7()
	again := chooseQuestion(wordsFor("de"), true, "Anna", []ids.UUID{a}, map[ids.UUID]ContactChoice{a: {Name: "Anna", Title: "CFO", Company: "B"}}, noLink)
	want := "Bitte antworte mit einer dieser Möglichkeiten.\nEs gibt 1 Kontakt mit diesem Namen: Anna, CFO bei B. Ist es dieser Kontakt? Antworte mit 1 oder NEU für einen neuen Kontakt."
	if again != want {
		t.Fatalf("repeat = %q\nwant     %q", again, want)
	}
	if got := chooseQuestion(wordsFor("vi"), false, "Anna", []ids.UUID{a}, map[ids.UUID]ContactChoice{}, noLink); got != "" {
		t.Fatalf("a question naming no contact the member may see = %q, want none", got)
	}
}

func TestEveryLanguageWordsTheChoiceAndTheKeptNumber(t *testing.T) {
	t.Parallel()
	for locale, words := range clarifyCatalog {
		for name, text := range map[string]string{
			"chooseOne": words.chooseOne, "chooseMany": words.chooseMany, "chooseTail": words.chooseTail,
			"chooseAgain": words.chooseAgain, "detail": words.detail, "keptNumber": words.keptNumber, "keptAccount": words.keptAccount,
		} {
			if text == "" {
				t.Errorf("%s has no %s", locale, name)
			}
		}
	}
	if got := keptText(wordsFor("en"), "whatsapp"); got != wordsFor("en").keptNumber {
		t.Errorf("WhatsApp kept text = %q, want the number form", got)
	}
	if got := keptText(wordsFor("en"), "zalo_oa"); got != wordsFor("en").keptAccount {
		t.Errorf("Zalo kept text = %q, want the account form", got)
	}
}

func noLink(ids.UUID) string { return "" }

func TestEachContactTheQuestionNamesLinksToItsPageOnTheLineBelow(t *testing.T) {
	t.Parallel()
	a, b := ids.NewV7(), ids.NewV7()
	asker := &ChatAsker{PublicBaseURL: "https://crm.example/"}
	seen := map[ids.UUID]ContactChoice{a: {Name: "Anna", Title: "COO"}, b: {Name: "Anna"}}
	want := "I know these contacts named Anna:\n1. Anna, COO\nhttps://crm.example/#/contacts/" + a.String() +
		"\n2. Anna\nhttps://crm.example/#/contacts/" + b.String() +
		"\nReply with the number of the one who wrote the messages, or NEW for a new contact."
	if got := chooseQuestion(wordsFor("en"), false, "Anna", []ids.UUID{a, b}, seen, asker.contactLink); got != want {
		t.Fatalf("question = %q\nwant       %q", got, want)
	}
	one := chooseQuestion(wordsFor("en"), false, "Anna", []ids.UUID{a}, seen, asker.contactLink)
	if !strings.HasSuffix(one, "for a new contact.\nhttps://crm.example/#/contacts/"+a.String()) {
		t.Fatalf("one-contact question = %q, want the link on the last line", one)
	}
	if got := (&ChatAsker{}).contactLink(a); got != "" {
		t.Fatalf("link with no app address = %q, want none", got)
	}
}

func TestAContactWithNoTitleOrCompanyIsNamedAlone(t *testing.T) {
	t.Parallel()
	if got := choiceLine(wordsFor("en"), ContactChoice{Name: "James\nExample"}); got != "James Example" {
		t.Fatalf("line = %q, want the name on one line", got)
	}
}
