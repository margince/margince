// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package rewrite

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func warmerIn(lang textlang.Lang, body string) Input {
	return Input{Envelope: EnvelopeEmail, Verb: VerbWarmer, Body: body, Language: lang, Detected: true}
}

func TestWarmerRefusesWhatItMayNotAdd(t *testing.T) {
	ask := "Could you send the signed offer within eleven days?"
	in := emailInput(VerbWarmer, followUp)
	for name, body := range map[string]string{
		"a promise, a day and a signature":  "Hi Anna,\n\n" + ask + " I will call you tomorrow.\n\nWarmly, Lars",
		"a promise between the lines":       "Hi Anna,\n\n" + ask + " I'll call you on Friday. Looking forward to hearing from you.",
		"a promise as the closing line":     "Hi Anna,\n\n" + ask + "\n\nI will send the contract myself.",
		"a number in the opening line":      "Hi Anna,\n\nI hope the last 3 weeks were good. " + ask,
		"a name in the closing line":        "Hi Anna,\n\n" + ask + "\n\nGreetings to Peter and his team.",
		"a signature line":                  "Hi Anna,\n\n" + ask + "\n\nLars",
		"two greeting words":                "Hello and welcome Anna,\n\n" + ask,
		"three added lines":                 "Hi Anna,\n\nI hope you are well. " + ask + " I appreciate your help.\n\nLooking forward to hearing from you.",
		"a closing line that is a sign-off": "Hi Anna,\n\n" + ask + "\n\nWarm regards,",
	} {
		if err := Check(in, Reply{Body: body}); err == nil {
			t.Errorf("Warmer accepted %s", name)
		}
	}
}

func TestWarmerKeepsTheForceOfAnOptOutAndADeadline(t *testing.T) {
	for _, tc := range []struct{ source, softened string }{
		{"Unsubscribe me immediately.", "Would you mind unsubscribing me when convenient?"},
		{"Stop emailing me.", "Could you perhaps pause the emails when you can?"},
		{"Send me the offer immediately.", "Could you send me the offer when you have a moment?"},
	} {
		if err := Check(emailInput(VerbWarmer, tc.source), Reply{Body: tc.softened}); err == nil {
			t.Errorf("Warmer softened %q into %q", tc.source, tc.softened)
		}
	}
	keeps := emailInput(VerbWarmer, "Unsubscribe me immediately.")
	if err := Check(keeps, Reply{Body: "Could you please unsubscribe me immediately?"}); err != nil {
		t.Errorf("a polite opt-out that keeps its force was refused: %v", err)
	}
}

func TestWarmerAddsAGreetingWordAnOpeningAndAClosingLineInGerman(t *testing.T) {
	in := warmerIn(textlang.German, "Anna,\n\nschick mir bitte das Angebot innerhalb von elf Tagen.")
	warm := Reply{Body: "Hallo Anna,\n\nich hoffe, es geht dir gut. Könntest du mir bitte das Angebot innerhalb von elf Tagen schicken?\n\nIch freue mich auf deine Antwort."}
	if err := Check(in, warm); err != nil {
		t.Errorf("the wanted German warmer answer was refused: %v", err)
	}
	signed := Reply{Body: "Hallo Anna,\n\nKönntest du mir bitte das Angebot innerhalb von elf Tagen schicken? Ich rufe dich morgen an.\n\nLiebe Grüße, Lars"}
	if err := Check(in, signed); err == nil {
		t.Error("a German answer with an invented call, a day and a signature was accepted")
	}
}

func TestAWarmerAnswerWithTheOpeningAndClosingPositionedRightPasses(t *testing.T) {
	in := emailInput(VerbWarmer, "Anna,\n\nSend me the signed offer within eleven days. The seats must stay at 40.")
	warm := Reply{Body: "Hi Anna,\n\nI hope your week is going well. Could you send me the signed offer within eleven days? The seats must stay at 40.\n\nLooking forward to hearing from you."}
	if err := Check(in, warm); err != nil {
		t.Errorf("the wanted warmer answer was refused: %v", err)
	}
}

