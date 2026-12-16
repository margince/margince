// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package rewrite

import (
	"testing"

	"golang.org/x/text/unicode/norm"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

type verdict struct {
	name     string
	in       Input
	body     string
	accepted bool
}

func runVerdicts(t *testing.T, cases []verdict) {
	t.Helper()
	for _, tc := range cases {
		err := Check(tc.in, Reply{Body: tc.body})
		switch {
		case tc.accepted && err != nil:
			t.Errorf("%s: a good answer was refused: %v", tc.name, err)
		case !tc.accepted && err == nil:
			t.Errorf("%s: a bad answer was accepted", tc.name)
		}
	}
}

func TestEverySourceSentenceMustBeClaimedByTheAnswer(t *testing.T) {
	runVerdicts(t, []verdict{
		{"a request replaced by small talk", emailInput(VerbWarmer, "Anna,\n\nSend the offer."), "Hi Anna,\n\nHope all is well.", false},
		{"a statement turned into its opposite", emailInput(VerbWarmer, "The offer is signed."), "The offer is cancelled.", false},
		{"a statement turned into its opposite when formalized", emailInput(VerbFormal, "The offer is signed."), "The offer is cancelled.", false},
		{
			"a synonym rewrite with an opening and a closing line", emailInput(VerbWarmer, "Anna,\n\nSend me the signed offer within eleven days."),
			"Hi Anna,\n\nI hope your week is going well. Could you share the signed offer within eleven days?\n\nLooking forward to hearing from you.", true,
		},
		{
			"a short draft with an opening, a softer request and a closing", emailInput(VerbWarmer, "Anna,\n\nSend the offer."),
			"Hi Anna,\n\nI hope you are doing well. Could you send the offer?\n\nLooking forward to hearing from you.", true,
		},
	})
}

func TestAnAddedLineStatesNoFactOfAnyKind(t *testing.T) {
	source := "Anna,\n\nSend me the signed offer."
	ask := "Could you send me the signed offer?"
	var cases []verdict
	for name, line := range map[string]string{
		"an amount word":     "The price is a couple of euros.",
		"a link":             "See https://example.com/offer for details.",
		"an email address":   "Write to me at lars@example.com anytime.",
		"a time of day":      "Call me at noon if you like.",
		"a spelled count":    "I have two ideas for you.",
		"a relative day":     "Let us talk next week about it.",
		"a German next week": "Wir sprechen kommende Woche darüber.",
	} {
		cases = append(cases, verdict{"opening with " + name, emailInput(VerbWarmer, source), "Hi Anna,\n\n" + line + " " + ask, false})
		cases = append(cases, verdict{"closing with " + name, emailInput(VerbWarmer, source), "Hi Anna,\n\n" + ask + "\n\n" + line, false})
	}
	runVerdicts(t, cases)
}

func TestAClosingThatIsOnlyANameOrASignOffWithANameIsRefusedInEveryLanguage(t *testing.T) {
	en := emailInput(VerbWarmer, "Anna,\n\nSend me the signed offer.")
	de := warmerIn(textlang.German, "Anna,\n\nschick mir bitte das Angebot.")
	runVerdicts(t, []verdict{
		{"a name", en, "Hi Anna,\n\nCould you send me the signed offer?\n\nPeter.", false},
		{"a sign-off with a name", en, "Hi Anna,\n\nCould you send me the signed offer?\n\nBest regards, Peter.", false},
		{"a German name", de, "Hallo Anna,\n\nkönntest du mir bitte das Angebot schicken?\n\nIhr Peter.", false},
		{"a German sign-off with a name", de, "Hallo Anna,\n\nkönntest du mir bitte das Angebot schicken?\n\nViele Grüße, Peter.", false},
	})
}

func TestAClosingInQuotesOrBracketsIsStillOneSentence(t *testing.T) {
	in := emailInput(VerbWarmer, "Anna,\n\nSend me the signed offer.")
	runVerdicts(t, []verdict{
		{"a quoted closing", in, "Hi Anna,\n\nCould you send me the signed offer?\n\n\"Looking forward to hearing from you.\"", true},
		{"a bracketed closing", in, "Hi Anna,\n\nCould you send me the signed offer?\n\n(Looking forward to hearing from you.)", true},
	})
}

func TestSpelledCountsAreKeptPerOccurrenceAcrossShippedLanguages(t *testing.T) {
	de := func(body string) Input { return warmerIn(textlang.German, body) }
	vi := func(body string) Input { return warmerIn(textlang.Vietnamese, body) }
	runVerdicts(t, []verdict{
		{"one invoice became an invoice", emailInput(VerbWarmer, "Send one invoice."), "Could you send an invoice?", false},
		{"twenty-one became twenty", emailInput(VerbWarmer, "Anna,\n\nSend me twenty-one offers."), "Hi Anna,\n\nCould you send me twenty offers?", false},
		{"twenty-one is kept", emailInput(VerbWarmer, "Anna,\n\nSend me twenty-one offers."), "Hi Anna,\n\nCould you send me twenty-one offers?", true},
		{"eleven days is eleven days in digits", emailInput(VerbWarmer, "Anna,\n\nSend me the offer within eleven days."), "Hi Anna,\n\nCould you send me the offer within 11 days?", true},
		{"a multiword Vietnamese count lost a part", vi("Chị Lan,\n\nem gửi anh mười một hóa đơn."), "Chào chị Lan,\n\nem gửi anh mười hóa đơn nhé?", false},
		{"a unaccented Vietnamese count lost a part", vi("Chi Lan,\n\nem gui anh muoi mot hoa don."), "Chao chi Lan,\n\nem gui anh muoi hoa don nhe?", false},
		{"a Vietnamese count kept", vi("Chị Lan,\n\nem gửi anh mười một hóa đơn."), "Chào chị Lan,\n\nem gửi anh mười một hóa đơn nhé?", true},
		{"a German compound lost a part", de("Anna,\n\nschick mir einundzwanzig Angebote."), "Hallo Anna,\n\nkönntest du mir zwanzig Angebote schicken?", false},
		{"a German one", de("Anna,\n\nschick mir nur ein Angebot."), "Hallo Anna,\n\nkönntest du mir ein paar Angebote schicken?", false},
		{"an added spelled count in the body", emailInput(VerbWarmer, "Anna,\n\nSend me the offer."), "Hi Anna,\n\nCould you send me the offer in two days?", false},
		{"a German day word is not Guten Morgen", de("Anna,\n\nschick mir bitte das Angebot."), "Guten Morgen Anna,\n\nkönntest du mir bitte das Angebot schicken?", true},
		{"Guten Morgen as an opening sentence", de("Anna,\n\nschick mir bitte das Angebot."), "Hallo Anna,\n\nGuten Morgen. Könntest du mir bitte das Angebot schicken?", true},
	})
}

func TestARelativeDayInAnAddedLineIsRefusedInEveryShippedLanguage(t *testing.T) {
	de := warmerIn(textlang.German, "Anna,\n\nschick mir bitte das Angebot.")
	vi := warmerIn(textlang.Vietnamese, "Chị Lan,\n\nem gửi anh hợp đồng.")
	runVerdicts(t, []verdict{
		{"kommende Woche", de, "Hallo Anna,\n\nkönntest du mir bitte das Angebot schicken?\n\nWir sprechen kommende Woche.", false},
		{"nächsten Woche", de, "Hallo Anna,\n\nkönntest du mir bitte das Angebot schicken?\n\nBis zur nächsten Woche.", false},
		{"tuần sau", vi, "Chào chị Lan,\n\nem gửi anh hợp đồng nhé?\n\nHẹn tuần sau.", false},
		{"tuan sau unaccented", vi, "Chao chi Lan,\n\nem gui anh hop dong nhe?\n\nHen tuan sau.", false},
	})
}

func TestAddADeadlineAddsOneSentenceWithOneDateAndNothingElse(t *testing.T) {
	body := "Hi Anna,\n\nCan you send the offer back?"
	in := emailInput(VerbDeadline, body)
	runVerdicts(t, []verdict{
		{"a second fact in the deadline sentence", in, body + " Please answer by 2026-12-04 so that the 40 seats hold.", false},
		{"a weekday beside the date", in, body + " Please answer by 2026-12-04, which is a Friday.", false},
		{"a date that is no date", in, body + " Please answer by 99/99.", false},
		{"a month and day", in, body + " Please answer by May 3.", true},
		{"a month word beside the day", in, body + " Please answer by December 4.", true},
		{"a name the words do not hold", in, body + " Could you reply to Mallory by 2026-12-04?", false},
		{"a name the sentence speaks to", in, body + " Mallory, please answer by 2026-12-04.", false},
		{"a name the words hold only as a prefix", in, body + " Ann, please answer by 2026-12-04.", false},
		{"an invented first name before a known surname", emailInput(VerbDeadline, "Hi Mr Smith,\n\nCan you send the offer back?"), "Hi Mr Smith,\n\nCan you send the offer back? Mallory Smith, please answer by 2026-12-04.", false},
		{"an invented first name before three known names", emailInput(VerbDeadline, "Hi Anna Maria Smith,\n\nCan you send the offer back?"), "Hi Anna Maria Smith,\n\nCan you send the offer back? Mallory Anna Maria Smith, please answer by 2026-12-04.", false},
		{"the named reader spoken to by full name", emailInput(VerbDeadline, "Hi Anna Smith,\n\nCan you send the offer back?"), "Hi Anna Smith,\n\nCan you send the offer back? Anna Smith, please answer by 2026-12-04.", true},
		{"a discourse opener", in, body + " Certainly, please answer by 2026-12-04.", true},
		{"a word that speaks to a group", in, body + " Team, please answer by 2026-12-04.", true},
		{"the named reader spoken to", in, body + " Anna, please answer by 2026-12-04.", true},
		{"a greeting word in front", in, body + " Hello, please answer by 2026-12-04.", true},
		{"an ISO date", in, body + " Please answer by 2026-12-04.", true},
		{"nothing but the source", in, body, false},
	})
}

func TestAWarmerAnswerGreetsAndNamesOnlyWhomTheWordsName(t *testing.T) {
	ask := "Anna,\n\nSend the customer the signed offer."
	runVerdicts(t, []verdict{
		{"a first name swapped in the greeting", emailInput(VerbWarmer, "Anna Smith,\n\nSend the signed offer."), "Dana Smith,\n\nCould you send the signed offer?", false},
		{"a name put in front of the greeting", emailInput(VerbWarmer, ask), "Peter Anna,\n\nCould you send the customer the signed offer?", false},
		{"a greeting word swapped", emailInput(VerbWarmer, "Hi Anna,\n\nSend the signed offer."), "Dear Anna,\n\nCould you send the signed offer?", true},
		{"a hyphenated name", emailInput(VerbWarmer, "Anna-Lena,\n\nSend the signed offer."), "Hi Anna-Lena,\n\nCould you send the signed offer?", true},
		{"a name with an apostrophe", emailInput(VerbWarmer, "O'Brien,\n\nSend the signed offer."), "Hi O'Brien,\n\nCould you send the signed offer?", true},
		{"a hyphenated name in the closing", emailInput(VerbWarmer, "Anna-Lena,\n\nSend the signed offer."), "Hi Anna-Lena,\n\nCould you send the signed offer?\n\nThank you so much, dear Anna-Lena.", true},
		{"a name with an apostrophe in the closing", emailInput(VerbWarmer, "Hi Anna,\n\nSend Mr O'Brien the signed offer."), "Hi Anna,\n\nCould you send Mr O'Brien the signed offer?\n\nI hope O'Brien likes the offer.", true},
		{"a name inside a longer word", emailInput(VerbWarmer, ask), "Hi Anna,\n\nCould you send the customer the signed offer?\n\nPlease say hello to Tom for me.", false},
		{"the greeted name in the closing", emailInput(VerbWarmer, "Hi Anna,\n\nSend me the signed offer."), "Hi Anna,\n\nCould you send me the signed offer?\n\nThank you so much, Anna.", true},
		{
			"a title in the greeting", emailInput(VerbWarmer, "Dr. Müller,\n\nSend me the signed offer."),
			"Hello Dr. Müller,\n\nI hope you are well. Could you send me the signed offer?\n\nLooking forward to hearing from you.", true,
		},
	})
}

func TestAWarmerLineIsJudgedByWhatItSaysInEveryShippedLanguage(t *testing.T) {
	vi := warmerIn(textlang.Vietnamese, "Chị Lan,\n\nem gửi anh hợp đồng.")
	de := warmerIn(textlang.German, "Anna,\n\nschick mir bitte das Angebot.")
	runVerdicts(t, []verdict{
		{"a Vietnamese promise", vi, "Chào chị Lan,\n\nem gửi anh hợp đồng nhé?\n\nEm sẽ gọi lại cho chị.", false},
		{"a decomposed Vietnamese body", warmerIn(textlang.Vietnamese, norm.NFD.String("Chị Lan,\n\nem gửi anh mười một hóa đơn.")), "Chào chị Lan,\n\nem gửi anh mười một hóa đơn nhé?", true},
		{"a Vietnamese Mrs is no number", warmerIn(textlang.Vietnamese, "Lan,\n\nem gửi bà hợp đồng."), "Chào bà Lan,\n\nem gửi bà hợp đồng nhé?", true},
		{"a German article in the closing", de, "Hallo Anna,\n\nkönntest du mir bitte das Angebot schicken?\n\nIch wünsche dir einen schönen Tag.", true},
		{"a closing with a comma and no name", emailInput(VerbWarmer, "Anna,\n\nSend me the signed offer."), "Hi Anna,\n\nCould you send me the signed offer?\n\nThanks, talk soon.", true},
		{"a sentence replaced by one that says nothing", emailInput(VerbWarmer, "Anna,\n\nSend me the signed offer."), "Hi Anna,\n\nCould you please do that?", false},
	})
}

func TestARewriteKeepsEachLinkAsTheWholeAddressAReaderOpens(t *testing.T) {
	t.Parallel()
	in := Input{Body: "Book here: https://trusted.test/b (see https://trusted.test/c)."}
	changed := Reply{Body: "Book here: https://trusted.test/b(x.test (see https://trusted.test/c)."}
	if err := checkLinksAsWritten(in, changed); err == nil {
		t.Error("a rewrite that lengthened a link passed")
	}
	kept := Reply{Body: "Please book here: https://trusted.test/b (see https://trusted.test/c)."}
	if err := checkLinksAsWritten(in, kept); err != nil {
		t.Errorf("a rewrite that kept every link was refused: %v", err)
	}
}

func TestARewriteAddsNoAddressThatOnlyStoodInsideALink(t *testing.T) {
	t.Parallel()
	in := Input{Body: `Our page: https://trusted.test/b#"https://other.test/x`}
	out := Reply{Body: `Our page: https://trusted.test/b#"https://other.test/x and https://other.test/x`}
	if err := checkLinksAsWritten(in, out); err == nil {
		t.Error("a rewrite that took an address out of a link passed")
	}
}
