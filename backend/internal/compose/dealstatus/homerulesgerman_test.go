// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"reflect"
	"regexp"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

// A seller who reads German or Vietnamese sees no English in a row sentence
// the fixed rules write, and the German speaks to the seller as du.
func TestEveryHomeRuleSentenceIsWrittenInEveryShippedLanguage(t *testing.T) {
	t.Parallel()
	formal := regexp.MustCompile(`\b(Sie|Ihr|Ihre|Ihren|Ihrem|Ihnen)\b`)
	rules := reflect.ValueOf(homeWords)
	for i := range rules.NumField() {
		name := rules.Type().Field(i).Name
		phrase, ok := rules.Field(i).Interface().(langcopy.Phrase)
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
