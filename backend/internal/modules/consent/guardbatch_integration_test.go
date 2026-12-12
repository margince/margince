// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The batch answer must block wherever the contact page blocks. A stop held
// against an address alone, with no contact on it, is the case a read that
// matches contact_id misses.
func TestTheChannelGuardsAgreeWithTheContactGuardOnBlocks(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		stop string
		args func(e *qualifyingEnv) []any
	}{
		{"held against the contact", `INSERT INTO communication_suppression (contact_id, kind, source, captured_by, decided_by_level)
			VALUES ($1, 'subject_request', 'test', 'human:x', 'subject')`, func(e *qualifyingEnv) []any { return []any{e.contact} }},
		{"held against the address only", `INSERT INTO communication_suppression (address, kind, source, captured_by, decided_by_level)
			VALUES ($1, 'subject_request', 'test', 'human:x', 'subject')`, func(e *qualifyingEnv) []any { return []any{"Dana.Address@Example.Test"} }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := setupQualifying(t)
			if _, err := e.owner.Exec(e.ctx, `INSERT INTO contact_email (contact_id, email, is_primary, source, captured_by)
				VALUES ($1, 'dana.address@example.test', true, 'manual', 'human:x')`, e.contact); err != nil {
				t.Fatal(err)
			}
			before := batchEmail(t, e)
			if before.Verdict == VerdictBlocked {
				t.Fatalf("blocked before any stop: %+v", before)
			}
			if _, err := e.owner.Exec(e.ctx, c.stop, c.args(e)...); err != nil {
				t.Fatal(err)
			}
			single := e.verdictAt(t, time.Now().Add(-defaultReplyWindow), time.Now())
			batch := batchEmail(t, e)
			if single.State != VerdictBlocked {
				t.Fatalf("the contact guard answers %q, want blocked", single.State)
			}
			if batch.Verdict != VerdictBlocked || batch.ReasonCode != string(single.ReasonCode) {
				t.Errorf("the batch guard answers %+v, the contact guard %q %q", batch, single.State, single.ReasonCode)
			}
		})
	}
}

func batchEmail(t *testing.T, e *qualifyingEnv) ChannelGuard {
	t.Helper()
	var got ChannelGuards
	var found bool
	if err := e.store.db.Tx(e.ctx, func(tx pgx.Tx) error {
		m, err := ContactChannelGuardsTx(e.ctx, tx, []ids.UUID{e.contact.UUID})
		got, found = m[e.contact.UUID]
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("the contact is missing from the batch answer")
	}
	return got.Email
}
