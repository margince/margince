// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type switchAccount struct {
	id      string
	deliver func(event int, at time.Time, outbound bool)
	edit    func(event, original int, at time.Time)
}

type captureFixture struct {
	env      *telegramEnv
	runner   *jobs.Runner
	sub      <-chan *river.Event
	kind     string
	resource string
	accounts [2]switchAccount
}

func TestBusinessCaptureSwitchKeepsEachAccountIndependent(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		fixture func(*testing.T) captureFixture
	}{{"WhatsApp", whatsAppCaptureFixture}, {"Zalo", zaloCaptureFixture}, {"Telegram", telegramCaptureFixture}} {
		t.Run(tc.name, func(t *testing.T) { proveBusinessCaptureSwitch(t, tc.fixture(t)) })
	}
}

func proveBusinessCaptureSwitch(t *testing.T, f captureFixture) {
	t.Helper()
	startTelegramWorker(t, f.runner)
	main, other := f.accounts[0], f.accounts[1]
	c := f.env
	original := f.readAccount(t, main.id)
	otherOriginal := f.readAccount(t, other.id)
	if !original.CaptureEnabled || !otherOriginal.CaptureEnabled {
		t.Fatal("new accounts should capture by default")
	}
	earlier := time.Unix(telegramProviderDate, 0)
	main.deliver(1, earlier, false)
	awaitJobKind(t, f.sub, f.kind)
	c.assertNativeReplyWork(t, false)
	var history string
	if err := c.Owner.QueryRow(context.Background(), `SELECT id::text FROM activity
		WHERE business_chat_link_id=@link AND kind <> 'task'`, pgx.NamedArgs{"link": main.id}).Scan(&history); err != nil {
		t.Fatal(err)
	}

	path := "/v1/channel-connections/" + main.id + "/capture"
	rep := c.strangerRepCtx(t, map[string]principal.ObjectGrant{"channel_connection": {Read: true}})
	if err := c.channelStore().SetBusinessCapture(rep, ids.MustParse(main.id), false); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a read-only rep changed capture: %v", err)
	}
	for _, invalid := range []string{`{}`, `{"enabled":null}`} {
		if status := c.CallVerbatim(t, http.MethodPatch, path, json.RawMessage(invalid), nil, nil); status != http.StatusUnprocessableEntity {
			t.Fatalf("capture with %s returned %d, want 422", invalid, status)
		}
	}
	f.setCapture(t, main.id, false)
	off := original
	off.CaptureEnabled = false
	if got := f.readAccount(t, main.id); got != off {
		t.Fatalf("paused account = %+v, want %+v", got, off)
	}
	f.assertHistory(t, history)
	rawBefore := c.count(t, "SELECT count(*) FROM raw_capture")
	main.deliver(2, earlier, false)
	main.deliver(3, earlier, true)
	if raw := c.count(t, "SELECT count(*) FROM raw_capture"); raw != rawBefore {
		t.Fatalf("paused deliveries stored %d originals, want 0", raw-rawBefore)
	}
	other.deliver(4, earlier, false)
	awaitJobKind(t, f.sub, f.kind)
	f.assertWork(t, main.id, 1, 0)
	f.assertWork(t, other.id, 1, 0)
	if got := f.readAccount(t, other.id); got != otherOriginal {
		t.Fatalf("changing one account also changed the other: %+v", got)
	}

	f.setCapture(t, main.id, true)
	resumed := f.resumeTime(t, main.id)
	f.setCapture(t, main.id, true)
	if again := f.resumeTime(t, main.id); !again.Equal(resumed) {
		t.Fatalf("an idempotent request moved the resume boundary from %s to %s", resumed, again)
	}
	f.assertHistory(t, history)
	if got := f.readAccount(t, main.id); got != original {
		t.Fatalf("resumed account = %+v, want %+v", got, original)
	}
	rawBefore = c.count(t, "SELECT count(*) FROM raw_capture")
	main.deliver(5, resumed.Add(-time.Minute), false)
	main.deliver(6, resumed.Add(-time.Minute), true)
	if raw := c.count(t, "SELECT count(*) FROM raw_capture"); raw != rawBefore {
		t.Fatalf("old deliveries stored %d originals after resume, want 0", raw-rawBefore)
	}
	if main.edit != nil {
		main.edit(7, 2, resumed.Add(time.Minute))
		awaitJobKind(t, f.sub, f.kind)
		f.assertWork(t, main.id, 1, 0)
		if raw := c.count(t, "SELECT count(*) FROM raw_capture"); raw != rawBefore {
			t.Fatalf("an edit of a skipped message left %d originals, want 0", raw-rawBefore)
		}
	}
	main.deliver(8, resumed.Add(time.Minute), false)
	awaitJobKind(t, f.sub, f.kind)
	main.deliver(9, resumed.Add(2*time.Minute), true)
	awaitJobKind(t, f.sub, f.kind)
	f.assertWork(t, main.id, 3, 1)
	f.assertWork(t, other.id, 1, 0)
}

