// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"errors"
	"os"
	"strings"
	"sync"
)

// ErrNotInPlan refuses a task whose feature slice this deployment does not serve.
var ErrNotInPlan = errors.New("ai: this feature is not in the workspace's plan")

// taskSlices names the slice each model task belongs to; a task not listed is AI assist.
var taskSlices = map[Task]string{
	"capture_classify": "email", "capture_confidentiality_verdict": "email",
	"capture_counterparty_verdict": "email", "owed_verdict": "email",
	"enrich": "enrich", "site_extract": "enrich", "site_fact_extract": "enrich",
	"site_triage": "enrich", "growth_fit": "enrich",
}

// servedSlices mirrors the deployment's MARGINCE_SLICES; nil serves every slice.
var servedSlices = sync.OnceValue(func() map[string]bool {
	raw := strings.TrimSpace(os.Getenv("MARGINCE_SLICES"))
	if raw == "" {
		return nil
	}
	served := map[string]bool{}
	for _, name := range strings.Split(raw, ",") {
		served[strings.TrimSpace(name)] = true
	}
	return served
})

func planAdmits(task Task) bool {
	served := servedSlices()
	if served == nil {
		return true
	}
	slice, ok := taskSlices[task]
	if !ok {
		slice = "ai"
	}
	return served[slice]
}
