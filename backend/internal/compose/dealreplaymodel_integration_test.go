// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// The stand-in model of the replay. It proposes what the reference file
// scripts, for the scenario's own deal only, and counts its calls.

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// replayStageProbability is the Proposal stage's, where every scenario starts.
const replayStageProbability = 50

type replayStandIn struct {
	target string
	script []map[string]any
	calls  int
}

func (s *replayStandIn) Complete(_ context.Context, req model.Request) (model.Response, error) {
	prompt := req.System
	for _, message := range req.Messages {
		prompt += "\n" + message.Content
	}
	actions := []map[string]any{}
	if strings.Contains(prompt, "Deal: "+s.target+"\n") {
		s.calls++
		actions = append(actions, s.script...)
	}
	reply, err := json.Marshal(map[string]any{"actions": actions})
	if err != nil {
		return model.Response{}, err
	}
	return model.Response{Text: string(reply)}, nil
}

// propose sets what the next calls answer, naming records by their ids.
func (r *replayRun) propose(proposals []replayProposal) {
	r.t.Helper()
	r.lane.script = nil
	for _, p := range proposals {
		cited, known := r.mails[p.Cite]
		if !known {
			r.t.Fatalf("%s proposes from event %q, which was never logged", r.c.ID, p.Cite)
		}
		confidence := p.Confidence
		if confidence == 0 {
			confidence = 0.9
		}
		action := map[string]any{
			"kind": p.Do, "date": replayDated(p.Date, r.today), "amount": p.Amount, "currency": "",
			"quoted_words": replayDated(p.Quote, r.today), "probability": 0, "stage_id": "",
			"criteria": []map[string]string{}, "cited_activity_ids": []string{cited},
			"reason": "The buyer's words say so", "confidence": confidence,
		}
		switch p.Do {
		case "set_amount":
			action["currency"] = "EUR"
		case "set_probability":
			action["probability"] = replayStageProbability + p.Delta
		case "move_stage":
			action["stage_id"] = r.nextStage.String()
			action["criteria"] = r.citedCriteria(p, cited)
		}
		r.lane.script = append(r.lane.script, action)
	}
}

func (r *replayRun) citedCriteria(p replayProposal, cited string) []map[string]string {
	cites := []map[string]string{}
	for _, label := range r.c.Facts.Criteria {
		quote, met := p.Criteria[label]
		if !met {
			continue
		}
		cites = append(cites, map[string]string{
			"criterion_id": r.criteria[label], "activity_id": cited, "quoted_words": quote,
		})
	}
	return cites
}
