// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package rewrite

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestWarmerRefusesAKeptSentenceThatChangesAName(t *testing.T) {
	for _, tc := range []struct {
		name, source, answer string
		lang                 textlang.Lang
	}{
		{"a swapped first word", "Anna will join the call tomorrow.", "Peter will join the call tomorrow.", textlang.English},
		{"a swapped first word before a past tense", "Anna joined the call.", "Peter joined the call.", textlang.English},
		{"a swapped name inside", "Please ask Anna to join the call.", "Please ask Peter to join the call.", textlang.English},
		{"an added name", "The team will join the call.", "The team and Peter will join the call.", textlang.English},
		{"a dropped name", "Please ask Anna to join the call.", "Please ask someone to join the call.", textlang.English},
		{"a swapped German name", "Bitte frag Anna wegen der Einladung.", "Bitte frag Peter wegen der Einladung.", textlang.German},
		{"a swapped German first word before a weak past", "Anna meldete sich gestern.", "Peter meldete sich gestern.", textlang.German},
		{"a swapped German first word before a strong past", "Anna kam zum Termin.", "Peter kam zum Termin.", textlang.German},
		{"a swapped Vietnamese first word before a past marker", "Lan đã gọi hôm qua.", "Minh đã gọi hôm qua.", textlang.Vietnamese},
		{"a swapped Vietnamese first word before a future marker", "Lan sẽ tham gia cuộc gọi.", "Minh sẽ tham gia cuộc gọi.", textlang.Vietnamese},
		{"a swapped Vietnamese name", "Chị hãy hỏi Lan về cuộc gọi.", "Chị hãy hỏi Minh về cuộc gọi.", textlang.Vietnamese},
		{"a swapped first word before an irregular past", "Anna went to the meeting.", "Peter went to the meeting.", textlang.English},
		{"a swapped first word before sent", "Anna sent the offer.", "Peter sent the offer.", textlang.English},
		{"a swapped German first word before fuhr", "Anna fuhr zum Kunden.", "Peter fuhr zum Kunden.", textlang.German},
		{"a swapped German first word before bekam", "Anna bekam das Angebot.", "Peter bekam das Angebot.", textlang.German},
		{"a swapped Vietnamese first word before từng", "Lan từng làm việc ở đó.", "Minh từng làm việc ở đó.", textlang.Vietnamese},
		{"a swapped Vietnamese first word before sắp", "Lan sắp gọi lại.", "Minh sắp gọi lại.", textlang.Vietnamese},
		{"a swapped first word before understood", "Anna understood the offer.", "Peter understood the offer.", textlang.English},
		{"a swapped Vietnamese name that is an English article", "An, hãy gọi lại cho tôi.", "My, hãy gọi lại cho tôi.", textlang.Vietnamese},
	} {
		if err := Check(warmerIn(tc.lang, tc.source), Reply{Body: tc.answer}); err == nil {
			t.Errorf("Warmer accepted %s: %q", tc.name, tc.answer)
		}
	}
}

