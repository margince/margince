// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

// A business reply between staging and the account's copy of it. Who reads
// it, when its task closes, and how a copy finds a reply sent with no number.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/clocktest"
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
	colleague := readerSeat{user: c.teamMember(t, formerTeam), team: formerTeam}
	c.assertSeenEverywhere(t, colleague, asked, reply, true)

	newTeam := ids.NewV7()
	c.exec(t, `INSERT INTO team (id, name) VALUES ($1, $2)`, newTeam, "Night desk "+newTeam.String())
	newcomer := readerSeat{user: c.teamMember(t, newTeam), team: newTeam}
	link := c.scalar(t, `SELECT id::text FROM channel_connection WHERE channel_id = 'bc-readers'`)
	if status := c.Call(t, http.MethodPatch, "/v1/channel-connections/telegram-business/"+link+"/visibility",
		integration.AnyMap{"mail_visibility": "held", "confirm": true, "readerTeamId": newTeam.String()}, nil, nil); status != http.StatusOK {
		t.Fatalf("handing the account to another team → %d, want 200", status)
	}

	c.assertSeenEverywhere(t, newcomer, asked, reply, true)
	c.assertSeenEverywhere(t, colleague, asked, reply, false)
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

// A send the provider refuses for good parks the delivery, and the customer is
// still waiting: the reply task stays open.
func TestAReplyTheProviderRefusesLeavesTheReplyTaskOpen(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	_, reply := c.replyStagedUnsent(t, 880075, "bc-blocked")
	c.api.refuseSends(fmt.Errorf("telegram: sendMessage: Forbidden: bot was blocked by the user: %w", telegram.ErrRecipientUnreachable))

	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()})
	startTelegramWorker(t, runner)
	awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind())

	if status := c.scalar(t, `SELECT status FROM comms_outbound WHERE activity_id = $1 AND provider_message_id IS NULL`, reply); status != "parked" {
		t.Fatalf("a delivery the provider refused is %q, want parked without a number", status)
	}
	c.assertNativeReplyWork(t, false)
}

// A worker that died after the provider took the reply recorded no message
// number. The account's copy with the reply's words lands on the reply. The
// delivery then reads as sent, so no one is asked to send it again.
func TestACopyOfAReplyWhoseOutcomeWasLostLandsOnTheReply(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	asked, reply := c.replyStagedUnsent(t, 880073, "bc-lost")
	sentAt := clocktest.Now(t).Add(-10 * time.Minute)
	c.exec(t, `UPDATE comms_outbound SET inflight_at = $2 WHERE activity_id = $1`, reply, sentAt)

	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()})
	startTelegramWorker(t, runner)
	awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind())
	if status := c.scalar(t, `SELECT status FROM comms_outbound WHERE activity_id = $1 AND provider_message_id IS NULL`, reply); status != "parked" {
		t.Fatalf("a send whose outcome is unknown is %q, want parked without a number", status)
	}

	copied := c.accountCopy(7711, 4242, 880073, "bc-lost", sentAt.Add(time.Minute))
	c.deliverMessage(t, sub, copied)
	awaitJobKind(t, sub, compose.TelegramIngestArgs{}.Kind())

	if filed, ok := c.filed(t, copied.sourceID(880073)); !ok || filed.id != reply {
		t.Fatalf("the account's copy is filed as %+v (%v), want the reply %s", filed, ok, reply)
	}
	c.assertOneLiveReply(t, asked.thread)
	if status := c.scalar(t, `SELECT status FROM comms_outbound WHERE activity_id = $1 AND parked_at IS NULL AND reason IS NULL`, reply); status != "sent" {
		t.Errorf("the delivery the copy proved is %q, want sent with no park", status)
	}
}

// Words the account types days after a lost send are a new message, even
// when they are the same words.
func TestTheSameWordsTypedDaysAfterALostReplyAreANewMessage(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	_, reply := c.replyStagedUnsent(t, 880076, "bc-later")
	now := clocktest.Now(t)
	c.exec(t, `UPDATE comms_outbound SET inflight_at = $2 WHERE activity_id = $1`, reply, now.AddDate(0, 0, -2))

	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()})
	startTelegramWorker(t, runner)
	awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind())
	typed := c.accountCopy(7731, 4343, 880076, "bc-later", now)
	c.deliverMessage(t, sub, typed)
	awaitJobKind(t, sub, compose.TelegramIngestArgs{}.Kind())

	if filed, ok := c.filed(t, typed.sourceID(880076)); !ok || filed.id == reply {
		t.Fatalf("the message typed days later is filed as %+v (%v), want a record of its own", filed, ok)
	}
	if status := c.scalar(t, `SELECT status FROM comms_outbound WHERE activity_id = $1 AND provider_message_id IS NULL`, reply); status != "parked" {
		t.Fatalf("the lost reply is %q, want parked without a number", status)
	}
}

