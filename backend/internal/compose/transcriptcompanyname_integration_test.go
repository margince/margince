// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const (
	spokenSummary = "Finalize the service agreement with Kautron this week."
	storedSummary = "Finalize the service agreement with KORTRON this week."
	spokenBody    = "Dana: Thanks for joining.\nPriya Raman: Glad to be here.\n" +
		"Priya Raman: I will finalize the service agreement with Kautron this week.\nDana: Great."
)

// requestKeepingBrain answers one fixed reply and keeps the request it was sent.
type requestKeepingBrain struct {
	reply string
	seen  *model.Request
}

func (b requestKeepingBrain) Complete(_ context.Context, req model.Request) (model.Response, error) {
	*b.seen = req
	return model.Response{Text: b.reply}, nil
}

func spokenCompanyReply(t *testing.T, summary string, promiser ids.UUID) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"proposals": []map[string]any{{
		"summary": summary, "owner": "Priya Raman", "promiser_ref": "seat:" + promiser.String(),
		"due_date": "", "source_lines": []int{3}, "confidence": 0.9,
		"commitment": &commitmentMeaning{State: "open", DeadlinePrecision: "none"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// spokenMeeting is a transcript whose cited line says "Kautron", held with an
// external attendee who works at attendeeCompany ("" for none).
func spokenMeeting(t *testing.T, body string) *transcriptEnv {
	t.Helper()
	e := setupTranscript(t)
	e.WsExec(t, `UPDATE app_user SET display_name = 'Priya Raman' WHERE id = $1`, e.Rep2)
	if _, err := e.Activities.UpdateActivity(e.ctx, e.activity, activities.UpdateActivityInput{Body: &body}); err != nil {
		t.Fatal(err)
	}
	e.WsExec(t, `UPDATE activity SET meeting_status = 'held' WHERE id = $1`, e.activity)
	return e
}

// attend seats an external contact at a company in the meeting.
func (e *transcriptEnv) attend(t *testing.T, name string, company ids.UUID) {
	t.Helper()
	contact := e.SeedContact(t, name, &e.Rep1)
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, company_id, source, captured_by)
		VALUES ('employment', $1, $2, 'manual', 'human:x')`, contact, company)
	e.WsExec(t, `INSERT INTO activity_participant (activity_id, contact_id, role) VALUES ($1, $2, 'attendee')`, e.activity, contact)
}

func (e *transcriptEnv) readSpoken(t *testing.T, summary string) (activities.TranscriptRead, model.Request) {
	t.Helper()
	var seen model.Request
	read := e.read(t, requestKeepingBrain{reply: spokenCompanyReply(t, summary, e.Rep2), seen: &seen})
	return read, seen
}

func (e *transcriptEnv) taskTitle(t *testing.T) string {
	return e.wsString(t, `SELECT subject FROM activity WHERE kind = 'task'`)
}

func (e *transcriptEnv) companyLinks(t *testing.T) int {
	return e.WsCount(t, `SELECT count(*) FROM activity_link l JOIN activity a ON a.id = l.activity_id
		WHERE a.kind = 'task' AND l.entity_type = 'company'`)
}

func (e *transcriptEnv) suggestions(t *testing.T) int {
	return e.WsCount(t, `SELECT count(*) FROM activity_link_suggestion WHERE entity_type = 'company' AND status = 'pending'`)
}

func TestAnAttendeesEmployerCorrectsTheSpokenNameAndIsShownToTheModel(t *testing.T) {
	t.Parallel()
	e := spokenMeeting(t, spokenBody)
	company := e.SeedCompany(t, "KORTRON", &e.Rep1)
	e.attend(t, "Mira Buyer", company)
	_, seen := e.readSpoken(t, spokenSummary)

	if prompt := seen.Messages[0].Content; !strings.Contains(prompt, "- KORTRON\n") {
		t.Errorf("the request lacks the attendee's employer in its stored-names block:\n%s", prompt)
	}
	if got := e.taskTitle(t); got != storedSummary {
		t.Errorf("task title = %q, want the stored spelling %q", got, storedSummary)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM activity_link l JOIN activity a ON a.id = l.activity_id
		WHERE a.kind = 'task' AND l.entity_type = 'company' AND l.company_id = $1`, company); n != 1 {
		t.Errorf("the task has %d link(s) to the company, want 1", n)
	}
	if n := e.suggestions(t); n != 0 {
		t.Errorf("a certain correction also left %d suggestion(s)", n)
	}
}

func TestAnEvidencedCompanyIsNotLinkedOnAWeakGround(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, stored, body, summary string }{
		{"a common word", "Friday", "Priya Raman: I will send the agreement on Friday.", "Send the agreement on Friday."},
		{"a name under four letters", "Kor", "Priya Raman: I will finalize the agreement with Kor this week.", "Finalize the agreement with Kor this week."},
		{"a contact's own name", "Lindqvist", "Priya Raman: I will call Lindqvist this week.", "Call Lindqvist this week."},
		{"a name only the summary holds", "KORTRON", "Priya Raman: I will finalize the service agreement with them this week.", spokenSummary},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := spokenMeeting(t, "Dana: Hello.\nPriya Raman: Hi.\n"+tc.body+"\nDana: Great.")
			company := e.SeedCompany(t, tc.stored, &e.Rep1)
			e.attend(t, "Mira Lindqvist", company)
			e.readSpoken(t, tc.summary)

			if got := e.taskTitle(t); got != tc.summary {
				t.Errorf("task title = %q, want the model's own words %q", got, tc.summary)
			}
			if n := e.companyLinks(t); n != 0 {
				t.Errorf("%d company link(s) on a weak ground, want 0", n)
			}
		})
	}
}

