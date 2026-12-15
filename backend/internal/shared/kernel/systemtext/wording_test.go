// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package systemtext

import (
	"fmt"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestAStoredEarlierWordingReadsAsThePhraseInItsOwnLanguage(t *testing.T) {
	code := "booking.meeting"
	definition, _ := definitionOf(code)
	for _, language := range textlang.Shipped {
		if len(definition.Retired[language]) == 0 {
			t.Errorf("%s keeps no earlier %s wording to read", code, language)
		}
		for _, stored := range definition.Retired[language] {
			if !Says(code, language, stored) || Reworded(code, stored) != Copy(code, language) {
				t.Errorf("%s %q did not read as today's %q", language, stored, Copy(code, language))
			}
		}
	}
	if Says(code, textlang.German, "Let's meet") || Reworded(code, "My own title") != "My own title" {
		t.Error("an earlier wording matched outside its language, or a member's title was reworded")
	}
}

func TestAPhraseInAnyShippedLanguageOrWordingIsRecognised(t *testing.T) {
	code := "booking.meeting"
	definition, _ := definitionOf(code)
	for _, language := range textlang.Shipped {
		for _, wording := range append([]string{Copy(code, language)}, definition.Retired[language]...) {
			if !SaysInAnyLanguage(code, wording) {
				t.Errorf("the %s wording %q of %s was not recognised", language, wording, code)
			}
		}
	}
	if SaysInAnyLanguage(code, "My own title") || SaysInAnyLanguage("no.such.code", "Meeting") {
		t.Error("a member's title, or a code with no phrase, was recognised")
	}
}

// A kept wording that some language shows today lets Reworded move a title into the wrong language.
func TestEveryRetiredWordingIsNoLongerShown(t *testing.T) {
	for code, definition := range catalog {
		for language, retired := range definition.Retired {
			if !slices.Contains(textlang.Shipped, language) || len(retired) == 0 {
				t.Errorf("%s keeps wordings for %q, which ships no earlier wording", code, language)
			}
			for _, shipped := range textlang.Shipped {
				if slices.Contains(retired, Copy(code, shipped)) {
					t.Errorf("%s keeps %q as earlier wording, but %s shows it today", code, Copy(code, shipped), shipped)
				}
			}
		}
	}
}

func TestTextStoredInAnEarlierEnglishWordingRecoversToItsCodeAndShowsTodaysWords(t *testing.T) {
	kept := 0
	for code, definition := range catalog {
		for _, retired := range definition.Retired[textlang.English] {
			kept++
			component, values, recoverable := sampleSentence(t, code, definition)
			stored := retired
			if len(values) > 0 {
				stored = fmt.Sprintf(retired, values...)
			}
			bound, err := Bind(&Message{Subject: component}, stored, "")
			if err != nil || bound == nil || bound.Subject == nil {
				t.Errorf("%s does not bind its earlier wording %q: %v", code, stored, err)
				continue
			}
			if shown := bound.Subject.Display(stored, textlang.English); shown == nil || *shown != Canonical(component, textlang.English) {
				t.Errorf("%s stored as %q shows %v, not today's words", code, stored, shown)
			}
			if !recoverable {
				continue
			}
			recovered, err := RecoverCanonicalText(stored)
			if err != nil || recovered == nil || recovered.Code != code {
				t.Errorf("%q recovered as %+v, not %s: %v", stored, recovered, code, err)
			}
		}
	}
	if kept == 0 {
		t.Fatal("no code keeps an earlier English wording, so this test reads nothing")
	}
}

// An approval summary is stored in the base language, so a Vietnamese one
// written before "thất bại" became "thua" must still bind.
func TestAVietnameseReopenSummaryStoredInItsEarlierWordingStillBinds(t *testing.T) {
	component := Sentence("agent.dealReopen", Text("Example"), Text("thất bại"))
	stored := "MỞ LẠI deal Example, hiện đang là thất bại; thao tác này xóa ngày chốt, lý do thất bại và tỷ giá đã cố định khi deal đóng"
	bound, err := Bind(&Message{Subject: component}, stored, "")
	if err != nil || bound == nil || bound.Subject == nil {
		t.Fatalf("the earlier Vietnamese wording %q did not bind: %v", stored, err)
	}
	if shown := bound.Subject.Display(stored, textlang.Vietnamese); shown == nil || *shown != Canonical(component, textlang.Vietnamese) {
		t.Errorf("stored as %q shows %v, not today's words", stored, shown)
	}
}

// Codes are reworded in different releases, so one stored sentence can hold a
// part in today's words beside a part in an earlier wording.
func TestEachPartOfAStoredSentenceBindsInTheWordingItWasStoredIn(t *testing.T) {
	var reworded []string
	for code, definition := range catalog {
		if len(definition.Arguments) == 0 && len(definition.Retired[textlang.English]) > 0 {
			reworded = append(reworded, code)
		}
	}
	slices.Sort(reworded)
	english := func(code string) []string {
		definition, _ := definitionOf(code)
		return storedWordings(definition, textlang.English)
	}
	why, finding := english("assurance.why"), english("assurance.finding.amount_vs_offer")
	if len(reworded) < 2 || len(why) < 2 || len(finding) < 2 {
		t.Fatal("too few codes keep an earlier English wording to mix them")
	}
	first, second := english(reworded[0]), english(reworded[1])
	sequence := Sequence(Sentence(reworded[0]), Sentence(reworded[1]))
	nested := Sentence("assurance.why", MessageArgument("assurance.finding.amount_vs_offer"))
	for _, mixed := range []struct {
		component *Component
		stored    string
	}{
		{sequence, first[0] + " " + second[1]},
		{sequence, first[1] + " " + second[0]},
		{nested, fmt.Sprintf(why[0], finding[1])},
		{nested, fmt.Sprintf(why[1], finding[0])},
	} {
		bound, err := Bind(&Message{Subject: mixed.component}, mixed.stored, "")
		if err != nil || bound == nil || bound.Subject == nil {
			t.Errorf("%q does not bind: %v", mixed.stored, err)
			continue
		}
		if shown := bound.Subject.Display(mixed.stored, textlang.English); shown == nil || *shown != Canonical(mixed.component, textlang.English) {
			t.Errorf("%q shows %v, not today's words", mixed.stored, shown)
		}
	}
}

// sampleSentence fills code's arguments and gives the values they print, and
// reports whether recovery can read them back: it reads text, labels and counts.
func sampleSentence(t *testing.T, code string, definition Definition) (*Component, []any, bool) {
	t.Helper()
	component, recoverable := Sentence(code), true
	var values []any
	for _, kind := range definition.Arguments {
		switch kind {
		case argumentText:
			component.Args, values = append(component.Args, Text("Example")), append(values, "Example")
		case argumentLabel:
			component.Args, values = append(component.Args, Label("Lena")), append(values, "Lena")
		case argumentCount:
			component.Args, values = append(component.Args, Count(2)), append(values, int64(2))
		case argumentDate:
			component.Args, values = append(component.Args, Date("2026-11-09")), append(values, "2026-11-09")
			recoverable = false
		default:
			t.Fatalf("%s keeps an earlier wording with an argument this test cannot fill: %s", code, kind)
		}
	}
	return component, values, recoverable
}

// A reworded phrase keeps its code, so an old row shows today's words. A phrase
// that gained an argument is a new code; the old code still reads its rows.
func TestNoticesStoredBeforeTheirWordsChangedStillRenderForEveryReader(t *testing.T) {
	rows := []struct {
		message       *Message
		subject, body string
		wantGerman    string
	}{
		{
			message:    &Message{Subject: Sentence("approval.draftedReplyWaiting", Text("Re: Preise"))},
			subject:    "Eine Antwort auf „Re: Preise“ ist entworfen und wartet auf den Versand: Das Gespräch endete ohne geplanten nächsten Schritt",
			wantGerman: "Antwort auf „Re: Preise“ versandbereit",
		},
		{
			message: &Message{
				Subject: Sentence("notice.deal_net_value.subject"),
				Body:    Sentence("notice.deal_net_value.body", Text("Globex Renewal"), Text("EUR 14,280.00"), Text("EUR 12,000.00")),
			},
			subject:    "A deal’s value now leaves out tax",
			body:       "The value of Globex Renewal now leaves out tax: EUR 14,280.00 became EUR 12,000.00. The accepted offer’s tax had been counted in it.",
			wantGerman: Copy("notice.deal_net_value.subject", textlang.German),
		},
		{
			message:    &Message{Subject: Sentence("notice.chat_reply_assigned.subject"), Body: Sentence("notice.chat_reply_assigned.body")},
			subject:    "A customer chat is yours to answer",
			body:       "The conversation plan gave you this chat. Reply from Margince or in the app before the chat’s reply window closes.",
			wantGerman: "Ein Kontakt wartet auf deine Antwort",
		},
	}
	for _, row := range rows {
		bound, err := Bind(row.message, row.subject, row.body)
		if err != nil || bound == nil || bound.Subject == nil {
			t.Errorf("%q no longer binds to its stored descriptor: %v", row.subject, err)
			continue
		}
		if shown := bound.SubjectIn(row.subject, textlang.German); shown != row.wantGerman {
			t.Errorf("%q reads %q in German, want %q", row.subject, shown, row.wantGerman)
		}
		if row.body != "" && bound.BodyIn(row.body, textlang.Vietnamese) == row.body {
			t.Errorf("the body stored as %q is not shown in Vietnamese", row.body)
		}
	}
}
