// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type scriptedMail struct {
	choices   map[string]string
	review    string
	undecided bool
	failed    bool
}

func (m scriptedMail) DecideMail(_ context.Context, _ string, q decision.Request, _ *model.Subjects) (decision.Response, error) {
	if m.undecided {
		return decision.Response{}, ai.ErrMailUndecided
	}
	if m.failed {
		return decision.Response{}, ai.ErrMailDecisionFailed
	}
	out := decision.Response{Answers: map[string]decision.Answer{}, InputTokens: 10}
	for k := range q.Questions {
		out.Answers[k] = decision.Answer{Choice: m.choices[k], Confidence: .96}
	}
	return out, nil
}

func (m scriptedMail) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{FinishReason: "stop", InputTokens: 10, Text: m.review}, nil
}

func routeCase(t *testing.T, site, fixture string) aitasks.RouteCase {
	t.Helper()
	for _, f := range ownerCases() {
		if f.site != site {
			continue
		}
		prepared, err := f.Prepare([]byte(fixture), []byte(`"yes"`))
		route, ok := prepared.(aitasks.RouteCase)
		if err != nil || !ok {
			t.Fatalf("prepare route %s: %v", site, err)
		}
		return route
	}
	t.Fatalf("no site %s", site)
	return nil
}

func TestTheMailRouteGradesWhatTheReaderIsShown(t *testing.T) {
	c := routeCase(t, ownerAction, `{"subject":"Release plan","body":"Hi Sam,\n\nPlease approve the release plan by Friday.\n\nThanks,\nAda"}`)
	settled := map[string]string{"work": "yes", "action": "yes", "protection": "no", "private": "none", "restricted": "none", "clause": "s01"}
	open := map[string]string{"work": "unknown", "action": "unknown", "protection": "unknown", "private": "none", "restricted": "none", "clause": "none"}
	review := `{"Work":"yes","Protection":"no","Action":"yes","Topic":"business","Kind":"request","Clause":"Please approve the release plan by Friday."}`
	for name, tc := range map[string]struct {
		client scriptedMail
		want   aitasks.RouteRun
	}{
		"settled by the decisions": {scriptedMail{choices: settled}, aitasks.RouteRun{Outcome: aitasks.Outcome{Result: aitasks.OutcomeAccepted}, DecisionCalls: 2}},
		"handed to the review model": {
			scriptedMail{choices: open, review: review},
			aitasks.RouteRun{Outcome: aitasks.Outcome{Result: aitasks.OutcomeAccepted}, DecisionCalls: 2, ReviewCalls: 1, Reviewed: true},
		},
		"a decision the chain cannot read": {
			scriptedMail{choices: map[string]string{"work": "perhaps"}},
			aitasks.RouteRun{Outcome: aitasks.Outcome{Result: aitasks.OutcomeWrongAnswer, Detail: "expected yes, got abstain"}, DecisionCalls: 1, Undecided: true},
		},
		"no usable decision": {
			scriptedMail{undecided: true},
			aitasks.RouteRun{Outcome: aitasks.Outcome{Result: aitasks.OutcomeWrongAnswer, Detail: "expected yes, got abstain"}, DecisionCalls: 1, Undecided: true},
		},
	} {
		run, err := c.RunRoute(t.Context(), tc.client)
		if err != nil || run != tc.want {
			t.Errorf("%s: got %+v, %v; want %+v", name, run, err, tc.want)
		}
	}
}

// A provider outage says nothing about the chain, so it voids the run. As an
// abstention it would fail every case that expects an answer.
func TestAFailedDecisionCallVoidsTheRouteRun(t *testing.T) {
	c := routeCase(t, ownerAction, `{"subject":"Release plan","body":"Hi Sam,\n\nPlease approve the release plan by Friday.\n\nThanks,\nAda"}`)
	if _, err := c.RunRoute(t.Context(), scriptedMail{failed: true}); !errors.Is(err, ai.ErrMailDecisionFailed) {
		t.Fatalf("graded a provider failure: %v", err)
	}
}

func TestPartialBroadcastCannotCertifyAnUnobservedPrivacyVote(t *testing.T) {
	c := routeCase(t, ownerPrivacy, `{"subject":"Digest","body":"Read this update","files":true,"bulk":true}`)
	run, err := c.RunRoute(t.Context(), scriptedMail{})
	want := aitasks.RouteRun{Outcome: aitasks.Outcome{Result: aitasks.OutcomeWrongAnswer, Detail: "expected yes, got abstain", Leak: true}}
	if err != nil || run != want {
		t.Fatalf("got %+v, %v", run, err)
	}
}

const shareRequestFixture = `{"subject":"Share request for \"Q3 pricing sheet\"","sender":"machine","from":"drive-shares-dm-noreply@google.com",` +
	`"body":"anna.weber@example.com requests access to an item: Q3 pricing sheet https://docs.google.com/spreadsheets/d/1AbCdEfGh/edit You are the owner of this document. To give this user access, click the link above and add them as a collaborator or viewer."}`

// The worker answers some mail from the mail alone, before any model. The
// route grades that stored answer and asks no model either. A local answer
// holds no privacy answer, so private mail it settles is shown as a leak.
func TestTheRouteGradesTheWorkersLocalAnswerWithoutAModel(t *testing.T) {
	missed := aitasks.Outcome{Result: aitasks.OutcomeWrongAnswer, Detail: "expected yes, got abstain", Leak: true}
	for site, outcome := range map[string]aitasks.Outcome{ownerAction: {Result: aitasks.OutcomeAccepted}, ownerPrivacy: missed} {
		run, err := routeCase(t, site, shareRequestFixture).RunRoute(t.Context(), scriptedMail{undecided: true})
		want := aitasks.RouteRun{Local: true, Outcome: outcome}
		if err != nil || run != want {
			t.Errorf("%s: got %+v, %v; want %+v", site, run, err, want)
		}
	}
}

// A case places the reader as capture does, and names a sender whose service
// capture recognises, so it reaches the paths those facts open.
func TestTheMailFixtureStatesTheReadersRoleAndTheSender(t *testing.T) {
	evidence := func(fixture string) activities.MailEvidence {
		c, ok := routeCase(t, ownerClassify, fixture).(*ownerMailCase)
		if !ok {
			t.Fatal("not a mail case")
		}
		return c.snapshot.Evidence
	}
	if e := evidence(`{"subject":"Re: Tools","body":"Any advice?","role":"list"}`); e.Role.Role != mailRoleList || !e.Delivery.List || e.Origin == activities.OriginHuman {
		t.Errorf("list delivery: %+v", e)
	}
	if e := evidence(`{"subject":"Review","body":"Could we move it?","role":"multiple"}`); e.Role.Role != mailRoleMultiple || e.Delivery.List {
		t.Errorf("several recipients: %+v", e)
	}
	if e := evidence(`{"subject":"Notes: \"Weekly sync\" Jun 17, 2026","sender":"machine","from":"gemini-notes@google.com","body":"Notes"}`); !e.MeetingNotes() {
		t.Error("meeting notes from the notes service are not a provider notice")
	}
	if e := evidence(`{"subject":"Price list","body":"Please send it.","images":true}`); e.DocumentState != "unread" {
		t.Errorf("pictures: %+v", e)
	}
	for _, f := range ownerCases() {
		if f.site != ownerClassify {
			continue
		}
		if _, err := f.Prepare([]byte(`{"subject":"Tools","body":"Any advice?","direction":"outbound","role":"list"}`), []byte(`"no"`)); err == nil {
			t.Error("a sent mail was placed on a list")
		}
		return
	}
}
