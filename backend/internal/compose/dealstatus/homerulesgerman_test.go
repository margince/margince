// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
)

// A seller who reads German or Vietnamese sees no English in a row sentence
// the fixed rules write, and the German speaks to the seller as du.
func TestEveryHomeRuleSentenceIsWrittenInEveryShippedLanguage(t *testing.T) {
	t.Parallel()
	formal := regexp.MustCompile(`\b(Sie|Ihr|Ihre|Ihren|Ihrem|Ihnen)\b`)
	rules := reflect.ValueOf(homeWords)
	for i := range rules.NumField() {
		name := rules.Type().Field(i).Name
		phrase, ok := reflect.TypeAssert[langcopy.Phrase](rules.Field(i))
		if !ok {
			t.Fatalf("%s is not a phrase", name)
		}
		if phrase.De == "" || phrase.Vi == "" {
			t.Errorf("%s: no German or no Vietnamese sentence", name)
		}
		if phrase.De == phrase.En || phrase.Vi == phrase.En {
			t.Errorf("%s: the German or the Vietnamese sentence is the English one", name)
		}
		if formal.MatchString(phrase.De) {
			t.Errorf("%s: %q addresses the seller as Sie, German copy says du", name, phrase.De)
		}
	}
}

// The advice a seller reads on a deal (statusWords, managerWords) speaks to the
// seller as du. A capital Sie or an Ihr form anywhere in these tables is the
// formal address; no sentence in them uses Sie to mean "they", so none is
// allowed. A sentence that does must name itself in theySentences.
func TestDealAdviceGermanSpeaksToTheSellerAsDu(t *testing.T) {
	t.Parallel()
	formal := regexp.MustCompile(`\b(Sie|Ihr|Ihre|Ihren|Ihrem|Ihrer|Ihres|Ihnen)\b`)
	theySentences := map[string]bool{}
	for _, table := range []any{statusWords, managerWords} {
		rules := reflect.ValueOf(table)
		for i := range rules.NumField() {
			name := rules.Type().Field(i).Name
			phrase, ok := reflect.TypeAssert[langcopy.Phrase](rules.Field(i))
			if !ok {
				t.Fatalf("%s is not a phrase", name)
			}
			if phrase.De == "" {
				t.Errorf("%s: no German sentence", name)
			}
			if formal.MatchString(phrase.De) && !theySentences[name] {
				t.Errorf("%s: %q addresses the seller as Sie, German copy says du", name, phrase.De)
			}
		}
	}
}

// Every sentence Home can write from the fixed rules is German for a German
// seller. The matrix is every state, every source kind, a due day that is
// ahead, past and absent, and the withheld form, so a new kind that falls back
// to English fails here.
func TestEveryHomeRuleSentenceReadsGermanForEveryStateAndSource(t *testing.T) {
	t.Parallel()
	loc := time.UTC
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, loc)
	ahead, past := now.AddDate(0, 0, 3), now.AddDate(0, 0, -3)
	states := []State{StateActNow, StateSuggested, StateReview, StateScheduled, StateWaiting}
	sources := []SourceKind{SourceRequest, SourceTask, SourceMeeting, SourceFollowUp, SourceReadiness, SourceReview, SourceExchange, SourceNone}
	seen := map[string]bool{}
	for _, withheld := range []bool{false, true} {
		for _, state := range states {
			for _, kind := range sources {
				for _, due := range []*time.Time{nil, &ahead, &past} {
					shown := Shown{State: state, DueAt: due, Source: Source{Kind: kind}}
					german := HomeSentence("de", now, loc, shown, 2, withheld)
					english := HomeSentence("en", now, loc, shown, 2, withheld)
					if german == "" || german == english {
						t.Errorf("%s/%s/withheld=%v: German %q, English %q", state, kind, withheld, german, english)
					}
					if words := langcopytest.EnglishWordsIn(german); len(words) > 0 {
						t.Errorf("%s/%s/withheld=%v: %q holds the English %v", state, kind, withheld, german, words)
					}
					seen[german] = true
				}
			}
		}
	}
	if len(seen) < 10 {
		t.Errorf("the matrix reached %d German sentences, the rules write more", len(seen))
	}
}

func TestEveryDealAdvicePhraseHoldsNoEnglishWord(t *testing.T) {
	t.Parallel()
	for _, table := range []any{statusWords, managerWords, homeWords} {
		rules := reflect.ValueOf(table)
		for i := range rules.NumField() {
			phrase, ok := reflect.TypeAssert[langcopy.Phrase](rules.Field(i))
			if !ok {
				t.Fatalf("%s is not a phrase", rules.Type().Field(i).Name)
			}
			if words := langcopytest.EnglishWordsIn(phrase.De); len(words) > 0 {
				t.Errorf("%s: %q holds the English %v", rules.Type().Field(i).Name, phrase.De, words)
			}
		}
	}
}
