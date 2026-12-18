// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/go-pdf/fpdf"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// carryingAnswer is a binding that takes the media types it names.
type carryingAnswer []string

func (carryingAnswer) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{Text: "ok"}, nil
}

func (c carryingAnswer) AttachmentMIMEs() []string { return c }

// journaledThenReplayed records one live call, asking carriage when ask says so,
// and returns the completer a replay of its journal line drives the case with.
func journaledThenReplayed(t *testing.T, live carryingAnswer, ask bool) aitasks.Completer {
	t.Helper()
	recorder := &recordingCompleter{next: live}
	if ask {
		recorder.AttachmentMIMEs()
	}
	if _, err := recorder.Complete(t.Context(), model.Request{Messages: []model.Message{{Role: roleUser, Content: "read it"}}}); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	evidence, err := recorder.evidence(runCalls{}, 0)
	if err != nil {
		t.Fatalf("evidence: %v", err)
	}
	line, err := json.Marshal(evidence)
	if err != nil {
		t.Fatalf("journaling: %v", err)
	}
	var read replayEvidence
	if err := json.Unmarshal(line, &read); err != nil {
		t.Fatalf("reading the journal back: %v", err)
	}
	return (&replayCompleter{evidence: &read}).forCase()
}

func TestAReplayTellsTheCaseWhatTheLiveBindingCarried(t *testing.T) {
	replay := journaledThenReplayed(t, carryingAnswer{"image/png", "application/pdf"}, true)

	carrier, ok := replay.(aitasks.Carrier)
	if !ok {
		t.Fatal("a journal whose case asked carriage must replay as a completer that answers it")
	}
	if got := carrier.AttachmentMIMEs(); !slices.Equal(got, []string{"image/png", "application/pdf"}) {
		t.Errorf("the replay answered %v, want what the live binding carried", got)
	}
}

func TestAReplayOfABindingThatCarriedNothingStillAnswers(t *testing.T) {
	carrier, ok := journaledThenReplayed(t, nil, true).(aitasks.Carrier)
	if !ok {
		t.Fatal("carrying nothing is an answer, and the replay must give it")
	}
	if got := carrier.AttachmentMIMEs(); len(got) != 0 {
		t.Errorf("the replay answered %v, want nothing carried", got)
	}
}

func TestAReplayOfACaseThatNeverAskedCannotSay(t *testing.T) {
	if _, ok := journaledThenReplayed(t, carryingAnswer{"application/pdf"}, false).(aitasks.Carrier); ok {
		t.Error("a journal from a case that never asked must replay on the fixture's own lane, as it ran")
	}
}

func TestTheRoutedCompleterAnswersWhatTheCandidateLaneCarries(t *testing.T) {
	router, _ := judgeOver(t, ai.NewFakeClient())
	completer := routedCompleter{router: router, task: ai.TaskSummarize}

	got := completer.AttachmentMIMEs()
	if !slices.Equal(got, router.AttachmentMIMEs(ai.TaskSummarize)) || !slices.Contains(got, "application/pdf") {
		t.Errorf("the completer answered %v, want the router's carriage for the task, which takes PDFs", got)
	}
}

func TestAPDFScenarioIsStampedOnBothLanesAndATextScenarioOnOne(t *testing.T) {
	census, err := compose.NewTaskCensus()
	if err != nil {
		t.Fatalf("building the task census: %v", err)
	}
	scenarios, err := LoadCorpus("corpus", census)
	if err != nil {
		t.Fatalf("loading the corpus: %v", err)
	}
	lanes := map[string]bool{}
	for _, sc := range scenarios {
		if sc.Task != string(ai.TaskDocumentExtract) || sc.Site != "fields" {
			continue
		}
		request, err := firstBuiltRequest(t.Context(), sc, census)
		if err != nil {
			t.Fatalf("%s: %v", sc.Name, err)
		}
		onFixtureLane, err := canonicalRequestDigest(request)
		if err != nil {
			t.Fatalf("%s: %v", sc.Name, err)
		}
		textLane, err := textLaneDigest(t.Context(), sc, census, onFixtureLane)
		if err != nil {
			t.Fatalf("%s: %v", sc.Name, err)
		}
		isPDF := strings.Contains(string(sc.Fixture), "application/pdf")
		if isPDF == (textLane == "") {
			t.Errorf("%s: a PDF fixture must add its text lane to the stamp and a text fixture must not; got %q", sc.Name, textLane)
		}
		lanes[sc.Name] = isPDF
	}
	if !slices.Contains(slices.Collect(maps.Values(lanes)), true) || !slices.Contains(slices.Collect(maps.Values(lanes)), false) {
		t.Fatalf("the corpus must hold a PDF and a text fixture on document_extract/fields for this test to say anything, got %v", lanes)
	}
}

func TestAScanScenarioIsStampedByTheTextLanesRefusal(t *testing.T) {
	census, err := compose.NewTaskCensus()
	if err != nil {
		t.Fatalf("building the task census: %v", err)
	}
	scenarios, err := LoadCorpus("corpus", census)
	if err != nil {
		t.Fatalf("loading the corpus: %v", err)
	}
	at := slices.IndexFunc(scenarios, func(sc Scenario) bool {
		return sc.Task == string(ai.TaskDocumentExtract) && strings.Contains(string(sc.Fixture), "application/pdf")
	})
	if at < 0 {
		t.Fatal("the corpus holds no PDF scenario on document_extract to turn into a scan")
	}
	scan := fpdf.New("P", "mm", "A4", "")
	scan.AddPage()
	scan.Rect(20, 20, 80, 40, "F")
	var raw bytes.Buffer
	if err := scan.Output(&raw); err != nil {
		t.Fatalf("building the scan: %v", err)
	}
	sc := scenarios[at]
	if sc.Fixture, err = json.Marshal(map[string]any{"mime": "application/pdf", "bytes": raw.Bytes(), "filename": "scan.pdf"}); err != nil {
		t.Fatalf("encoding the scan fixture: %v", err)
	}

	stamps, err := ScenarioStamps(t.Context(), []Scenario{sc}, census)
	if err != nil {
		t.Fatalf("a scan the text lane refuses must still be stamped, got %v", err)
	}
	if stamps[sc.Name] == "" {
		t.Errorf("the scan scenario has no stamp")
	}
}
