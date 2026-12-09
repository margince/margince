// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

// A business reply between staging and the account's copy of it. Who reads
// it, when its task closes, and how a copy finds a reply sent with no number.

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const replyText = "Yes, until noon."

// A reply is read by whoever reads the account, as the customer's question is:
// handing the account to another team hands over the reply too.
func TestAReplyIsReadByTheTeamThatReadsTheAccountNow(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()})
	startTelegramWorker(t, runner)
	asked := c.askOnHeldAccount(t, sub, 880071, "bc-readers")
	reply := c.replyTo(t, asked)
	awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind())

	formerTeam := ids.MustParse(c.scalar(t, `SELECT reader_team_id::text FROM capture_connection WHERE account_label = '880071'`))
	colleague := c.teamMember(t, formerTeam)
	if !c.reads(t, colleague, asked.id) || !c.reads(t, colleague, reply) {
		t.Fatal("a member of the account's reader team must read the question and the reply")
	}

	newTeam := ids.NewV7()
	c.exec(t, `INSERT INTO team (id, name) VALUES ($1, $2)`, newTeam, "Night desk "+newTeam.String())
	newcomer := c.teamMember(t, newTeam)
	link := c.scalar(t, `SELECT id::text FROM channel_connection WHERE channel_id = 'bc-readers'`)
	if status := c.Call(t, http.MethodPatch, "/v1/channel-connections/telegram-business/"+link+"/visibility",
		integration.AnyMap{"mail_visibility": "held", "confirm": true, "readerTeamId": newTeam.String()}, nil, nil); status != http.StatusOK {
		t.Fatalf("handing the account to another team → %d, want 200", status)
	}

	if !c.reads(t, newcomer, asked.id) || !c.reads(t, newcomer, reply) {
		t.Error("the team that reads the account now must read the question and the reply")
	}
	if c.reads(t, colleague, asked.id) || c.reads(t, colleague, reply) {
		t.Error("the former reader team must lose the question and the reply together")
	}
}

// A delivery the sender may no longer send is parked, and the customer is
// still waiting: the reply task stays open.
func TestAReplyItsSenderMayNoLongerSendLeavesTheReplyTaskOpen(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	_, reply := c.replyStagedUnsent(t, 880072, "bc-left")
	c.assertNativeReplyWork(t, false)
	c.exec(t, `DELETE FROM team_membership WHERE user_id = $1::uuid`, c.admin)

	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()})
	startTelegramWorker(t, runner)
	awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind())

	if status := c.scalar(t, `SELECT status FROM comms_outbound WHERE activity_id = $1`, reply); status != "parked" {
		t.Fatalf("the delivery of a sender who left the reader team is %q, want parked", status)
	}
	if n := len(c.api.sentMessages()); n != 0 {
		t.Fatalf("%d messages reached the Telegram API, want none", n)
	}
	c.assertNativeReplyWork(t, false)
}

// A worker that died after the provider took the reply recorded no message
// number. The account's copy with the reply's words lands on the reply.
func TestACopyOfAReplyWhoseOutcomeWasLostLandsOnTheReply(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	asked, reply := c.replyStagedUnsent(t, 880073, "bc-lost")
	c.exec(t, `UPDATE comms_outbound SET inflight_at = now() - interval '10 minutes' WHERE activity_id = $1`, reply)

	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()})
	startTelegramWorker(t, runner)
	awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind())
	if status := c.scalar(t, `SELECT status FROM comms_outbound WHERE activity_id = $1 AND provider_message_id IS NULL`, reply); status != "parked" {
		t.Fatalf("a send whose outcome is unknown is %q, want parked without a number", status)
	}

	copied := c.accountCopy(7711, 4242, 880073, "bc-lost")
	c.deliverMessage(t, sub, copied)
	awaitJobKind(t, sub, compose.TelegramIngestArgs{}.Kind())

	if filed, ok := c.filed(t, copied.sourceID(880073)); !ok || filed.id != reply {
		t.Fatalf("the account's copy is filed as %+v (%v), want the reply %s", filed, ok, reply)
	}
	c.assertOneLiveReply(t, asked.thread)
}

// A copy filed before its reply was numbered is folded into the reply once the
// number is known. A sent mail absorbs its captured echo the same way.
func TestACopyFiledBeforeItsReplyWasNumberedFoldsIntoTheReply(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	asked, reply := c.replyStagedUnsent(t, 880074, "bc-early")
	c.holdJobs(t, compose.SendEmailArgs{}.Kind(), true)

	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()})
	startTelegramWorker(t, runner)
	early := c.accountCopy(7721, 900001, 880074, "bc-early")
	c.deliverMessage(t, sub, early)
	awaitJobKind(t, sub, compose.TelegramIngestArgs{}.Kind())
	if filed, ok := c.filed(t, early.sourceID(880074)); !ok || filed.id == reply {
		t.Fatalf("a copy that arrived before any send is filed as %+v (%v), want a record of its own", filed, ok)
	}

	c.holdJobs(t, compose.SendEmailArgs{}.Kind(), false)
	awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind())
	if got := c.sentProviderMessageID(t, reply); got != early.messageID {
		t.Fatalf("the reply was numbered %d, want %d", got, early.messageID)
	}
	again := c.accountCopy(7722, early.messageID, 880074, "bc-early")
	c.deliverMessage(t, sub, again)
	awaitJobKind(t, sub, compose.TelegramIngestArgs{}.Kind())

	if filed, ok := c.filed(t, again.sourceID(880074)); !ok || filed.id != reply {
		t.Fatalf("the account's copy is filed as %+v (%v), want the reply %s", filed, ok, reply)
	}
	c.assertOneLiveReply(t, asked.thread)
}

