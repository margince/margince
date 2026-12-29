// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/calendarevent"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

func TestAHomeRowQuotesTheAuthorsWordsOfItsSource(t *testing.T) {
	t.Parallel()
	generated := &systemtext.Message{Version: 1, Subject: systemtext.Prose(systemtext.Generated, "")}
	generated.Subject.Digest = systemtext.Fingerprint("Budget call summary")
	template := systemtext.BoundLiteral("activity.html_alternative", "This message was also sent as HTML.")
	generatedBody := &systemtext.Message{Version: 1, Body: systemtext.Prose(systemtext.Generated, "")}
	for name, tc := range map[string]struct {
		kind, subject, body, completeness string
		system                            *systemtext.Message
		want                              string
	}{
		"a mail by its own words":              {"email", "Offer", "Please wait until next week.\n\nOn Tuesday, Ada wrote:\n> Call today.", "complete", nil, "Please wait until next week."},
		"a mail of quoted history":             {"email", "Re: Offer", "> Call today.", "complete", nil, "Re: Offer"},
		"a forwarded mail":                     {"email", "Fwd: Offer", "Someone else's words.", "forwarded", nil, "Fwd: Offer"},
		"a mail also sent as HTML":             {"email", "Offer", "See you Monday.\n\n[This message was also sent as HTML.]", "complete", nil, "See you Monday."},
		"a mail with neither":                  {"email", "", "> Call today.", "complete", nil, ""},
		"a chat message":                       {"message", "", "Is Friday fine?", "complete", nil, "Is Friday fine?"},
		"a meeting by its subject":             {"meeting", "Rollout plan", "Agenda", "complete", nil, "Rollout plan"},
		"a meeting with a description only":    {"meeting", "", calendarevent.OrganizerLabel + "a@b.test\nAttendees: c@d.test\n\nFirst look at the line.", "complete", nil, "First look at the line."},
		"a meeting with a calendar header":     {"meeting", " ", calendarevent.OrganizerLabel + "a@b.test\nAttendees: c@d.test", "complete", nil, ""},
		"a note by its first line":             {"note", "", "\n---\n## **Decision**: go\nThen more.", "complete", nil, "Decision: go"},
		"a call titled by a model":             {"call", "Budget call summary", "They have budget.\nMore.", "complete", generated, "They have budget."},
		"a meeting titled from the catalog":    {"meeting", "This message was also sent as HTML.", "", "complete", template, ""},
		"a note a model wrote without a title": {"note", "", "The buyer is keen.", "complete", generatedBody, ""},
		"a task":                               {"task", "Call back", "Today", "complete", nil, ""},
	} {
		got := homeSourceExcerpt(t.Context(), tc.kind, homeText{subject: &tc.subject, body: &tc.body, completeness: tc.completeness, system: tc.system})
		if optional.OrEmpty(got) != tc.want || got != nil && tc.want == "" {
			t.Errorf("%s: quoted %q, want %q", name, optional.OrEmpty(got), tc.want)
		}
	}
}

func TestAHomeQuoteIsCutOnAWord(t *testing.T) {
	t.Parallel()
	body := strings.Repeat("Lieferung ", 40)
	got := optional.OrEmpty(homeSourceExcerpt(t.Context(), "email", homeText{body: &body, completeness: "complete"}))
	if n := utf8.RuneCountInString(got); n > homeSourceExcerptChars || n < homeSourceExcerptChars/2 || !strings.HasSuffix(got, "Lieferung…") {
		t.Errorf("got %d characters: %q", n, got)
	}
}
