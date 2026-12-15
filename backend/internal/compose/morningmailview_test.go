// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

// The morning mail lists the Other work Home counts as due today. A decision
// that expires in two days is in it, and a task due then is not.
func TestTheMorningMailListsADecisionThatExpiresLater(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)
	later := now.AddDate(0, 0, 2)
	home := crmcontracts.HomeDeals{OtherWork: []crmcontracts.WorklistItem{
		{Id: "approval", Source: crmcontracts.WorklistItemSourceApproval, Category: "decisions", DueAt: &later},
		{Id: "task", Source: crmcontracts.WorklistItemSourceTask, Category: "tasks", DueAt: &later},
	}}
	got := morningWork(home, now, time.UTC)
	if len(got) != 1 || got[0].Id != "approval" {
		t.Errorf("morning work = %v, want only the decision", got)
	}
}
