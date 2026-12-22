// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The contact stays live throughout, so only the address's own removal can bring the verdict back.
func TestARemovedAddressNoLongerOutranksANoiseVerdict(t *testing.T) {
	t.Parallel()
	const sender = "lena@loud-offers.example"
	env := newCaptureEnv(t)
	owner, store := ownerDeskCtx(env.e), contacts.NewStore(compose.InstallationDB(env.e.Pool))
	engine := compose.NewCounterpartyVerdictEngine(env.e.Pool, kindVerdict{kind: capturemod.KindSpam}, compose.CaptureConfig{}, quietLog())
	keepsText := func(when string, want int) {
		t.Helper()
		if err := engine.RedactNoiseWorkspace(context.Background(), 0, 0); err != nil {
			t.Fatalf("redaction sweep: %v", err)
		}
		if n := countRows(t, env.e, `SELECT count(*) FROM activity WHERE source_id = 'judged@loud-offers.example'
			AND archived_at IS NOT NULL AND body IS NOT NULL`); n != want {
			t.Errorf("%s: %d hidden messages keep their text, want %d", when, n, want)
		}
	}
	filed := func(when, messageID string, want int) {
		t.Helper()
		env.sync(t, email(sender, "Lena Loud", captureOwner, messageID, ""))
		if n := countRows(t, env.e, `SELECT count(*) FROM activity a JOIN activity_link l ON l.activity_id = a.id
			WHERE a.source_id = '`+messageID+`' AND l.contact_id IS NOT NULL`); n != want {
			t.Errorf("%s: the next message is filed under %d contacts, want %d", when, n, want)
		}
	}

	env.sync(t, emailWithListUnsub(sender, "Lena Loud", "judged@loud-offers.example"))
	if err := engine.RunWorkspace(context.Background(), 0); err != nil {
		t.Fatalf("verdict pass: %v", err)
	}
	typed, err := store.QuickCapture(owner, contacts.QuickCaptureInput{FullName: "Lena Loud", Email: new(sender)})
	if err != nil {
		t.Fatalf("typing the contact in: %v", err)
	}
	keepsText("while the contact holds the address", 1)
	filed("while the contact holds the address", "held@loud-offers.example", 1)

	if _, err := store.UpdateContact(owner, ids.From[ids.ContactKind](ids.UUID(typed.Contact.Id)),
		contacts.UpdateContactInput{Emails: []contacts.ContactEmailInput{}}); err != nil {
		t.Fatalf("removing the address: %v", err)
	}
	keepsText("after the address was removed", 0)
	filed("after the address was removed", "removed@loud-offers.example", 0)
}