func TestACountSpelledInWordsIsKeptPerOccurrenceInEveryShippedLanguage(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   Input
		body string
	}{
		{"one day in English", emailInput(VerbWarmer, "Anna,\n\nSend me the offer within one day."), "Hi Anna,\n\nCould you send me the offer within a few days?"},
		{"seventy", emailInput(VerbWarmer, "Anna,\n\nWe need seventy seats."), "Hi Anna,\n\nWe would like many seats."},
		{"a repeated count", emailInput(VerbWarmer, "Anna,\n\nSend me eleven files in eleven days."), "Hi Anna,\n\nCould you send me eleven files soon?"},
		{"eleven in German", warmerIn(textlang.German, "Anna,\n\nschick mir das Angebot in elf Tagen."), "Hallo Anna,\n\nkönntest du mir das Angebot in ein paar Wochen schicken?"},
		{"eleven in Vietnamese", warmerIn(textlang.Vietnamese, "Chị Lan,\n\nem gửi anh hợp đồng trong mười một ngày."), "Chào chị Lan,\n\nem gửi anh hợp đồng trong vài tuần."},
		{"a count spelled out when formalizing", emailInput(VerbFormal, "Hi Anna,\n\nSend it back within eleven days."), "Dear Anna,\n\nPlease return it within some weeks."},
	} {
		if err := Check(tc.in, Reply{Body: tc.body}); err == nil {
			t.Errorf("%s: a lost count was accepted", tc.name)
		}
	}
}

func TestAKeptCountPassesAndAPronounOneIsNotACount(t *testing.T) {
	in := emailInput(VerbWarmer, "Anna,\n\nThe one we sent needs a signature within eleven days.")
	if err := Check(in, Reply{Body: "Hi Anna,\n\nCould you sign the offer we sent within eleven days?"}); err != nil {
		t.Errorf("a pronoun one was held as a count: %v", err)
	}
	de := warmerIn(textlang.German, "Anna,\n\nschick mir das Angebot in elf Tagen.")
	if err := Check(de, Reply{Body: "Hallo Anna,\n\nkönntest du mir das Angebot in elf Tagen schicken?"}); err != nil {
		t.Errorf("a kept German count was refused: %v", err)
	}
}

func TestDeadlineMayAddExactlyOneSentenceWithOneDate(t *testing.T) {
	text := requestText(emailInput(VerbDeadline, followUp))
	if strings.Contains(text, "Add nothing the words do not say,") {
		t.Error("the Add a deadline request forbids the sentence it asks for")
	}
	if !strings.Contains(text, "except the one deadline sentence") {
		t.Error("the Add a deadline request does not allow the one sentence and date")
	}
	body := "Hi Anna,\n\nCan you send the offer back? We need the 40 seats confirmed. The terms stay as they are."
	in := emailInput(VerbDeadline, body)
	for name, reply := range map[string]string{
		"a second added fact":   body + " Please answer by 2026-12-04. I will also send the contract on 2026-12-02.",
		"two dates in one line": body + " Please answer by 2026-12-04, or by 2026-12-09.",
		"no date in the line":   body + " Please answer soon.",
		"a promise in the line": body + " I will call you by 2026-12-04.",
	} {
		if err := Check(in, Reply{Body: reply}); err == nil {
			t.Errorf("Add a deadline accepted %s", name)
		}
	}
	if err := Check(in, Reply{Body: body + " Please let me know by 2026-12-04."}); err != nil {
		t.Errorf("the one deadline sentence was refused: %v", err)
	}
}