// askOnHeldAccount files a customer's question on a new held account.
func (c *telegramEnv) askOnHeldAccount(t *testing.T, sub <-chan *river.Event, account int64, connection string) filedMessage {
	t.Helper()
	c.linkOnSeat(t, account, connection, "connected", "held")
	question := businessMessage{
		updateID: 7700, messageID: 21, chatID: account + 110000, fromID: account + 110000, connection: connection,
		text: "Do you deliver on Saturday?", at: time.Now().Add(-time.Minute).Unix(),
	}
	c.deliverMessage(t, sub, question)
	awaitJobKind(t, sub, compose.TelegramIngestArgs{}.Kind())
	asked, ok := c.filed(t, question.sourceID(account))
	if !ok {
		t.Fatal("the customer's question was not filed")
	}
	c.grantConsent(t, asked.contact, "transactional")
	return asked
}

// replyTo stages a reader's reply to the question and answers its id.
func (c *telegramEnv) replyTo(t *testing.T, asked filedMessage) string {
	t.Helper()
	var sent crmcontracts.Activity
	if status := c.Call(t, http.MethodPost, "/v1/activities/"+asked.id+"/send-message", integration.AnyMap{
		"body": replyText, "consent_purpose": "transactional",
	}, nil, &sent); status != http.StatusAccepted {
		t.Fatalf("a reader's reply into the business chat → %d, want 202", status)
	}
	return sent.Id.String()
}

// replyStagedUnsent stages a reply to a question on a held account while no
// worker runs, so the test decides what happens before it is sent.
func (c *telegramEnv) replyStagedUnsent(t *testing.T, account int64, connection string) (filedMessage, string) {
	t.Helper()
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()})
	stop := startStoppableWorker(t, runner)
	asked := c.askOnHeldAccount(t, sub, account, connection)
	stop()
	return asked, c.replyTo(t, asked)
}

// accountCopy is the account's own copy of the reply, numbered messageID.
func (c *telegramEnv) accountCopy(updateID, messageID, account int64, connection string) businessMessage {
	return businessMessage{
		updateID: updateID, messageID: messageID, chatID: account + 110000, fromID: account,
		connection: connection, text: replyText, at: time.Now().Unix(),
	}
}

func (c *telegramEnv) assertOneLiveReply(t *testing.T, thread string) {
	t.Helper()
	if n := c.count(t, `SELECT count(*) FROM activity WHERE thread_key = $1 AND direction = 'outbound' AND archived_at IS NULL`, thread); n != 1 {
		t.Fatalf("%d live outbound messages on the conversation, want the reply once", n)
	}
}

// holdJobs parks every waiting job of kind until it is released, so a worker
// started meanwhile runs everything else.
func (c *telegramEnv) holdJobs(t *testing.T, kind string, hold bool) {
	t.Helper()
	statement := `UPDATE river_job SET state = 'available', scheduled_at = now() WHERE kind = $1 AND state = 'scheduled'`
	if hold {
		statement = `UPDATE river_job SET state = 'scheduled', scheduled_at = now() + interval '1 hour' WHERE kind = $1 AND state = 'available'`
	}
	tag, err := c.Owner.Exec(context.Background(), statement, kind)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("holding (%t) the %s job: %d rows, %v", hold, kind, tag.RowsAffected(), err)
	}
}

func (c *telegramEnv) scalar(t *testing.T, query string, args ...any) string {
	t.Helper()
	var value string
	if err := apptest.InWorkspace(c.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), query, args...).Scan(&value)
	}); err != nil {
		t.Fatalf("reading (%s): %v", query, err)
	}
	return value
}

// teamMember adds a new live user to team.
func (c *telegramEnv) teamMember(t *testing.T, team ids.UUID) ids.UUID {
	t.Helper()
	user := ids.NewV7()
	c.exec(t, `INSERT INTO app_user (id, email, display_name, status) VALUES ($1, $2, 'Reader', 'active')`, user, user.String()+"@replies.test")
	c.exec(t, `INSERT INTO team_membership (team_id, user_id) VALUES ($1, $2)`, team, user)
	return user
}

// reads answers whether user may read the activity's content.
func (c *telegramEnv) reads(t *testing.T, user ids.UUID, activity string) bool {
	t.Helper()
	ctx := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"}, Objects: map[string]principal.ObjectGrant{"activity": {Read: true}}, RowScope: principal.RowScopeAll,
		},
	})
	_, err := activities.NewStore(c.DB()).GetActivityContent(principal.WithCorrelationID(ctx, ids.NewV7()),
		ids.From[ids.ActivityKind](ids.MustParse(activity)), storekit.LiveOnly)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false
	}
	if err != nil {
		t.Fatalf("reading activity %s as %s: %v", activity, user, err)
	}
	return true
}

// startStoppableWorker is startTelegramWorker with the stop handed back.
func startStoppableWorker(t *testing.T, runner *jobs.Runner) (stop func()) {
	t.Helper()
	if err := runner.Start(context.Background()); err != nil {
		t.Fatalf("starting the worker: %v", err)
	}
	var once sync.Once
	stop = func() {
		once.Do(func() {
			stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := runner.Stop(stopCtx); err != nil {
				t.Errorf("stopping the worker: %v", err)
			}
		})
	}
	t.Cleanup(stop)
	return stop
}
