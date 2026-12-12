// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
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
			VALUES ($1, 'subject_request', 'test', 'human:x', 'subject')`, func(e *qualifyingEnv) []any { return []any{"dana.address@example.test"} }},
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
			// The send path reads the stops with the recipient's address. The
			// contact page passes none, so an address-only stop is the case where
			// only the send path is the reference.
			var sendStop liveStop
			var binds bool
			if err := e.store.db.Tx(e.ctx, func(tx pgx.Tx) error {
				stops, err := liveSuppression(e.ctx, tx, e.contact.String(), connector.Recipient{Email: "dana.address@example.test"})
				if err != nil {
					return err
				}
				sendStop, binds, err = stopBindingPurpose(stops, e.correspondence)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if !binds {
				t.Fatal("the send path does not stop the address")
			}
			batch := batchEmail(t, e)
			if batch.Verdict != VerdictBlocked || batch.ReasonCode != suppressionReasonCode(sendStop.Kind) {
				t.Errorf("the batch guard answers %+v, the send path stops with %q", batch, sendStop.Kind)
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
