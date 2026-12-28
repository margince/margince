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
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// discardTelegramWork files one Telegram message job for the bot, or for one
// of its linked accounts, and lets it run out of attempts.
func discardTelegramWork(t *testing.T, c *telegramEnv, runner *jobs.Runner, source, businessLink string) {
	t.Helper()
	queueTelegramWork(t, c, runner, source, businessLink)
	if _, err := c.Owner.Exec(context.Background(), `UPDATE river_job SET state='discarded', attempt=max_attempts, finalized_at=now()
 WHERE kind='telegram_ingest' AND state<>'discarded'`); err != nil {
		t.Fatal(err)
	}
}

// queueTelegramWork leaves one message of the account waiting for its ingest
// job: work the job still retries, since this runner never starts.
func queueTelegramWork(t *testing.T, c *telegramEnv, runner *jobs.Runner, source, businessLink string) {
	t.Helper()
	retainedChatJob(t, c, runner, source, func(raw ids.UUID) river.JobArgs {
		return compose.TelegramIngestArgs{ConnectionID: c.conn.ID.String(), BotID: "77", RawCaptureID: raw.String(), BusinessLinkID: businessLink}
	})
}

// messagingHealth reads System health as the admin, by finding code.
func messagingHealth(t *testing.T, c *telegramEnv) map[string]int {
	t.Helper()
	var report identityapi.SystemHealth
	if status := c.Call(t, http.MethodGet, "/v1/admin/system-health", nil, nil, &report); status != http.StatusOK {
		t.Fatalf("system health = %d", status)
	}
	counts := map[string]int{}
	for _, f := range report.Findings {
		if f.Count != nil {
			counts[f.Code] = *f.Count
		}
	}
	return counts
}

func botFailedEvents(t *testing.T, c *telegramEnv) *bool {
	t.Helper()
	var listed connectorsapi.ChannelConnectionListResponse
	if status := c.Call(t, http.MethodGet, "/v1/channel-connections", nil, nil, &listed); status != http.StatusOK {
		t.Fatalf("list = %d", status)
	}
	for _, conn := range listed.Data {
		if conn.Id.String() == c.conn.ID.String() {
			return conn.FailedEvents
		}
	}
	t.Fatal("the bot is missing from the list")
	return nil
}

// A bot's row and System health flag the messages the bot itself failed to
// file; a linked account's failed messages count on that account alone.
func TestABotIsFlaggedForItsOwnFailedMessagesAndNotForItsLinkedAccounts(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	runner, _ := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	c.link(t, 882001, "health-linked", "connected")
	linked, _ := c.businessRow(t, "882001")

	discardTelegramWork(t, c, runner, "linked-failed", linked.id)
	if failed := botFailedEvents(t, c); failed == nil || *failed {
		t.Fatalf("failedEvents = %v after a linked account's failure, want false", failed)
	}
	if counts := messagingHealth(t, c); counts["messaging_filing_failed"] != 1 {
		t.Fatalf("filing_failed = %d, want the linked account alone", counts["messaging_filing_failed"])
	}

	discardTelegramWork(t, c, runner, "bot-failed", "")
	if failed := botFailedEvents(t, c); failed == nil || !*failed {
		t.Fatalf("failedEvents = %v after the bot's own failure, want true", failed)
	}
	if counts := messagingHealth(t, c); counts["messaging_filing_failed"] != 2 {
		t.Fatalf("filing_failed = %d, want the linked account and the bot", counts["messaging_filing_failed"])
	}
}

