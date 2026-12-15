// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/modules/capture/zalo/zalotest"
	"github.com/margince/margince/backend/internal/platform/keyvault"
)

var shopGrant = zalotest.Grant{OAID: "oa-shop", AppID: "app-1", AppSecret: "app-secret"}

// pasted is the grant an admin pastes for the shop OA.
func pasted(access, refresh string) zaloGrant {
	return zaloGrant{App: zalo.App{ID: shopGrant.AppID, Secret: shopGrant.AppSecret}, OAID: shopGrant.OAID, AccessToken: access, RefreshToken: refresh}
}

func zaloStore(t *testing.T) (*ChannelStore, *zalotest.Zalo) {
	t.Helper()
	fake, client := zalotest.New(t)
	return (&ChannelStore{}).WithZaloClient(client), fake
}

func zaloCode(err error) string {
	if refused, ok := errors.AsType[*ZaloSetupError](err); ok {
		return refused.Code
	}
	return ""
}

func TestAZaloCheckSealsTheRenewedPairInPlaceOfThePastedOne(t *testing.T) {
	store, fake := zaloStore(t)
	fake.Grant(shopGrant, "access", "refresh")

	tokens, _, err := store.checkZaloGrant(context.Background(), pasted("access", "refresh"))
	if err != nil {
		t.Fatal(err)
	}
	if tokens.AccessToken != "zalo-access-1" || tokens.RefreshToken != "zalo-refresh-1" {
		t.Errorf("tokens %+v, want the pair Zalo renewed: the pasted refresh token is spent", tokens)
	}
	if left := time.Until(tokens.ExpiresAt); left < 24*time.Hour || left > 26*time.Hour {
		t.Errorf("the renewed pair expires in %v, want the 25 hours Zalo stated", left)
	}
}

func TestAZaloCheckAnswersTheNameZaloShowsForTheOA(t *testing.T) {
	store, fake := zaloStore(t)
	fake.Grant(shopGrant, "access", "refresh")

	_, oa, err := store.checkZaloGrant(context.Background(), pasted("access", "refresh"))
	if err != nil {
		t.Fatal(err)
	}
	if oa.ID != shopGrant.OAID || oa.Name != "OA oa-shop" {
		t.Errorf("checked %+v, want the shop OA with the name Zalo answered for it", oa)
	}
}

func TestAnExpiredAccessTokenIsRenewedAndTheOACheckedWithTheNewOne(t *testing.T) {
	store, fake := zaloStore(t)
	fake.Grant(shopGrant, "access", "refresh")
	delete(fake.Access, "access")

	if _, _, err := store.checkZaloGrant(context.Background(), pasted("access", "refresh")); err != nil {
		t.Fatalf("an expired access token with a good refresh token got %v, want it accepted", err)
	}
	if fake.Refreshes() != 1 {
		t.Errorf("%d refreshes, want one", fake.Refreshes())
	}
}

func TestTokensOfAnotherOAAreRefusedBeforeZaloSpendsThem(t *testing.T) {
	store, fake := zaloStore(t)
	fake.Grant(zalotest.Grant{OAID: "oa-other", AppID: "app-1", AppSecret: "app-secret"}, "access", "refresh")

	_, _, err := store.checkZaloGrant(context.Background(), pasted("access", "refresh"))
	if zaloCode(err) != ZaloOAMismatch || fake.Refreshes() != 0 {
		t.Errorf("got %v after %d refreshes, want %s with the refresh token unspent", err, fake.Refreshes(), ZaloOAMismatch)
	}
}

func TestAnotherOAFoundOnlyAfterTheRefreshIsStillRefused(t *testing.T) {
	store, fake := zaloStore(t)
	fake.Grant(zalotest.Grant{OAID: "oa-other", AppID: "app-1", AppSecret: "app-secret"}, "expired", "refresh")
	delete(fake.Access, "expired")

	if _, _, err := store.checkZaloGrant(context.Background(), pasted("expired", "refresh")); zaloCode(err) != ZaloOAMismatch {
		t.Errorf("got %v, want %s", err, ZaloOAMismatch)
	}
}

func TestARefreshTokenOfAnotherOAIsRefusedEvenWithThisOAsAccessToken(t *testing.T) {
	store, fake := zaloStore(t)
	fake.Grant(shopGrant, "access", "shop-refresh")
	fake.Grant(zalotest.Grant{OAID: "oa-other", AppID: "app-1", AppSecret: "app-secret"}, "other-access", "refresh")

	tokens, _, err := store.checkZaloGrant(context.Background(), pasted("access", "refresh"))
	if zaloCode(err) != ZaloOAMismatch || tokens != (zaloTokens{}) {
		t.Errorf("got %+v, %v, want %s and no pair: the renewed pair reads another OA", tokens, err, ZaloOAMismatch)
	}
}

