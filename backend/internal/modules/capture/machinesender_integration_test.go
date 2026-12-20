// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// Capture stamps once whether a sending system sent a received mail, from the
// sender's own address, so every reader asks the stored answer.
func TestCaptureMarksMailASendingSystemSent(t *testing.T) {
	t.Parallel()
	ctx, db := bootstrapInternalMailWorkspace(t, "acme.com")
	company, err := db.Workspace(ctx)
	if err != nil {
		t.Fatalf("the installation has no workspace: %v", err)
	}
	ws := company.UUID
	seat := seedSeat(ctx, t, db, "rep@acme.com", "active")
	for _, test := range []struct {
		name, from, direction string
		want                  bool
	}{
		{"a file-share notice", "drive-shares-dm-noreply@google.com", connector.DirectionInbound, true},
		{"a document comment reply address", "d+" + strings.Repeat("aorgB9", 34) + "@docs.google.com", connector.DirectionInbound, true},
		{"a delivery report", "mailer-daemon@googlemail.com", connector.DirectionInbound, true},
		{"a human's mail", "pat@client.io", connector.DirectionInbound, false},
		{"a human whose name holds a marker", "anna.notify.weber@client.io", connector.DirectionInbound, false},
		{"our mail to a no-reply address", "noreply@client.io", connector.DirectionOutbound, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			rec := mailRecord("machine-sender-"+test.name, test.from, test.from, "rep@acme.com")
			rec.Counterparty.Direction = test.direction
			fields, ok := rec.Fields.(capture.ActivityFields)
			if !ok {
				t.Fatal("a mail record carries ActivityFields")
			}
			fields.Direction = test.direction
			rec.Fields = fields
			ref, err := capture.NewSink(db).Upsert(capturedAs(ctx, ws, seat, rec))
			if err != nil {
				t.Fatal(err)
			}
			var machine bool
			if err := db.Tx(ctx, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx, `SELECT sender_is_machine FROM activity WHERE id=$1`, ref.ID).Scan(&machine)
			}); err != nil {
				t.Fatal(err)
			}
			if machine != test.want {
				t.Fatalf("sender_is_machine=%v, want %v", machine, test.want)
			}
		})
	}
}

func TestProviderFiledSenderStaysOnTheOwnerRow(t *testing.T) {
	t.Parallel()
	ctx, db := bootstrapInternalMailWorkspace(t, "acme.com")
	company, err := db.Workspace(ctx)
	if err != nil {
		t.Fatal(err)
	}
	const address = "rep@acme.com"
	seat := seedSeat(ctx, t, db, address, "active")
	for _, tc := range []struct {
		key, provider string
		sent          bool
		want          string
	}{
		{"login", "gmail", true, ""}, {"sent", "gmail", true, address}, {"unconfirmed", "gmail", false, ""}, {"folder", "imap", true, ""},
	} {
		if tc.key == "sent" {
			if err := db.Tx(ctx, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `INSERT INTO capture_connection (user_id,provider,status,credential_ref,account_label)
 VALUES (@seat,'gmail','connected','vault:test',@address)`, pgx.StrictNamedArgs{"seat": seat, "address": address})
				return err
			}); err != nil {
				t.Fatal(err)
			}
		}
		raw := []byte("Message-ID: <" + tc.key + "@acme.com>\r\nDate: Wed, 01 Jan 2025 12:00:00 +0000\r\nFrom: " + address + "\r\nTo: pat@client.io\r\nSubject: Review\r\n\r\nHello")
		msg, err := mailmap.Parse(raw, address)
		if err != nil {
			t.Fatal(err)
		}
		rec := msg.AttestSentByOwner(tc.sent).ToRecord(tc.provider, raw)
		ref, err := capture.NewSink(db).Upsert(capturedAs(ctx, company.UUID, seat, rec))
		if err != nil {
			t.Fatal(err)
		}
		if tc.sent && tc.key != "login" {
			second := "gmail"
			if tc.provider == "gmail" {
				second = "imap"
			}
			duplicate, err := capture.NewSink(db).Upsert(capturedAs(ctx, company.UUID, seat, msg.AttestSentByOwner(true).ToRecord(second, raw)))
			if err != nil || duplicate.ID != ref.ID {
				t.Fatalf("second import via %s: %v, same activity %t", second, err, duplicate.ID == ref.ID)
			}
		}
		var count int
		var from string
		if err := db.Tx(ctx, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*),coalesce(max(address) FILTER (WHERE user_id=@seat),'')
 FROM activity_participant WHERE activity_id=@id AND role='from'`, pgx.StrictNamedArgs{"seat": seat, "id": ref.ID}).Scan(&count, &from)
		}); err != nil {
			t.Fatal(err)
		}
		if count != 1 || from != tc.want {
			t.Errorf("%s: %d senders, address %q, want one with %q", tc.key, count, from, tc.want)
		}
	}
}
