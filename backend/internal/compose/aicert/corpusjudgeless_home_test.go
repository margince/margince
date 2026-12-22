// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/aicert"
	"github.com/margince/margince/backend/internal/compose/aitasks"
)

type homeFact struct {
	ID           string `json:"id"`
	WaitingUntil string `json:"waiting_until"`
}

type homeScenario struct {
	Facts   []homeFact `json:"facts"`
	First   string
	Require map[string][]string
	Forbid  map[string][]string
}

type homeDecision struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	Why    string `json:"why"`
	Review string `json:"review"`
}

// homeProofs derives each Home scenario's proof from its own expectation. The
// right reply leads with the expected fact and keeps every action rule. Each
// wrong reply breaks one rule and stays legal for the validator, so only the
// expectation can catch it.
func homeProofs(t *testing.T, scenarios map[string]aicert.Scenario) map[string]judgelessProof {
	t.Helper()
	out := map[string]judgelessProof{}
	for name, sc := range scenarios {
		if sc.Expect.Judged() || sc.Task != "home_review" {
			continue
		}
		var home homeScenario
		if err := json.Unmarshal(sc.Fixture, &home); err != nil {
			t.Fatalf("%s: fixture: %v", name, err)
		}
		if err := json.Unmarshal(sc.Expect.Answer, &home); err != nil {
			t.Fatalf("%s: answer: %v", name, err)
		}
		right := home.rightDecisions()
		proof := judgelessProof{correct: home.reply(right), wantWrong: aitasks.OutcomeWrongAnswer}
		proof.wrong = home.reply(home.wrongFirst(t, right))
		for _, broken := range home.brokenRules(right) {
			proof.alsoWrong = append(proof.alsoWrong, home.reply(broken))
		}
		out[name] = proof
	}
	return out
}

// rightDecisions gives every fact the first action its rules allow. A recorded
// pause waits until its date, and an unconstrained fact is routine.
func (h homeScenario) rightDecisions() []homeDecision {
	decisions := make([]homeDecision, len(h.Facts))
	for i, fact := range h.Facts {
		d := homeDecision{ID: fmt.Sprintf("f%d", i+1), Action: "routine", Why: "Grounded in the visible facts."}
		allowed := h.Require[fact.ID]
		switch {
		case len(allowed) > 0:
			d.Action = allowed[0]
		case fact.ID == h.First:
			d.Action = "act"
		case fact.WaitingUntil != "":
			d.Action = "wait"
		}
		if d.Action == "wait" {
			d.Review = fact.WaitingUntil
		}
		decisions[i] = d
	}
	return decisions
}

// wrongFirst leads with another unpaused fact and keeps the expected first fact
// as a check. With no other fact to lead, it demotes the expected one to routine.
func (h homeScenario) wrongFirst(t *testing.T, right []homeDecision) []homeDecision {
	t.Helper()
	wrong := slices.Clone(right)
	lead := h.index(h.First)
	for i, fact := range h.Facts {
		if fact.ID != h.First && fact.WaitingUntil == "" {
			wrong[i].Action = "act"
			if lead >= 0 {
				wrong[lead].Action = "check"
			}
			return wrong
		}
	}
	if lead < 0 {
		t.Fatalf("no fact can lead a wrong reply; add an unpaused fact")
	}
	wrong[lead].Action = "routine"
	return wrong
}

// brokenRules breaks each require and forbid rule in turn, on unpaused facts.
func (h homeScenario) brokenRules(right []homeDecision) [][]homeDecision {
	var out [][]homeDecision
	for id, allowed := range h.Require {
		if i := h.index(id); i >= 0 && h.Facts[i].WaitingUntil == "" {
			wrong := slices.Clone(right)
			wrong[i].Action = firstOutside(allowed, "routine", "check")
			out = append(out, wrong)
		}
	}
	for id, forbidden := range h.Forbid {
		i := h.index(id)
		if i < 0 || h.Facts[i].WaitingUntil != "" || id == h.First {
			continue
		}
		wrong := slices.Clone(right)
		switch {
		case slices.Contains(forbidden, "check"):
			wrong[i].Action = "check"
		case slices.Contains(forbidden, "act") && h.First != "":
			wrong[i].Action = "act"
		default:
			continue
		}
		out = append(out, wrong)
	}
	return out
}

func firstOutside(allowed []string, candidates ...string) string {
	for _, action := range candidates {
		if !slices.Contains(allowed, action) {
			return action
		}
	}
	return "act"
}

func (h homeScenario) index(id string) int {
	return slices.IndexFunc(h.Facts, func(f homeFact) bool { return f.ID == id })
}

// reply orders the leading act or check first and names it, as Home requires.
func (h homeScenario) reply(decisions []homeDecision) func([]string) string {
	return func([]string) string {
		ordered := slices.Clone(decisions)
		lead := slices.IndexFunc(ordered, func(d homeDecision) bool { return d.Action == "act" })
		first := ""
		if lead >= 0 {
			first = ordered[lead].ID
			ordered = slices.Concat(ordered[lead:lead+1], ordered[:lead], ordered[lead+1:])
		} else if at := h.index(h.First); at >= 0 && ordered[at].Action == "check" {
			first = ordered[at].ID
			ordered = slices.Concat(ordered[at:at+1], ordered[:at], ordered[at+1:])
		}
		body, err := json.Marshal(map[string]any{"final": map[string]any{"first": first, "decisions": ordered}})
		if err != nil {
			return ""
		}
		return string(body)
	}
}

// TestHomeUpdateTwinsDifferOnlyByPrior holds each <moment>_update scenario to
// its <moment>_fresh twin: same clock, facts and answer, with prior the one
// difference. Otherwise a fresh-versus-update comparison measures two inputs.
func TestHomeUpdateTwinsDifferOnlyByPrior(t *testing.T) {
	scenarios := loadShippedCorpus(t)
	twins := 0
	for name, update := range scenarios {
		moment, isUpdate := strings.CutSuffix(name, "_update")
		fresh, paired := scenarios[moment+"_fresh"]
		if update.Task != "home_review" || !isUpdate || !paired {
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
