// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"strings"
	"testing"
)

func TestTheWorkerCheckRefusesAReserveThatLeavesBulkJobsFewerThanTwoConnections(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	args := []string{"--check-config", "--dsn", "postgres://localhost/margince_test", "--worker-max-connections", "10", "--job-bulk-reserved-connections", "9"}
	checked, err := checkWorkerConfig(args, nil, &out)
	if !checked || err == nil || !strings.Contains(err.Error(), "jobs.bulk_reserved_connections is 9") {
		t.Fatalf("checked %v, err %v; want the reserve refused by the config check", checked, err)
	}
}
