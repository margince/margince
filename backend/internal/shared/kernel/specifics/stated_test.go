// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package specifics

import (
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func keysOf(text string, lang textlang.Lang) []string {
	var keys []string
	for _, fact := range Stated(text, lang) {
		keys = append(keys, fact.Keys...)
	}
	slices.Sort(keys)
	return keys
}

func TestStatedReadsASpelledCountAsTheNumberItNames(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		lang       textlang.Lang
		want       []string
	}{
		{"digits and words are one fact", "eleven days or 11 days", textlang.English, []string{"num:11", "num:11"}},
		{"a hyphenated English count", "twenty-one offers", textlang.English, []string{"num:21"}},
		{"two counts side by side stay two", "two three", textlang.English, []string{"num:2", "num:3"}},
		{"a hundred and a unit", "one hundred and five seats", textlang.English, []string{"num:105"}},
		{"two counts joined by and stay two", "ten and twenty seats", textlang.English, []string{"num:10", "num:20"}},
		{"a hundred and tens", "one hundred twenty seats", textlang.English, []string{"num:120"}},
		{"two German tens stay two", "zwanzig und dreißig Sitze", textlang.German, []string{"num:20", "num:30"}},
		{"one before a noun", "send one invoice", textlang.English, []string{"num:1"}},
		{"one as a pronoun", "the one we sent", textlang.English, nil},
		{"a German compound", "einundzwanzig Angebote", textlang.German, []string{"num:21"}},
		{"a German hundred", "zweihundertdreiundvierzig Sitze", textlang.German, []string{"num:243"}},
		{"ein paar is a vague amount", "ein paar Tage", textlang.German, []string{"qty:paar"}},
		{"a Vietnamese count of several words", "mười một hóa đơn", textlang.Vietnamese, []string{"num:11"}},
		{"a Vietnamese tens count", "hai mươi lăm hóa đơn", textlang.Vietnamese, []string{"num:25"}},
		{"unaccented Vietnamese", "muoi mot hoa don", textlang.Vietnamese, []string{"num:11"}},
		{"a Vietnamese year is no count", "năm nay", textlang.Vietnamese, []string{"day:nam nay"}},
		{"a Vietnamese six with its marks", "sáu ngày", textlang.Vietnamese, []string{"num:6"}},
		{"after is no count", "sau khi gửi", textlang.Vietnamese, nil},
	} {
		if got := keysOf(tc.text, tc.lang); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q read as %v, want %v", tc.name, tc.text, got, tc.want)
		}
	}
}

func TestStatedReadsDaysTimesLinksAndAddresses(t *testing.T) {
	for _, tc := range []struct {
		text string
		lang textlang.Lang
		want []string
	}{
		{"call me tomorrow", textlang.English, []string{"day:tomorrow"}},
		{"see you next week", textlang.English, []string{"day:next week"}},
		{"Wir sprechen kommende Woche", textlang.German, []string{"day:kommende woche"}},
		{"bis zur nächsten Woche", textlang.German, []string{"day:nachsten woche"}},
		{"Hẹn tuần sau", textlang.Vietnamese, []string{"day:tuan sau"}},
		{"Hen tuan sau", textlang.Vietnamese, []string{"day:tuan sau"}},
		{"at noon", textlang.English, []string{"time:noon"}},
		{"see https://example.com/a for it", textlang.English, []string{"url:https://example.com/a"}},
		{"see https://example.com/Offer-A for it", textlang.English, []string{"url:https://example.com/Offer-A"}},
		{"write to Lars@Example.com now", textlang.English, []string{"email:lars@example.com"}},
		{"a couple of days", textlang.English, []string{"qty:couple"}},
		{"costs 5 euros", textlang.English, []string{"cur:EUR", "num:5"}},
		{"costs 500.000 đồng", textlang.Vietnamese, []string{"cur:VND", "num:500", "num:500000"}},
		{"Em gửi cho 3 đồng nghiệp.", textlang.Vietnamese, []string{"num:3"}},
		{"Em gửi cho 3 đồng\u00a0nghiệp.", textlang.Vietnamese, []string{"num:3"}},
		{"Em gửi cho 3 đồng\tnghiệp.", textlang.Vietnamese, []string{"num:3"}},
		{"we meet in May", textlang.English, []string{"date:05"}},
		{"by May 3 or I may call", textlang.English, []string{"date:05-03"}},
		{"I may visit in Jan.", textlang.English, []string{"date:01"}},
		{"Jan may come in May", textlang.English, []string{"date:05"}},
		{"We meet every May.", textlang.English, []string{"date:05"}},
		{"Wir treffen uns im Jan.", textlang.German, []string{"date:01"}},
		{"Please answer by Jan. 3", textlang.English, []string{"date:01-03"}},
		{"Signed on Sept. 3, 2026", textlang.English, []string{"date:2026-09-03"}},
		{"We met in June. 3 of them signed.", textlang.English, []string{"date:06", "num:3"}},
	} {
		if got := keysOf(tc.text, tc.lang); !slices.Equal(got, tc.want) {
			t.Errorf("%q states %v, want %v", tc.text, got, tc.want)
		}
	}
}