func TestBusinessCaptureDoesNotFileQueuedMessagesAfterResume(t *testing.T) {
	t.Parallel()
	f := whatsAppCaptureFixture(t)
	account := f.accounts[0]
	account.deliver(1, time.Unix(telegramProviderDate, 0), false)
	if got := f.env.waRaw(t); got != 1 {
		t.Fatalf("queued delivery stored %d originals, want 1", got)
	}
	f.setCapture(t, account.id, false)
	f.setCapture(t, account.id, true)
	startTelegramWorker(t, f.runner)
	awaitJobKind(t, f.sub, f.kind)
	if got := f.env.waRaw(t); got != 0 {
		t.Fatalf("stale queued delivery left %d originals, want 0", got)
	}
	f.assertWork(t, account.id, 0, 0)
}

func TestBusinessCaptureRetryOnlyCountsEventsFromTheCurrentSession(t *testing.T) {
	t.Parallel()
	f := whatsAppCaptureFixture(t)
	account := f.accounts[0]
	account.deliver(1, time.Unix(telegramProviderDate, 0), false)
	f.setCapture(t, account.id, false)
	f.setCapture(t, account.id, true)
	account.deliver(2, f.resumeTime(t, account.id).Add(time.Minute), false)
	if _, err := f.env.Owner.Exec(context.Background(), `UPDATE river_job
	 SET state='discarded', attempt=max_attempts, finalized_at=now() WHERE kind='whatsapp_ingest'`); err != nil {
		t.Fatal(err)
	}
	var result crmcontracts.ChatCaptureRetryResponse
	if status := f.env.Call(t, http.MethodPost, "/v1/channel-connections/"+account.id+"/retry", nil, nil, &result); status != http.StatusOK || result.Retried != 1 {
		t.Fatalf("retry returned %d and queued %d events, want 200 and 1 eligible event", status, result.Retried)
	}
	startTelegramWorker(t, f.runner)
	awaitJobKind(t, f.sub, f.kind)
	f.assertWork(t, account.id, 1, 0)
}

type captureAccountState struct {
	ID, Status, SeatID, ReaderTeamID, MailVisibility string
	CaptureEnabled                                   bool
}

func (f captureFixture) readAccount(t *testing.T, id string) captureAccountState {
	t.Helper()
	var listed struct{ Data []captureAccountState }
	if status := f.env.Call(t, http.MethodGet, "/v1/channel-connections/"+f.resource, nil, nil, &listed); status != http.StatusOK {
		t.Fatalf("listing %s accounts returned %d", f.resource, status)
	}
	for _, row := range listed.Data {
		if row.ID == id {
			return row
		}
	}
	t.Fatalf("list omitted account %s", id)
	return captureAccountState{}
}

func (f captureFixture) setCapture(t *testing.T, id string, enabled bool) {
	t.Helper()
	path := "/v1/channel-connections/" + id + "/capture"
	if status := f.env.Call(t, http.MethodPatch, path, integration.AnyMap{"enabled": enabled}, nil, nil); status != http.StatusNoContent {
		t.Fatalf("setting capture enabled=%t returned %d, want 204", enabled, status)
	}
}

func (f captureFixture) assertHistory(t *testing.T, id string) {
	t.Helper()
	if status := f.env.Call(t, http.MethodGet, "/v1/activities/"+id, nil, nil, nil); status != http.StatusOK {
		t.Fatalf("the reader team lost filed History: GET returned %d", status)
	}
}

func (f captureFixture) assertWork(t *testing.T, id string, messages, completed int) {
	t.Helper()
	filter := pgx.NamedArgs{"link": id}
	filed := f.env.count(t, "SELECT count(*) FROM activity WHERE business_chat_link_id=@link AND kind <> 'task'", filter)
	done := f.env.count(t, "SELECT count(*) FROM activity WHERE business_chat_link_id=@link AND source_system='business_chat_reply' AND is_done", filter)
	if filed != messages || done != completed {
		t.Fatalf("account has %d messages and %d completed tasks, want %d and %d", filed, done, messages, completed)
	}
}

func (f captureFixture) resumeTime(t *testing.T, id string) time.Time {
	t.Helper()
	var at time.Time
	if err := f.env.Owner.QueryRow(context.Background(), `SELECT capture_resumed_at FROM channel_connection WHERE id=@id`,
		pgx.NamedArgs{"id": id}).Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}