func TestWarmerRefusesAKeptSentenceThatChangesItsPolarity(t *testing.T) {
	for _, tc := range []struct {
		name, source, answer string
		lang                 textlang.Lang
	}{
		{"a dropped n't", "We don't accept the offer.", "We accept the offer.", textlang.English},
		{"a dropped not", "We will not accept the offer.", "We will accept the offer.", textlang.English},
		{"a dropped nicht", "Wir nehmen das Angebot nicht an.", "Wir nehmen das Angebot an.", textlang.German},
		{"a dropped kein", "Wir haben kein Interesse am Angebot.", "Wir haben Interesse am Angebot.", textlang.German},
		{"a dropped không", "Chúng tôi không chấp nhận báo giá.", "Chúng tôi chấp nhận báo giá.", textlang.Vietnamese},
		{"a name that only starts alike", "Anna will join the call tomorrow.", "Anne will join the call tomorrow.", textlang.English},
		{"a name that is a longer name", "Please ask Mark to join the call.", "Please ask Markus to join the call.", textlang.English},
		{"an added not", "We accept the offer.", "We do not accept the offer.", textlang.English},
		{"an answer word is no negation", "No, we accept the offer.", "We do not accept the offer.", textlang.English},
		{"an answer word is no negation in German", "Nein, wir nehmen das Angebot an.", "Wir nehmen das Angebot nicht an.", textlang.German},
		{"an added nicht", "Wir nehmen das Angebot an.", "Wir nehmen das Angebot nicht an.", textlang.German},
		{"an added không", "Chúng tôi chấp nhận báo giá.", "Chúng tôi không chấp nhận báo giá.", textlang.Vietnamese},
	} {
		if err := Check(warmerIn(tc.lang, tc.source), Reply{Body: tc.answer}); err == nil {
			t.Errorf("Warmer accepted %s: %q", tc.name, tc.answer)
		}
	}
}

func TestWarmerKeepsASentenceThatKeepsItsNamesAndPolarity(t *testing.T) {
	for _, tc := range []struct {
		name, source, answer string
		lang                 textlang.Lang
	}{
		{"a synonym", "Anna will join the call tomorrow.", "Anna is going to attend the call tomorrow.", textlang.English},
		{"a softened question", "Send Anna the signed offer.", "Could you send Anna the signed offer?", textlang.English},
		{"a possessive keeps its name", "Anna's team will join the call.", "Anna’s team is going to attend the call.", textlang.English},
		{"an answer word kept", "No, we accept the offer.", "No, we do accept the offer.", textlang.English},
		{"a kept negation", "We don't accept the offer.", "Unfortunately we do not accept the offer.", textlang.English},
		{"an imperative before a participle", "Find attached the signed offer.", "Please find attached the signed offer.", textlang.English},
		{"an article before a participle", "The signed offer is attached.", "The signed offer is attached to this mail.", textlang.English},
		{"a German noun opening the sentence", "Rechnungen sind noch offen.", "Die Rechnungen sind noch offen.", textlang.German},
		{"a German noun that changes", "Bitte schick uns das Angebot.", "Bitte schick uns die Offerte zum Angebot.", textlang.German},
		{"a kept German negation", "Wir nehmen das Angebot nicht an.", "Leider nehmen wir das Angebot nicht an.", textlang.German},
		{"a kept Vietnamese negation", "Chúng tôi không chấp nhận báo giá.", "Rất tiếc chúng tôi không chấp nhận báo giá.", textlang.Vietnamese},
		{"a German noun with an ending before a past", "Rechnung folgte gestern.", "Die Rechnung folgte gestern.", textlang.German},
		{"a German pronoun before a past", "Wir meldeten uns gestern.", "Gestern meldeten wir uns.", textlang.German},
		{"a Vietnamese pronoun before a marker", "Anh đã gọi hôm qua.", "Hôm qua anh đã gọi.", textlang.Vietnamese},
		{"a Vietnamese noun also written in lower case", "Hàng đã giao hôm qua.", "Hôm qua chúng tôi đã giao hàng.", textlang.Vietnamese},
		{"an indefinite pronoun before a past", "Someone joined the call.", "Somebody joined the call.", textlang.English},
		{"an indefinite pronoun before an irregular past", "Nobody came to the meeting.", "No one came to the meeting.", textlang.English},
		{"an indefinite pronoun before a helper verb", "Someone will join the call.", "Somebody will join the call.", textlang.English},
		{"a German adverb before a strong past", "Danach kam Anna.", "Anschließend kam Anna.", textlang.German},
		{"a German adverb before a helper verb", "Gestern ist Anna gekommen.", "Anna ist gestern gekommen.", textlang.German},
		{"a possessive indefinite opener", "Someone's car broke down.", "Somebody's car broke down.", textlang.English},
		{"a German article before a helper verb", "Der hat gestern angerufen.", "Der hat uns gestern angerufen.", textlang.German},
		{"an English indefinite opener under a German reader", "Someone will join the call.", "Somebody will join the call.", textlang.German},
		{"a German adverb before bitte", "Jetzt bitte die Rechnung prüfen.", "Nun bitte die Rechnung prüfen.", textlang.German},
		{"a noun opener before a present tense left out", "Budget covers the travel cost.", "It covers the travel cost.", textlang.English},
		{"a noun opener before a present tense kept", "Budget covers the travel cost.", "Budget covers all of the travel cost.", textlang.English},
		{"a list item opens with the word another sentence opens with", "- Call the office.\nCall me tomorrow.", "- Please call the office.\nCould you call me tomorrow?", textlang.English},
	} {
		if err := Check(warmerIn(tc.lang, tc.source), Reply{Body: tc.answer}); err != nil {
			t.Errorf("Warmer refused %s: %v", tc.name, err)
		}
	}
}

