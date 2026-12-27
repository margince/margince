// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture_test

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// A recipient address too long for the index costs its own row, not the mail.
func TestAnUnindexableRecipientDoesNotStopTheMail(t *testing.T) {
	t.Parallel()
	ctx, db := bootstrapInternalMailWorkspace(t, "ours.test")
	company, err := db.Workspace(ctx)
	if err != nil {
		t.Fatalf("the installation has no workspace: %v", err)
	}
	seat := seedSeat(ctx, t, db, "rep@ours.test", "active")

	// Random text, so the index cannot compress it under its limit.
	local := make([]byte, 6000)
	for i := range local {
		local[i] = byte('a' + rand.IntN(26))
	}
	rec := threadMail("bound-thread", 1, time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC))
	rec.Participants = connector.CapParticipants([]connector.MessageParticipant{
		{Email: "eli@client.test", Role: connector.ParticipantRoleTo},
		{Email: string(local) + "@client.test", Role: connector.ParticipantRoleCC},
	}).Participants
	if _, err := capture.NewSink(db).Upsert(capturedAs(ctx, company.UUID, seat, rec)); err != nil {
		t.Fatalf("Upsert: %v", err)
	}

	var kept, long int
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE p.address = 'eli@client.test'),
			count(*) FILTER (WHERE length(p.address) > $1)
			FROM activity_participant p JOIN activity a ON a.id = p.activity_id
			WHERE a.source_id = 'settled-1'`, connector.MaxIndexedAddressBytes).Scan(&kept, &long)
	}); err != nil {
		t.Fatal(err)
	}
	if kept != 1 || long != 0 {
		t.Errorf("kept %d ordinary and %d oversized participants, want 1 and 0", kept, long)
	}
}
