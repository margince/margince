// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package rewrite

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

var everyRewordingVerb = []Verb{VerbWarmer, VerbFormal, VerbPolish, VerbShorter}

func inLanguage(verb Verb, lang textlang.Lang, body string) Input {
	in := emailInput(verb, body)
	in.Language = lang
	return in
}

func TestARewriteKeepsAMustOnATermOrAFigure(t *testing.T) {
	for _, tc := range []struct {
		name, source, answer string
		lang                 textlang.Lang
	}{
		{"must becomes should", "The seats must stay at 40.", "The seats should stay at 40.", textlang.English},
		{"must is dropped", "The seats must stay at 40.", "The seats stay at 40.", textlang.English},
		{"has to becomes can", "Payment has to arrive within 30 days.", "Payment can arrive within 30 days.", textlang.English},
		{"must not becomes should not", "The price must not change before March.", "The price should not change before March.", textlang.English},
		{"a must to the reader becomes a permission", "You must pay within 30 days.", "You may pay within 30 days.", textlang.English},
		{"müssen becomes sollten", "Die Plätze müssen bei 40 bleiben.", "Die Plätze sollten bei 40 bleiben.", textlang.German},
		{"a German must to the reader becomes a permission", "Sie müssen innerhalb von 30 Tagen zahlen.", "Sie können innerhalb von 30 Tagen zahlen.", textlang.German},
		{"phải becomes nên", "Số ghế phải giữ ở mức 40.", "Số ghế nên giữ ở mức 40.", textlang.Vietnamese},
		{"a Vietnamese must to the reader becomes a permission", "Anh phải thanh toán trong 30 ngày.", "Anh có thể thanh toán trong 30 ngày.", textlang.Vietnamese},
	} {
		for _, verb := range everyRewordingVerb {
			if err := Check(inLanguage(verb, tc.lang, tc.source), Reply{Body: tc.answer}); err == nil {
				t.Errorf("%s: %s accepted %q", tc.name, verb, tc.answer)
			}
		}
	}
}

func TestARewriteMaySoftenAMustAddressedToTheReader(t *testing.T) {
	for _, tc := range []struct {
		name, source, answer string
		verb                 Verb
		lang                 textlang.Lang
	}{
		{"a question", "You must sign the offer.", "Could you sign the offer?", VerbWarmer, textlang.English},
		{"a polite ask", "You must sign the offer.", "Kindly sign the offer.", VerbFormal, textlang.English},
		{"a joined question", "You must sign the offer and return it.", "Could you sign the offer and return it?", VerbWarmer, textlang.English},
		{"a joined German question", "Du musst das Angebot unterschreiben und zurückschicken.", "Könntest du das Angebot unterschreiben und zurückschicken?", VerbWarmer, textlang.German},
		{"a term to the reader as a question", "You must pay within 30 days.", "Could you pay within 30 days?", VerbWarmer, textlang.English},
		{"a must kept in other words", "The seats must stay at 40.", "The seats have to stay at 40.", VerbFormal, textlang.English},
		{"a guess is no must", "You must have seen the offer.", "You have probably seen the offer.", VerbWarmer, textlang.English},
		{"a German question", "Sie müssen das Angebot unterschreiben.", "Könnten Sie das Angebot bitte unterschreiben?", VerbWarmer, textlang.German},
		{"a German must kept in other words", "Die Plätze müssen bei 40 bleiben.", "Die Plätze müssen unbedingt bei 40 bleiben.", VerbFormal, textlang.German},
		{"a Vietnamese polite ask", "Anh phải ký báo giá.", "Anh vui lòng ký báo giá nhé.", VerbWarmer, textlang.Vietnamese},
		{"a Vietnamese must kept", "Số ghế phải giữ ở mức 40.", "Số ghế bắt buộc phải giữ ở mức 40.", VerbFormal, textlang.Vietnamese},
	} {
		if err := Check(inLanguage(tc.verb, tc.lang, tc.source), Reply{Body: tc.answer}); err != nil {
			t.Errorf("%s: refused %q: %v", tc.name, tc.answer, err)
		}
	}
}

