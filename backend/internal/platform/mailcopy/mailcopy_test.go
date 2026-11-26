// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailcopy

// The catalog's own two decisions: which language a message is written in, and
// what happens to one this build has no copy for.
//
// The CONTENT is held elsewhere — TestEveryMailLabelMatchesTheScreenThatShowsIt
// compares the weekly labels against the panel's, which is the only thing that
// can say whether a translation is the right one. What is here is the lookup.

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
)

func TestALanguageThisBuildCarriesIsWrittenInIt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		language string
		subject  string
	}{
		{language: "en", subject: "Reset your Margince password"},
		{language: "de", subject: "Margince-Passwort zurücksetzen"},
		{language: "vi", subject: "Đặt lại mật khẩu Margince"},
	} {
		t.Run(c.language, func(t *testing.T) {
			t.Parallel()
			if got := For(c.language).ResetSubject; got != c.subject {
				t.Errorf("For(%q).ResetSubject = %q, want %q", c.language, got, c.subject)
			}
			if !Known(c.language) {
				t.Errorf("Known(%q) = false for a language the catalog carries", c.language)
			}
		})
	}
}

// A language this build cannot write is answered in the fallback rather than
// refused: a password link that does not arrive is worse for its reader than an
// English one. Known says so where For cannot — For answers for everything,
// which is what makes it safe to call.
func TestALanguageThisBuildDoesNotCarryFallsBackAndSaysSo(t *testing.T) {
	t.Parallel()
	for _, language := range []string{"fr", "", "EN", "en-GB", "zz"} {
		t.Run(language, func(t *testing.T) {
			t.Parallel()
			if Known(language) {
				t.Errorf("Known(%q) = true for a language the catalog does not carry", language)
			}
			if got := For(language); got != For(string(Fallback)) {
				t.Errorf("For(%q) is not the fallback copy", language)
			}
		})
	}
}

// Every entry is filled in. The gate over the contract holds this for the
// languages the API admits; this holds it for the catalog as it stands, so a
// half-written entry fails here too — beside the data it is about.
func TestEveryEntryIsFilledIn(t *testing.T) {
	t.Parallel()
	for language := range catalog {
		t.Run(string(language), func(t *testing.T) {
			t.Parallel()
			words := For(string(language))
			for name, value := range map[string]string{
				"ResetSubject": words.ResetSubject, "ResetIntro": words.ResetIntro,
				"ResetAction": words.ResetAction, "ResetIgnore": words.ResetIgnore,
				"InviteSubject": words.InviteSubject, "InviteIntro": words.InviteIntro,
				"InviteAction": words.InviteAction, "InviteIgnore": words.InviteIgnore,
				"WeeklySubject": words.WeeklySubject, "WeeklyHeading": words.WeeklyHeading,
				"WeeklyOfDue": words.WeeklyOfDue, "WeeklyAndMore": words.WeeklyAndMore,
				"WebLead.Subject": words.WebLead.Subject, "WebLead.Intro": words.WebLead.Intro,
				"WebLead.Open": words.WebLead.Open, "WebLead.Name": words.WebLead.Name,
			} {
				if value == "" {
					t.Errorf("%s is empty in the %s copy", name, language)
				}
			}
		})
	}
}

func TestConfirmConsentBodyHasNoForcedLineBreak(t *testing.T) {
	for _, lang := range []string{"en", "de", "vi"} {
		if body := For(lang).ConfirmConsentBody; strings.Contains(body, "\n") {
			t.Errorf("%s: ConfirmConsentBody breaks a sentence with a newline: %q", lang, body)
		}
	}
}

func TestNoticeBodyBreaksOnlyBetweenSentences(t *testing.T) {
	for _, lang := range []string{"en", "de", "vi"} {
		body := For(lang).NoticeBody
		for i, r := range body {
			if r == '\n' && (i == 0 || body[i-1] != '.') {
				t.Errorf("%s: NoticeBody breaks mid-sentence at byte %d: %q", lang, i, body)
			}
		}
	}
}

// Every language says "Powered by Margince" in its own words. Derived from
// Languages(), so a language added later is held to it too.
func TestThePoweredByLineSpeaksEveryLanguage(t *testing.T) {
	english := For(string(Fallback)).PoweredBy
	if english == "" {
		t.Fatal("the attribution line is empty in the fallback language")
	}
	for _, language := range Languages() {
		words := For(string(language)).PoweredBy
		if words == "" {
			t.Errorf("%s has no attribution line", language)
		}
		if language != Fallback && words == english {
			t.Errorf("%s carries the English attribution line", language)
		}
	}
}

// A mail to a contact is in Sie and one to a member in du. The tests of each
// audience hold the register, so this one holds only the punctuation.
func TestTheGermanMailCopyFollowsTheGermanStylePage(t *testing.T) {
	for name, text := range langcopytest.Sentences(t, catalog[German], "Language", "WebLead") {
		langcopytest.GermanPunctuation(t, name, text)
	}
	for name, text := range langcopytest.Sentences(t, catalog[German].WebLead) {
		langcopytest.GermanPunctuation(t, "WebLead."+name, text)
	}
}