// System health counts an account under the cause its row shows.
func TestSystemHealthCountsEachMessagingAccountUnderTheCauseItsRowShows(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	runner, _ := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	c.link(t, 882101, "health-pending", "pending_approval")
	c.link(t, 882102, "health-refused", "connected")
	c.link(t, 882103, "health-limited", "connected")
	c.link(t, 882104, "health-auth", "connected")
	c.link(t, 882105, "health-internal", "connected")
	c.link(t, 882106, "health-stale", "connected")
	refused, _ := c.businessRow(t, "882102")
	limited, _ := c.businessRow(t, "882103")
	rejected, _ := c.businessRow(t, "882104")
	broken, _ := c.businessRow(t, "882105")
	stale, _ := c.businessRow(t, "882106")
	queueTelegramWork(t, c, runner, "limited-queued", limited.id)
	queueTelegramWork(t, c, runner, "broken-queued", broken.id)
	if _, err := c.Owner.Exec(context.Background(), `INSERT INTO capture_sync_state (connection_id, refused_deliveries, refused_since)
 SELECT seat_id, 2, now() FROM channel_connection WHERE id=$1`, refused.id); err != nil {
		t.Fatal(err)
	}
	if err := database.WithTx(c.adminCtx(t), c.Pool, func(tx pgx.Tx) error {
		if err := capture.RecordChatResultTx(c.adminCtx(t), tx, ids.MustParse(limited.id), connector.ErrUnreachable); err != nil {
			return err
		}
		for _, id := range []string{broken.id, stale.id} {
			if err := capture.RecordChatResultTx(c.adminCtx(t), tx, ids.MustParse(id), errors.New("filing broke")); err != nil {
				return err
			}
		}
		return capture.RecordChatResultTx(c.adminCtx(t), tx, ids.MustParse(rejected.id), connector.ErrAuthRejected)
	}); err != nil {
		t.Fatal(err)
	}

	counts := messagingHealth(t, c)
	if counts["messaging_awaiting_approval"] != 1 || counts["messaging_deliveries_refused"] != 1 || counts["messaging_filing_failed"] != 0 {
		t.Fatalf("counts = %v; want one awaiting approval, one refusing deliveries, and work still retried counted nowhere", counts)
	}
	if counts["messaging_token_refused"] != 1 {
		t.Fatalf("token_refused = %d; want the account whose credentials were refused, which Retry cannot fix", counts["messaging_token_refused"])
	}
	if class, failed := limitedHealth(t, c, limited.id); class != "unreachable" || failed {
		t.Fatalf("the row reads %q with failed work %v; want the provider still retried and nothing to Retry", class, failed)
	}
	if class, failed := limitedHealth(t, c, broken.id); class != "internal" || failed {
		t.Fatalf("the row reads %q with failed work %v; want the message still retried and nothing to Retry", class, failed)
	}
	if class, failed := limitedHealth(t, c, stale.id); class != "" || failed {
		t.Fatalf("the row reads %q with failed work %v; want nothing, since no work of the account retries or failed", class, failed)
	}

	discardTelegramWork(t, c, runner, "limited-failed", limited.id)
	discardTelegramWork(t, c, runner, "broken-failed", broken.id)
	if counts = messagingHealth(t, c); counts["messaging_filing_failed"] != 2 {
		t.Fatalf("filing_failed = %d once the retries ran out, want both accounts", counts["messaging_filing_failed"])
	}
	if class, failed := limitedHealth(t, c, broken.id); class != "retained_events" || !failed {
		t.Fatalf("the row reads %q with failed work %v once the retries ran out, want the failed work Retry replays", class, failed)
	}
	if class, failed := limitedHealth(t, c, limited.id); class != "retained_events" || !failed {
		t.Fatalf("the row reads %q with failed work %v once the retries ran out, want the failed work Retry replays", class, failed)
	}

	// Pausing keeps the epoch, so the work still matches, but Retry is closed to it.
	if _, err := c.Owner.Exec(context.Background(), `UPDATE channel_connection SET capture_enabled=false WHERE id=$1`, limited.id); err != nil {
		t.Fatal(err)
	}
	if counts = messagingHealth(t, c); counts["messaging_filing_failed"] != 1 {
		t.Fatalf("filing_failed = %d with one account paused, want the other alone: Retry is not offered on a paused one", counts["messaging_filing_failed"])
	}
}

// One refused bot token is one thing to fix, so its links are not listed for it.
// A new token ends the refusal on every link at once.
func TestARefusedBotIsOneConcernAndItsNewTokenClearsEveryLink(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	c.link(t, 882201, "refused-first", "connected")
	c.link(t, 882202, "refused-second", "connected")
	first, _ := c.businessRow(t, "882201")
	second, _ := c.businessRow(t, "882202")
	if err := database.WithTx(c.adminCtx(t), c.Pool, func(tx pgx.Tx) error {
		for _, id := range []string{first.id, second.id} {
			if err := capture.RecordChatResultTx(c.adminCtx(t), tx, ids.MustParse(id), connector.ErrAuthRejected); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if counts := messagingHealth(t, c); counts["messaging_token_refused"] != 2 {
		t.Fatalf("token_refused = %d while the bot reads, want each link", counts["messaging_token_refused"])
	}

	if _, err := c.Owner.Exec(context.Background(), `UPDATE channel_connection SET status='reauth_required' WHERE id=$1`, c.conn.ID); err != nil {
		t.Fatal(err)
	}
	if counts := messagingHealth(t, c); counts["messaging_token_refused"] != 1 {
		t.Fatalf("token_refused = %d once the bot is refused, want the bot alone", counts["messaging_token_refused"])
	}

	if err := c.channelStore().ReplaceToken(c.adminCtx(t), c.conn.ID, "8100:AAH-acceptance-replaced-secret", ""); err != nil {
		t.Fatalf("replacing the bot's token: %v", err)
	}
	if counts := messagingHealth(t, c); counts["messaging_token_refused"] != 0 {
		t.Fatalf("token_refused = %d after a new token, want none", counts["messaging_token_refused"])
	}
	for _, id := range []string{first.id, second.id} {
		if class, _ := limitedHealth(t, c, id); class != "" {
			t.Errorf("link %s still reads %q after the bot's new token", id, class)
		}
	}
}

// limitedHealth is the account's error class and whether failed work waits, as
// its row reads them.
func limitedHealth(t *testing.T, c *telegramEnv, id string) (string, bool) {
	t.Helper()
	var listed connectorsapi.TelegramBusinessConnectionListResponse
	if status := c.Call(t, http.MethodGet, "/v1/channel-connections/telegram-business", nil, nil, &listed); status != http.StatusOK {
		t.Fatalf("list = %d", status)
	}
	for _, account := range listed.Data {
		if account.Id.String() != id {
			continue
		}
		class := ""
		if account.LastErrorClass != nil {
			class = *account.LastErrorClass
		}
		return class, account.FailedEvents != nil && *account.FailedEvents
	}
	t.Fatalf("account %s is missing from the list", id)
	return "", false
}
