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
	if n := c.count(t, `SELECT count(*) FROM activity WHERE id = $1 AND legal_entity_id::text = $2`, filed, c.defaultLegalEntity(t)); n != 1 {
		t.Fatal("the data task did not give the older bot message the bot's legal entity")
	}
}