func TestAKeptSentenceGainsNoNameAndNoPromise(t *testing.T) {
	for _, tc := range []struct {
		name, source, answer string
		verb                 Verb
		lang                 textlang.Lang
	}{
		{"Warmer adds a name", "Send the signed offer.", "Could you send the signed offer to Mallory?", VerbWarmer, textlang.English},
		{"Warmer adds a promise", "Send the signed offer.", "Could you send the signed offer, and I will call you after?", VerbWarmer, textlang.English},
		{"Warmer adds a contracted promise", "Send the signed offer.", "Could you send the signed offer, and I'll call you after?", VerbWarmer, textlang.English},
		{"More formal adds a promise", "Please send the signed offer.", "Kindly send the signed offer, and I shall call you afterwards.", VerbFormal, textlang.English},
		{"More formal adds a name", "Please send the signed offer.", "Kindly send the signed offer to Mallory.", VerbFormal, textlang.English},
		{"Warmer swaps the subject for an invented name", "She sends the offer today.", "Mallory sends the offer today.", VerbWarmer, textlang.English},
		{"More formal swaps the subject for an invented name", "She sends the offer today.", "Mallory sends the offer today.", VerbFormal, textlang.English},
		{"Add a deadline adds a promise to a kept sentence", "Please send the signed offer.", "Please send the signed offer, and I will call you after. Please reply by 2026-12-04.", VerbDeadline, textlang.English},
		{"a German promise", "Schick mir bitte das Angebot.", "Könntest du mir bitte das Angebot schicken, dann werde ich dich anrufen?", VerbWarmer, textlang.German},
		{"a Vietnamese promise", "Anh gửi báo giá cho tôi nhé.", "Anh gửi báo giá cho tôi nhé, tôi sẽ gọi lại sau.", VerbWarmer, textlang.Vietnamese},
		{"a present statement becomes a promise", "We ship the goods on Friday.", "We shall ship the goods on Friday.", VerbFormal, textlang.English},
		{"a German present becomes a promise", "Wir liefern am Freitag.", "Wir werden am Freitag liefern.", VerbFormal, textlang.German},
		{"a German present becomes a promise with a ge- infinitive", "Wir genehmigen das.", "Wir werden das genehmigen.", VerbFormal, textlang.German},
		{"a German present becomes a promise with a weak ge- infinitive", "Wir gehorchen.", "Wir werden gehorchen.", VerbFormal, textlang.German},
		{"a German present becomes a promise with a strong ge- infinitive", "Wir geraten nicht in Verzug.", "Wir werden nicht in Verzug geraten.", VerbFormal, textlang.German},
		{"a Vietnamese present becomes a promise", "Tôi gọi lại vào thứ Sáu.", "Tôi sẽ gọi lại vào thứ Sáu.", VerbFormal, textlang.Vietnamese},
	} {
		in := emailInput(tc.verb, tc.source)
		in.Language = tc.lang
		if err := Check(in, Reply{Body: tc.answer}); err == nil {
			t.Errorf("%s: accepted %q", tc.name, tc.answer)
		}
	}
}

