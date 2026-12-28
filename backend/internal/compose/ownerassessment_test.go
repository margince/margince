// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/maileval"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type ownerFixture struct {
	refuse                   context.CancelFunc
	id, trace                ids.UUID
	calls                    int
	incomplete, missingUsage bool
}

func (f *ownerFixture) DecideMail(ctx context.Context, site string, q decision.Request, s *model.Subjects) (decision.Response, error) {
	if s == nil || len(s.Activities) != 1 || s.Activities[0] != f.id || strings.Contains(string(q.State), "never-export") {
		return decision.Response{}, errors.New("wrong evidence or subject")
	}
	if f.refuse != nil {
		f.refuse()
		return decision.Response{}, ai.ErrMailNotAttempted
	}
	trace, _ := principal.CorrelationID(ctx)
	if f.calls > 0 && trace != f.trace {
		return decision.Response{}, errors.New("mail stages changed trace")
	}
	f.trace = trace
	f.calls++
	choices := map[string]string{"work": "yes", "action": "yes", "protection": "no", "private": "none", "restricted": "none", "clause": "s01"}
	out := decision.Response{Answers: map[string]decision.Answer{}, InputTokens: 100, ServedModel: "gemini-decision-2"}
	if f.missingUsage {
		out.InputTokens = 0
	}
	for k := range q.Questions {
		if f.incomplete && k == "action" {
			continue
		}
		out.Answers[k] = decision.Answer{Choice: choices[k], Confidence: .96}
	}
	return out, nil
}

func (*ownerFixture) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{}, errors.New("unexpected full review")
}

func TestOwnerMailChecksEveryDispatchAndRequiresOriginalEvidence(t *testing.T) {
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name                                    string
		missingRole, settled, revoke, malformed bool
		requests, calls                         int
	}{
		{name: "direct", requests: 1, calls: 2},
		{name: "unproven delivery", missingRole: true, calls: 2},
		{name: "existing settlement", settled: true, calls: 2},
		{name: "revoked between stages", revoke: true, calls: 1},
		{name: "partial decision", malformed: true, calls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := activities.MailSnapshot{
				Settled: tc.settled, Admission: activities.CommitmentAdmissionEvidence{OccurredAt: now, ContextAssessed: true},
				Evidence: activities.MailEvidence{
					At: now, Digest: "never-export", BodyState: "complete", DocumentState: "none", Origin: "human",
					Delivery: activities.MailDelivery{Direction: "inbound", Authenticated: true, Original: true},
					Role:     storekit.MailRoleProof{Role: "direct", Since: now}, Authored: "Please approve the revised schedule.",
					Quoted: "Earlier https://example.test/book/manage-never-export and editor@never-export.test",
				},
			}
			if tc.missingRole {
				s.Evidence.Role.Since = time.Time{}
			}
			client := &ownerFixture{id: ids.NewV7(), incomplete: tc.malformed}
			checks := 0
			result, err := runOwnerAssessmentFor(t.Context(), client, s, client.id, now, func() error {
				checks++
				if tc.revoke && checks == 2 {
					return context.Canceled
				}
				return nil
			}, nil)
			if client.calls != tc.calls || (err != nil) != (tc.revoke || tc.malformed) {
				t.Fatalf("calls %d, error %v", client.calls, err)
			}
			if err == nil && (result.Stop != mailAccepted || result.Assessment.Work != "work" || result.Assessment.Suggestions.Requests != tc.requests || checks != client.calls) {
				t.Fatalf("result %+v after %d checks", result, checks)
			}
		})
	}
}

func TestOwnerMailContextNeverEstablishesAnAction(t *testing.T) {
	pass := ownerPass{authored: "Please approve.", input: ownerInput{Short: ownerPayload{Current: "Please approve."}}}
	response := model.Response{
		ServedModel: ai.GeminiMailReviewModel, FinishReason: "stop", InputTokens: 12,
		Text: `{"Work":"yes","Protection":"no","Action":"yes","Topic":"business","Kind":"request","Clause":"Please approve."}`,
	}
	if _, err := pass.readReview(maileval.ContextStage, response); err != nil || pass.clause != "" {
		t.Fatalf("context clause %q, err %v", pass.clause, err)
	}
	response.Text += " {}"
	if _, err := pass.readReview(maileval.ReviewStage, response); err == nil {
		t.Fatal("accepted a second object")
	}
}

