// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import "testing"

// servedModelCases is the switch rule as a table; the integration lane runs the
// same rows through switchedModelSQL so Go and Postgres cannot disagree.
// Held by: TestTheSwitchQueryAgreesWithSameServedModel (backend/internal/modules/ai/answeredmodel_integration_test.go)
var servedModelCases = []struct {
	name          string
	bound, served string
	same          bool
}{
	{"the bound model itself", "typesafe/jev-1.13", "typesafe/jev-1.13", true},
	{"a compact dated version", "typesafe/jev-1.13", "typesafe/jev-1.13-20260917", true},
	{"an ISO dated version", "gpt-5.4-mini", "gpt-5.4-mini-2026-09-17", true},
	{"a Vertex-style dated version", "claude-sonnet-5-5", "claude-sonnet-5-5@20260917", true},
	{"another model", "gemini-3.5-flash", "gemini-3.6-flash", false},
	{"a numbered build is not a date", "gemini-3.5-flash", "gemini-3.5-flash-001", false},
	{"another dated release of a dated binding", "gpt-5.4-mini-2026-09-17", "gpt-5.4-mini-2026-10-01", false},
	{"a date inside the name is no suffix", "model-20260917-large", "model-20260917-large-v2", false},
	{"a dated version of another model", "jev-1.13", "jev-1.14-20260917", false},
}

func TestSameServedModelCountsOnlyAnotherModelAsASwitch(t *testing.T) {
	t.Parallel()
	for _, c := range servedModelCases {
		if got := SameServedModel(c.bound, c.served); got != c.same {
			t.Errorf("%s: SameServedModel(%q, %q) = %v, want %v", c.name, c.bound, c.served, got, c.same)
		}
	}
}
