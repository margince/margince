// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import (
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/ai"
)

// An unsure privacy check asks for a privacy review, so the stamp also walks the
// mail chain at a low confidence. Sure answers alone leave those requests unstamped.
func TestTheRouteStampWalksTheUnsureBranches(t *testing.T) {
	census, err := compose.NewTaskCensus()
	if err != nil {
		t.Fatal(err)
	}
	corpus, err := LoadCorpus("corpus", census)
	if err != nil {
		t.Fatal(err)
	}
	sure, all := map[string]bool{}, map[string]bool{}
	for _, sc := range corpus {
		if sc.Task != string(ai.TaskMailAssessment) {
			continue
		}
		rc, ok, err := routeCaseFor(sc, census)
		if err != nil || !ok {
			t.Fatalf("%s: routeCaseFor: %v %v", sc.Name, ok, err)
		}
		for _, walk := range stampPasses {
			pass := &stampMail{stampPass: walk}
			if _, err := rc.RunRoute(t.Context(), pass); err != nil && !errors.Is(err, errStampEnd) {
				t.Fatalf("%s: %v", sc.Name, err)
			}
			for _, request := range pass.requests {
				all[request] = true
				sure[request] = sure[request] || walk.confidence == 1
			}
		}
	}
	unsureOnly := 0
	for request := range all {
		if !sure[request] {
			unsureOnly++
		}
	}
	if unsureOnly == 0 {
		t.Errorf("the unsure passes reached no request the sure ones miss, over %d requests", len(all))
	}
}
