// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package graph

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func folderTree() []FolderNode {
	return []FolderNode{
		{ID: inboxFolderID, Path: "Inbox", Messages: 9},
		{ID: sentFolderID, Path: "Sent Items", Messages: 4},
		{ID: "f-cust", Path: "Customers", Messages: 3},
		{ID: "f-acme", Parent: "f-cust", Path: "Customers/Acme", Messages: 2},
		{ID: junkFolderID, Path: "Junk Email", Messages: 7},
		{ID: "f-spam", Parent: junkFolderID, Path: "Junk Email/Spam", Messages: 1},
	}
}

func TestListBackfillFoldersOffersOwnFoldersNeverJunkOrTheStandingOnes(t *testing.T) {
	c := pinnedConn(&fakeAPI{historyTree: folderTree()}).WithHistoryFolders([]string{FolderPickable})
	got, _, err := c.ListBackfillFolders(context.Background(), authBytes(t))
	if err != nil {
		t.Fatalf("ListBackfillFolders: %v", err)
	}
	want := []connector.BackfillFolder{
		{ID: "f-cust", Path: "Customers", Messages: 3},
		{ID: "f-acme", Path: "Customers/Acme", Messages: 2},
	}
	if !slices.Equal(got, want) {
		t.Errorf("offered = %+v, want %+v (no Inbox, Sent Items, Junk Email or its subfolder)", got, want)
	}
}

func TestListBackfillFoldersSaysWhenTheWalkStoppedShort(t *testing.T) {
	c := pinnedConn(&fakeAPI{historyTree: folderTree(), historyCut: true}).WithHistoryFolders([]string{FolderPickable})
	_, partial, err := c.ListBackfillFolders(context.Background(), authBytes(t))
	if err != nil || !partial {
		t.Errorf("partial = %v, %v; want true", partial, err)
	}
}

func TestPickedRefsSkipsAFolderMovedUnderAnExcludedTree(t *testing.T) {
	api := &fakeAPI{
		knownFolders: map[string]bool{"f-acme": true, "f-ok": true},
		parentOf:     map[string]string{"f-acme": "f-mid", "f-mid": junkFolderID},
	}
	c := pinnedConn(api)
	ctx := connector.WithBackfillFolders(context.Background(), []connector.BackfillFolder{
		{ID: "f-acme", Path: "Customers/Acme"}, {ID: "f-ok", Path: "Other"},
	})
	got, err := c.pickedRefs(ctx, "access-1")
	if err != nil || len(got) != 1 || got[0].ID != "f-ok" {
		t.Errorf("pickedRefs = %+v, %v; want only f-ok", got, err)
	}
}

func TestListBackfillFoldersOffersNothingUnlessTheInstallationAllowsPicking(t *testing.T) {
	for _, extra := range [][]string{nil, {FolderArchive}} {
		c := pinnedConn(&fakeAPI{historyTree: folderTree()}).WithHistoryFolders(extra)
		got, _, err := c.ListBackfillFolders(context.Background(), authBytes(t))
		if err != nil || len(got) != 0 {
			t.Errorf("extra %v: offered %+v, %v; want nothing", extra, got, err)
		}
	}
}

