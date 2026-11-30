// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration && bench

package contacts

import "testing"

// At a fifth of this background the planner reads a suffix domain's every
// row, so only this size shows the plan a real installation gets. The gate
// holds the same reads on a small seed in historyreadplans_integration_test.go.
func TestHistoryReadsSeekPastAnUnrelatedInstallation(t *testing.T) {
	checkHistoryReads(t, historyScale{background: 100000, hot: 2000, meetings: 20000, channel: 20000})
}
