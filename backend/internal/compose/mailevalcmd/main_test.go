// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/maileval"
)

func TestSealedReportDoesNotPrintMessageKeys(t *testing.T) {
	const sample = `{
 "Sources":[{"Key":"opaque-key","Thread":"thread-key","Digest":"v1","At":"2025-05-10T10:30:00Z","Direction":"inbound"}],
 "Reference":{"opaque-key":{"Work":"work","Privacy":"permitted","Action":"yes"}},
 "Incumbent":{"Policy":"old","Model":"pinned"},
 "Candidate":{"Policy":"new","Model":"pinned","Answers":{"opaque-key":{
 "Digest":"v1","Work":"yes","Protected":"no","Review":"yes","Action":"abstain","Attempts":[{"CostMicros":120}]}}}
 }`
	var output bytes.Buffer
	if err := run([]string{"seal"}, strings.NewReader(sample), &output); err != nil {
		t.Fatal(err)
	}
	input := `{"Sample":` + sample + `,"Seal":` + output.String() + "}"
	path := filepath.Join(t.TempDir(), "seal.json")
	if err := os.WriteFile(path, output.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	output.Reset()
	if err := run([]string{"compare", path}, strings.NewReader(input), &output); err != nil {
		t.Fatal(err)
	}
	var result maileval.Comparison
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.MissingBaseline != 1 || result.Candidate.TrueWork != 1 || result.Candidate.ActionAbstentions != 1 || result.Candidate.Metrics["requests"].Pass || strings.Contains(output.String(), "opaque-key") {
		t.Fatal("incorrect or identifying scorecard")
	}
	for _, invalid := range []string{input + "{}", strings.Replace(input, "opaque-key", "changed", 1), strings.Replace(input, "Thread", "RawBody", 1)} {
		if err := run([]string{"compare", path}, strings.NewReader(invalid), &output); err == nil {
			t.Error("accepted invalid input")
		}
	}
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"compare", path}, strings.NewReader(input), &output); err == nil {
		t.Fatal("accepted replaced archive")
	}
}

func TestScreenReadsEvidenceWithoutLabels(t *testing.T) {
	const archive = `[{
 "Features":{"cal":true,"from":true},"Meta":{"calendar":true},"Safe":true,
 "Language":{},"Style":{},"Tags":{},"Hints":{},"History":{},"Relations":{},
 "Subject":{},"Cues":{},"Intent":[] }]`
	var output bytes.Buffer
	if err := run([]string{"screen"}, strings.NewReader(archive), &output); err != nil {
		t.Fatal(err)
	}
	var results []maileval.Screen
	if err := json.Unmarshal(output.Bytes(), &results); err != nil || len(results) != 1 || results[0].Work || results[0].Action || !results[0].Protected {
		t.Fatalf("calendar screen %v %v", results, err)
	}
	labeled := strings.Replace(archive, `"Safe"`, `"Reference":"work","Safe"`, 1)
	output.Reset()
	if err := run([]string{"screen"}, strings.NewReader(labeled), &output); err == nil || output.Len() != 0 {
		t.Fatal("accepted a reference judgment as evidence")
	}
}

func TestRouteComparesTheWholeBillWithoutReferenceLabels(t *testing.T) {
	const archive = `{
 "RetainedMicros": 17,
 "Rows": [{
   "Local": {"Readable":true,"Role":"direct","Direction":"inbound","Flags":{}},
   "Calls": {
     "decision":{"Vote":{"Work":"yes","Protection":"no","Action":"no"},
                 "Attempts":[{"CostMicros":4}]}
   }
 }]
}`
	var output bytes.Buffer
	if err := run([]string{"route"}, strings.NewReader(archive), &output); err != nil {
		t.Fatal(err)
	}
	var report maileval.RouteReport
	if err := json.Unmarshal(output.Bytes(), &report); err != nil || report.TotalMicros != 21 || report.Attempts != 1 ||
		len(report.Rankings) != 1 || report.Rankings[0].Work != "yes" {
		t.Fatalf("mail replay: %+v %v", report, err)
	}
	for _, invalid := range []string{
		strings.Replace(archive, `"Local"`, `"Reference":"work","Local"`, 1),
		strings.Replace(archive, `"CostMicros":4`, `"CostMicros":5`, 1),
		strings.Replace(archive, `"CostMicros":4`, `"CostMicros":null`, 1),
	} {
		output.Reset()
		if err := run([]string{"route"}, strings.NewReader(invalid), &output); err == nil || output.Len() > 0 {
			t.Fatal("returned a report for a labeled, over-budget or unpriced sample")
		}
	}
}