func TestStatedStatesNothingForGreetingsAndWordsThatLookLikeFacts(t *testing.T) {
	for _, tc := range []struct {
		text string
		lang textlang.Lang
	}{
		{"Guten Morgen Anna", textlang.German},
		{"Guten Morgen.", textlang.German},
		{"I hope your week is going well", textlang.English},
		{"We love working in Europe", textlang.English},
		{"I may call you", textlang.English},
		{"This may take a while", textlang.English},
		{"Chào bà Lan, em làm tạm ở trạm.", textlang.Vietnamese},
		{"Em đồng ý gửi hợp đồng.", textlang.Vietnamese},
	} {
		if got := keysOf(tc.text, tc.lang); got != nil {
			t.Errorf("%q states %v, want nothing", tc.text, got)
		}
	}
}

func TestStatedMarksTheGermanArticleAsWeak(t *testing.T) {
	facts := Stated("ein Angebot", textlang.German)
	if len(facts) != 1 || !facts[0].Weak {
		t.Errorf("an article ein is %v, want one weak count", facts)
	}
	if facts := Stated("einundzwanzig Angebote", textlang.German); len(facts) != 1 || facts[0].Weak {
		t.Errorf("a compound is %v, want one strong count", facts)
	}
}

func TestTheVietnameseNumberWordsWithAndWithoutMarksAreOneList(t *testing.T) {
	spelled := map[string]bool{}
	for marked, at := range vietnameseMarked {
		folded := Fold(marked)
		if unmarked, ok := vietnameseAtoms[folded]; !ok || unmarked != at {
			t.Errorf("%q folds to %q, which the unmarked list reads as %v, want %v", marked, folded, unmarked, at)
		}
		spelled[folded] = true
	}
	for unmarked := range vietnameseAtoms {
		if !spelled[unmarked] {
			t.Errorf("%q has no spelling with its marks in vietnameseMarked", unmarked)
		}
	}
}

func TestNegationsCountsTheWordsThatTurnAStatementAround(t *testing.T) {
	for _, tc := range []struct {
		text string
		lang textlang.Lang
		want int
	}{
		{"We don't accept it, and we won’t.", textlang.English, 2},
		{"Nobody has anything. Neither of us.", textlang.English, 2},
		{"We accept the offer.", textlang.English, 0},
		{"Wir nehmen das nicht an, ohne keinen Grund.", textlang.German, 3},
		{"Chúng tôi không biết, chưa gửi. Đừng gọi.", textlang.Vietnamese, 3},
		{"khong chua chang", textlang.Vietnamese, 3},
		{"Chúng tôi kho\u0302ng biết. Đu\u031b\u0300ng gọi. Đ\u01b0\u0300ng nói.", textlang.Vietnamese, 3},
		{"Gửi cho tôi", textlang.Vietnamese, 0},
		{"nicht", textlang.Unknown, 1},
		{"No, we accept it.", textlang.English, 0},
		{"Nein, wir nehmen an. Không, tôi đồng ý.", textlang.Unknown, 0},
		{"No, we do not accept it.", textlang.English, 1},
		{"I cannot say we met.", textlang.English, 1},
	} {
		if got := Negations(tc.text, tc.lang); got != tc.want {
			t.Errorf("Negations(%q, %q) = %d, want %d", tc.text, tc.lang, got, tc.want)
		}
	}
}

