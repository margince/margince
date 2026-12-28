// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func TestOnlyAnOpenUnroutedTaskNobodyHoldsIsTakeable(t *testing.T) {
	task := func(mutate func(*commonapi.Activity)) commonapi.Activity {
		a := commonapi.Activity{Kind: commonapi.ActivityKindTask}
		mutate(&a)
		return a
	}
	system := func(a *commonapi.Activity, source string) { a.SourceSystem = &source }
	for name, tc := range map[string]struct {
		activity commonapi.Activity
		want     bool
	}{
		"a hand-made unassigned task": {task(func(*commonapi.Activity) {}), true},
		"a note":                      {commonapi.Activity{Kind: commonapi.ActivityKindNote}, false},
		"a done task":                 {task(func(a *commonapi.Activity) { a.IsDone = new(true) }), false},
		"a privacy request task":      {task(func(a *commonapi.Activity) { system(a, provenance.PrivacyRequestTaskSource) }), false},
		"a lead SLA task":             {task(func(a *commonapi.Activity) { system(a, provenance.LeadSLATaskSource) }), false},
		"an assurance task":           {task(func(a *commonapi.Activity) { system(a, provenance.AssuranceTaskSource) }), false},
		"a quiet-account reminder":    {task(func(a *commonapi.Activity) { system(a, provenance.NoActivityReminderSource) }), false},
		"a website inquiry task": {task(func(a *commonapi.Activity) {
			system(a, provenance.WebsiteInquirySource)
			a.SourceId = new("submission-1")
		}), false},
		"a task from a caller's own system": {task(func(a *commonapi.Activity) { system(a, "crm_import_x") }), true},
	} {
		if got := TakeableTask(tc.activity); got != tc.want {
			t.Errorf("%s: takeable = %v, want %v", name, got, tc.want)
		}
	}
}
