// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/channelstore"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// accountEnding is one way a business account stops being live.
type accountEnding struct {
	name, provider string
	end            func(t *testing.T, r replyWorkEnv, link ids.UUID)
}

var accountEndings = []accountEnding{
	{"whatsapp disconnect", "whatsapp", func(t *testing.T, r replyWorkEnv, link ids.UUID) {
		mustEnd(t, channelAdminStore(r).DisconnectWhatsApp(channelAdmin(r), link))
	}},
	{"zalo disconnect", "zalo_oa", func(t *testing.T, r replyWorkEnv, link ids.UUID) {
		mustEnd(t, channelAdminStore(r).DisconnectZaloOA(channelAdmin(r), link))
	}},
	{"telegram business link disconnect", "telegram_business", func(t *testing.T, r replyWorkEnv, link ids.UUID) {
		replyAccountBot(t, r, link)
		mustEnd(t, channelAdminStore(r).DisconnectBusinessConnection(channelAdmin(r), link))
	}},
	{"telegram bot disconnect", "telegram_business", func(t *testing.T, r replyWorkEnv, link ids.UUID) {
		mustEnd(t, channelAdminStore(r).Disconnect(channelAdmin(r), replyAccountBot(t, r, link)))
	}},
	{"telegram owner switches the link off", "telegram_business", func(t *testing.T, r replyWorkEnv, link ids.UUID) {
		bot := replyAccountBot(t, r, link)
		owner, err := strconv.ParseInt(replyAccount, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		update, err := json.Marshal(map[string]any{"update_id": 1, "business_connection": map[string]any{
			"id": replyAccount, "user": map[string]any{"id": owner, "first_name": "Demo"}, "user_chat_id": owner,
			"date": telegramProviderDate, "is_enabled": false,
		}})
		if err != nil {
			t.Fatal(err)
		}
		mustEnd(t, database.WithTx(r.e.Admin(), r.e.Pool, func(tx pgx.Tx) error {
			return capture.RecordTelegramBusinessUpdateTx(sinkConnectorCtx(r.e), tx, bot, update, r.e.Activities.CloseBusinessReplyWorkTx)
		}))
	}},
}

// Every way a business account ends closes its open reply tasks, each with its
// own audit row. Its work does not stay open where nobody can see it.
func TestAnEndedBusinessAccountClosesItsReplyTasks(t *testing.T) {
	t.Parallel()
	for _, ending := range accountEndings {
		t.Run(ending.name, func(t *testing.T) {
			r := newReplyWorkEnv(t)
			link := replyWorkConnection(t, r, ending.provider)
			sink := compose.NewCaptureSink(r.e.Pool, compose.CaptureConfig{})
			fileReplyWorkMessage(t, r, sink, ending.provider, link, 1, r.now.Add(-time.Minute), false)
			row := onlyBusinessReply(t, r.worklist(r.rep1, t).Queue)
			if row == nil || row.Version == nil {
				t.Fatalf("no reply task opened: %+v", row)
			}
			task := ids.MustParse(row.Id)
			if _, err := r.e.Activities.TakeTask(r.rep1, ids.From[ids.ActivityKind](task), *row.Version); err != nil {
				t.Fatalf("rep1 takes the reply task: %v", err)
			}
			audits := replyTaskAudits(t, r, task)

			ending.end(t, r, link)

			requireNoOpenReplyWork(t, r, link)
			if got := replyTaskAudits(t, r, task); got != audits+1 {
				t.Fatalf("audit rows of the reply task = %d, want %d", got, audits+1)
			}
		})
	}
}

// requireNoOpenReplyWork fails when an open reply task of the account is left,
// in the table or on the Worklist.
func requireNoOpenReplyWork(t *testing.T, r replyWorkEnv, link ids.UUID) {
	t.Helper()
	open := r.e.WsScalar(t, `SELECT count(*)::text FROM activity
		WHERE business_chat_link_id = @link AND source_system = 'business_chat_reply' AND NOT is_done`,
		pgx.StrictNamedArgs{"link": link})
	if open != "0" {
		t.Fatalf("open reply tasks left on the ended account: %s", open)
	}
	if got := onlyBusinessReply(t, r.worklist(r.rep1, t).Queue); got != nil {
		t.Fatalf("the ended account still has work: %+v", got)
	}
}

func replyTaskAudits(t *testing.T, r replyWorkEnv, task ids.UUID) int {
	t.Helper()
	count, err := strconv.Atoi(r.e.WsScalar(t, `SELECT count(*)::text FROM audit_log WHERE entity_type = 'activity' AND entity_id = $1`, task))
	if err != nil {
		t.Fatalf("count the reply task's audit rows: %v", err)
	}
	return count
}

func mustEnd(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("end the business account: %v", err)
	}
}

// channelAdminStore is the channel store as the API wires it.
func channelAdminStore(r replyWorkEnv) *capture.ChannelStore {
	return channelstore.New(r.e.DB(), keyvault.NewMemory(), nil, identity.RbacObjects{})
}

func channelAdmin(r replyWorkEnv) context.Context {
	return r.e.As(r.e.AdminUser, nil, principal.Permissions{
		RoleKeys: []string{"admin"},
		Objects: map[string]principal.ObjectGrant{
			"channel_connection": {Create: true, Read: true, Update: true, Delete: true},
			"activity":           {Read: true, Update: true},
		},
		RowScope: principal.RowScopeAll,
	})
}

// replyAccountBot gives a Telegram Business link the bot it rides on.
func replyAccountBot(t *testing.T, r replyWorkEnv, link ids.UUID) ids.UUID {
	t.Helper()
	bot := ids.NewV7()
	r.e.WsExec(t, `INSERT INTO channel_connection (id, provider, channel_id, channel_label, credential_ref, status, connected_by)
		VALUES (@bot, 'telegram', 'demo-bot', 'Demo bot', '', 'connected', @admin)`,
		pgx.StrictNamedArgs{"bot": bot, "admin": r.e.AdminUser})
	r.e.WsExec(t, `UPDATE channel_connection SET parent_connection_id = @bot WHERE id = @link`,
		pgx.StrictNamedArgs{"bot": bot, "link": link})
	return bot
}