func TestAKeptSentenceMayRewordAPromiseTheRepMade(t *testing.T) {
	for _, tc := range []struct {
		name, source, answer string
		verb                 Verb
	}{
		{"gonna becomes will", "We're gonna ship it on Friday.", "We will ship it on Friday.", VerbFormal},
		{"a repeated helper", "We will review the offer and reply on Friday.", "We shall review the offer and shall respond on Friday.", VerbFormal},
		{"an ask becomes a will-question", "Send the signed offer.", "Will you send the signed offer?", VerbWarmer},
		{"an ask becomes a will-question with a new word", "Please send the signed offer.", "Will you please send over the signed offer?", VerbWarmer},
		{"a promise kept", "I'll call you on Friday.", "I will call you on Friday.", VerbFormal},
		{"a promise with no content kept", "I will.", "I will.", VerbFormal},
		{"a promise of short words kept", "I will do it.", "I will do it.", VerbPolish},
		{"a promise of a short verb kept shorter", "I will go to Berlin.", "I will go.", VerbPolish},
		{"a promise whose object pronoun changes", "I will call her.", "I will call them.", VerbPolish},
		{"a promise that gains a polite word", "I will call.", "I will please call.", VerbPolish},
		{"a promise that gains its recipient", "I will send it.", "I will send it to you.", VerbPolish},
		{"a promise whose possessive changes", "The choice will be his.", "The choice will be theirs.", VerbPolish},
	} {
		if err := Check(emailInput(tc.verb, tc.source), Reply{Body: tc.answer}); err != nil {
			t.Errorf("%s: refused %q: %v", tc.name, tc.answer, err)
		}
	}
}

func TestAKeptPromiseMayRepeatItsHelperInEveryShippedLanguage(t *testing.T) {
	for _, tc := range []struct {
		name, source, answer string
		lang                 textlang.Lang
	}{
		{"English", "We will review the offer and reply on Friday.", "We shall review the offer and shall respond on Friday.", textlang.English},
		{"German", "Wir werden das Angebot prüfen und antworten.", "Wir werden das Angebot prüfen und werden Ihnen antworten.", textlang.German},
		{"Vietnamese", "Chúng tôi sẽ xem báo giá và trả lời.", "Chúng tôi sẽ xem báo giá và sẽ trả lời.", textlang.Vietnamese},
		{"a German passive", "Wir bearbeiten die Anfragen bis Freitag.", "Die Anfragen werden von uns bis Freitag bearbeitet.", textlang.German},
	} {
		in := emailInput(VerbFormal, tc.source)
		in.Language = tc.lang
		if err := Check(in, Reply{Body: tc.answer}); err != nil {
			t.Errorf("%s: refused %q: %v", tc.name, tc.answer, err)
		}
	}
}

