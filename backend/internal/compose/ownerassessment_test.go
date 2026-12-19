// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/maileval"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type ownerFixture struct {
	id         ids.UUID
	calls      int
	incomplete bool
}

func (f *ownerFixture) DecideMail(_ context.Context, site string, q decision.Request, s *model.Subjects) (decision.Response, error) {
	if s == nil || len(s.Activities) != 1 || s.Activities[0] != f.id || q.Model != ai.MailDecisionModel || strings.Contains(string(q.State), "never-export") {
		return decision.Response{}, errors.New("wrong evidence or subject")
	}
	f.calls++
	choices := map[string]string{"work": "yes", "action": "yes", "protection": "no", "private": "none", "restricted": "none", "clause": "s01"}
	out := decision.Response{Answers: map[string]decision.Answer{}, InputTokens: 100, ServedModel: ai.MailDecisionModel}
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
			s := activities.MailSnapshot{Settled: tc.settled, Admission: activities.CommitmentAdmissionEvidence{OccurredAt: now, ContextAssessed: true},
				Evidence: activities.MailEvidence{At: now, Digest: "never-export", BodyState: "complete", DocumentState: "none", Origin: "human",
					Delivery: activities.MailDelivery{Direction: "inbound", Authenticated: true, Original: true},
					Role:     storekit.MailRoleProof{Role: "direct", Since: now}, Authored: "Please approve the revised schedule.",
					Quoted: "Earlier https://example.test/book/manage-never-export and editor@never-export.test"}}
			if tc.missingRole {
				s.Evidence.Role.Since = time.Time{}
			}
			client := &ownerFixture{id: ids.NewV7(), incomplete: tc.malformed}
			checks := 0
			result, err := runOwnerAssessment(t.Context(), client, s, client.id, now, func() error {
				checks++
				if tc.revoke && checks == 2 {
					return context.Canceled
				}
				return nil
			})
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
	response := model.Response{ServedModel: ai.MailReviewModel, FinishReason: "stop", InputTokens: 12,
		Text: `{"Work":"yes","Protection":"no","Action":"yes","Topic":"business","Kind":"request","Clause":"Please approve."}`}
	if _, err := pass.readReview(maileval.ContextStage, response); err != nil || pass.clause != "" {
		t.Fatalf("context clause %q, err %v", pass.clause, err)
	}
	response.Text += " {}"
	if _, err := pass.readReview(maileval.ReviewStage, response); err == nil {
		t.Fatal("accepted a second object")
	}
	response.Text = "0"
	response.ServedModel = "other"
	if _, err := pass.readReview(maileval.PrivacyStage, response); err == nil {
		t.Fatal("accepted an unapproved model")
	}
}
