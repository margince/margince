// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// holdSnapshot checks the stored core answer schema of an overridable site
// equals what its request sends with the per-call enums left open.
func holdSnapshot(t *testing.T, task ai.Task, site string, sent json.RawMessage) {
	t.Helper()
	stored, ok := ai.CoreAnswerSchema(task, site)
	if !ok {
		t.Fatalf("no stored core schema for %s/%s", task, site)
	}
	var want, got any
	if err := json.Unmarshal(sent, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(stored, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("siteschemas/%s.%s.json is out of date:\nsent   %s\nstored %s", task, site, sent, stored)
	}
}

func TestTheClassifyCoreSchemaSnapshotMatchesTheSchemaTheSiteSends(t *testing.T) {
	holdSnapshot(t, ai.TaskCaptureClassify, classifySite, classifySchema(nil))
}

func TestTheTagSuggestCoreSchemaSnapshotMatchesTheSchemaTheSiteSends(t *testing.T) {
	holdSnapshot(t, ai.TaskTagSuggest, tagSuggestSite, tagSuggestSchema(nil, nil))
}

func TestTheOwedCoreSchemaSnapshotMatchesTheSchemaTheSiteSends(t *testing.T) {
	holdSnapshot(t, ai.TaskOwedVerdict, owedSite, owedSchema(nil))
}

func TestTheSettleCoreSchemaSnapshotMatchesTheSchemaTheSiteSends(t *testing.T) {
	holdSnapshot(t, ai.TaskRequestSettlement, settleSite, settleSchema(nil))
}

func TestTheStageEvidenceCoreSchemaSnapshotMatchesTheSchemaTheSiteSends(t *testing.T) {
	holdSnapshot(t, ai.TaskStageEvidenceExtract, stageEvidenceSite, stageEvidenceSchema(nil, nil))
}

func TestTheTranscriptCoreSchemaSnapshotMatchesTheSchemaTheSiteSends(t *testing.T) {
	holdSnapshot(t, ai.TaskTranscriptPropose, transcriptSite, transcriptSchema())
}

func TestTheOverridableRequestsNameTheirSite(t *testing.T) {
	if got := classifyRequest(nil).Site; got != classifySite {
		t.Fatalf("classify request names site %q", got)
	}
	if got := tagSuggestRequest(nil, nil).Site; got != tagSuggestSite {
		t.Fatalf("tag suggest request names site %q", got)
	}
	if got := owedRequest(nil).Site; got != owedSite {
		t.Fatalf("owed request names site %q", got)
	}
	if got := settleRequest(nil).Site; got != settleSite {
		t.Fatalf("settle request names site %q", got)
	}
	if got := stageEvidenceRequest(nil, nil, "en").Site; got != stageEvidenceSite {
		t.Fatalf("stage evidence request names site %q", got)
	}
	if got := transcriptRequest(ids.UUID{}, nil, "", "en", nil, meetingEvidence{}).Site; got != transcriptSite {
		t.Fatalf("transcript request names site %q", got)
	}
}
