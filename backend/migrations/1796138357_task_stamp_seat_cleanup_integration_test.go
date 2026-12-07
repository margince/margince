// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package migrations_test

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/platform/dbmigrate"
	"github.com/margince/margince/backend/migrations"
)

// A member who became an agent or a read seat before the seat trigger existed
// kept the stamps they gave or held. The cleanup ends those and no other.
func TestATaskStampOfAReadSeatOrAgentIsClearedOnUpgrade(t *testing.T) {
	t.Parallel()
	ownerDSN, _ := dsns(t)
	conn := connect(t, ownerDSN)
	resetSchema(t, conn)
	ctx := context.Background()

	core, err := migrations.CoreHistory()
	if err != nil {
		t.Fatalf("loading core: %v", err)
	}
	if _, err := dbmigrate.Up(ctx, conn, namespaceThroughVersion(t, core, "1796128219")); err != nil {
		t.Fatalf("up: %v", err)
	}
	member := func(email, seat string, agent bool) string {
		return seedValue(t, conn, `INSERT INTO app_user (email, display_name, seat_type, is_agent)
			VALUES ($1, $1, $2, $3) RETURNING id::text`, email, seat, agent)
	}
	giver := member("giver@stamp.test", "full", false)
	assignee := member("assignee@stamp.test", "full", false)
	readGiver := member("read-giver@stamp.test", "read", false)
	agentGiver := member("agent-giver@stamp.test", "full", true)
	readAssignee := member("read-assignee@stamp.test", "read", false)
	agentAssignee := member("agent-assignee@stamp.test", "full", true)
	company := seedValue(t, conn, `INSERT INTO company (display_name, owner_id, source, captured_by)
		VALUES ('Acme', $1, 'seed', 'system') RETURNING id::text`, giver)
	stamp := func(subject, by, to string) {
		task := seedValue(t, conn, `INSERT INTO activity (kind, subject, assignee_id, source, captured_by)
			VALUES ('task', $1, $2, 'manual', 'system') RETURNING id::text`, subject, to)
		seedValue(t, conn, `INSERT INTO activity_link (activity_id, entity_type, company_id, work_given_by)
			VALUES ($1, 'company', $2, $3) RETURNING id::text`, task, company, by)
	}
	stamp("kept", giver, assignee)
	stamp("read giver", readGiver, assignee)
	stamp("agent giver", agentGiver, assignee)
	stamp("read assignee", giver, readAssignee)
	stamp("agent assignee", giver, agentAssignee)

	if _, err := dbmigrate.Up(ctx, conn, core); err != nil {
		t.Fatalf("migrating up: %v", err)
	}
	got := seedValue(t, conn, `SELECT coalesce(string_agg(a.subject, ',' ORDER BY a.subject), '')
		FROM activity_link l JOIN activity a ON a.id = l.activity_id WHERE l.work_given_by IS NOT NULL`)
	if got != "kept" {
		t.Errorf("stamped tasks after the upgrade: %q, want only %q", got, "kept")
	}
}