func TestPolishAndShorterAddNoNameAndNoPromise(t *testing.T) {
	germanPolish := func(body string) Input {
		return Input{Envelope: EnvelopeEmail, Verb: VerbPolish, Body: body, Language: textlang.German, Detected: true}
	}
	germanShorter := func(body string) Input {
		in := germanPolish(body)
		in.Verb = VerbShorter
		return in
	}
	note := func(verb Verb, subject, body string) Input {
		return Input{Envelope: EnvelopeNote, Verb: verb, Subject: subject, Body: body, Language: textlang.English, Detected: true}
	}
	for _, tc := range []struct {
		name  string
		in    Input
		reply Reply
	}{
		{"Polish adds a name", emailInput(VerbPolish, "pls send the signed offer."), Reply{Body: "Please send the signed offer to Mallory."}},
		{"Polish adds a name it opens with", emailInput(VerbPolish, "the offer is signed."), Reply{Body: "Mallory has signed the offer."}},
		{"Polish adds a promise", emailInput(VerbPolish, "pls send the signed offer."), Reply{Body: "Please send the signed offer, and I will call you after."}},
		{"Shorter adds a promise", emailInput(VerbShorter, "Please send me the signed offer when you find the time. Thanks a lot for your help with this."), Reply{Body: "Please send the signed offer; I'll call."}},
		{"Polish adds a name that opens a present tense", emailInput(VerbPolish, "please send the offer."), Reply{Body: "Mallory sends the offer."}},
		{"Polish adds a German name", germanPolish("Bitte senden Sie das Angebot."), Reply{Body: "Bitte senden Sie das Angebot an Mallory."}},
		{"Shorter adds a German promise", germanShorter("Bitte senden Sie mir das Angebot, sobald Sie Zeit finden."), Reply{Body: "Bitte senden Sie das Angebot, ich werde anrufen."}},
		{"Polish turns a present into a promise", emailInput(VerbPolish, "we ship the goods friday."), Reply{Body: "We will ship the goods on Friday."}},
		{"Polish swaps a promise that shares only its subject", emailInput(VerbPolish, "She will ship the offer."), Reply{Body: "She will call you."}},
		{"Polish swaps a promise for one whose verb is too short to count", emailInput(VerbPolish, "I will send the offer."), Reply{Body: "I will go."}},
		{"Shorter swaps a promise that shares only its name", emailInput(VerbShorter, "Anna will ship the offer."), Reply{Body: "Anna will call you."}},
		{"Polish changes the day a promise keeps its preposition for", emailInput(VerbPolish, "I will call on Friday."), Reply{Body: "I will call on Monday."}},
		{"Shorter changes the way a promise keeps its preposition for", emailInput(VerbShorter, "I will send it to you by mail."), Reply{Body: "I will send it by fax."}},
		{"Polish changes the day of a German promise", germanPolish("Ich werde am Freitag anrufen."), Reply{Body: "Ich werde am Montag anrufen."}},
		{"Polish swaps a promise that shares only a helper and a preposition", emailInput(VerbPolish, "I will be on leave."), Reply{Body: "I will be on call."}},
		{"Polish swaps a promise that shares a day and a helper", emailInput(VerbPolish, "I will be on leave tomorrow."), Reply{Body: "I will be on call tomorrow."}},
		{"Polish swaps a promise for one of helpers alone", emailInput(VerbPolish, "I will send the offer."), Reply{Body: "I will be there."}},
		{"Polish swaps a German promise that shares a day and a helper", germanPolish("Ich werde morgen im Urlaub sein."), Reply{Body: "Ich werde morgen im Dienst sein."}},
		{"Polish adds a name to a note's subject", note(VerbPolish, "call re offer", "call about the offer."), Reply{Subject: "Call Mallory about the offer", Body: "Call about the offer."}},
	} {
		if err := Check(tc.in, tc.reply); err == nil {
			t.Errorf("%s: accepted %+v", tc.name, tc.reply)
		}
	}
	for _, tc := range []struct {
		name  string
		in    Input
		reply Reply
	}{
		{"a list item opens in capitals", note(VerbPolish, "", "- call anna about the offer\n- send the contract"), Reply{Body: "- Call Anna about the offer\n- Send the contract"}},
		{"a heading opens in capitals", note(VerbPolish, "", "## next steps\ncall anna about the offer."), Reply{Body: "## Next steps\nCall Anna about the offer."}},
		{"I'm inside a sentence", emailInput(VerbPolish, "Thanks, i am at the office."), Reply{Body: "Thanks, I'm at the office."}},
		{"a courtesy word opens with a comma", emailInput(VerbPolish, "thank you for sending the offer."), Reply{Body: "Thanks, I appreciate you sending the offer."}},
		{"gonna becomes going to", emailInput(VerbPolish, "we're gonna ship it friday."), Reply{Body: "We're going to ship it on Friday."}},
		{"a name moves from the body into the subject", note(VerbPolish, "call re offer", "Call Anna about the offer."), Reply{Subject: "Call Anna re offer", Body: "Call Anna about the offer."}},
		{"a German polish adds common nouns", germanPolish("danke für die hilfe. bei fragen melde dich."), Reply{Body: "Vielen Dank für Ihre Hilfe. Bei Fragen melden Sie sich gern."}},
		{"a German polish keeps a name", germanPolish("Bitte senden Sie das Angebot an Anna."), Reply{Body: "Bitte schicken Sie das Angebot an Anna."}},
		{"an English noun opens a present tense", emailInput(VerbPolish, "delivery takes two weeks."), Reply{Body: "Shipping takes two weeks."}},
		{"a kept name and promise", emailInput(VerbShorter, "Anna, I will really send you the offer on Friday, I promise."), Reply{Body: "Anna, I'll send the offer Friday, promise."}},
	} {
		if err := Check(tc.in, tc.reply); err != nil {
			t.Errorf("%s: refused %+v: %v", tc.name, tc.reply, err)
		}
	}
}

