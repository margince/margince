// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package specifics

import (
	"slices"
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
		want string
	}{
		{"call me tomorrow", textlang.English, "day:tomorrow"},
		{"see you next week", textlang.English, "day:next week"},
		{"Wir sprechen kommende Woche", textlang.German, "day:kommende woche"},
		{"bis zur nächsten Woche", textlang.German, "day:nachsten woche"},
		{"Hẹn tuần sau", textlang.Vietnamese, "day:tuan sau"},
		{"Hen tuan sau", textlang.Vietnamese, "day:tuan sau"},
		{"at noon", textlang.English, "time:noon"},
		{"see https://example.com/a for it", textlang.English, "url:https://example.com/a"},
		{"write to Lars@Example.com now", textlang.English, "email:lars@example.com"},
		{"a couple of days", textlang.English, "qty:couple"},
		{"costs 5 euros", textlang.English, "cur:EUR"},
	} {
		if !slices.Contains(keysOf(tc.text, tc.lang), tc.want) {
			t.Errorf("%q does not state %s: %v", tc.text, tc.want, keysOf(tc.text, tc.lang))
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
