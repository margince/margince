// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import "time"

// The published record budgets. Changing one is a noted budget revision, never
// a bump made to turn a red run green.
const (
	// perf1RecordOpenBudget bounds opening a contact, company or deal.
	// PERF-1's other half, 300 ms perceived, is a browser measurement that
	// belongs to the throttled mobile profile (MOBILE-AC-2).
	perf1RecordOpenBudget = 100 * time.Millisecond
	// perf4RecordSaveBudget bounds a save/mutation (PERF-4).
	perf4RecordSaveBudget = 150 * time.Millisecond
)