// Two lost replies with the same words take one copy each, in the order they
// were sent, and each is numbered by its own copy.
func TestTwoLostRepliesWithTheSameWordsTakeOneCopyEach(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	asked, first := c.replyStagedUnsent(t, 880077, "bc-twice")
	second := c.replyTo(t, asked)
	sentAt := clocktest.Now(t).Add(-10 * time.Minute)
	c.exec(t, `UPDATE comms_outbound SET inflight_at = $2 WHERE activity_id = $1`, first, sentAt)
	c.exec(t, `UPDATE comms_outbound SET inflight_at = $2 WHERE activity_id = $1`, second, sentAt.Add(time.Minute))

	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()})
	startTelegramWorker(t, runner)
	awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind())
	awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind())

	for i, want := range []string{first, second} {
		copied := c.accountCopy(int64(7741+i), int64(4441+i), 880077, "bc-twice", sentAt.Add(time.Minute))
		c.deliverMessage(t, sub, copied)
		awaitJobKind(t, sub, compose.TelegramIngestArgs{}.Kind())
		if filed, ok := c.filed(t, copied.sourceID(880077)); !ok || filed.id != want {
			t.Fatalf("copy %d is filed as %+v (%v), want the reply %s", i+1, filed, ok, want)
		}
		if got := c.sentProviderMessageID(t, want); got != copied.messageID {
			t.Fatalf("reply %d is numbered %d, want its copy's %d", i+1, got, copied.messageID)
		}
	}
}

// A reply that has not gone yet answers nothing. A customer message filed
// between its staging and its send moves the open reply task onto itself.
func TestACustomerMessageFiledBeforeTheReplyWentStillAwaitsAnAnswer(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	_, staged := c.replyStagedUnsent(t, 880078, "bc-between")
	if err := activities.NewStore(c.DB()).SettleSentBusinessReply(c.adminCtx(t), ids.From[ids.ActivityKind](ids.MustParse(staged)), clocktest.Now(t)); err != nil {
		t.Fatal(err)
	}
	c.assertNativeReplyWork(t, false)
	c.holdJobs(t, compose.SendEmailArgs{}.Kind(), true)

	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()})
	startTelegramWorker(t, runner)
	followUp := businessMessage{
		updateID: 7741, messageID: 22, chatID: 880078 + 110000, fromID: 880078 + 110000, connection: "bc-between",
		text: "And on Sunday?", at: clocktest.Now(t).Add(-30 * time.Second).Unix(),
	}
	c.deliverMessage(t, sub, followUp)
	awaitJobKind(t, sub, compose.TelegramIngestArgs{}.Kind())
	filed, ok := c.filed(t, followUp.sourceID(880078))
	if !ok {
		t.Fatal("the customer's follow-up was not filed")
	}

	c.assertNativeReplyWork(t, false)
	if source := c.scalar(t, `SELECT source_activity_id::text FROM activity WHERE source_system = 'business_chat_reply'`); source != filed.id {
		t.Errorf("the open reply task answers %s, want the follow-up %s the unsent reply did not answer", source, filed.id)
	}
}

// A copy filed before its reply was numbered stays a record of its own until
// the account reports it again. That capture folds it into the reply, as a sent
// mail absorbs its captured echo.
func TestACopyFiledBeforeItsReplyWasNumberedFoldsIntoTheReply(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	asked, reply := c.replyStagedUnsent(t, 880074, "bc-early")
	c.holdJobs(t, compose.SendEmailArgs{}.Kind(), true)

	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()})
	startTelegramWorker(t, runner)
	early := c.accountCopy(7721, 900001, 880074, "bc-early", clocktest.Now(t))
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
	again := c.accountCopy(7722, early.messageID, 880074, "bc-early", clocktest.Now(t))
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
		text: "Do you deliver on Saturday?", at: clocktest.Now(t).Add(-time.Minute).Unix(),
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