func TestMoreFormalMayRephraseAStatementsRegister(t *testing.T) {
	text := requestText(emailInput(VerbFormal, "Hi Anna,\n\nWe're gonna ship it on Friday."))
	if strings.Contains(text, "Only the phrasing of a request") {
		t.Error("the More formal request limits formalizing to requests, so a statement keeps its slang")
	}
	if !strings.Contains(text, "any sentence") {
		t.Error("the More formal request does not allow every sentence's register to change")
	}
	in := emailInput(VerbFormal, "Hi Anna,\n\nWe're gonna ship it on Friday.")
	if err := Check(in, Reply{Body: "Dear Anna,\n\nWe intend to ship it on Friday."}); err != nil {
		t.Errorf("a formalized statement was refused: %v", err)
	}
}

func TestMoreFormalAddsNoLine(t *testing.T) {
	text := requestText(emailInput(VerbFormal, followUp))
	if strings.Contains(text, "closing line, is yours to write") || strings.Contains(text, "is yours to write") {
		t.Error("the More formal request lets the model write a line of its own")
	}
	if !strings.Contains(text, "Add no sentence of your own") {
		t.Error("the More formal request does not forbid an added line")
	}
	for name, in := range map[string]Input{
		"one sentence":    emailInput(VerbFormal, "Hi Anna,\n\nCan you send the offer back within eleven days?"),
		"three sentences": emailInput(VerbFormal, "Hi Anna,\n\nCan you send the offer back within eleven days? The seats stay at 40. We ship the goods on Friday."),
	} {
		reply := "Dear Anna,\n\nWould you kindly return the offer within eleven days?"
		if strings.Contains(in.Body, "seats") {
			reply = "Dear Anna,\n\nWould you kindly return the offer within eleven days? The seats remain at 40. We ship the goods on Friday."
		}
		if err := Check(in, Reply{Body: reply}); err != nil {
			t.Fatalf("%s: the formal rewrite without an added line was refused: %v", name, err)
		}
		if err := Check(in, Reply{Body: reply + "\n\nThank you for your time and consideration."}); err == nil {
			t.Errorf("%s: More formal kept a courtesy closing line", name)
		}
		if err := Check(in, Reply{Body: "Dear Anna,\n\nI hope this finds you well. " + strings.TrimPrefix(reply, "Dear Anna,\n\n")}); err == nil {
			t.Errorf("%s: More formal kept an added opening line", name)
		}
	}
}

func TestASentenceWrappedOverTwoLinesIsStillOneSentence(t *testing.T) {
	in := emailInput(VerbFormal, "Hi Anna,\n\nSend me the offer\nwithin 11 days.")
	if err := Check(in, Reply{Body: "Dear Anna,\n\nCould you kindly send me the offer within 11 days?"}); err != nil {
		t.Errorf("a rewrite of a hard-wrapped sentence was refused: %v", err)
	}
	for _, wrapped := range []string{"Please call Dr.\nand ask for the offer.", "Send the offer;\nthe contract can follow."} {
		if got := sentencesOf(wrapped); len(got) != 1 {
			t.Errorf("%q was read as %q, want one sentence as on one line", wrapped, got)
		}
	}
	if got := sentencesOf("Bring:\n- the offer\n- the contract"); len(got) != 3 {
		t.Errorf("a list was read as %q, want its heading and each item apart", got)
	}
}

func TestEitherSpellingOfAnOptOutKeepsIt(t *testing.T) {
	for source, answer := range map[string]string{
		"Please don't contact me again.":  "Please do not contact me again.",
		"Please do not contact me again.": "Please don’t contact me again.",
	} {
		if err := Check(emailInput(VerbFormal, source), Reply{Body: answer}); err != nil {
			t.Errorf("%q to %q was refused: %v", source, answer, err)
		}
	}
	if err := Check(emailInput(VerbFormal, "Please don't contact me again."), Reply{Body: "Please reach out to me again."}); err == nil {
		t.Error("a rewrite that drops the opt-out was accepted")
	}
}

