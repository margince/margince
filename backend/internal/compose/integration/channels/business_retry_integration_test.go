// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func retainedChatJob(t *testing.T, c *telegramEnv, runner *jobs.Runner, source string, args func(ids.UUID) river.JobArgs) ids.UUID {
	t.Helper()
	var raw ids.UUID
	err := database.WithTx(c.adminCtx(t), c.Pool, func(tx pgx.Tx) error {
		var err error
		raw, err = capture.InsertRawCaptureTx(c.adminCtx(t), tx, capture.RawRecord{SourceSystem: "telegram", SourceID: source, Payload: []byte(`{}`)})
		if err != nil {
			return err
		}
		return runner.EnqueueTx(c.adminCtx(t), tx, args(raw), nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestBusinessRetryDoesNotReachAPendingSiblingTelegramLink(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	runner, _ := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	c.link(t, 881001, "retry-a", "connected")
	c.link(t, 881002, "retry-b", "pending_approval")
	a, _ := c.businessRow(t, "881001")
	b, _ := c.businessRow(t, "881002")
	queue := func(link businessRow, source string) ids.UUID {
		return retainedChatJob(t, c, runner, source, func(raw ids.UUID) river.JobArgs {
			return compose.TelegramIngestArgs{ConnectionID: c.conn.ID.String(), BotID: "77", RawCaptureID: raw.String(), BusinessLinkID: link.id}
		})
	}
	queue(a, "retry-a")
	rawB := queue(b, "retry-b")
	if _, err := c.Owner.Exec(context.Background(), `UPDATE river_job SET state='discarded', attempt=max_attempts, finalized_at=now() WHERE kind='telegram_ingest'`); err != nil {
		t.Fatal(err)
	}
	for index, connection := range []string{a.id, c.conn.ID.String()} {
		var result connectorsapi.ChatCaptureRetryResponse
		if status := c.Call(t, http.MethodPost, "/v1/channel-connections/"+connection+"/retry", nil, nil, &result); status != http.StatusOK {
			t.Fatalf("retry = %d", status)
		}
		want := 1 - index
		if result.Retried != want {
			t.Fatalf("retry %d queued %d jobs, want %d", index, result.Retried, want)
		}
	}
	if count := c.count(t, `SELECT count(*) FROM raw_capture WHERE id=$1`, rawB); count != 1 {
		t.Fatal("retry removed a pending sibling's original")
	}
	if count := c.count(t, `SELECT count(*) FROM river_job WHERE args->>'business_link_id'=$1 AND state='discarded'`, b.id); count != 1 {
		t.Fatal("retry queued a pending sibling's work")
	}
}

func TestBusinessHealthKeepsRetainedFailureVisibleAfterAnotherSuccess(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	n := c.connectNumber(t, "7031")
	runner, _ := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	retainedChatJob(t, c, runner, "health-discarded", func(raw ids.UUID) river.JobArgs {
		return compose.WhatsAppIngestArgs{ConnectionID: ids.MustParse(n.id), RawCaptureID: raw}
	})
	if _, err := c.Owner.Exec(context.Background(), `UPDATE river_job SET state='discarded', attempt=max_attempts, finalized_at=now() WHERE kind='whatsapp_ingest'`); err != nil {
		t.Fatal(err)
	}
	if err := database.WithTx(c.adminCtx(t), c.Pool, func(tx pgx.Tx) error {
		if err := capture.RecordChatResultTx(c.adminCtx(t), tx, ids.MustParse(n.id), errors.New("failed file")); err != nil {
			return err
		}
		return capture.RecordChatResultTx(c.adminCtx(t), tx, ids.MustParse(n.id), nil)
	}); err != nil {
		t.Fatal(err)
	}
	var result connectorsapi.WhatsAppConnectionListResponse
	if status := c.Call(t, http.MethodGet, "/v1/channel-connections/whatsapp", nil, nil, &result); status != http.StatusOK || len(result.Data) != 1 {
		t.Fatalf("list = %d", status)
	}
	if result.Data[0].LastErrorClass == nil {
		t.Fatal("a later success hid retained failed work")
	}
}

// A missing permission keeps the number connected with its credentials, and
// the next filing that succeeds ends it.
func TestWhatsAppPermissionFailureDoesNotRejectItsCredentials(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	n := c.connectNumber(t, "7032")
	record := func(result error) connectorsapi.WhatsAppConnection {
		t.Helper()
		if err := database.WithTx(c.adminCtx(t), c.Pool, func(tx pgx.Tx) error {
			return capture.RecordChatResultTx(c.adminCtx(t), tx, ids.MustParse(n.id), result)
		}); err != nil {
			t.Fatal(err)
		}
		var list connectorsapi.WhatsAppConnectionListResponse
		if status := c.Call(t, http.MethodGet, "/v1/channel-connections/whatsapp", nil, nil, &list); status != http.StatusOK || len(list.Data) != 1 {
			t.Fatalf("list = %d", status)
		}
		return list.Data[0]
	}

	if row := record(whatsapp.ErrPermission); row.Status != "connected" || row.LastErrorClass == nil || *row.LastErrorClass != "forbidden" {
		t.Fatalf("permission refusal: %+v", row)
	}
	if row := record(nil); row.Status != "connected" || row.LastErrorClass != nil {
		t.Fatalf("a filing after the refusal left status %s, class %v; want connected with none", row.Status, row.LastErrorClass)
	}
}

func TestWhatsAppRejectedCredentialsAskForReauthorizationOnce(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	n := c.connectNumber(t, "7033")
	if err := database.WithTx(c.adminCtx(t), c.Pool, func(tx pgx.Tx) error {
		for range 2 {
			if err := capture.RecordChatResultTx(c.adminCtx(t), tx, ids.MustParse(n.id), connector.ErrAuthRejected); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var result connectorsapi.WhatsAppConnectionListResponse
	if status := c.Call(t, http.MethodGet, "/v1/channel-connections/whatsapp", nil, nil, &result); status != http.StatusOK || len(result.Data) != 1 {
		t.Fatalf("list = %d", status)
	}
	if row := result.Data[0]; row.Status != "reauth_required" || row.LastErrorClass == nil {
		t.Fatalf("rejected credentials: %+v", row)
	}
	var audits int
	if err := c.Owner.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_log WHERE entity_id=$1 AND after->>'status'='reauth_required'`, n.id).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 1 {
		t.Fatalf("reauthorization audits = %d, want 1", audits)
	}
}
