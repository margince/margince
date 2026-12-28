// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/aicert"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// brokenReply answers every request with a reply no step parses.
type brokenReply struct{}

func (brokenReply) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{FinishReason: "stop", Text: "not a step"}, nil
}

// The runner refuses a Home review over its input limit before any model sees
// it. A day that grew past the limit would spend a paid run on nothing.
func TestEveryHomeDayReachesTheModel(t *testing.T) {
	census, err := compose.NewTaskCensus()
	if err != nil {
		t.Fatalf("building the task census: %v", err)
	}
	scenarios, err := aicert.LoadCorpus("corpus", census)
	if err != nil {
		t.Fatalf("loading the corpus: %v", err)
	}
	days := 0
	for _, sc := range scenarios {
		if ai.Task(sc.Task) != ai.TaskHomeReview {
			continue
		}
		days++
		factory, bound := census.CaseFor(ai.Task(sc.Task), sc.Site)
		if !bound {
			t.Fatalf("%s names site %s, which no case is bound to", sc.Name, sc.Site)
		}
		prepared, err := factory.Prepare(json.RawMessage(sc.Fixture), json.RawMessage(sc.Expect.Answer))
		if err != nil {
			t.Fatalf("%s: %v", sc.Name, err)
		}
		if _, err := prepared.Run(t.Context(), brokenReply{}); err != nil {
			t.Errorf("%s never reached the model: %v", sc.Name, err)
		}
	}
	if days == 0 {
		t.Fatal("the corpus holds no Home day")
	}
}
