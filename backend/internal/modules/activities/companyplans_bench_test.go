// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration && bench

package activities

import "testing"

// busyAccount is the volume at which Postgres picks a real installation's
// plan for an account's reads. The gate holds the same rules on smallBusyAccount.
var busyAccount = busyAccountScale{busyMails: 5000, busyEmployees: 200, quietMails: 40000, quietEmployees: 3800}

func TestABusyAccountsDocumentsListStartsFromTheAccount(t *testing.T) {
	checkDocumentsListStartsFromTheAccount(t, busyAccount)
}

func TestTheAccountReachWalkNeverScansEveryActivity(t *testing.T) {
	checkAccountReachWalk(t, busyAccount)
}

func TestCollapsedCompanyHistoryDoesNotRescanTheActivityTableForEachGroup(t *testing.T) {
	checkCollapsedHistoryHydration(t, busyAccount)
}
