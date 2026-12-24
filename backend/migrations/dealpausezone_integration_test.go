// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package migrations_test

import (
	"context"
	"testing"
)

// A deal's pause is read by everybody who reads the deal, so an owner's zone
// the database does not know reads as the installation's.
func TestADealPauseReadsAnUnknownOwnerZoneAsTheInstallations(t *testing.T) {
	t.Parallel()
	ownerDSN, _ := dsns(t)
	conn := connect(t, ownerDSN)
	headSchema(t, conn)

	for name, tc := range map[string]struct{ zone, want string }{
		"known":   {zone: "Asia/Tokyo", want: "2026-05-09 15:00:00"},
		"unknown": {zone: "Europe//Berlin", want: "2026-05-10 00:00:00"},
	} {
		var got string
		err := conn.QueryRow(context.Background(), `
			WITH owner AS (
				INSERT INTO app_user (email, display_name, timezone)
				VALUES ($1::text || '@example.test', $1, $2) RETURNING id)
			SELECT to_char(deal_pause_ends_at(jsonb_populate_record(NULL::deal,
				jsonb_build_object('owner_id', id, 'wait_until', '2026-05-10'))) AT TIME ZONE 'UTC',
				'YYYY-MM-DD HH24:MI:SS') FROM owner`, name, tc.zone).Scan(&got)
		if err != nil {
			t.Fatalf("%s zone: %v", name, err)
		}
		if got != tc.want {
			t.Errorf("%s zone: pause ends %s, want %s", name, got, tc.want)
		}
	}
}