func TestARewriteKeepsEveryPromiseTheRepMade(t *testing.T) {
	for _, tc := range []struct {
		name, source, answer string
		lang                 textlang.Lang
	}{
		{"will is dropped", "I will send the offer on Friday.", "I send the offer on Friday.", textlang.English},
		{"'ll is dropped", "We'll ship the goods on Friday.", "We ship the goods on Friday.", textlang.English},
		{"a promise becomes a hope", "I promise to send the offer on Friday.", "I hope to send the offer on Friday.", textlang.English},
		{"werde is dropped", "Ich werde das Angebot am Freitag schicken.", "Ich schicke das Angebot am Freitag.", textlang.German},
		{"sẽ is dropped", "Tôi sẽ gửi báo giá vào thứ Sáu.", "Tôi gửi báo giá vào thứ Sáu.", textlang.Vietnamese},
	} {
		for _, verb := range everyRewordingVerb {
			if err := Check(inLanguage(verb, tc.lang, tc.source), Reply{Body: tc.answer}); err == nil {
				t.Errorf("%s: %s accepted %q", tc.name, verb, tc.answer)
			}
		}
	}
	shorter := emailInput(VerbShorter, "Thanks for the call today. I will send the revised offer on Friday.")
	if err := Check(shorter, Reply{Body: "Thanks for the call today."}); err == nil {
		t.Error("Shorter accepted an answer that cuts the promise sentence")
	}
	for _, tc := range []struct {
		name, source, answer string
		verb                 Verb
	}{
		{"two promises joined", "I will send the revised offer. I will call you on Friday.", "I'll send the revised offer and call you on Friday.", VerbShorter},
		{"one promise split", "I will send the offer and call the supplier.", "I will send the offer. I will call the supplier.", VerbPolish},
		{"a plan reworded as a plan", "We intend to send the revised offer.", "We plan to send the revised offer.", VerbPolish},
		{"a plan made firm", "We're gonna ship it on Friday.", "We will ship it on Friday.", VerbFormal},
	} {
		if err := Check(emailInput(tc.verb, tc.source), Reply{Body: tc.answer}); err != nil {
			t.Errorf("%s: refused %q: %v", tc.name, tc.answer, err)
		}
	}
}

// Each promise or must is read against one sentence of the other side. Two
// promises cannot trade their days, and a weakened must cannot borrow the
// modal of another.
func TestARewriteKeepsEachCommitmentWithItsOwnTerms(t *testing.T) {
	for _, tc := range []struct {
		name, source, answer string
		lang                 textlang.Lang
	}{
		{"two promises trade their days", "I will call on Monday. I will ship on Friday.", "I will call on Friday. I will ship on Monday.", textlang.English},
		{"two German promises trade their days", "Ich werde am Montag anrufen. Ich werde am Freitag liefern.", "Ich werde am Freitag anrufen. Ich werde am Montag liefern.", textlang.German},
		{"a joined must weakens the second term", "The seats must stay at 40. Payment must arrive within 30 days.", "The seats must stay at 40, and payment should arrive within 30 days.", textlang.English},
		{"a joined German must weakens the second term", "Die Plätze müssen bei 40 bleiben. Die Zahlung muss in 30 Tagen eingehen.", "Die Plätze müssen bei 40 bleiben, und die Zahlung sollte in 30 Tagen eingehen.", textlang.German},
	} {
		for _, verb := range []Verb{VerbPolish, VerbShorter} {
			if err := Check(inLanguage(verb, tc.lang, tc.source), Reply{Body: tc.answer}); err == nil {
				t.Errorf("%s: %s accepted %q", tc.name, verb, tc.answer)
			}
		}
	}
	for _, tc := range []struct {
		name, source, answer string
		verb                 Verb
		lang                 textlang.Lang
	}{
		{"two musts joined, both kept", "The seats must stay at 40. Payment must arrive within 30 days.", "The seats must stay at 40, and payment must arrive within 30 days.", VerbPolish, textlang.English},
		{"two German musts joined, both kept", "Die Plätze müssen bei 40 bleiben. Die Zahlung muss in 30 Tagen eingehen.", "Die Plätze müssen bei 40 bleiben, und die Zahlung muss in 30 Tagen eingehen.", VerbPolish, textlang.German},
		{"two objects reordered in one promise", "I will send the offer and the contract.", "I will send the contract and the offer.", VerbPolish, textlang.English},
		{"a lifted obligation reworded", "You are not obliged to sign.", "You do not have to sign.", VerbWarmer, textlang.English},
		{"a lifted German obligation reworded", "Du bist nicht verpflichtet, das Angebot zu unterschreiben.", "Du musst das Angebot nicht unterschreiben.", VerbWarmer, textlang.German},
	} {
		if err := Check(inLanguage(tc.verb, tc.lang, tc.source), Reply{Body: tc.answer}); err != nil {
			t.Errorf("%s: refused %q: %v", tc.name, tc.answer, err)
		}
	}
}

