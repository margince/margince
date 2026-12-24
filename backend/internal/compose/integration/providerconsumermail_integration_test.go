// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/integrations"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/provider"
)

// offlineAnswerDomain is the mail domain of the address the offline provider
// sells. The shipped list calls it consumer mail.
const offlineAnswerDomain = "example.com"

// A bought address puts the subject on the domain of two contacts who hold the
// same number. A workspace that carves the domain out of the shipped list makes
// that number a company line.
func TestAProviderFillReadsTheWorkspaceConsumerMailList(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		carvedOut bool
		pairs     bool
	}{
		"the shipped list files the shared number": {pairs: true},
		"a carved-out domain files nothing":        {carvedOut: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := Setup(t)
			if tc.carvedOut {
				e.WsExec(t, `INSERT INTO capture_freemail_domain (domain, kind) VALUES ($1, 'never')`, offlineAnswerDomain)
			}
			const line = "+49305550218"
			for _, colleague := range []struct{ name, local string }{{"Ola Berg", "ola"}, {"Kim Lund", "kim"}} {
				seedPhoneHolder(t, e, colleague.name, line, contacts.ContactEmailInput{
					Email: colleague.local + "@" + offlineAnswerDomain, EmailType: "work", IsPrimary: true,
				})
			}
			subject := ids.NewV7()
			execAsOwner(t, e, `INSERT INTO contact (id, full_name, first_name, last_name, source, captured_by)
				VALUES ($1, 'Zoe Quinn', 'Zoe', 'Quinn', 'manual', 'human:x')`, subject)
			execAsOwner(t, e, `INSERT INTO contact_phone (contact_id, phone, phone_type, is_primary, position, source, captured_by)
				VALUES ($1, $2, 'mobile', true, 0, 'manual', 'human:x')`, subject, line)
			execAsOwner(t, e, `INSERT INTO contact_social (contact_id, platform, handle)
				VALUES ($1, 'linkedin', 'https://www.linkedin.com/in/zoe-quinn')`, subject)

			buyOffline(t, e, subject)

			if got := e.WsCount(t, `SELECT count(*) FROM contact_email WHERE contact_id = $1
				AND email LIKE '%@' || $2`, subject, offlineAnswerDomain); got != 1 {
				t.Fatalf("the purchase filled %d addresses, want one", got)
			}
			if count, _ := openContactPairsOf(t, e, subject); (count > 0) != tc.pairs {
				t.Errorf("open pairs = %d, want some = %v", count, tc.pairs)
			}
		})
	}
}

func seedPhoneHolder(t *testing.T, e *Env, name, phone string, email contacts.ContactEmailInput) {
	t.Helper()
	if _, err := contacts.NewStore(e.DB()).CreateContact(e.Admin(), contacts.CreateContactInput{
		FullName: name, Source: "manual", Emails: []contacts.ContactEmailInput{email},
		Phones: []contacts.ContactPhoneInput{{Phone: phone, PhoneType: "work", IsPrimary: true}},
	}); err != nil {
		t.Fatal(err)
	}
}

// buyOffline runs one purchase from the queue to the hand-off over the binding
// the api and the worker ship.
func buyOffline(t *testing.T, e *Env, subject ids.UUID) {
	t.Helper()
	connectProvider(t, e)
	reg, err := integrations.NewRegistry(integrations.NewOfflineProvider(0, time.Now))
	if err != nil {
		t.Fatal(err)
	}
	vault := keyvault.NewMemory()
	raw, err := integrations.NewStore(e.DB(), vault, reg, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	store := compose.BindProviderDomain(raw).WithSubmitEnqueue(
		func(context.Context, pgx.Tx, string, string) error { return nil })
	ref, err := vault.Put(context.Background(), ids.From[ids.WorkspaceKind](e.WS), []byte("test-key"))
	if err != nil {
		t.Fatal(err)
	}
	e.WsExec(t, `UPDATE provider_connection SET credential_ref = $1, execution_epoch = execution_epoch + 1
		WHERE provider = 'surfe'`, ref)
	run, err := store.QueueRun(e.Admin(), provider.QueueInput{
		ContactID: subject.String(), Provider: "surfe", Trigger: "manual",
		Categories: []provider.Category{"professional_email"},
	})
	if err != nil {
		t.Fatalf("queueing the purchase: %v", err)
	}
	if err := store.ExecuteSubmit(e.Admin(), run.ID); err != nil {
		t.Fatalf("submitting the purchase: %v", err)
	}
	if err := store.RunDueSweep(e.Admin()); err != nil {
		t.Fatalf("landing the purchase: %v", err)
	}
}
