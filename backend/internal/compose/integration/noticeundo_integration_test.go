// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestMarkAllReadIsUndoneByItsReaderAndByTheirAgent(t *testing.T) {
	t.Parallel()
	d := apptest.SetupTwoDoors(t, "notice-undo", nil, "read", "write")
	if _, err := notices.NewStore(compose.InstallationDB(d.E.Pool)).Create(
		principal.SystemActing(t.Context(), "system:automation"), notices.NewNotice{
			Recipient: ids.From[ids.UserKind](ids.MustParse(apptest.SessionUserID(t, d.E))),
			Kind:      "automation", Subject: "A deal you own changed stage",
		}); err != nil {
		t.Fatalf("raising a notice: %v", err)
	}
	type marked struct {
		ID              string `json:"id"`
		MarkedReadCount int    `json:"marked_read_count"`
	}

	byReader := marked{MarkedReadCount: -1}
	if status := d.E.Call(t, "POST", "/v1/notices/read-all", nil, nil, &byReader); status != http.StatusOK || byReader.ID == "" || byReader.MarkedReadCount != 1 {
		t.Fatalf("mark all read → %d %+v, want 200 naming the press and 1 notice", status, byReader)
	}
	if status := d.E.Call(t, "POST", "/v1/notices/read-all", nil, nil, nil); status != http.StatusNoContent {
		t.Errorf("mark all read on a clear centre → %d, want 204", status)
	}
	wantUnread(t, d.E, 0)
	for range 2 {
		if status := d.E.Call(t, "POST", "/v1/notices/read-all/"+byReader.ID+"/undo", nil, nil, nil); status != http.StatusNoContent {
			t.Fatalf("undo → %d, want 204 for the first undo and for a repeat", status)
		}
		wantUnread(t, d.E, 1)
	}

	byAgent := marked{MarkedReadCount: -1}
	d.MCP.CallOK(t, "change_attention", AnyMap{"action": "mark_all_notices_read"}).JSON(t, &byAgent)
	if byAgent.ID == "" || byAgent.MarkedReadCount != 1 {
		t.Fatalf("the agent's mark all read answered %+v, want the press and 1 notice", byAgent)
	}
	wantUnread(t, d.E, 0)
	d.MCP.CallOK(t, "change_attention", AnyMap{"action": "undo_mark_all_notices_read", "id": byAgent.ID})
	wantUnread(t, d.E, 1)

	if status := d.E.Call(t, "POST", "/v1/notices/read-all/not-an-id/undo", nil, nil, nil); status != http.StatusUnprocessableEntity {
		t.Errorf("undo of a malformed id → %d, want 422", status)
	}
	// One sentence, so an unknown id and a colleague's press read the same.
	var unknown struct {
		Detail string `json:"detail"`
	}
	if status := d.E.Call(t, "POST", "/v1/notices/read-all/"+ids.NewV7().String()+"/undo", nil, nil, &unknown); status != http.StatusNotFound || unknown.Detail != "not found" {
		t.Errorf("undo of an unknown press → %d %q, want 404 \"not found\"", status, unknown.Detail)
	}
}

func wantUnread(t *testing.T, e *apptest.AppEnv, want int) {
	t.Helper()
	page := struct {
		UnreadCount int `json:"unread_count"`
	}{UnreadCount: -1}
	if status := e.Call(t, "GET", "/v1/notices", nil, nil, &page); status != http.StatusOK || page.UnreadCount != want {
		t.Errorf("the centre → %d with %d unread, want %d", status, page.UnreadCount, want)
	}
}