// A clause that lifts or negates does not take the must of the clause before
// it, on either side.
func TestALiftedClauseAfterAMustBindsNobody(t *testing.T) {
	for _, tc := range []struct {
		name, source, answer string
		lang                 textlang.Lang
	}{
		{"a joined must lifts the second term", "The seats must stay at 40. Payment must arrive early.", "The seats must stay at 40, and payment need not arrive early.", textlang.English},
		{"a joined German must lifts the second term", "Die Plätze müssen bei 40 bleiben. Die Zahlung muss früh eingehen.", "Die Plätze müssen bei 40 bleiben, und die Zahlung muss nicht früh eingehen.", textlang.German},
		{"a polite ask lifts its second clause", "You must sign the offer and return it.", "Could you sign the offer, but you don't have to return it?", textlang.English},
		{"a German polite ask lifts its second clause", "Du musst das Angebot unterschreiben und zurückschicken.", "Könntest du das Angebot unterschreiben, aber du musst es nicht zurückschicken?", textlang.German},
		{"a joined Vietnamese must lifts the second term", "Số ghế phải giữ ở mức 40. Thanh toán phải đến sớm.", "Số ghế phải giữ ở mức 40, và thanh toán không cần đến sớm.", textlang.Vietnamese},
	} {
		for _, verb := range []Verb{VerbPolish, VerbShorter} {
			if err := Check(inLanguage(verb, tc.lang, tc.source), Reply{Body: tc.answer}); err == nil {
				t.Errorf("%s: %s accepted %q", tc.name, verb, tc.answer)
			}
		}
	}
	for _, tc := range []struct {
		name, source, answer string
		lang                 textlang.Lang
	}{
		{"a lifted clause split off", "The seats must stay at 40, and payment need not arrive early.", "The seats must stay at 40. Payment need not arrive early.", textlang.English},
		{"a lifted German clause split off", "Die Plätze müssen bei 40 bleiben, und die Zahlung muss nicht früh eingehen.", "Die Plätze müssen bei 40 bleiben. Die Zahlung muss nicht früh eingehen.", textlang.German},
		{"a lifted Vietnamese clause split off", "Số ghế phải giữ ở mức 40, và thanh toán không cần đến sớm.", "Số ghế phải giữ ở mức 40. Thanh toán không cần đến sớm.", textlang.Vietnamese},
		{"a deadline modifier keeps the joined must", "You must sign the offer. You must return it no later than Friday.", "You must sign the offer and return it no later than Friday.", textlang.English},
		{"a German deadline modifier keeps the joined must", "Du musst das Angebot unterschreiben. Du musst es ohne Verzögerung zurückschicken.", "Du musst das Angebot unterschreiben und es ohne Verzögerung zurückschicken.", textlang.German},
		{"two musts joined by and", "The seats must stay at 40 and payment must arrive within 30 days.", "The seats must stay at 40. Payment must arrive within 30 days.", textlang.English},
	} {
		if err := Check(inLanguage(VerbPolish, tc.lang, tc.source), Reply{Body: tc.answer}); err != nil {
			t.Errorf("%s: refused %q: %v", tc.name, tc.answer, err)
		}
	}
}

