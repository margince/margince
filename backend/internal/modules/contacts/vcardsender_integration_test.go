// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

// A mailed card names whoever its author chose, so it rewrites an existing
// contact only when that contact sent the mail. Any other card for the contact
// waits for a human, who sees it as a proposal and not as a write.

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const cardForPetra = `BEGIN:VCARD
VERSION:3.0
FN:Petra Post
EMAIL;TYPE=INTERNET:petra@briefkasten.example
TEL;TYPE=WORK,VOICE:+49 30 5556677
END:VCARD
`

// seedMailFrom writes an inbound workspace-readable message from one address.
func seedMailFrom(ctx context.Context, t *testing.T, e *dedupeEnv, from string, authenticated bool) ids.UUID {
	t.Helper()
	activity := ids.NewV7()
	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO activity (id, kind, subject, body, direction, occurred_at, source_system, source_id,
			                      source, captured_by, audience, inbound_sender_authenticated)
			VALUES ($1, 'email', 'a card', 'attached', 'inbound', now(), 'gmail', $2, 'gmail:test',
			        'connector:gmail', 'workspace', $3)`,
			activity, activity.String(), authenticated); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO activity_participant (activity_id, address, role) VALUES ($1, $2, 'from')`, activity, from)
		return err
	}); err != nil {
		t.Fatalf("seeding a message from %s: %v", from, err)
	}
	return activity
}

func (e *dedupeEnv) importCardFrom(ctx context.Context, t *testing.T, card string, source ids.UUID) VCardResult {
	t.Helper()
	entries, err := ParseVCards(strings.NewReader(card))
	if err != nil {
		t.Fatalf("parsing the card: %v", err)
	}
	results, err := e.store.ImportVCardsFromMessage(ctx, entries, source)
	if err != nil || len(results) != 1 {
		t.Fatalf("importing the card: %+v, %v", results, err)
	}
	return results[0]
}

func (e *dedupeEnv) liveNumbersOf(ctx context.Context, t *testing.T, contact ids.ContactID) int {
	t.Helper()
	var n int
	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM contact_phone WHERE contact_id = $1 AND archived_at IS NULL`, contact).Scan(&n)
	}); err != nil {
		t.Fatalf("counting phones: %v", err)
	}
	return n
}

func TestAMailedCardWritesTheContactOnlyWhenTheContactSentIt(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	petra := e.seedContact(ctx, t, "Petra Post", []string{"petra@briefkasten.example"}, nil)

	for name, source := range map[string]ids.UUID{
		"another sender's authenticated mail":    seedMailFrom(ctx, t, e, "mallory@elsewhere.example", true),
		"the contact's own unauthenticated mail": seedMailFrom(ctx, t, e, "petra@briefkasten.example", false),
	} {
		got := e.importCardFrom(ctx, t, cardForPetra, source)
		if got.Outcome != VCardNeedsReview || got.ContactID == nil || *got.ContactID != petra {
			t.Errorf("%s: outcome %q contact %v, want needs_review naming Petra", name, got.Outcome, got.ContactID)
		}
		if n := e.liveNumbersOf(ctx, t, petra); n != 0 {
			t.Errorf("%s: Petra holds %d numbers, want the card unwritten", name, n)
		}
	}

	own := seedMailFrom(ctx, t, e, "petra@briefkasten.example", true)
	got := e.importCardFrom(ctx, t, cardForPetra, own)
	if got.Outcome != VCardUpdated || got.ContactID == nil || *got.ContactID != petra {
		t.Fatalf("the contact's own authenticated mail: outcome %q contact %v, want updated", got.Outcome, got.ContactID)
	}
	if n := e.liveNumbersOf(ctx, t, petra); n != 1 {
		t.Errorf("Petra holds %d numbers, want the one her own card states", n)
	}
}
