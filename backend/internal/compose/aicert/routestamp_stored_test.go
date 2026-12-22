// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
)

// settledChain asks one question and stores answer, as a chain whose decisions
// settle the mail does.
type settledChain struct {
	aitasks.PreparedCase
	answer string
}

func (c settledChain) RunRoute(ctx context.Context, client aitasks.MailClient) (aitasks.RouteRun, error) {
	q := decision.Request{State: []byte(`{}`), Questions: map[string]decision.Question{
		"work": {Criteria: map[string]string{"yes": "work", "no": "noise"}},
	}}
	if _, err := client.DecideMail(ctx, "classification", q, nil); err != nil {
		return aitasks.RouteRun{}, err
	}
	return aitasks.RouteRun{Outcome: aitasks.Outcome{Result: aitasks.OutcomeWrongAnswer, Detail: "expected yes, got " + c.answer}, DecisionCalls: 1}, nil
}

// Two builds that send the same requests and store another answer are two
// chains, so a record of one is no record of the other.
func TestTheRouteStampChangesWithTheStoredAnswer(t *testing.T) {
	noise, err := chainRequests(t.Context(), settledChain{answer: "no"})
	if err != nil {
		t.Fatal(err)
	}
	open, err := chainRequests(t.Context(), settledChain{answer: "abstain"})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Equal(noise, open) {
		t.Fatal("the stamp reads only the requests, so a change to what the chain stores leaves its records current")
	}
}

// Every mail site has a scenario its decisions settle, so the stored answer of
// every site is in some stamp.
func TestEveryMailSiteStampsAStoredAnswer(t *testing.T) {
	census, err := compose.NewTaskCensus()
	if err != nil {
		t.Fatal(err)
	}
	corpus, err := LoadCorpus("corpus", census)
	if err != nil {
		t.Fatal(err)
	}
	stored := map[string]bool{}
	for _, sc := range corpus {
		if sc.Task != string(ai.TaskMailAssessment) {
			continue
		}
		rc, ok, err := routeCaseFor(sc, census)
		if err != nil || !ok {
			t.Fatalf("%s: routeCaseFor: %v %v", sc.Name, ok, err)
		}
		requests, err := chainRequests(t.Context(), rc)
		if err != nil {
			t.Fatalf("%s: %v", sc.Name, err)
		}
		stored[sc.Site] = stored[sc.Site] || slices.ContainsFunc(requests, func(r string) bool { return strings.HasPrefix(r, "stored ") })
	}
	if len(stored) == 0 {
		t.Fatal("no mail_assessment scenario in the corpus: the check read nothing")
	}
	for site, ok := range stored {
		if !ok {
			t.Errorf("%s: no stamping pass settled a scenario, so a change to what this site stores leaves its records current", site)
		}
	}
}
