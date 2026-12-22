// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A question the provider never answered for may have arrived, so it keeps its
// claim, and the account is not marked as failing for it.
func TestAQuestionSentInDoubtLeavesTheAccountHealthy(t *testing.T) {
	t.Parallel()
	e := newCaptureEnv(t).e
	sink := compose.NewCaptureSink(e.Pool, compose.CaptureConfig{})
	n := clarifyNetworks(t, e)[0]
	c := newClarifyCase(t, n, e, sink)
	giveSeat(t, e, n)
	n.provider2.fail = func(int) (int, string) { return http.StatusBadGateway, `` }
	a := c.forward("f1", "price?")
	c.settle(a)
	c.sweep()
	if got := wsScalar(t, e, `SELECT (ask_claimed_at IS NOT NULL)::text FROM raw_capture WHERE ask_batch_id IS NOT NULL`); got != "true" {
		t.Fatalf("question claimed = %s, want the claim kept so it is never sent twice", got)
	}
	if got := seatClass(t, e, n); got != "" {
		t.Fatalf("the account records %q for a send in doubt, want nothing an admin is asked to fix", got)
	}
	if failing := filingFailedAccounts(t, e); failing != 0 {
		t.Fatalf("filing_failed = %d for a question sent in doubt, want none", failing)
	}
}

// A refused permission ends with the next filing, unless a question to a
// colleague still fails on it: filing proves nothing about messaging them.
func TestARefusedPermissionEndsWithTheNextFilingUnlessAQuestionStillFails(t *testing.T) {
	t.Parallel()
	e := newCaptureEnv(t).e
	sink := compose.NewCaptureSink(e.Pool, compose.CaptureConfig{})
	n := clarifyNetworks(t, e)[0]
	c := newClarifyCase(t, n, e, sink)
	giveSeat(t, e, n)
	record := func(failure error) string {
		t.Helper()
		if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
			return capturemod.RecordChatResultTx(e.Admin(), tx, n.connection, failure)
		}); err != nil {
			t.Fatal(err)
		}
		return seatClass(t, e, n)
	}

	if got := record(apperrors.ErrPermissionDenied); got != "forbidden" {
		t.Fatalf("a filing refused for a role records %q, want forbidden", got)
	}
	if got := record(nil); got != "" {
		t.Fatalf("after the next filing the account records %q, want nothing to fix", got)
	}

	n.provider2.fail = func(int) (int, string) {
		return http.StatusForbidden, `{"error":{"code":10,"message":"permission"}}`
	}
	a := c.forward("f1", "price?")
	c.settle(a)
	c.sweep()
	if got := seatClass(t, e, n); got != "forbidden" {
		t.Fatalf("a question Meta refused for a permission records %q, want forbidden", got)
	}
	if got := record(nil); got != "forbidden" {
		t.Fatalf("a filing while the question still fails leaves %q, want forbidden kept", got)
	}

	n.provider2.fail = nil
	b := c.forward("f2", "delivery date?")
	c.settle(b)
	c.sweep()
	if sent := len(n.provider2.messages()); sent != 1 {
		t.Fatalf("sent %d questions, want the second batch asked while the first waits to retry", sent)
	}
	if got := seatClass(t, e, n); got != "forbidden" {
		t.Fatalf("a question sent while another still fails leaves %q, want forbidden kept", got)
	}
}

// giveSeat files the account's health on a seat, which the bare test row lacks.
func giveSeat(t *testing.T, e *testworkspace.TwoTeams, n clarifyNetwork) {
	t.Helper()
	admin := principal.WithCorrelationID(e.Admin(), ids.NewV7())
	if err := database.WithTx(admin, e.Pool, func(tx pgx.Tx) error {
		seat, err := capturemod.EnsureChatSeatTx(admin, tx, capturemod.ChatSeat{Provider: n.provider, Account: "109", ReaderTeam: e.Team1, By: e.Rep1})
		if err != nil {
			return err
		}
		_, err = tx.Exec(admin, `UPDATE channel_connection SET seat_id = $2 WHERE id = $1`, n.connection, seat)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func seatClass(t *testing.T, e *testworkspace.TwoTeams, n clarifyNetwork) string {
	t.Helper()
	return wsScalar(t, e, `SELECT coalesce((SELECT last_error_class FROM capture_sync_state
 WHERE connection_id = (SELECT seat_id FROM channel_connection WHERE id = $1)), '')`, n.connection)
}

// filingFailedAccounts counts the accounts System health asks an admin to
// retry.
func filingFailedAccounts(t *testing.T, e *testworkspace.TwoTeams) int {
	t.Helper()
	operator := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.Rep1.String(), UserID: e.Rep1, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{"job_health": {Read: true}}, RowScope: principal.RowScopeAll},
	})
	var counts map[string]int
	if err := database.WithTx(operator, e.Pool, func(tx pgx.Tx) error {
		var err error
		counts, err = capturemod.MessagingConcernsTx(operator, tx, clocktest.Now(t))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return counts[capturemod.MessagingFilingFailed]
}