func TestBackfillWalksAndCountsExactlyThePickedFolders(t *testing.T) {
	api := &fakeAPI{
		knownFolders: map[string]bool{"f-acme": true},
		listIDs:      []string{"m-in", "m-acme", "m-junk"},
		folderOf:     map[string]string{"m-acme": "f-acme"},
		junkIDs:      map[string]bool{"m-junk": true},
		raws: map[string][]byte{
			"m-in":   rawMsg("in@mail.example", "alice@acme.com"),
			"m-acme": sentMsg("acme@mail.example", "bob@acme.com"),
		},
		estimate: 2,
	}
	// Even with Archive allowed, a pick replaces the extras.
	c := pinnedConn(api).WithHistoryFolders([]string{FolderArchive})
	ctx := connector.WithBackfillFolders(context.Background(), []connector.BackfillFolder{{ID: "f-acme", Path: "Customers/Acme"}})

	if _, err := c.EstimateBackfill(ctx, authBytes(t), time.Time{}); err != nil {
		t.Fatalf("EstimateBackfill: %v", err)
	}
	if want := []string{"folder-sent", "folder-inbox", "f-acme"}; !slices.Equal(api.estimateFolders, want) {
		t.Errorf("counted %v, want %v", api.estimateFolders, want)
	}
	sink := &recordingSink{}
	res, err := c.BackfillPage(ctx, authBytes(t), time.Time{}, "", sink)
	if err != nil || res.Scanned != 2 {
		t.Fatalf("BackfillPage = %+v, %v; want the inbox and picked-folder messages walked, junk left", res, err)
	}
	if len(api.fetched) != 2 || slices.Contains(api.fetched, "m-junk") {
		t.Errorf("fetched %v, want m-in and m-acme only", api.fetched)
	}
}

func TestBackfillWalksPastAPickedFolderDeletedSinceThePreview(t *testing.T) {
	api := &fakeAPI{listIDs: []string{"m-in"}, raws: map[string][]byte{"m-in": rawMsg("in@mail.example", "alice@acme.com")}}
	api.knownFolders = nil
	c := New(&fakeOAuth{access: "access-1"}, &goneFolders{fakeAPI: api, gone: "f-gone"})
	c.now = func() time.Time { return pinned }
	ctx := connector.WithBackfillFolders(context.Background(), []connector.BackfillFolder{{ID: "f-gone", Path: "Old"}})
	res, err := c.BackfillPage(ctx, authBytes(t), time.Time{}, "", &recordingSink{})
	if err != nil || res.Scanned != 1 {
		t.Fatalf("BackfillPage = %+v, %v; want the standing folders walked", res, err)
	}
}

// goneFolders answers one folder id as absent, as Graph does after a delete.
type goneFolders struct {
	*fakeAPI
	gone string
}

func (g *goneFolders) FolderID(ctx context.Context, access, name string) (string, error) {
	if name == g.gone {
		return "", errFolderAbsent
	}
	return g.fakeAPI.FolderID(ctx, access, name)
}

// brokenAPI fails the discovery calls the way a provider outage would.
type brokenAPI struct {
	*fakeAPI
	listErr, idErr error
}

func (b brokenAPI) ListHistoryFolders(ctx context.Context, access string) ([]FolderNode, bool, error) {
	if b.listErr != nil {
		return nil, false, b.listErr
	}
	return b.fakeAPI.ListHistoryFolders(ctx, access)
}

func (b brokenAPI) FolderID(ctx context.Context, access, name string) (string, error) {
	if b.idErr != nil {
		return "", b.idErr
	}
	return b.fakeAPI.FolderID(ctx, access, name)
}

func TestListBackfillFoldersSurfacesProviderAndCredentialFailures(t *testing.T) {
	boom := errors.New("provider down")
	cases := map[string]brokenAPI{
		"the folder walk fails": {fakeAPI: &fakeAPI{}, listErr: boom},
		"a folder lookup fails": {fakeAPI: &fakeAPI{historyTree: folderTree()}, idErr: boom},
	}
	for name, api := range cases {
		c := New(&fakeOAuth{access: "access-1"}, api).WithHistoryFolders([]string{FolderPickable})
		if _, _, err := c.ListBackfillFolders(context.Background(), authBytes(t)); !errors.Is(err, boom) {
			t.Errorf("%s: err = %v, want the provider error", name, err)
		}
	}
	c := pinnedConn(&fakeAPI{}).WithHistoryFolders([]string{FolderPickable})
	if _, _, err := c.ListBackfillFolders(context.Background(), connector.Auth("not json")); err == nil {
		t.Error("an unreadable credential must fail the listing")
	}
}
