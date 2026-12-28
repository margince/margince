// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	loudSender = "lena@loud-offers.example"
	loudMail   = "judged@loud-offers.example"
)

// loudSenderEnv holds one hidden message from a disowned sender whose address a contact then takes.
type loudSenderEnv struct {
	captureEnv
	engine  *compose.CounterpartyVerdictEngine
	contact ids.ContactID
}

func hiddenThenTypedIn(t *testing.T, raw []byte, disown func(captureEnv, *compose.CounterpartyVerdictEngine) error) loudSenderEnv {
	t.Helper()
	env := newCaptureEnv(t)
	engine := compose.NewCounterpartyVerdictEngine(env.e.Pool, kindVerdict{kind: capturemod.KindSpam}, compose.CaptureConfig{}, quietLog())
	env.sync(t, raw)
	if err := disown(env, engine); err != nil {
		t.Fatalf("disowning the sender: %v", err)
	}
	typed, err := contacts.NewStore(compose.InstallationDB(env.e.Pool)).QuickCapture(env.e.AsFullUser(),
		contacts.QuickCaptureInput{FullName: "Lena Loud", Email: new(loudSender)})
	if err != nil {
		t.Fatalf("typing the contact in: %v", err)
	}
	return loudSenderEnv{captureEnv: env, engine: engine, contact: ids.From[ids.ContactKind](ids.UUID(typed.Contact.Id))}
}

func judgedNoise(_ captureEnv, engine *compose.CounterpartyVerdictEngine) error {
	return engine.RunWorkspace(context.Background(), 0)
}

func keptOut(env captureEnv, engine *compose.CounterpartyVerdictEngine) error {
	if _, err := capturemod.NewSenderOverrideStore(compose.InstallationDB(env.e.Pool)).
		Set(ownerDeskCtx(env.e), loudSender, capturemod.OverrideKeepOut); err != nil {
		return err
	}
	return engine.HideNoiseStragglersWorkspace(context.Background())
}

func (l loudSenderEnv) removeAddress(t *testing.T) {
	t.Helper()
	if _, err := contacts.NewStore(compose.InstallationDB(l.e.Pool)).UpdateContact(ownerDeskCtx(l.e), l.contact,
		contacts.UpdateContactInput{Emails: []contacts.ContactEmailInput{}}); err != nil {
		t.Fatalf("removing the address: %v", err)
	}
}

// sweepLeaves runs the redaction sweep and wants this many hidden messages to keep their text.
func (l loudSenderEnv) sweepLeaves(t *testing.T, when string, window time.Duration, want int) {
	t.Helper()
	if err := l.engine.RedactNoiseWorkspace(context.Background(), window, 0); err != nil {
		t.Fatalf("redaction sweep: %v", err)
	}
	if n := countRows(t, l.e, `SELECT count(*) FROM activity WHERE source_id = '`+loudMail+`'
		AND archived_at IS NOT NULL AND body IS NOT NULL`); n != want {
		t.Errorf("%s: %d hidden messages keep their text, want %d", when, n, want)
	}
}

func (l loudSenderEnv) nextMessageIsFiled(t *testing.T, when, messageID string, want int) {
	t.Helper()
	l.sync(t, email(loudSender, "Lena Loud", captureOwner, messageID, ""))
	stored := `SELECT count(*) FROM activity a WHERE a.source_id = '` + messageID + `'`
	if n := countRows(t, l.e, stored); n != 1 {
		t.Fatalf("%s: the next message is stored %d times, want 1", when, n)
	}
	if n := countRows(t, l.e, stored+` AND EXISTS (SELECT 1 FROM activity_link l
		WHERE l.activity_id = a.id AND l.contact_id IS NOT NULL)`); n != want {
		t.Errorf("%s: %d next messages are filed under a contact, want %d", when, n, want)
	}
}

// The contact stays live throughout, so only the address's own removal can bring the verdict back.
func TestARemovedAddressNoLongerOutranksANoiseVerdict(t *testing.T) {
	t.Parallel()
	loud := hiddenThenTypedIn(t, emailWithListUnsub(loudSender, "Lena Loud", loudMail), judgedNoise)
	loud.sweepLeaves(t, "while the contact holds the address", 0, 1)
	loud.nextMessageIsFiled(t, "while the contact holds the address", "held@loud-offers.example", 1)

	loud.removeAddress(t)

	loud.sweepLeaves(t, "after the address was removed", 0, 0)
	loud.nextMessageIsFiled(t, "after the address was removed", "removed@loud-offers.example", 0)
}

func TestRemovingAnAddressStartsTheUndoWindowOfItsHiddenMail(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		raw    []byte
		disown func(captureEnv, *compose.CounterpartyVerdictEngine) error
	}{
		"noise verdict": {emailWithListUnsub(loudSender, "Lena Loud", loudMail), judgedNoise},
		"keep_out":      {email(loudSender, "Lena Loud", captureOwner, loudMail, ""), keptOut},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			loud := hiddenThenTypedIn(t, tc.raw, tc.disown)
			past := (capturemod.NoiseUndoWindow + 24*time.Hour).String()
			exec(t, loud.e, `UPDATE activity SET archived_at = now() - $2::interval WHERE source_id = $1`, loudMail, past)
			loud.sweepLeaves(t, "while the contact holds the address", capturemod.NoiseUndoWindow, 1)

			loud.removeAddress(t)
			loud.sweepLeaves(t, "just after the removal", capturemod.NoiseUndoWindow, 1)

			exec(t, loud.e, `UPDATE contact_email SET archived_at = now() - $2::interval WHERE email = $1`, loudSender, past)
			loud.sweepLeaves(t, "a window after the removal", capturemod.NoiseUndoWindow, 0)
		})
	}
}