func TestTheZaloCheckNamesWhatToFix(t *testing.T) {
	cases := []struct {
		name      string
		grant     zaloGrant
		breakZalo func(*zalotest.Zalo)
		want      string
	}{
		{"an app secret Zalo does not know", zaloGrant{App: zalo.App{ID: "app-1", Secret: "wrong"}, OAID: "oa-shop", AccessToken: "access", RefreshToken: "refresh"}, nil, ZaloGrantRefused},
		{"a refresh token Zalo does not know", pasted("access", "spent"), nil, ZaloGrantRefused},
		{"Zalo down", pasted("access", "refresh"), func(z *zalotest.Zalo) { z.Down = true }, ZaloUnreachable},
		{"a refresh with no answer", pasted("access", "refresh"), func(z *zalotest.Zalo) { z.RefreshDown = true }, ZaloTokenSpent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, fake := zaloStore(t)
			fake.Grant(shopGrant, "access", "refresh")
			if tc.breakZalo != nil {
				tc.breakZalo(fake)
			}
			if _, _, err := store.checkZaloGrant(context.Background(), tc.grant); zaloCode(err) != tc.want {
				t.Errorf("got %v (code %q), want %q", err, zaloCode(err), tc.want)
			}
		})
	}
}

func TestAStoreWithoutZaloOrAVaultCannotConnect(t *testing.T) {
	_, client := zalotest.New(t)
	for name, store := range map[string]*ChannelStore{
		"no zalo client": (&ChannelStore{}).withVault(keyvault.NewMemory()),
		"no vault":       (&ChannelStore{}).WithZaloClient(client),
	} {
		if err := store.requireZaloWiring(); !errors.Is(err, ErrChannelWiringIncomplete) {
			t.Errorf("%s: got %v, want ErrChannelWiringIncomplete", name, err)
		}
	}
	if err := (&ChannelStore{}).WithZaloClient(client).withVault(keyvault.NewMemory()).requireZaloWiring(); err != nil {
		t.Errorf("a store with both got %v", err)
	}
}

func TestARenewedPairIsSavedEvenWhenTheRequestEnds(t *testing.T) {
	store := &ChannelStore{log: slog.New(slog.DiscardHandler)}
	request, cancel := context.WithCancel(context.Background())
	cancel()
	err := store.saveRenewedZaloPair(request, func(ctx context.Context) error { return ctx.Err() })
	if err != nil {
		t.Errorf("the save saw %v, want it to outlive the ended request: Zalo already spent the pasted token", err)
	}
}

func TestAFailedSaveAfterTheRenewalSaysTheTokenIsSpent(t *testing.T) {
	store := &ChannelStore{log: slog.New(slog.DiscardHandler)}
	cause := errors.New("vault down")
	err := store.saveRenewedZaloPair(context.Background(), func(context.Context) error { return cause })
	if zaloCode(err) != ZaloTokenSpent || !errors.Is(err, cause) {
		t.Errorf("got %v, want %s wrapping the cause: the pasted refresh token no longer works", err, ZaloTokenSpent)
	}
}

func TestARenewalKeepsTheSavesTimeOrNeverAsksZalo(t *testing.T) {
	for name, tc := range map[string]struct {
		deadline time.Duration
		asked    bool
	}{
		"no deadline":                   {0, true},
		"time for the refresh and save": {time.Hour, true},
		"no time left before the save":  {time.Second, false},
	} {
		t.Run(name, func(t *testing.T) {
			fake, client := zalotest.New(t)
			fake.Grant(shopGrant, "access", "refresh")
			ctx := context.Background()
			if tc.deadline > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tc.deadline)
				defer cancel()
			}
			renewer := &ZaloRenewer{Client: client, SaveWithin: time.Minute}
			pair, err := renewer.refresh(ctx, zalo.App{ID: shopGrant.AppID, Secret: shopGrant.AppSecret}, "refresh")
			if asked := fake.Refreshes() == 1; asked != tc.asked {
				t.Fatalf("Zalo asked = %v, want %v: a refresh sent without the save's time can spend the token for nothing", asked, tc.asked)
			}
			if tc.asked && (err != nil || pair.RefreshToken != "zalo-refresh-1") {
				t.Fatalf("pair %+v, err %v, want Zalo's one new pair", pair, err)
			}
			if !tc.asked && err == nil {
				t.Fatal("a refresh never sent reported a new pair")
			}
		})
	}
}