func TestACompanyOutsideTheMeetingIsSuggestedAndNeverLinkedUntilAccepted(t *testing.T) {
	t.Parallel()
	e := spokenMeeting(t, spokenBody)
	company := e.SeedCompany(t, "KORTRON", &e.Rep1)
	e.readSpoken(t, spokenSummary)

	if got := e.taskTitle(t); got != spokenSummary {
		t.Errorf("task title = %q, want the spoken words kept: %q", got, spokenSummary)
	}
	if n := e.companyLinks(t); n != 0 {
		t.Errorf("%d company link(s) before anyone accepted, want 0", n)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM activity_link_suggestion s JOIN activity a ON a.id = s.activity_id
		WHERE a.kind = 'task' AND s.entity_type = 'company' AND s.entity_id = $1
		  AND s.status = 'pending' AND s.for_user = $2`, company, e.Rep1); n != 1 {
		t.Fatalf("%d pending suggestion(s) for the requester, want 1", n)
	}
	id := ids.MustParse(e.wsString(t, `SELECT id::text FROM activity_link_suggestion WHERE entity_type = 'company'`))
	if _, err := e.Activities.AcceptLinkSuggestion(e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AccountRepPerms), id); err != nil {
		t.Fatalf("accepting the suggestion: %v", err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM activity_link l JOIN activity a ON a.id = l.activity_id
		WHERE a.kind = 'task' AND l.company_id = $1`, company); n != 1 {
		t.Errorf("the task has %d link(s) to the company after accepting, want 1", n)
	}
}

func TestACompanyTheReaderCannotOpenIsNeitherSuggestedNorLinked(t *testing.T) {
	t.Parallel()
	e := spokenMeeting(t, spokenBody)
	hidden := e.SeedCompany(t, "KORTRON", &e.Rep3)
	e.MakeCapturePrivate(t, "company", hidden, e.Rep3)
	e.readSpoken(t, spokenSummary)

	if got := e.taskTitle(t); got != spokenSummary {
		t.Errorf("task title = %q, want the notes' own words", got)
	}
	if n := e.suggestions(t) + e.companyLinks(t); n != 0 {
		t.Errorf("%d suggestion(s) or link(s) for a company the reader cannot open, want 0", n)
	}
}

func TestAProcessingRestrictionBehindALinkedDealStopsTheModelCall(t *testing.T) {
	t.Parallel()
	e := spokenMeeting(t, spokenBody)
	company := e.SeedCompany(t, "KORTRON", &e.Rep1)
	deal := e.SeedOpenDealOn(t, "KORTRON service deal", company)
	e.WsExec(t, `INSERT INTO activity_link (activity_id, entity_type, deal_id) VALUES ($1, 'deal', $2)`, e.activity, deal)
	stakeholder := e.SeedContact(t, "Nils Restricted", &e.Rep1)
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'economic_buyer', 'manual', 'human:x')`, stakeholder, deal)
	e.WsExec(t, `INSERT INTO communication_suppression (contact_id, kind, source, captured_by, decided_by_level)
		VALUES ($1, 'processing_restriction', 'test', 'human:test', 'subject')`, stakeholder)
	_, seen := e.readSpoken(t, spokenSummary)

	if !strings.Contains(seen.Messages[0].Content, "KORTRON service deal") {
		t.Fatal("the request does not carry the deal name, so the restriction test proves nothing")
	}
	restricted, err := subjectRestrictions{pool: e.Pool}.AnyRestricted(context.Background(), *seen.Subjects)
	if err != nil || !restricted {
		t.Errorf("AnyRestricted = %v, %v; want the call stopped by the contact behind the linked deal", restricted, err)
	}
}

func TestACompanyTheReaderMayNotAttachNeverAbortsTheReading(t *testing.T) {
	t.Parallel()
	e := spokenMeeting(t, spokenBody)
	company := e.SeedCompany(t, "KORTRON", &e.Rep3)
	e.attend(t, "Mira Buyer", company)
	read, _ := e.readSpoken(t, spokenSummary)

	if read.Status != activities.TranscriptReadDone {
		t.Fatalf("reading = %s, want done", read.Status)
	}
	if n := e.taskCount(t); n != 1 {
		t.Errorf("%d task(s), want the task written without the company", n)
	}
}
