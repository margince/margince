// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

// A customer who wrote to the company's bot can be answered when the install
// has two legal entities. The bot speaks for one entity. Capture stamps it on
// what the bot files, and a reply through the bot goes out for it. So the
// consent check finds the customer's message for the company that answers.

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (c *telegramEnv) addLegalEntity(t *testing.T) string {
	t.Helper()
	var id string
	if err := apptest.InWorkspace(c.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `INSERT INTO legal_entity (display_name, legal_name, country, captured_by)
			VALUES ('Second', 'Second GmbH', 'de', 'human:x') RETURNING id::text`).Scan(&id)
	}); err != nil {
		t.Fatalf("adding a second legal entity: %v", err)
	}
	return id
}

func (c *telegramEnv) defaultLegalEntity(t *testing.T) string {
	t.Helper()
	var id string
	if err := apptest.InWorkspace(c.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT id::text FROM legal_entity WHERE is_default`).Scan(&id)
	}); err != nil {
		t.Fatalf("reading the default legal entity: %v", err)
	}
	return id
}

// replyAsComposer posts what the composer sends: the words and nothing else.
func (c *telegramEnv) replyAsComposer(t *testing.T, activityID, body string) int {
	t.Helper()
	return c.Call(t, http.MethodPost, "/v1/activities/"+activityID+"/send-message", integration.AnyMap{"body": body}, nil, nil)
}

func TestACustomerWhoWroteToTheBotIsAnsweredWhenTheInstallHasTwoLegalEntities(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	second := c.addLegalEntity(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()})
	startTelegramWorker(t, runner)

	start := telegramUpdate{updateID: 7701, messageID: 61, senderID: 770701, username: "mara", firstName: "Mara", text: "/start"}
	c.arrive(t, sub, start)
	awaitJobKind(t, sub, compose.TelegramIngestArgs{}.Kind())
	first, _ := c.capturedMessage(t, start)
	if n := c.count(t, `SELECT count(*) FROM activity WHERE id = $1 AND legal_entity_id::text = $2`, first, c.defaultLegalEntity(t)); n != 1 {
		t.Fatal("the bot filed the customer's message for no legal entity; the bot speaks for the default one until an admin chooses")
	}
	if status := c.replyAsComposer(t, first, "Hello Mara"); status != http.StatusAccepted {
		t.Fatalf("a reply to a customer who wrote to the bot → %d, want 202", status)
	}

	var moved crmcontracts.ChannelConnection
	status := c.Call(t, http.MethodPut, "/v1/channel-connections/"+c.conn.ID.String()+"/legal-entity",
		integration.AnyMap{"legalEntityId": second}, nil, &moved)
	if status != http.StatusOK || moved.LegalEntityId == nil || moved.LegalEntityId.String() != second {
		t.Fatalf("moving the bot to the second entity → %d with %v, want 200 naming it", status, moved.LegalEntityId)
	}
	again := telegramUpdate{
		updateID: 7702, messageID: 62, senderID: 770701, username: "mara", firstName: "Mara", text: "Any news?",
		sentAt: time.Unix(1785000600, 0),
	}
	c.arrive(t, sub, again)
	awaitJobKind(t, sub, compose.TelegramIngestArgs{}.Kind())
	next, _ := c.capturedMessage(t, again)
	if n := c.count(t, `SELECT count(*) FROM activity WHERE id = $1 AND legal_entity_id::text = $2`, next, second); n != 1 {
		t.Fatal("a message the bot filed after the move is not recorded for the entity the bot now speaks for")
	}
	if status := c.replyAsComposer(t, next, "On its way"); status != http.StatusAccepted {
		t.Fatalf("a reply after the bot moved entity → %d, want 202", status)
	}
	if n := c.count(t, `SELECT count(*) FROM activity WHERE direction = 'outbound' AND body = 'On its way' AND legal_entity_id::text = $1`, second); n != 1 {
		t.Fatal("the reply through the bot did not go out for the entity the bot speaks for")
	}
}

func TestABotIsMovedOnlyToALiveLegalEntity(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	var problem struct {
		Details struct {
			Errors []struct {
				Field string `json:"field"`
				Code  string `json:"code"`
			} `json:"errors"`
		} `json:"details"`
	}
	status := c.Call(t, http.MethodPut, "/v1/channel-connections/"+c.conn.ID.String()+"/legal-entity",
		integration.AnyMap{"legalEntityId": "0193b8c4-0000-7000-8000-000000000000"}, nil, &problem)
	faults := problem.Details.Errors
	if status != http.StatusUnprocessableEntity || len(faults) != 1 || faults[0].Field != "legalEntityId" || faults[0].Code != "unknown_legal_entity" {
		t.Fatalf("moving the bot to an unknown entity → %d %+v, want 422 unknown_legal_entity", status, problem)
	}
}

func TestOlderBotMessagesGetTheBotsLegalEntity(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	c.addLegalEntity(t)
	start := telegramUpdate{updateID: 7801, messageID: 71, senderID: 770801, username: "ola", firstName: "Ola", text: "/start"}
	c.ingestOne(t, start, compose.JobRunnerConfig{})
	filed, _ := c.capturedMessage(t, start)
	if err := apptest.InWorkspace(c.AppEnv, t, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `UPDATE activity SET legal_entity_id = NULL WHERE id = $1`, filed)
		return err
	}); err != nil {
		t.Fatalf("making the message look filed before the stamp: %v", err)
	}

	c.stampChatEntities(t)
	if n := c.count(t, `SELECT count(*) FROM activity WHERE id = $1 AND legal_entity_id::text = $2`, filed, c.defaultLegalEntity(t)); n != 1 {
		t.Fatal("the data task did not give the older bot message the bot's legal entity")
	}
}

// stampChatEntities runs the data task that gives older chat messages their
// connection's legal entity, until it has no work left.
func (c *telegramEnv) stampChatEntities(t *testing.T) {
	t.Helper()
	now := clocktest.Now(t)
	ctx := principal.SystemActing(c.adminCtx(t), "system:chat-entity-test")
	engine, err := datatask.New(c.Pool, []datatask.Task{activities.ChatEntitiesDataTask()}, "test",
		func() time.Time { return now }, func(context.Context, pgx.Tx, datatask.Progress) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	integration.DrainDataTask(ctx, t, engine, &now, nil)
}

// A message under a retention hold refuses every write. The task leaves it
// as it is and still stamps the messages beside it.
func TestARestrictedBotMessageDoesNotStopTheLegalEntityStamp(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	c.addLegalEntity(t)
	held := telegramUpdate{updateID: 7811, messageID: 81, senderID: 770811, username: "hal", firstName: "Hal", text: "keep this"}
	open := telegramUpdate{updateID: 7812, messageID: 82, senderID: 770812, username: "ona", firstName: "Ona", text: "hello"}
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	for _, u := range []telegramUpdate{held, open} {
		c.arrive(t, sub, u)
		awaitJobKind(t, sub, compose.TelegramIngestArgs{}.Kind())
	}
	heldID, _ := c.capturedMessage(t, held)
	openID, _ := c.capturedMessage(t, open)
	if err := apptest.InWorkspace(c.AppEnv, t, func(tx pgx.Tx) error {
		ctx := context.Background()
		if _, err := tx.Exec(ctx, `UPDATE activity SET legal_entity_id = NULL WHERE id = ANY($1)`, []string{heldID, openID}); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO activity_retention_evidence (activity_id, basis, qualified_at, decided_by_name, reason)
			VALUES ($1, 'controller_pin', now(), 'Datenschutz', 'litigation hold')`, heldID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE activity SET restricted_at = now(), archived_at = coalesce(archived_at, now()), restricted_reason = 'litigation hold',
			restricted_until = now() + interval '1 year', retention_class = 'commercial_correspondence', retention_class_at = now() WHERE id = $1`, heldID)
		return err
	}); err != nil {
		t.Fatalf("seeding a held message filed before the stamp: %v", err)
	}

	c.stampChatEntities(t)
	if n := c.count(t, `SELECT count(*) FROM activity WHERE id = $1 AND legal_entity_id::text = $2`, openID, c.defaultLegalEntity(t)); n != 1 {
		t.Error("the message beside the held one did not get the bot's legal entity")
	}
	if n := c.count(t, `SELECT count(*) FROM activity WHERE id = $1 AND legal_entity_id IS NULL`, heldID); n != 1 {
		t.Error("the held message was changed")
	}
}
