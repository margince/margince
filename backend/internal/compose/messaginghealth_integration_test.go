// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A messaging account that waits for an admin is its own finding in System
// health, sent to the account's row, and never a mailbox owner's.
func TestSystemHealthNamesEachMessagingAccountThatNeedsAnAdmin(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	insertBot := func(provider, status, polled string) {
		e.WsExec(t, `INSERT INTO channel_connection (provider, channel_id, channel_label, credential_ref, status, connected_by, last_polled_at, address)
 VALUES ($1, $1 || '-bot', $1, 'sealed-fixture', $2, $3, now() - $4::interval,
  CASE WHEN $1 = 'dispact' THEN 'https://dispact.example' END)`, provider, status, e.AdminUser, polled)
	}
	insertBot("telegram", "connected", "1 hour")
	insertBot("dispact", "reauth_required", "1 minute")
	insertBot("slack", "error", "1 minute")
	insertBot("teams", "connected", "1 minute")
	seat := ids.NewV7()
	e.WsExec(t, `INSERT INTO capture_connection (id, provider, user_id, connected_by, reader_team_id, account_label, mail_posture, status)
 VALUES ($1, 'whatsapp', NULL, $2, $3, 'Support line', 'held', 'connected')`, seat, e.AdminUser, e.Team1)
	number := ids.NewV7()
	e.WsExec(t, `INSERT INTO channel_connection (id, provider, account_id, channel_id, channel_label, credential_ref, status, connected_by, seat_id)
 VALUES ($1, 'whatsapp', 'waba-fixture', 'number-fixture', 'Support line', 'sealed-fixture', 'connected', $2, $3)`, number, e.AdminUser, seat)
	e.WsExec(t, `INSERT INTO capture_sync_state (connection_id, last_error_class, failing_since) VALUES ($1, 'internal', now() - interval '2 hours')`, seat)
	if _, counted := messagingFindings(t, e)["messaging_filing_failed"]; counted {
		t.Fatal("the number's error is counted before any of its work ran out of retries")
	}
	discardWhatsAppWork(t, e, number)
	e.WsExec(t, `INSERT INTO channel_connection (provider, account_id, channel_id, channel_label, credential_ref, status, connected_by, token_expires_at)
 VALUES ('whatsapp', 'signup-fixture', 'waba-fixture', 'Sales line', 'sealed-fixture', 'connected', $1, now() + interval '10 days')`, e.AdminUser)

	got := messagingFindings(t, e)
	for _, code := range []string{"messaging_token_refused", "messaging_stopped", "messaging_filing_failed", "messaging_polling_stopped", "messaging_token_expiring"} {
		f, ok := got[code]
		if !ok || f.Count == nil || *f.Count != 1 {
			t.Errorf("%s: %+v, want one account", code, f)
			continue
		}
		if f.Responsible != identityapi.HealthFindingResponsibleAdministrator ||
			f.Action.Destination != identityapi.HealthActionDestinationMessagingAccounts || f.Recovery != "messaging" {
			t.Errorf("%s is %s's, sent to %s with %q; want an admin's, at the messaging accounts", code, f.Responsible, f.Action.Destination, f.Recovery)
		}
	}
	for code := range got {
		if code == "capture_connection_sync_failing" || code == "capture_connection_capture_silent" || code == "capture_connection_sync_stalled" {
			t.Errorf("the chat account's seat also reads as a mailbox: %s", code)
		}
	}
	if _, ok := got["messaging_awaiting_approval"]; ok {
		t.Error("no account waits for approval, yet one is counted")
	}
}

// messagingFindings reads the admin's System health findings by code.
func messagingFindings(t *testing.T, e *integration.Env) map[string]identityapi.HealthFinding {
	t.Helper()
	_, findings, err := (Server{captureHealthHandlers: captureHealthHandlers{pool: e.Pool}}).captureSummary(e.Admin())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]identityapi.HealthFinding{}
	for _, f := range findings {
		got[f.Code] = f
	}
	return got
}

// discardWhatsAppWork leaves one message of the number whose ingest job ran out
// of tries: the failed work that makes an internal error the admin's.
func discardWhatsAppWork(t *testing.T, e *integration.Env, number ids.UUID) {
	t.Helper()
	var raw ids.UUID
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		var err error
		raw, err = capture.InsertRawCaptureTx(e.Admin(), tx, capture.RawRecord{SourceSystem: "whatsapp", SourceID: "health-failed", Payload: []byte(`{}`)})
		return err
	}); err != nil {
		t.Fatalf("filing the raw message: %v", err)
	}
	if _, err := e.Pool.Exec(context.Background(), `INSERT INTO river_job (state, kind, queue, priority, args, tags, errors, max_attempts, attempt, created_at, scheduled_at, finalized_at)
 VALUES ('discarded', $3, 'default', 1, jsonb_build_object('connection_id', $1::text, 'raw_capture_id', $2::text),
  '{}'::varchar(255)[], '{}'::jsonb[], 5, 5, now(), now(), now())`, number.String(), raw.String(), WhatsAppIngestArgs{}.Kind()); err != nil {
		t.Fatalf("seeding the discarded ingest job: %v", err)
	}
}