func TestLinksInReadsUppercaseSchemesAndBareHostsWithAPath(t *testing.T) {
	t.Parallel()
	got := LinksIn("See HTTPS://A.example.test/x, then calendar.example.com/anna/30min. Acme.com is a name.")
	want := []string{"HTTPS://A.example.test/x", "calendar.example.com/anna/30min"}
	if !slices.Equal(got, want) {
		t.Fatalf("LinksIn = %v, want %v", got, want)
	}
}

func TestLinksInKeepsAPortAndABalancedParenthesis(t *testing.T) {
	t.Parallel()
	got := LinksIn("Book at calendar.example.test:8443/anna or https://example.test/a(b)c (see https://example.test/d).")
	want := []string{"calendar.example.test:8443/anna", "https://example.test/a(b)c", "https://example.test/d"}
	if !slices.Equal(got, want) {
		t.Fatalf("LinksIn = %v, want %v", got, want)
	}
}

func TestAddressesInListsEveryAddressInsideARunAndLinksInOnlyTheRun(t *testing.T) {
	t.Parallel()
	text := `See https://trusted.test/b#"https://other.test/x today.`
	if got := AddressesIn(text); !slices.Contains(got, "https://other.test/x") {
		t.Errorf("AddressesIn = %v, missing the inner address", got)
	}
	if got := LinksIn(text); slices.Contains(got, "https://other.test/x") {
		t.Errorf("LinksIn = %v lists the inner address on its own", got)
	}
}

func TestLinkSpansReadsARunOnceWhateverItsMatches(t *testing.T) {
	t.Parallel()
	for _, text := range []string{strings.Repeat("x.io/a)", 5000), strings.Repeat(`https://trusted.test/b"`, 3800)} {
		spans, read := runSpans(text)
		if len(spans) != 1 {
			t.Fatalf("got %d spans for one run, want 1", len(spans))
		}
		if read > 4*len(text) {
			t.Errorf("read %d bytes of a %d-byte run; each run is read a fixed number of times", read, len(text))
		}
	}
}

// A German number is one token. A long one that fails only at its last letter
// is read in linear time: trying every split of it would not finish.
func TestALongNearNumberWordIsReadOnce(t *testing.T) {
	token := strings.Repeat("vierzehn", 4000) + "x"
	if got := Stated(token, textlang.German); len(got) != 0 {
		t.Errorf("Stated read %d facts in a word that is no number", len(got))
	}
}

func TestAGermanCompoundNumberKeepsItsValue(t *testing.T) {
	for text, want := range map[string]string{
		"vierzehn":                    "num:14",
		"einundzwanzig":               "num:21",
		"dreihundertsiebenundvierzig": "num:347",
		"zweitausendsechzehn":         "num:2016",
	} {
		got := Stated(text, textlang.German)
		if len(got) != 1 || got[0].Keys[0] != want {
			t.Errorf("Stated(%q) = %+v, want %s", text, got, want)
		}
	}
}

// Every "may" is judged by the words beside it. Judging each by the whole text
// before it would not finish here.
func TestALongRunOfMonthWordsIsReadOnce(t *testing.T) {
	text := strings.Repeat("may ", 1<<18)
	if got := maskBareMonths(text); strings.TrimSpace(got) != "" {
		t.Error("a may beside no day was read as a month")
	}
}

func TestAMonthKeepsItsContextAcrossALongGap(t *testing.T) {
	gap := strings.Repeat(" ", 64)
	for text, isMonth := range map[string]bool{
		"in" + gap + "May":                         true,
		"3." + gap + "May":                         true,
		"May" + gap + "3":                          true,
		"within" + gap + "May":                     false,
		"within" + strings.Repeat(" ", 30) + "May": false,
	} {
		if kept := maskBareMonths(text) == text; kept != isMonth {
			t.Errorf("maskBareMonths(%q) kept the month: %v, want %v", text, kept, isMonth)
		}
	}
}
