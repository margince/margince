// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Every shipped language reads a technical change in ITS OWN words.
//
// The bug this censuses against was real: the summaries were written in one
// language and stored, so every other installation read them in a language it
// never chose. An entry alone is not enough — a set copied from English and
// never translated is the same reader in the same wrong language — so the
// sentence frames are asserted different, not just present. The service names
// are not: a name can legitimately coincide across languages ("Webshop" is
// both the German and the English word), so for names the census asks for
// coverage of the owner's key set instead.

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/techprofile"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// frames flattens one language's sentence frames beside how many value holes
// each must keep: a %s dropped in translation prints a sentence without the
// thing the sentence is about.
func frames(said technicalSummaryCopy) []struct {
	name, frame string
	holes       int
} {
	return []struct {
		name, frame string
		holes       int
	}{
		{"mailMoved", said.mailMoved, 2},
		{"mailSet", said.mailSet, 1},
		{"mailGone", said.mailGone, 1},
		{"serviceGone", said.serviceGone, 1},
		{"serviceNew", said.serviceNew, 1},
		{"hostingMoved", said.hostingMoved, 2},
		{"hostingSet", said.hostingSet, 1},
		{"hostingGone", said.hostingGone, 1},
		{"technologyGone", said.technologyGone, 1},
		{"technologyNew", said.technologyNew, 1},
	}
}

func TestEveryShippedLanguageSummarisesTechnicalChanges(t *testing.T) {
	english, ok := technicalSummaryByLang[textlang.English]
	if !ok {
		t.Fatal("English has no technical summary set, and it is the fallback for everything else")
	}
	for _, lang := range textlang.Shipped {
		t.Run(string(lang), func(t *testing.T) {
			said, ok := technicalSummaryByLang[lang]
			if !ok {
				t.Fatalf("the product ships %s and this table has not learned it", lang)
			}
			for _, field := range frames(said) {
				if field.frame == "" {
					t.Errorf("%s is empty — a blank frame reaches the reader as nothing at all", field.name)
					continue
				}
				if got := strings.Count(field.frame, "%s"); got != field.holes {
					t.Errorf("%s carries %d %%s holes, want %d: %q", field.name, got, field.holes, field.frame)
				}
				if lang != textlang.English && field.frame == englishFrame(english, field.name) {
					t.Errorf("%s is the English frame verbatim; the entry exists and the reader still gets English", field.name)
				}
			}
			for _, key := range techprofile.ServiceKeys() {
				if serviceVocabulary[key].in(lang) == "" {
					t.Errorf("service %q has no %s name — its sentence would carry the record's label in whatever language the record stored", key, lang)
				}
			}
			for _, key := range []string{techprofile.MailSelfHosted, techprofile.MailOther} {
				if mailSentenceVocabulary[key].in(lang) == "" {
					t.Errorf("mail fallback %q has no %s name — the one mail label that is prose rather than a vendor name", key, lang)
				}
				if mailRecordVocabulary[key].in(lang) == "" {
					t.Errorf("mail fallback %q has no %s record label, so the fact row would carry its key", key, lang)
				}
			}
			// The postures are stored on the record, so a missing one is a
			// fact row naming its own key at a reader.
			for _, key := range techprofile.SecurityPostureKeys() {
				if securityVocabulary[key].in(lang) == "" {
					t.Errorf("posture %q has no %s label, so the fact row would carry its key", key, lang)
				}
				if securityEvidenceVocabulary[key].in(lang) == "" {
					t.Errorf("posture %q has no %s evidence, so the row would cite nothing", key, lang)
				}
			}
		})
	}
}

func englishFrame(english technicalSummaryCopy, name string) string {
	for _, field := range frames(english) {
		if field.name == name {
			return field.frame
		}
	}
	return ""
}

// A vendor name must survive untouched: the mail map holds only the two prose
// fallbacks, so a real provider's label passes through as recorded.
func TestVendorNamesAreNeverTranslated(t *testing.T) {
	for _, lang := range textlang.Shipped {
		if got := nameOr(mailSentenceVocabulary, lang, "microsoft365", "Microsoft 365"); got != "Microsoft 365" {
			t.Errorf("%s renames Microsoft 365 to %q", lang, got)
		}
	}
}

// What the lane builds is what a later reading contradicts: the state it left,
// however it was reached, and a "gone" of the state it arrived at.
func TestAChangeContradictsWhatSaidItsOldStateStands(t *testing.T) {
	reading := func(kind contacts.TechnicalChangeKind, value, previous string) contacts.TechnicalChange {
		return contacts.TechnicalChange{
			Field: contacts.FactMailProvider, Kind: kind, ValueKey: strings.ToLower(value), Value: value,
			PreviousKey: strings.ToLower(previous), Previous: previous,
		}
	}
	appeared, moved, gone := contacts.TechnicalAppeared, contacts.TechnicalMoved, contacts.TechnicalGone
	for name, tc := range map[string]struct {
		read contacts.TechnicalChange
		want []contacts.TechnicalChange
	}{
		"an arrival": {reading(appeared, "Google", ""), []contacts.TechnicalChange{reading(gone, "Google", "Google")}},
		"a move": {reading(moved, "Microsoft", "Google"), []contacts.TechnicalChange{
			reading(gone, "Microsoft", "Microsoft"), reading(appeared, "Google", ""), reading(moved, "Google", "Microsoft"),
		}},
		"a removal": {reading(gone, "Google", "Google"), []contacts.TechnicalChange{
			reading(appeared, "Google", ""), reading(moved, "Google", ""),
		}},
		"an unknown kind": {reading("renamed", "Google", "Microsoft"), nil},
	} {
		got := contradictedBy(tc.read)
		if len(got) != len(tc.want) {
			t.Fatalf("%s contradicts %+v, want %+v", name, got, tc.want)
		}
		for i, contradicted := range got {
			// The kind, field and key match a signal with parts, the fingerprint one without.
			if contradicted.Kind != tc.want[i].Kind || contradicted.Field != tc.want[i].Field ||
				contradicted.ValueKey != tc.want[i].ValueKey ||
				technicalFingerprint(contradicted) != technicalFingerprint(tc.want[i]) {
				t.Errorf("%s contradicts %+v, want %+v", name, contradicted, tc.want[i])
			}
			if contradicted.Kind == tc.read.Kind && contradicted.ValueKey == tc.read.ValueKey {
				t.Errorf("%s contradicts itself: %+v", name, contradicted)
			}
		}
	}
}

// A stored change leaves out an empty key, so a stated empty one matches none.
func TestAnEmptyKeyIsStatedRatherThanLeftOut(t *testing.T) {
	finding, err := technicalFinding(contacts.TechnicalChange{Field: contacts.FactMailProvider, Kind: contacts.TechnicalMoved}, new(""))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(finding.SummaryParams), `{"field":"mail_provider","kind":"moved","value_key":"","previous_key":""}`; got != want {
		t.Errorf("the finding is matched on %s, want %s", got, want)
	}
}
