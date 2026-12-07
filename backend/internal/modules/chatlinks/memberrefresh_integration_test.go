// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatlinks

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestConcurrentMemberReadsShareOneRotatingRefreshWithoutChangingAudienceVersion(t *testing.T) {
	t.Parallel()
	e := setupSlackMemberLinks(t)
	vault := keyvault.NewMemory()
	e.store.WithMessenger(func() keyvault.Vault { return vault }, func(context.Context, MemberGrant, []byte) (messaging.Client, error) {
		return identityClient{identity: messaging.Identity{Workspace: "TEAM", Member: messaging.Member{ID: "REP", Active: true}}}, nil
	})
	ctx := e.seat(e.rep)
	grant, err := e.store.ConnectMember(ctx, MemberGrant{Provider: "slack", Workspace: "TEAM", Member: "REP"}, []byte("old-token"))
	if err != nil {
		t.Fatal(err)
	}
	var refreshes atomic.Int64
	e.store.WithMemberRefresh(func(_ context.Context, _ MemberGrant, raw []byte) ([]byte, error) {
		if string(raw) == "old-token" {
			refreshes.Add(1)
			return []byte("new-token"), nil
		}
		return raw, nil
	})
	answers := make(chan error, 2)
	for range 2 {
		go func() { _, _, err := e.store.OpenMember(ctx, "slack"); answers <- err }()
	}
	for range 2 {
		if err := <-answers; err != nil {
			t.Fatal(err)
		}
	}
	if refreshes.Load() != 1 {
		t.Fatalf("rotating token spent %d times", refreshes.Load())
	}
	current, err := e.store.MemberGrant(ctx, "slack")
	if err != nil || current.Version != grant.Version || current.credential == grant.credential {
		t.Fatalf("refresh invalidated reviewed conversation or kept old secret: %v", err)
	}
	ws := ids.From[ids.WorkspaceKind](e.ws)
	if _, err := vault.Get(ctx, ws, keyvault.Ref(grant.credential)); !errors.Is(err, keyvault.ErrNotFound) {
		t.Fatalf("superseded refresh token survived: %v", err)
	}
	raw, err := vault.Get(ctx, ws, keyvault.Ref(current.credential))
	if err != nil || string(raw) != "new-token" {
		t.Fatal("rotated credential was not committed")
	}
}

// memberStoreBreakingCommit is e.store on a pool whose COMMIT after the grant's
// credential UPDATE breaks, as testdb.OwnPoolBreakingCommit describes.
func memberStoreBreakingCommit(t *testing.T, e *linkEnv, landed bool, vault keyvault.Vault) (*Store, *atomic.Bool) {
	t.Helper()
	pool, fired, err := testdb.OwnPoolBreakingCommit(context.Background(), os.Getenv("MARGINCE_TEST_APP_DSN"),
		"UPDATE chat_member_grant SET credential_ref", landed)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var connection ids.UUID
	if err := e.owner.QueryRow(context.Background(), `SELECT id FROM channel_connection`).Scan(&connection); err != nil {
		t.Fatal(err)
	}
	store := NewStore(database.BindTo(pool, ids.From[ids.WorkspaceKind](e.ws)), fakeChats{chat: e.chat, connection: connection}, e.flush, e.onlyRep)
	store.WithMemberAuthority(func(ctx context.Context, _ pgx.Tx) (context.Context, error) { return ctx, nil })
	store.WithMessenger(func() keyvault.Vault { return vault }, func(context.Context, MemberGrant, []byte) (messaging.Client, error) {
		return identityClient{identity: messaging.Identity{Workspace: "TEAM", Member: messaging.Member{ID: "REP", Active: true}}}, nil
	})
	store.WithMemberRefresh(func(_ context.Context, _ MemberGrant, raw []byte) ([]byte, error) {
		if string(raw) == "old-token" {
			return []byte("new-token"), nil
		}
		return raw, nil
	})
	return store, fired
}

func TestAMemberRefreshWhoseCommitLandsKeepsTheCredentialTheGrantNames(t *testing.T) {
	for name, landed := range map[string]bool{"the commit landed": true, "the commit never reached the server": false} {
		t.Run(name, func(t *testing.T) {
			e := setupSlackMemberLinks(t)
			vault := keyvault.NewMemory()
			providerVault(e, vault)
			ctx := e.seat(e.rep)
			grant, err := e.store.ConnectMember(ctx, MemberGrant{Provider: "slack", Workspace: "TEAM", Member: "REP"}, []byte("old-token"))
			if err != nil {
				t.Fatal(err)
			}
			broken, fired := memberStoreBreakingCommit(t, e, landed, vault)
			_, _, err = broken.OpenMember(ctx, "slack")
			if !fired.Load() {
				t.Fatal("the broken COMMIT did not happen")
			}
			if (err == nil) != landed {
				t.Fatalf("OpenMember answered %v; want success only when the commit landed", err)
			}
			current, err := e.store.MemberGrant(ctx, "slack")
			if err != nil {
				t.Fatal(err)
			}
			ws := ids.From[ids.WorkspaceKind](e.ws)
			raw, err := vault.Get(ctx, ws, keyvault.Ref(current.credential))
			want := map[bool]string{true: "new-token", false: "old-token"}[landed]
			if err != nil || string(raw) != want {
				t.Fatalf("the grant names a credential reading %q (%v), want %q", raw, err, want)
			}
			if _, _, err := e.store.OpenMember(ctx, "slack"); err != nil {
				t.Fatalf("the next open failed: %v", err)
			}
			if landed {
				if _, err := vault.Get(ctx, ws, keyvault.Ref(grant.credential)); !errors.Is(err, keyvault.ErrNotFound) {
					t.Fatalf("the superseded credential survived: %v", err)
				}
			}
		})
	}
}

// providerVault wires the messenger to vault for the fixture's own store.
func providerVault(e *linkEnv, vault keyvault.Vault) {
	e.store.WithMessenger(func() keyvault.Vault { return vault }, func(context.Context, MemberGrant, []byte) (messaging.Client, error) {
		return identityClient{identity: messaging.Identity{Workspace: "TEAM", Member: messaging.Member{ID: "REP", Active: true}}}, nil
	})
}