// accountCopy is the account's own copy of the reply, numbered messageID and
// stamped at.
func (c *telegramEnv) accountCopy(updateID, messageID, account int64, connection string, at time.Time) businessMessage {
	return businessMessage{
		updateID: updateID, messageID: messageID, chatID: account + 110000, fromID: account,
		connection: connection, text: replyText, at: at.Unix(),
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

// teamMember adds a new live rep to team.
func (c *telegramEnv) teamMember(t *testing.T, team ids.UUID) ids.UUID {
	t.Helper()
	user := ids.NewV7()
	c.exec(t, `INSERT INTO app_user (id, email, display_name, status) VALUES ($1, $2, 'Reader', 'active')`, user, user.String()+"@replies.test")
	c.exec(t, `INSERT INTO team_membership (team_id, user_id) VALUES ($1, $2)`, team, user)
	c.harness(t).GrantRole(t, user, "rep")
	return user
}

// harness is the shared seeding harness over this installation, acting as its
// admin.
func (c *telegramEnv) harness(t *testing.T) *integration.Env {
	t.Helper()
	env := new(integration.Env)
	env.Fixture = testworkspace.Fixture{Pool: c.Pool, WS: c.workspaceID(t), AdminUser: ids.MustParse(c.admin)}
	return env
}

// readerSeat is a user reading as a member of team.
type readerSeat struct{ user, team ids.UUID }

// readerSurfaces are the places a reader meets a message.
var readerSurfaces = []string{"content", "timeline", "conversation", "search", "agent"}

// assertSeenEverywhere checks that the reader meets the question and the reply
// on every surface when want holds, and on none when it does not.
func (c *telegramEnv) assertSeenEverywhere(t *testing.T, reader readerSeat, asked filedMessage, reply string, want bool) {
	t.Helper()
	var expected []string
	if want {
		expected = readerSurfaces
	}
	for activity, word := range map[string]string{asked.id: "Saturday", reply: "noon"} {
		if seen := c.seenOn(t, reader, asked, activity, word); !slices.Equal(seen, expected) {
			t.Errorf("a member of team %s meets %s on %v, want %v", reader.team, activity, seen, expected)
		}
	}
}

// seenOn answers the surfaces on which reader meets the activity, found by a
// word of its body.
func (c *telegramEnv) seenOn(t *testing.T, reader readerSeat, asked filedMessage, activity, word string) []string {
	t.Helper()
	perms := principal.Permissions{
		RoleKeys: []string{"rep"}, RowScope: principal.RowScopeAll,
		Objects: map[string]principal.ObjectGrant{"activity": {Read: true}, "contact": {Read: true}, "company": {Read: true}},
	}
	human := principal.WithCorrelationID(principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + reader.user.String(), UserID: reader.user,
		TeamIDs: []ids.UUID{reader.team}, SeatType: principal.SeatFull, Permissions: perms,
	}), ids.NewV7())
	store := activities.NewStore(c.DB())
	var seen []string
	_, err := store.GetActivityContent(human, ids.From[ids.ActivityKind](ids.MustParse(activity)), storekit.LiveOnly)
	switch {
	case err == nil:
		seen = append(seen, "content")
	case !errors.Is(err, apperrors.ErrNotFound):
		t.Fatalf("reading activity %s as %s: %v", activity, reader.user, err)
	}
	contactType, contact := "contact", ids.MustParse(asked.contact)
	if listsWord(human, t, store, activities.ListActivitiesInput{EntityType: &contactType, EntityID: &contact}, activity, word) {
		seen = append(seen, "timeline")
	}
	if listsWord(human, t, store, activities.ListActivitiesInput{ThreadKey: &asked.thread}, activity, word) {
		seen = append(seen, "conversation")
	}
	found, err := search.NewStore(c.DB()).Search(human, search.Input{Query: word, Types: []string{"activity"}, Limit: 10})
	if err != nil {
		t.Fatalf("searching %q as %s: %v", word, reader.user, err)
	}
	if slices.ContainsFunc(found.Hits, func(hit search.Hit) bool { return hit.ID.String() == activity }) {
		seen = append(seen, "search")
	}
	harness := c.harness(t)
	passport := harness.SeedPassportFor(t, c.Owner, "business reply reader", reader.user)
	agent := harness.AgentOnPassport(t, reader.user, []ids.UUID{reader.team}, perms, ids.From[ids.PassportKind](passport))
	out, err := compose.NewRegistryFor(c.DB(), compose.SendPath{}).Invoke(agent, "read_record",
		json.RawMessage(fmt.Sprintf(`{"record_type":"activity","id":%q}`, activity)))
	if err == nil && strings.Contains(string(out), word) {
		seen = append(seen, "agent")
	}
	return seen
}

// listsWord answers whether the list holds the activity with its body, so a
// row listed with its content withheld does not count.
func listsWord(ctx context.Context, t *testing.T, store *activities.Store, in activities.ListActivitiesInput, activity, word string) bool {
	t.Helper()
	rows, _, err := store.ListActivities(ctx, in)
	if err != nil {
		t.Fatalf("listing activities: %v", err)
	}
	return slices.ContainsFunc(rows, func(row crmcontracts.Activity) bool {
		return row.Id.String() == activity && row.Body != nil && strings.Contains(*row.Body, word)
	})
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