func TestOwnerMailUsesTopicCuesWithoutSendingFileNames(t *testing.T) {
	e := activities.MailEvidence{
		Subject: "Re: Confidential board meeting", Authored: "Thank you!", DocumentState: "unread",
		Delivery: activities.MailDelivery{Direction: "inbound", Document: true, FileTitles: "legal-payroll-never-export.pdf"},
	}
	input := ownerEvidence(e)
	for _, key := range []string{"thread", "reply", "financial", "personnel", "legal", "confidential", "sensitive", "ack", "document"} {
		if !input.Local.Flags[key] {
			t.Errorf("missing %q", key)
		}
	}
	q, _, err := input.questions(t.Context(), maileval.CheckStage, maileval.ContextStage)
	if err != nil || strings.Contains(string(q.State), "never-export") {
		t.Fatalf("private file name in context or invalid state: %v", err)
	}
	e.Authored = "Unsubscribe here. Verification\ncode: never-export"
	input = ownerEvidence(e)
	if input.Local.Flags["marketing"] || strings.Contains(input.Short.Current, "never-export") {
		t.Fatal("wording established a list or exposed a split access code")
	}
}

func TestOwnerMailUsesTheRegisteredQuestionAndReviewForms(t *testing.T) {
	x := ownerEvidence(activities.MailEvidence{Subject: "Plan", Authored: "Please review the plan.", DocumentState: "none", Delivery: activities.MailDelivery{Direction: "inbound"}})
	for _, c := range ownerCases() {
		if ownerSite(c.stage, c.purpose) != c.site {
			t.Errorf("unreachable case %q", c.site)
		}
		q, _, err := x.questions(t.Context(), c.stage, c.purpose)
		if err != nil {
			t.Fatal(err)
		}
		review, err := ownerReview(t.Context(), x, c.review)
		if err != nil {
			t.Fatal(err)
		}
		if full := strings.Contains(string(q.State), "DirectionDisputed"); full != (c.purpose == maileval.ContextStage) {
			t.Errorf("wrong context for %s", c.site)
		}
		for _, word := range []string{"ownerTerms", "ownerPromises"} {
			if strings.Contains(review.System, word) || strings.Contains(fmt.Sprint(q.Questions), word) {
				t.Errorf("identifier %s escaped into %s", word, c.site)
			}
		}
	}
}

func TestOwnerCitationRequiresCompleteCurrentText(t *testing.T) {
	const request = "Please call the supplier."
	for _, truncated := range []bool{true, false} {
		e := activities.MailEvidence{Origin: activities.OriginHuman, Authored: request, Quoted: strings.Repeat("Prior correspondence. ", 50), Excerpt: truncated, BodyState: "complete", DocumentState: "none"}
		p := ownerPass{input: ownerEvidence(e), authored: e.Authored}
		if !p.input.Short.Excerpt {
			t.Fatal("expected clipped history")
		}
		p.cite(request, &maileval.OwnerCheck{}, mailActionYes)
		if (p.clause == request) == truncated {
			t.Errorf("truncated current message %t, cited %q", truncated, p.clause)
		}
	}
}

func TestOwnerMailChecksBothRequests(t *testing.T) {
	x := ownerEvidence(activities.MailEvidence{Authored: "Please review the contract. Should we include withholding tax?", Delivery: activities.MailDelivery{Direction: "inbound"}})
	x.Local.Flags = maileval.Signals{"verifyRequest": true, "confirmTerms": true}
	q, _, err := x.questions(t.Context(), maileval.CheckStage, maileval.ReviewStage)
	if err != nil {
		t.Fatal(err)
	}
	question := fmt.Sprint(q.Questions[mailActionKey])
	if !strings.Contains(question, "review a shared file") || !strings.Contains(question, "confirm commercial terms") {
		t.Fatal(question)
	}
}

func TestMeetingNotesAskAboutTheMeetingAndNotTheService(t *testing.T) {
	ordinary := ownerEvidence(activities.MailEvidence{Subject: "Notes", Authored: "We agreed on the price.", BodyState: "complete", Delivery: activities.MailDelivery{Direction: "inbound"}})
	notes := ordinary
	notes.Local.Flags = maileval.Signals{"meetingNotes": true}
	ask := func(x ownerInput) decision.Question {
		t.Helper()
		q, _, err := x.questions(t.Context(), maileval.DecisionStage, maileval.DecisionStage)
		if err != nil {
			t.Fatal(err)
		}
		return q.Questions[ownerWorkLabel]
	}
	if got, plain := ask(notes), ask(ordinary); got.Instructions == plain.Instructions || !strings.Contains(got.Instructions, "original language") {
		t.Errorf("work question for notes: %q", got.Instructions)
	}
	review, err := ownerReview(t.Context(), notes, maileval.ReviewStage)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(review.System, "assign nothing to the owner") {
		t.Error("the review can read a suggested step as the reader's task")
	}
}
