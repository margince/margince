// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"encoding/json"
	"regexp"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/clocktest"
)

// seatKeyedOnAMailContact is an index condition that takes the seat's contact
// from the mail in hand. The planner may name the contact by either branch.
var seatKeyedOnAMailContact = regexp.MustCompile(`contact_id = \w+\.contact_id`)

// stakeholderPlanNode is the part of an EXPLAIN (FORMAT JSON) node this test reads.
type stakeholderPlanNode struct {
	Alias     string                `json:"Alias"`      //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	IndexCond string                `json:"Index Cond"` //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
	Plans     []stakeholderPlanNode `json:"Plans"`      //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
}

func (n stakeholderPlanNode) walk(visit func(stakeholderPlanNode)) {
	visit(n)
	for _, child := range n.Plans {
		child.walk(visit)
	}
}

// The backfill's candidate list reaches a seat through the mail's own
// contacts. The other way round, the contact subquery ran once per seat and
// mail, past the statement timeout. Sequential scans are off so a test-sized
// table cannot hide the shape. The close phase is left out: its one deal has
// few seats, so starting from them is right.
func TestTheStakeholderMailListReachesASeatByTheMailsContact(t *testing.T) {
	t.Parallel()
	owner := ownerConn(t)
	ctx := context.Background()
	// The seed and its statistics live in one transaction that is rolled back.
	// Replica mode skips the foreign keys, so a seat needs no deal or contact.
	tx, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Errorf("rolling back the seed: %v", err)
		}
	}()
	// The planner prices the seat lookup from the statistics. A long mail
	// history with a few hundred seats is the shape where the order matters.
	for _, step := range []string{
		`SET LOCAL session_replication_role = replica`,
		`INSERT INTO activity (kind, subject, source, captured_by, occurred_at)
		SELECT 'email', 'plan seed ' || g, 'manual', 'connector:imap', now() - (g || ' minutes')::interval
		  FROM generate_series(1, 5000) g`,
		`INSERT INTO activity_participant (activity_id, contact_id, role, address)
		SELECT a.id, uuidv7(), 'to', 'plan-' || a.id || '@example.test' FROM activity a WHERE a.subject LIKE 'plan seed %'`,
		`INSERT INTO relationship (kind, deal_id, contact_id, role, source, captured_by)
		SELECT 'deal_stakeholder', uuidv7(), uuidv7(), 'champion', 'manual', 'human:test' FROM generate_series(1, 1000)`,
		`ANALYZE activity`, `ANALYZE activity_participant`, `ANALYZE relationship`,
		`SET LOCAL enable_seqscan = off`,
	} {
		if _, err := tx.Exec(ctx, step); err != nil {
			t.Fatalf("seeding the plan: %v", err)
		}
	}
	since := clocktest.Now(t).Add(-120 * 24 * time.Hour)
	for _, phase := range []struct {
		name  string
		query string
		args  []any
	}{
		{"the open phase", stakeholderMailSQL(``) + ` AND a.occurred_at > $1`, []any{since}},
	} {
		name := phase.name
		var raw []byte
		if err := tx.QueryRow(ctx, `EXPLAIN (FORMAT JSON) `+phase.query, phase.args...).Scan(&raw); err != nil {
			t.Fatalf("%s: planning: %v", name, err)
		}
		var plans []struct {
			Plan stakeholderPlanNode `json:"Plan"` //nolint:tagliatelle // Postgres's EXPLAIN key, not ours to rename
		}
		if err := json.Unmarshal(raw, &plans); err != nil || len(plans) != 1 {
			t.Fatalf("%s: reading the plan: %v (%d plans)", name, err, len(plans))
		}
		var keyed int
		plans[0].Plan.walk(func(n stakeholderPlanNode) {
			if n.Alias == "seat" && seatKeyedOnAMailContact.MatchString(n.IndexCond) {
				keyed++
			}
		})
		if keyed == 0 {
			t.Errorf("%s: no seat lookup is keyed on the mail's contact:\n%s", name, raw)
		}
	}
}
