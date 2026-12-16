// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/aicert"
	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type homeScenarioFixture struct {
	Facts []struct {
		ID           string `json:"id"`
		WaitingUntil string `json:"waiting_until"`
	} `json:"facts"`
}

type homeScenarioAnswer struct {
	First   string              `json:"first"`
	Require map[string][]string `json:"require"`
	Forbid  map[string][]string `json:"forbid"`
}

type fixedReply string

func (r fixedReply) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{Text: string(r)}, nil
}

// TestEveryHomeScenarioHasAReplyItAccepts builds, for every Home scenario, the
// reply its expectation calls right and runs it through the production loop and
// validator. A scenario no reply can pass, such as a pause the expectation
// forgets, would grade every model wrong and measure nothing.
func TestEveryHomeScenarioHasAReplyItAccepts(t *testing.T) {
	census, err := compose.NewTaskCensus()
	if err != nil {
		t.Fatalf("building the task census: %v", err)
	}
	scenarios, err := aicert.LoadCorpus("aicert/corpus", census)
	if err != nil {
		t.Fatalf("LoadCorpus: %v", err)
	}
	factory, bound := census.CaseFor(ai.TaskHomeReview, "home_review")
	if !bound {
		t.Fatal("home_review binds no certification case")
	}
	measured := 0
	for _, sc := range scenarios {
		if sc.Task != string(ai.TaskHomeReview) {
			continue
		}
		measured++
		t.Run(sc.Name, func(t *testing.T) {
			reply, err := rightHomeReply(sc)
			if err != nil {
				t.Fatal(err)
			}
			prepared, err := factory.Prepare(json.RawMessage(sc.Fixture), json.RawMessage(sc.Expect.Answer))
			if err != nil {
				t.Fatalf("Prepare: %v", err)
			}
			trace, err := prepared.Run(context.Background(), fixedReply(reply))
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if got := prepared.Evaluate(trace); got.Result != aitasks.OutcomeAccepted {
				t.Fatalf("the reply the scenario calls right grades %q: %s\nreply: %s", got.Result, got.Detail, reply)
			}
		})
	}
	if measured < 2 {
		t.Fatalf("measured %d Home scenarios; the corpus should hold a morning and an update case at least", measured)
	}
}

// rightHomeReply leads with the expected first fact. Every other fact takes the
// first action its rules allow. A recorded pause waits until its date, and an
// unconstrained fact is routine.
func rightHomeReply(sc aicert.Scenario) (string, error) {
	var fixture homeScenarioFixture
	var want homeScenarioAnswer
	if err := json.Unmarshal(sc.Fixture, &fixture); err != nil {
		return "", fmt.Errorf("fixture: %w", err)
	}
	if err := json.Unmarshal(sc.Expect.Answer, &want); err != nil {
		return "", fmt.Errorf("answer: %w", err)
	}
	type decision struct {
		ID     string `json:"id"`
		Action string `json:"action"`
		Why    string `json:"why"`
		Review string `json:"review"`
	}
	var lead, rest []decision
	for i, fact := range fixture.Facts {
		d := decision{ID: fmt.Sprintf("f%d", i+1), Why: "Grounded in the visible facts."}
		switch allowed := want.Require[fact.ID]; {
		case fact.ID == want.First:
			d.Action = "act"
			if len(allowed) > 0 {
				d.Action = allowed[0]
			}
		case len(allowed) > 0:
			d.Action = allowed[0]
		case fact.WaitingUntil != "":
			d.Action = "wait"
		case slices.Contains(want.Forbid[fact.ID], "routine"):
			d.Action = "check"
		default:
			d.Action = "routine"
		}
		if d.Action == "wait" {
			d.Review = fact.WaitingUntil
		}
		if fact.ID == want.First {
			lead = append(lead, d)
		} else {
			rest = append(rest, d)
		}
	}
	first := ""
	if len(lead) > 0 {
		first = lead[0].ID
	}
	body, err := json.Marshal(map[string]any{"final": map[string]any{"first": first, "decisions": append(lead, rest...)}})
	return string(body), err
}

// TestHomeUpdateTwinsDifferOnlyByPrior holds each <moment>_update scenario to
// its <moment>_fresh twin: same clock, facts and answer, with prior the one
// difference. Otherwise a fresh-versus-update comparison measures two inputs.
func TestHomeUpdateTwinsDifferOnlyByPrior(t *testing.T) {
	census, err := compose.NewTaskCensus()
	if err != nil {
		t.Fatalf("building the task census: %v", err)
	}
	scenarios, err := aicert.LoadCorpus("aicert/corpus", census)
	if err != nil {
		t.Fatalf("LoadCorpus: %v", err)
	}
	byName := map[string]aicert.Scenario{}
	for _, sc := range scenarios {
		if sc.Task == string(ai.TaskHomeReview) {
			byName[sc.Name] = sc
		}
	}
	twins := 0
	for name, update := range byName {
		moment, isUpdate := strings.CutSuffix(name, "_update")
		fresh, paired := byName[moment+"_fresh"]
		if !isUpdate || !paired {
			continue
		}
		twins++
		var withPrior, without map[string]json.RawMessage
		if json.Unmarshal(update.Fixture, &withPrior) != nil || json.Unmarshal(fresh.Fixture, &without) != nil {
			t.Fatalf("%s: unreadable fixture", moment)
		}
		if _, ok := withPrior["prior"]; !ok {
			t.Errorf("%s carries no prior, so it is not an update", name)
		}
		delete(withPrior, "prior")
		if !reflect.DeepEqual(withPrior, without) || !bytes.Equal(update.Expect.Answer, fresh.Expect.Answer) {
			t.Errorf("%s and its fresh twin differ beyond prior", name)
		}
	}
	if twins == 0 {
		t.Fatal("no fresh and update twins found; the corpus needs one to compare an update with a fresh review")
	}
}
