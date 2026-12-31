// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatsync

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact/dispacttest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// operator may file activities on the deal and hide any mail.
func (e *flushEnv) operator() context.Context {
	change := principal.ObjectGrant{Create: true, Read: true, Update: true}
	return principal.WithActor(principal.WithCorrelationID(context.Background(), ids.NewV7()), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RoleKeys: []string{"admin"}, RowScope: principal.RowScopeAll,
			Objects: map[string]principal.ObjectGrant{"activity": change, "data_task": change, "deal": change},
		},
	})
}

// A channel whose chat does not say who reads it still gets no title of a task
// that quotes a hidden mail. The task of a mail left visible posts.
func TestAPlainChannelNamesNoTaskThatQuotesAHiddenMail(t *testing.T) {
	t.Parallel()
	e := setupFlush(t)
	e.exec(t, `UPDATE chat_link SET verbosity = $2 WHERE id = $1`, e.link, chatlinks.VerbosityEverything)
	store := activities.NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)))
	onDeal := []activities.ActivityLinkInput{{EntityType: "deal", EntityID: e.deal}}
	var tasks []ids.UUID
	for thread, title := range map[string]string{"hidden": "Offer for 40000", "visible": "Send the contract"} {
		mail, _, err := store.LogActivity(e.operator(), activities.LogActivityInput{
			Kind: emailKind, Subject: new("Budget"), Body: new(title), Direction: new("inbound"), ThreadKey: thread, Links: onDeal,
		})
		if err != nil {
			t.Fatalf("filing the mail: %v", err)
		}
		task, _, err := store.LogActivity(e.operator(), activities.LogActivityInput{
			Kind: "task", Subject: &title, SourceActivityID: new(ids.UUID(mail.Id)), Links: onDeal,
		})
		if err != nil {
			t.Fatalf("filing the task: %v", err)
		}
		tasks = append(tasks, ids.UUID(task.Id))
	}
	for _, task := range tasks {
		e.handle(t, "activity.captured", "activity", task, `{"kind":"task"}`)
	}
	if _, err := store.HideMailThread(e.operator(), "hidden", ""); err != nil {
		t.Fatalf("hiding the mail: %v", err)
	}
	// Taking the task out mid-flush asks for one more round, which settles the post.
	var again *river.JobSnoozeError
	if err := e.flusher.Flush(context.Background(), e.link); err != nil && !errors.As(err, &again) {
		t.Fatalf("flush: %v", err)
	}
	e.flush(t)

	rewritten, _ := e.chat.Updated(dispacttest.TS(2))
	posted := strings.Join(append(postTexts(e.chat), rewritten), "\n")
	if strings.Contains(posted, "Offer for 40000") || !strings.Contains(posted, "New task: Send the contract") {
		t.Fatalf("posted %q, want only the task of the visible mail", posted)
	}
}
