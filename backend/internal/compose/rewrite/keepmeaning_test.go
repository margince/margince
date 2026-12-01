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
		{"an English indefinite opener under a German reader", "Someone will join the call.", "Somebody will join the call.", textlang.German},
		{"a German adverb before bitte", "Jetzt bitte die Rechnung prüfen.", "Nun bitte die Rechnung prüfen.", textlang.German},
	} {
		if err := Check(warmerIn(tc.lang, tc.source), Reply{Body: tc.answer}); err != nil {
			t.Errorf("Warmer refused %s: %v", tc.name, err)
		}
	}
}