func TestAFirstWordThatNamesNobodyIsNoNameWhateverFollowsIt(t *testing.T) {
	for _, tc := range []struct {
		name, sentence, rest, wantName string
		lang                           textlang.Lang
	}{
		{"a German adverb before a helper verb", "Gestern ist Anna gekommen.", "", "anna", textlang.German},
		{"a German article before a helper verb", "Der hat angerufen.", "", "", textlang.German},
		{"an indefinite pronoun with a possessive", "Someone's car broke down.", "", "", textlang.English},
		{"an indefinite pronoun the text capitalizes inside a sentence", "Someone called.", "Ask for Someone at the desk.", "", textlang.English},
		{"an indefinite pronoun before a comma", "Someone, please call the office.", "", "", textlang.English},
	} {
		text := tc.sentence + " " + tc.rest
		names := nameStems(tc.lang, tc.sentence, spellingsOf(text), spellingsOf(text), true)
		if len(names) > 1 || len(names) == 1 && !names[tc.wantName] || len(names) == 0 && tc.wantName != "" {
			t.Errorf("%s: %q names %v, want only %q", tc.name, tc.sentence, names, tc.wantName)
		}
	}
}

// A short note in lower case carries too few function words to place, so the
// reader's language stands in for it. A correct German answer must still pass
// the name check, and an invented name must still fail it.
func TestPolishReadsAnUnplacedGermanNoteInTheLanguageOfItsAnswer(t *testing.T) {
	in := InputFor(Ask{
		Envelope: EnvelopeNote, Verb: VerbPolish, Reader: textlang.English,
		Subject: "telefonat Herr Lindqvist",
		Body:    "hat gesagt budget kommt erst Q1, will aber angebot 2026-118 bis freitag nochmal sehen. rückruf am 20.11. um 14 uhr",
	})
	if in.Detected {
		t.Fatal("the note was placed, so this test no longer covers an unplaced one")
	}
	accepted := Reply{Subject: "Telefonat mit Herrn Lindqvist", Body: "Herr Lindqvist hat mitgeteilt, dass das Budget erst in Q1 zur Verfügung steht. Er möchte das Angebot 2026-118 bis Freitag noch einmal sehen. Rückruf am 20.11. um 14 Uhr."}
	if err := Check(in, accepted); err != nil {
		t.Errorf("a correct German rewrite of a German note was refused: %v", err)
	}
	invented := Reply{Subject: accepted.Subject, Body: "Herr Lindqvist hat mitgeteilt, dass das Budget erst in Q1 kommt. Mallory ruft am 20.11. um 14 Uhr zurück."}
	if err := Check(in, invented); err == nil {
		t.Error("a German rewrite that adds a name was accepted")
	}
}
