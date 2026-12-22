// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatsync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (e *flushEnv) systemCtx() context.Context {
	return principal.WithCorrelationID(principal.WithActor(context.Background(), chatLinksPrincipal), ids.NewV7())
}

func (e *flushEnv) pulledLink(t *testing.T) chatlinks.Link {
	t.Helper()
	var connection ids.UUID
	if err := e.owner.QueryRow(context.Background(), `SELECT connection_id FROM chat_link WHERE id=$1`, e.link).Scan(&connection); err != nil {
		t.Fatal(err)
	}
	links, err := e.store.PullLinks(e.systemCtx(), connection)
	if err != nil || len(links) != 1 {
		t.Fatalf("links: %+v %v", links, err)
	}
	return links[0]
}

func (e *flushEnv) enablePostsAt(link chatlinks.Link) error {
	yes := true
	_, err := e.store.SetSyncOptions(e.member(), "deal", e.deal, chatlinks.SyncOptions{Post: &yes, ExpectedLink: &link.ID, ExpectedVersion: &link.Version})
	return err
}

func (e *flushEnv) requestBackfill(t *testing.T) {
	t.Helper()
	e.exec(t, `UPDATE chat_link SET backfill_requested=true, post_supported=true, post_disabled=true WHERE id=$1`, e.link)
}

func TestFinishedRootScanKeepsTheVersionThePreviewRead(t *testing.T) {
	t.Parallel()
	e := setupFlush(t)
	e.requestBackfill(t)
	ctx := e.systemCtx()
	reviewed := e.pulledLink(t)
	scan, err := e.store.StartRootScan(ctx, reviewed, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.store.RecordRootPage(ctx, reviewed, scan, chatwire.RootPage{}); err != nil {
		t.Fatal(err)
	}
	if after := e.pulledLink(t); after.BackfillRequested || after.Version != reviewed.Version {
		t.Fatalf("finished read changed the reviewed link: backfill=%v version %d -> %d", after.BackfillRequested, reviewed.Version, after.Version)
	}
	if err := e.enablePostsAt(reviewed); err != nil {
		t.Fatalf("a finished read refused the click: %v", err)
	}
}

func TestFinishedHistoryPullKeepsTheVersionThePreviewRead(t *testing.T) {
	t.Parallel()
	e := setupFlush(t)
	e.requestBackfill(t)
	reviewed := e.pulledLink(t)
	moved, err := e.store.AdvanceHistory(e.systemCtx(), e.link, nil, 7, true)
	if err != nil || !moved {
		t.Fatalf("history did not move: %v %v", moved, err)
	}
	if err := e.enablePostsAt(reviewed); err != nil {
		t.Fatalf("a finished history pull refused the click: %v", err)
	}
}

func TestChangeTheMemberReviewedStillRaisesTheVersion(t *testing.T) {
	t.Parallel()
	changes := map[string]string{
		"verbosity":     `UPDATE chat_link SET verbosity='everything' WHERE id=$1`,
		"root_id":       `UPDATE chat_link SET root_id='root-two' WHERE id=$1`,
		"status":        `UPDATE chat_link SET status='channel_gone' WHERE id=$1`,
		"read_disabled": `UPDATE chat_link SET read_disabled=true WHERE id=$1`,
	}
	for column, update := range changes {
		t.Run(column, func(t *testing.T) {
			t.Parallel()
			e := setupFlush(t)
			e.requestBackfill(t)
			reviewed := e.pulledLink(t)
			e.exec(t, update, e.link)
			var version int64
			if err := e.owner.QueryRow(context.Background(), `SELECT version FROM chat_link WHERE id=$1`, e.link).Scan(&version); err != nil {
				t.Fatal(err)
			}
			if version == reviewed.Version {
				t.Fatalf("changing %s kept version %d", column, version)
			}
			if err := e.enablePostsAt(reviewed); !errors.Is(err, apperrors.ErrConflict) {
				t.Fatalf("changing %s did not refuse the stale click: %v", column, err)
			}
		})
	}
}
