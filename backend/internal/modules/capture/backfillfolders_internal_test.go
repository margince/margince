// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func pickedContext() context.Context {
	return connector.WithBackfillFolders(context.Background(), []connector.BackfillFolder{
		{ID: "b", Path: "Customers/Acme"}, {ID: "a", Path: "Customers"},
	})
}

func TestPickedFoldersJSONIsNilForNoPickAndStoresThePickOtherwise(t *testing.T) {
	t.Parallel()
	if got, err := pickedFoldersJSON(context.Background()); err != nil || got != nil {
		t.Errorf("no pick = %s, %v; want nil", got, err)
	}
	got, err := pickedFoldersJSON(pickedContext())
	if err != nil {
		t.Fatalf("pickedFoldersJSON: %v", err)
	}
	back, err := withStoredFolders(context.Background(), got)
	if err != nil {
		t.Fatalf("withStoredFolders: %v", err)
	}
	if n := len(connector.BackfillFoldersFrom(back)); n != 2 {
		t.Errorf("round trip kept %d folders, want 2", n)
	}
}

func TestPickedIDsJSONIsSortedAndEmptyListForNoPick(t *testing.T) {
	t.Parallel()
	got, err := pickedIDsJSON(pickedContext())
	if err != nil || string(got) != `["a","b"]` {
		t.Errorf("ids = %s, %v; want [\"a\",\"b\"]", got, err)
	}
	if got, err := pickedIDsJSON(context.Background()); err != nil || string(got) != `[]` {
		t.Errorf("no pick ids = %s, %v; want []", got, err)
	}
}

func TestWithStoredFoldersKeepsContextWhenNothingStoredAndRejectsBadJSON(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	if got, err := withStoredFolders(ctx, nil); err != nil || got != ctx {
		t.Errorf("nothing stored must return the context untouched, got err %v", err)
	}
	if _, err := withStoredFolders(ctx, []byte("{")); err == nil {
		t.Error("unreadable stored folders must fail")
	}
}

func TestPageStartReadsTheTokenAndTheStoredPickAndFailsOnEitherBeingBad(t *testing.T) {
	t.Parallel()
	ctx, token, err := pageStart(context.Background(), []byte(`{"page_token":"p2"}`), []byte(`[{"id":"a","path":"Customers"}]`))
	if err != nil || token != "p2" {
		t.Fatalf("pageStart = %q, %v", token, err)
	}
	if got := connector.BackfillFoldersFrom(ctx); !slices.Equal(got, []connector.BackfillFolder{{ID: "a", Path: "Customers"}}) {
		t.Errorf("stored pick = %+v", got)
	}
	if _, _, err := pageStart(context.Background(), []byte("{"), nil); err == nil {
		t.Error("a bad cursor must fail")
	}
	if _, _, err := pageStart(context.Background(), nil, []byte("{")); err == nil {
		t.Error("bad stored folders must fail")
	}
}

func TestWithPickedBackfillFoldersNeedsNoProviderCallForNoPick(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	got, err := (&Registry{}).WithPickedBackfillFolders(ctx, Mailbox{}, ids.UserID{}, nil)
	if err != nil || got != ctx {
		t.Errorf("empty pick = %v, want the context untouched", err)
	}
}

// Without a resolvable authority the member may not capture. No folder is
// listed and no provider is asked. The pick itself is refused with that error.
func TestBackfillFoldersAndAPickStopWhereTheMemberMayNotCapture(t *testing.T) {
	t.Parallel()
	r := &Registry{}
	ctx := context.Background()
	if got, _, err := r.BackfillFolders(ctx, Mailbox{}, ids.UserID{}); err == nil || got != nil {
		t.Errorf("BackfillFolders = %v, %v; want the refusal", got, err)
	}
	if _, err := r.WithPickedBackfillFolders(ctx, Mailbox{}, ids.UserID{}, []string{"a"}); err == nil {
		t.Error("a pick for a member who may not capture must fail")
	}
}
