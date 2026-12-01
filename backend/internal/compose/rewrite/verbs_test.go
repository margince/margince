// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package rewrite

import (
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/draftvoice"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

const followUp = "Anna,\n\nSend me the signed offer within eleven days."

func emailInput(verb Verb, body string) Input {
	return Input{Envelope: EnvelopeEmail, Verb: verb, Body: body, Language: textlang.English, Detected: true}
}

func requestText(in Input) string {
	req := Request(in, nil, draftvoice.Context{})
	return req.System + "\n" + req.Messages[0].Content
}

func TestWarmerRequestAllowsAGreetingASofterAskAndAClosingLineAndKeepsEveryFact(t *testing.T) {
	text := requestText(emailInput(VerbWarmer, followUp))
	for _, want := range []string{
		`"Anna," into a greeting such as "Hi Anna,"`,
		"one short friendly opening line",
		"softer question",
		"one short warm closing line",
		`"eleven days" never becomes "a few weeks"`,
		"Still write no name after it and no signature",
		"Keep the meaning and every fact",
		"Keep what each promise, plan, wish and claim commits to",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the Warmer request does not say %q", want)
		}
	}
	for _, banned := range []string{"Keep how strongly each thing is said", "Add nothing the words do not say,"} {
		if strings.Contains(text, banned) {
			t.Errorf("the Warmer request still carries the phrasing lock %q", banned)
		}
	}
}

func TestOnlyWarmersMailMayAddAGreetingWordAndAClosingLine(t *testing.T) {
	for _, verb := range []Verb{VerbPolish, VerbShorter, VerbFormal, VerbDeadline} {
		if strings.Contains(requestText(emailInput(verb, followUp)), warmerEmailRule) {
			t.Errorf("%s is allowed Warmer's closing line", verb)
		}
	}
}

func TestStrictVerbsKeepTheStrictKeepRules(t *testing.T) {
	for _, verb := range []Verb{VerbPolish, VerbShorter} {
		text := requestText(emailInput(verb, followUp))
		for _, want := range []string{"Keep how strongly each thing is said", "Add nothing the words do not say, and no explanation"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s lost the keep-rule %q", verb, want)
			}
		}
	}
}

func TestEachVerbsRequestAllowsTheChangeItsLabelPromises(t *testing.T) {
	for verb, want := range map[Verb]string{
		VerbShorter:  "cut filler, repetition and courtesy padding",
		VerbFormal:   `"Hi Anna," becomes "Dear Anna,"`,
		VerbDeadline: "asks for an answer by a named date",
	} {
		if !strings.Contains(requestText(emailInput(verb, followUp)), want) {
			t.Errorf("the %s request does not allow %q", verb, want)
		}
	}
}

func TestAFormalRequestKeepsEveryFactToo(t *testing.T) {
	text := requestText(emailInput(VerbFormal, followUp))
	if !strings.Contains(text, `"eleven days" never becomes "a few weeks"`) || !strings.Contains(text, "Keep the meaning and every fact") {
		t.Error("the More formal request does not require every fact")
	}
}

func TestADeadlineRequestNamesTodayOnlyWhenTheServiceGaveIt(t *testing.T) {
	in := emailInput(VerbDeadline, followUp)
	if strings.Contains(requestText(in), "Today is") {
		t.Error("a request with no date says what today is")
	}
	in.Today = time.Date(2026, time.November, 30, 9, 0, 0, 0, time.UTC)
	if !strings.Contains(requestText(in), "Today is 2026-11-30.") {
		t.Error("the Add a deadline request does not name today, so the model has no date to count from")
	}
}

func TestAWarmerAnswerWithAGreetingASofterAskAndAClosingLinePassesCheck(t *testing.T) {
	in := emailInput(VerbWarmer, followUp)
	warm := Reply{Body: "Hi Anna,\n\nI hope your week is going well. Could you send me the signed offer within eleven days?\n\nLooking forward to hearing from you."}
	if err := Check(in, warm); err != nil {
		t.Errorf("the wanted warmer answer was refused: %v", err)
	}
}

func TestAnAnswerThatChangesTheCountOrThePlainNumberFailsCheck(t *testing.T) {
	in := emailInput(VerbWarmer, followUp)
	if err := Check(in, Reply{Body: "Hi Anna,\n\nCould you send me the signed offer within a few weeks?\n\nLooking forward to hearing from you."}); err == nil {
		t.Error(`"eleven days" became "a few weeks" and Check accepted it`)
	}
	digits := emailInput(VerbWarmer, "Anna,\n\nSend me the signed offer within 11 days.")
	if err := Check(digits, Reply{Body: "Hi Anna,\n\nCould you send me the signed offer within a few weeks?"}); err == nil {
		t.Error(`"11 days" became "a few weeks" and Check accepted it`)
	}
}

func TestOnlyWarmerMayGrowTheSentenceCount(t *testing.T) {
	grown := Reply{Body: "Hi Anna,\n\nI hope your week is going well. Could you send me the signed offer within eleven days?\n\nLooking forward to hearing from you."}
	if err := Check(emailInput(VerbPolish, followUp), grown); err == nil {
		t.Error("a Polish answer that tripled the sentences was accepted")
	}
}

func TestAShorterAndAFormalAnswerPassCheck(t *testing.T) {
	long := emailInput(VerbShorter, "Hello Ms Berg,\n\nI wanted to follow up on the offer 2026-118 that we sent last week, because I know the budget discussion is planned for this month. Could you tell me by 20.11.2026 whether we should adjust the 40 seats?")
	if err := Check(long, Reply{Body: "Hello Ms Berg,\n\nCould you tell me by 20.11.2026 whether we should adjust the 40 seats in offer 2026-118?"}); err != nil {
		t.Errorf("the wanted shorter answer was refused: %v", err)
	}
	formal := emailInput(VerbFormal, "Hi Anna,\n\nCan you send the offer back within eleven days?")
	if err := Check(formal, Reply{Body: "Dear Anna,\n\nWould you kindly return the offer within eleven days?"}); err != nil {
		t.Errorf("the wanted formal answer was refused: %v", err)
	}
	deadline := emailInput(VerbDeadline, "Hi Anna,\n\nCan you send the offer back?")
	if err := Check(deadline, Reply{Body: "Hi Anna,\n\nCan you send the offer back? Please let me know by 2026-12-04."}); err != nil {
		t.Errorf("the wanted deadline answer was refused: %v", err)
	}
}