func TestALinkIsKeptByteForByte(t *testing.T) {
	in := emailInput(VerbPolish, "See https://example.com/café for it.")
	if err := Check(in, Reply{Body: "See https://example.com/café for the details."}); err == nil {
		t.Error("a link whose bytes changed in composing was accepted")
	}
	for name, tc := range map[string][2]string{
		"a link that grew longer": {"See https://example.com/a for it.", "See https://example.com/abc for the details."},
		"a repeated link dropped": {"See https://example.com/a or https://example.com/a again.", "See https://example.com/a for the details."},
		"a link added":            {"See the offer.", "See the offer at https://example.com/a."},
		"a link written twice":    {"See https://example.com/a for it.", "See https://example.com/a or https://example.com/a for it."},
	} {
		if err := Check(emailInput(VerbPolish, tc[0]), Reply{Body: tc[1]}); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for source, answer := range map[string]string{
		"See https://example.com/a.":         "Please see https://example.com/a.",
		"Did you see https://example.com/a?": "Have you seen https://example.com/a?",
		"Look at https://example.com/a!":     "Please look at https://example.com/a.",
	} {
		if err := Check(emailInput(VerbPolish, source), Reply{Body: answer}); err != nil {
			t.Errorf("a link kept as written was refused: %q to %q: %v", source, answer, err)
		}
	}
}

func TestAddADeadlineIsBlockedOnlyByADateThatAlreadyAsksForTheAnswer(t *testing.T) {
	for name, tc := range map[string]struct {
		source, reply string
		accepted      bool
	}{
		"a meeting date":    {"We met on 2026-11-20. Can you send the offer?", "We met on 2026-11-20. Can you send the offer? Please answer by 2026-12-04.", true},
		"a past date alone": {"The offer expired on 2026-11-20. Can you send a new one?", "The offer expired on 2026-11-20. Can you send a new one? Please answer by 2026-12-04.", true},
		"a deadline date":   {"Please answer by Friday 2026-12-05.", "Please answer by Friday 2026-12-05. Please answer by 2026-12-04.", false},
		"a due date":        {"The offer is due on 2026-12-05.", "The offer is due on 2026-12-05. Please answer by 2026-12-04.", false},
	} {
		err := Check(emailInput(VerbDeadline, tc.source), Reply{Body: tc.reply})
		if tc.accepted && err != nil {
			t.Errorf("%s: the one deadline sentence was refused: %v", name, err)
		}
		if !tc.accepted && err == nil {
			t.Errorf("%s: a second deadline sentence was accepted", name)
		}
	}
}

func TestAddADeadlineIsNotBlockedByADeadlineThatHasPassed(t *testing.T) {
	in := emailInput(VerbDeadline, "The invoice was due on 2026-11-01. Can you confirm it?")
	in.Today = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	reply := Reply{Body: in.Body + " Please answer by 2026-12-04."}
	if err := Check(in, reply); err != nil {
		t.Errorf("a deadline that has passed blocked the added sentence: %v", err)
	}
	in.Body = "The invoice is due on 2026-12-20. Can you confirm it?"
	if err := Check(in, Reply{Body: in.Body + " Please answer by 2026-12-04."}); err == nil {
		t.Error("a deadline still ahead did not block the added sentence")
	}
}

func TestAddADeadlineIsBlockedByADeadlineOfToday(t *testing.T) {
	in := emailInput(VerbDeadline, "Please answer by today.")
	in.Today = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if err := Check(in, Reply{Body: in.Body + " Please answer by 2026-12-04."}); err == nil {
		t.Error("a deadline of today did not block the added sentence")
	}
}

func TestAddADeadlineCountsTodayInTheInstallationZone(t *testing.T) {
	saigon := time.FixedZone("ICT", 7*3600)
	service := NewService(nil, nil).
		WithClock(func() time.Time { return time.Date(2026, 12, 1, 23, 30, 0, 0, time.UTC) }).
		WithZone(func(context.Context) (*time.Location, error) { return saigon, nil })
	today, err := service.today(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	in := emailInput(VerbDeadline, "The invoice is due on 2026-12-01. Can you confirm it?")
	in.Today = today
	if err := Check(in, Reply{Body: in.Body + " Please answer by 2026-12-04."}); err != nil {
		t.Errorf("a deadline the installation's day has left blocked the sentence (today %s): %v", today.Format(time.DateOnly), err)
	}
}

func TestAddADeadlineKeepsADeadlineWrittenInWords(t *testing.T) {
	for _, tc := range []struct {
		lang   textlang.Lang
		source string
	}{
		{textlang.English, "Can you send the offer back by Friday?"},
		{textlang.English, "Please confirm the seats by the end of next week."},
		{textlang.English, "Send me the signed offer within eleven days."},
		{textlang.German, "Kannst du das Angebot bis Freitag zurückschicken?"},
		{textlang.German, "Bitte bestätige die Plätze innerhalb von zehn Tagen."},
		{textlang.Vietnamese, "Anh gửi lại báo giá trước thứ Sáu nhé."},
	} {
		in := emailInput(VerbDeadline, tc.source)
		in.Language = tc.lang
		if err := Check(in, Reply{Body: tc.source}); err != nil {
			t.Errorf("%q: the kept deadline in words was refused: %v", tc.source, err)
		}
	}
}

func TestAddADeadlineReadsWordsBesideADeadlineThatHasPassed(t *testing.T) {
	in := emailInput(VerbDeadline, "The invoice was due on 2026-11-01. Please confirm it by Friday.")
	in.Today = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if err := Check(in, Reply{Body: in.Body}); err != nil {
		t.Errorf("the deadline in words beside a passed date was refused: %v", err)
	}
}

func TestAddADeadlineMayStillAddOneBesideADurationTheTextOnlyReports(t *testing.T) {
	in := emailInput(VerbDeadline, "We delivered within eleven days. Can you confirm receipt?")
	if err := Check(in, Reply{Body: in.Body + " Please answer by 2026-12-04."}); err != nil {
		t.Errorf("the deadline sentence beside a reported duration was refused: %v", err)
	}
}

func TestAddADeadlineRefusesAnAnswerThatAddsNone(t *testing.T) {
	for _, source := range []string{
		"Can you send the offer back?",
		"We met on Friday. Can you send the offer back?",
		"The invoice was due on 2026-11-01. Can you confirm it?",
	} {
		in := emailInput(VerbDeadline, source)
		in.Today = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
		if err := Check(in, Reply{Body: source}); err == nil {
			t.Errorf("%q: the answer added no deadline and was accepted", source)
		}
	}
}

func TestAddADeadlineReadsTheDeadlineTheSubjectAsks(t *testing.T) {
	in := emailInput(VerbDeadline, "Can you send the offer back?")
	in.Subject = "Offer: please reply by Friday"
	if err := Check(in, Reply{Subject: in.Subject, Body: in.Body}); err != nil {
		t.Errorf("a deadline in the subject did not count: %v", err)
	}
}

// An answer with no sentence left after the greeting dropped every sentence.
// The judge refuses it on its own, whatever the length check before it says.
func TestAddADeadlineRefusesAnAnswerWithNoSentence(t *testing.T) {
	in := emailInput(VerbDeadline, "Anna,\n\nCan you send the offer?")
	if err := Check(in, Reply{Body: "Anna,"}); err == nil {
		t.Error("a reply with only the greeting was accepted")
	}
	if _, err := alignAndJudge(in, "Can you send the offer?", []string{"Can you send the offer?"}, nil); err == nil {
		t.Error("the judge accepted an answer with no sentence")
	}
}

// A window that lies behind asks for nothing, so the draft back unchanged adds
// no deadline and is refused.
func TestAddADeadlineIsNotHeldByAPastWindow(t *testing.T) {
	in := emailInput(VerbDeadline, "We met within the last 3 days. Can you send the offer?")
	if err := Check(in, Reply{Body: in.Body}); err == nil {
		t.Error("an unchanged draft naming a past window passed as holding a deadline")
	}
}