func whatsAppCaptureFixture(t *testing.T) captureFixture {
	t.Helper()
	c := setupWhatsApp(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	f := captureFixture{env: c, runner: runner, sub: sub, kind: compose.WhatsAppIngestArgs{}.Kind(), resource: "whatsapp"}
	for i := range f.accounts {
		n := c.connectNumber(t, strconv.Itoa(7100+i))
		f.accounts[i] = switchAccount{id: n.id, deliver: func(event int, at time.Time, outbound bool) {
			message, timestamp := waInbound, "1764000300"
			if outbound {
				message, timestamp = waEcho, "1764000400"
			}
			body := strings.Replace(message(n.phoneID, fmt.Sprintf("wamid.switch-%d", event), "capture test"),
				timestamp, strconv.FormatInt(at.Unix(), 10), 1)
			if status := c.deliverWA(t, n, body); status != http.StatusOK {
				t.Fatalf("WhatsApp fixture delivery returned %d", status)
			}
		}, edit: func(event, original int, at time.Time) {
			body := waEdit(n.phoneID, fmt.Sprintf("wamid.switch-%d", event), fmt.Sprintf("wamid.switch-%d", original), "edited while resumed", int(at.Unix()))
			if status := c.deliverWA(t, n, body); status != http.StatusOK {
				t.Fatalf("WhatsApp fixture edit returned %d", status)
			}
		}}
	}
	return f
}

func zaloCaptureFixture(t *testing.T) captureFixture {
	t.Helper()
	c := setupZalo(t)
	runner, sub := newChannelFixtureRunner(t, c, compose.JobRunnerConfig{})
	f := captureFixture{env: c, runner: runner, sub: sub, kind: compose.ZaloOAIngestArgs{}.Kind(), resource: "zalo-oa"}
	for i := range f.accounts {
		oa := c.connectOA(t, strconv.Itoa(9100+i))
		f.accounts[i] = switchAccount{id: oa.id, deliver: func(event int, at time.Time, outbound bool) {
			message := zaloInbound
			if outbound {
				message = zaloOutbound
			}
			timestamp := strconv.FormatInt(at.UnixMilli(), 10)
			body := strings.Replace(message(oa.oaID, fmt.Sprintf("switch-%d", event), "capture test"), zaloTimestamp, timestamp, 1)
			if status := c.deliverZaloAt(t, oa, body, timestamp); status != http.StatusOK {
				t.Fatalf("Zalo fixture delivery returned %d", status)
			}
		}}
	}
	return f
}

func telegramCaptureFixture(t *testing.T) captureFixture {
	t.Helper()
	c := setupTelegramConnected(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	runner.RemovePeriodic(compose.TelegramPollSweepArgs{}.Kind())
	pollDone, cancel := runner.SubscribeCompleted()
	t.Cleanup(cancel)
	poll := func(update int64) {
		t.Helper()
		args := compose.TelegramPollArgs{ConnectionID: c.conn.ID.String()}
		if err := c.inserter.Enqueue(context.Background(), args, nil); err != nil {
			t.Fatal(err)
		}
		awaitJobKind(t, pollDone, args.Kind())
		if offset := c.pollCursor(t); offset != update+1 {
			t.Fatalf("poll cursor = %d, want %d", offset, update+1)
		}
	}
	f := captureFixture{env: c, runner: runner, sub: sub, kind: compose.TelegramIngestArgs{}.Kind(), resource: "telegram-business"}
	for i := range f.accounts {
		account, channel, customer := int64(880800+i), fmt.Sprintf("bc-switch-%d", i), int64(990800+i)
		c.linkOnSeat(t, account, channel, "connected", "held")
		row, ok := c.businessRow(t, strconv.FormatInt(account, 10))
		if !ok {
			t.Fatalf("Telegram fixture account %d is missing", account)
		}
		f.accounts[i] = switchAccount{id: row.id, deliver: func(event int, at time.Time, outbound bool) {
			sender := customer
			if outbound {
				sender = account
			}
			update := int64(8100 + event)
			message := businessMessage{
				updateID: update, messageID: int64(event), chatID: customer,
				fromID: sender, connection: channel, text: "capture test", at: at.Unix(),
			}
			c.api.hold(message.body(t))
			poll(update)
		}, edit: func(event, original int, at time.Time) {
			message := businessMessage{messageID: int64(original), chatID: customer, fromID: customer, connection: channel}
			update := int64(8100 + event)
			c.api.hold(message.edited(t, update, at.Unix(), "edited while resumed"))
			poll(update)
		}}
	}
	return f
}
