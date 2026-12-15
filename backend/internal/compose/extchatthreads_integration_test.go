// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/pkg/extension"
)

// sevenThreads is the chat's boundary: one channel of seven roots in one page.
type sevenThreads struct{ chatlinks.Chat }

func (sevenThreads) Roots(context.Context, string, time.Time, string) (chatwire.RootPage, error) {
	page := chatwire.RootPage{Roots: []chatwire.RootRef{}}
	for i := range 7 {
		page.Roots = append(page.Roots, chatwire.RootRef{ID: "R" + strconv.Itoa(i)})
	}
	return page, nil
}

func (sevenThreads) Thread(context.Context, string, string, string) (chatwire.ThreadPage, error) {
	return chatwire.ThreadPage{}, nil
}

func (sevenThreads) Audience(context.Context, string) (messaging.Conversation, error) {
	return messaging.Conversation{}, nil
}

func TestAUnitListsOnlyTheThreadsNoActiveLinkFollows(t *testing.T) {
	t.Parallel()
	w := setupReads(t)
	connection := ids.NewV7()
	seed := func(sql string, args ...any) {
		t.Helper()
		if _, err := w.owner.Exec(context.Background(), sql, args...); err != nil {
			t.Fatalf("seeding the links: %v", err)
		}
	}
	seed(`INSERT INTO channel_connection (id, provider, channel_id, channel_label, credential_ref, status, connected_by)
		VALUES ($1, 'teams', 'TEAM', 'Sales', 'fixture', 'connected', $2)`, connection, w.user)
	seed(`INSERT INTO chat_link (connection_id, provider, channel_slug, channel_name, company_id, linked_by, root_id)
		VALUES ($1, 'teams', 'team/CHANNEL', 'Pilot', $2, $3, 'R1')`, connection, w.mineCompany, w.user)
	seed(`INSERT INTO chat_link (connection_id, provider, channel_slug, channel_name, deal_id, linked_by, root_id, archived_at)
		VALUES ($1, 'teams', 'TEAM/CHANNEL', 'Old', $2, $3, 'R2', now())`, connection, w.mineDeal, w.user)

	open := func(context.Context, string) (chatlinks.Session, error) {
		return chatlinks.Session{Provider: "teams", ConnectionID: connection, Chat: sevenThreads{}}, nil
	}
	rt := runtimeFor(w.invocation(), coreUnit, coreVersion, coreVia, extensionRuntimeBinding{pool: w.pool, chats: open})
	list := func(unlinked bool) string {
		t.Helper()
		var ids []string
		err := rt.Tx(w.invocation(), func(ctx context.Context, tx extension.Tx) error {
			paging := extension.ReadPage{Limit: extension.MaxReadPage}
			q := extension.ChatThreadQuery{ReadPage: paging, Provider: "teams", Channel: "TEAM/CHANNEL", Unlinked: unlinked}
			page, err := tx.Core().ChatThreads().List(ctx, q)
			for _, thread := range page.Items {
				ids = append(ids, thread.RootID)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(ids, ",")
	}
	if got := list(false); got != "R0,R1,R2,R3,R4,R5,R6" {
		t.Errorf("all threads = %s, want all seven", got)
	}
	if got := list(true); got != "R0,R2,R3,R4,R5,R6" {
		t.Errorf("unlinked threads = %s, want all but R1, which an active link follows; the archived link on R2 follows nothing", got)
	}
}
