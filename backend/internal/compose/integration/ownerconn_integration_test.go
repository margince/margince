// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"testing"
)

// Setup seeds through the test's shared owner session, so a test that asks for
// it afterwards opens no second one.
func TestSetupSeedsThroughTheSharedOwnerSession(t *testing.T) {
	t.Parallel()
	Setup(t)
	var sessions int
	if err := OwnerConn(t).QueryRow(context.Background(), `
		SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND usename = current_user`).Scan(&sessions); err != nil {
		t.Fatalf("counting the owner sessions: %v", err)
	}
	if sessions != 1 {
		t.Fatalf("the test holds %d owner sessions on its database, want the one Setup seeded through", sessions)
	}
}