// A "nicht" after a comma negates its own clause and leaves the must before it.
func TestAGermanNichtAfterACommaKeepsTheMustBeforeIt(t *testing.T) {
	source := "Du musst es ausfüllen, nicht nur ansehen."
	if err := Check(inLanguage(VerbPolish, textlang.German, source), Reply{Body: "Du solltest es ausfüllen, nicht nur ansehen."}); err == nil {
		t.Error("a must weakened to sollte was accepted")
	}
	if err := Check(inLanguage(VerbPolish, textlang.German, source), Reply{Body: "Du musst es ausfüllen und nicht nur ansehen."}); err != nil {
		t.Errorf("a kept must was refused: %v", err)
	}
}

// A polite ask holds the clauses it joins only until one names a weaker modal.
func TestAPoliteAskEndsAtAWeakerModal(t *testing.T) {
	source := "You must sign the offer and return it."
	if err := Check(inLanguage(VerbWarmer, textlang.English, source), Reply{Body: "Could you sign the offer, and you may return it?"}); err == nil {
		t.Error("a second must weakened to may inside a polite ask was accepted")
	}
	if err := Check(inLanguage(VerbWarmer, textlang.English, source), Reply{Body: "Could you sign the offer and return it?"}); err != nil {
		t.Errorf("a polite ask that keeps both clauses was refused: %v", err)
	}
}

// A polite ask opened by "Please," or asked twice keeps every clause it joins.
func TestAPoliteAskKeepsItsClausesAfterPleaseOrAskedTwice(t *testing.T) {
	for _, tc := range []struct {
		answer string
		lang   textlang.Lang
		source string
	}{
		{"Please, could you sign the offer and return it?", textlang.English, "You must sign the offer and return it."},
		{"Could you sign the offer, and could you return it?", textlang.English, "You must sign the offer and return it."},
		{"Bitte, könntest du das Angebot unterschreiben und zurückschicken?", textlang.German, "Du musst das Angebot unterschreiben und zurückschicken."},
	} {
		if err := Check(inLanguage(VerbWarmer, tc.lang, tc.source), Reply{Body: tc.answer}); err != nil {
			t.Errorf("refused %q: %v", tc.answer, err)
		}
	}
}

// Only the ask's own modal carries it on. A second weaker modal in the same
// clause, or a German "sie" (they), ends it.
func TestAPoliteAskEndsAtAWeakerModalBesideItsOwn(t *testing.T) {
	for _, tc := range []struct {
		answer string
		lang   textlang.Lang
		source string
	}{
		{"Could you sign the offer or you may return it?", textlang.English, "You must sign the offer and return it."},
		{"Könntest du das Angebot unterschreiben, und können sie es zurückschicken?", textlang.German, "Du musst das Angebot unterschreiben und zurückschicken."},
	} {
		if err := Check(inLanguage(VerbWarmer, tc.lang, tc.source), Reply{Body: tc.answer}); err == nil {
			t.Errorf("accepted %q", tc.answer)
		}
	}
}

// A weaker modal inside a relative clause is not the reader's, so the ask holds.
// One that weakens the reader's own action still ends it.
func TestAPoliteAskHoldsPastAModalInARelativeClause(t *testing.T) {
	source := "You must sign the offer that I can send today."
	if err := Check(inLanguage(VerbWarmer, textlang.English, source), Reply{Body: "Could you sign the offer that I can send today?"}); err != nil {
		t.Errorf("a polite ask with a relative clause was refused: %v", err)
	}
	source = "You must sign the offer and return it."
	for _, answer := range []string{"Could you sign the offer so that you may return it?", "Could you sign the offer or you may return it?"} {
		if err := Check(inLanguage(VerbWarmer, textlang.English, source), Reply{Body: answer}); err == nil {
			t.Errorf("accepted %q", answer)
		}
	}
}
