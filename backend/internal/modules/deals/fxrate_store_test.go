// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The clock-free shape gates only — currency and rate. The effective-day guard
// moved into writeFxRate (sampled at write time), so its past/future behaviour
// is proven in the integration lane (TestFxRateAppendForward /
// TestFxRateRejectsPastBaseAndNonPositive) where a fixed clock is injected.
func TestNormalizeFxCurrencyRate(t *testing.T) {
	t.Run("uppercases and accepts a valid currency + rate", func(t *testing.T) {
		from, err := normalizeFxCurrencyRate(SetFxRateInput{FromCurrency: "usd", Rate: "0.92"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if from != "USD" {
			t.Errorf("from = %q, want USD", from)
		}
	})

	cases := map[string]SetFxRateInput{
		"non-3-letter currency": {FromCurrency: "US", Rate: "0.9"},
		"non-letter currency":   {FromCurrency: "U5D", Rate: "0.9"},
		"empty currency":        {FromCurrency: "", Rate: "0.9"},
		"zero rate":             {FromCurrency: "USD", Rate: "0"},
		"negative rate":         {FromCurrency: "USD", Rate: "-0.5"},
		"non-numeric rate":      {FromCurrency: "USD", Rate: "abc"},
	}
	for name, in := range cases {
		t.Run("rejects "+name, func(t *testing.T) {
			_, err := normalizeFxCurrencyRate(in)
			if _, ok := errors.AsType[*FxRateValidationError](err); !ok {
				t.Fatalf("expected FxRateValidationError, got %v", err)
			}
		})
	}
}

// fxRateCtx binds a human holding exactly one fx_rate grant row.
func fxRateCtx(g principal.ObjectGrant) context.Context {
	return principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:test",
		Permissions: principal.Permissions{
			RoleKeys: []string{"fixture"},
			Objects:  map[string]principal.ObjectGrant{"fx_rate": g},
		},
	})
}

// The upfront half of the sheet's admission pair: it cannot know yet whether
// the write inserts or replaces, so EITHER write grant gets past it and a
// principal holding neither is refused here — before a pool connection is
// taken. The grant-specific half runs inside the transaction and is proven end
// to end in the integration lane (TestFxRateCreateAndUpdateGrantsGateSeparately).
func TestPrepareFxRateAdmitsEitherWriteGrant(t *testing.T) {
	in := SetFxRateInput{FromCurrency: "USD", Rate: "0.92"}
	admitted := map[string]principal.ObjectGrant{
		"create only":       {Create: true},
		"update only":       {Update: true},
		"create and update": {Create: true, Update: true},
	}
	for name, g := range admitted {
		t.Run("admits "+name, func(t *testing.T) {
			if _, err := NewStore(nil, Installation{BaseCurrency: unreachableBaseCurrency}).prepareFxRate(fxRateCtx(g), in); err != nil {
				t.Fatalf("prepareFxRate = %v, want admitted", err)
			}
		})
	}

	refused := map[string]principal.ObjectGrant{
		"read only": {Read: true},
		"no grant":  {},
		// delete is the one verb the sheet never grants (a past-dated row
		// prices historical rollups), so it must not open the write either.
		"delete only": {Delete: true},
	}
	for name, g := range refused {
		t.Run("refuses "+name, func(t *testing.T) {
			_, err := NewStore(nil, Installation{BaseCurrency: unreachableBaseCurrency}).prepareFxRate(fxRateCtx(g), in)
			if !errors.Is(err, apperrors.ErrPermissionDenied) {
				t.Fatalf("prepareFxRate = %v, want ErrPermissionDenied", err)
			}
		})
	}
}

// unreachableBaseCurrency stands in for the installation-settings seam in the
// tests above. prepareFxRate is the connection-free half of the fx write — it
// admits or refuses before any value is resolved — so reaching this is a
// signal that the split moved, not a fixture that needs a currency.
func unreachableBaseCurrency(context.Context, pgx.Tx) (string, error) {
	return "", errors.New("prepareFxRate resolved the base currency; it is meant to run before any connection")
}

// EVERY installation seam a store can be built without must fail closed, and
// the obligation is derived from the struct rather than listed: a field added
// later that orRefusing forgets would otherwise reintroduce exactly the nil
// dereference — inside an open transaction, on a money path — that function
// exists to prevent, and no test would notice.
func TestEveryUninjectedInstallationSeamRefuses(t *testing.T) {
	t.Parallel()
	inst := reflect.ValueOf(Installation{}.orRefusing())
	for i := range inst.NumField() {
		field := inst.Type().Field(i).Name
		t.Run(field, func(t *testing.T) {
			// Each seam shape on this struct must refuse when un-injected, so
			// the test calls whichever this field is. A skipped field is a
			// seam nobody proved fails closed.
			var err error
			switch seam := inst.Field(i).Interface().(type) {
			case InstallationValue:
				if seam == nil {
					t.Fatalf("%s is nil after orRefusing; an un-injected seam must refuse, not panic", field)
				}
				_, err = seam(context.Background(), nil)
			case StampCorrespondence:
				if seam == nil {
					t.Fatalf("%s is nil after orRefusing; an un-injected seam must refuse, not panic", field)
				}
				err = seam(context.Background(), nil, ids.DealID{}, BasisDealWon)
			case EnsurePartner:
				if seam == nil {
					t.Fatalf("%s is nil after orRefusing; an un-injected seam must refuse, not panic", field)
				}
				err = seam(context.Background(), nil, ids.CompanyID{})
			case EnsureContractsShareCompany:
				if seam == nil {
					t.Fatalf("%s is nil after orRefusing; an un-injected seam must refuse, not panic", field)
				}
				err = seam(context.Background(), nil, ids.DealID{}, ids.CompanyID{})
			case EnsureProjectAttachable:
				if seam == nil {
					t.Fatalf("%s is nil after orRefusing; an un-injected seam must refuse, not panic", field)
				}
				err = seam(context.Background(), nil, ids.UUID{})
			case StartDeliveryForWonDeal:
				if seam == nil {
					t.Fatalf("%s is nil after orRefusing; an un-injected seam must refuse, not panic", field)
				}
				err = seam(context.Background(), nil, ids.DealID{}, "")
			case FollowOwner:
				if seam == nil {
					t.Fatalf("%s is nil after orRefusing; an un-injected seam must refuse, not panic", field)
				}
				err = seam(context.Background(), nil, ids.UUID{}, nil, nil)
			case ContractVisibleClause:
				if seam == nil {
					t.Fatalf("%s is nil after orRefusing; an un-injected seam must refuse, not panic", field)
				}
				_, err = seam(context.Background(), "k", func(any) int { return 1 })
			case AuthorEntity:
				if seam == nil {
					t.Fatalf("%s is nil after orRefusing; an un-injected seam must refuse, not panic", field)
				}
				_, err = seam(context.Background(), nil, ids.UserID{})
			case KnownCountry:
				if seam == nil {
					t.Fatalf("%s is nil after orRefusing; an un-injected seam must refuse, not panic", field)
				}
				_, err = seam("de")
			case ManagerOwners:
				if seam == nil {
					t.Fatalf("%s is nil after orRefusing; an un-injected seam must refuse, not panic", field)
				}
				_, err = seam(context.Background(), nil, nil, nil)
			case IssuerEntityReader:
				if seam == nil {
					t.Fatalf("%s is nil after orRefusing; an un-injected seam must refuse, not panic", field)
				}
				_, err = seam(context.Background(), nil, nil)
			case CarryGrants:
				err = seam(context.Background(), nil, "deal", ids.UUID{}, ids.UUID{})
			case []MoveDealRefs:
				if len(seam) == 0 {
					t.Fatalf("%s is empty after orRefusing; an un-injected seam must refuse, not panic", field)
				}
				_, err = seam[0](context.Background(), nil, ids.UUID{}, ids.UUID{})
			case func(context.Context, pgx.Tx, ids.DealID, bool, time.Time) error:
				err = seam(context.Background(), nil, ids.DealID{}, false, time.Time{})
			case MergeReach:
				_, err = seam()
			case WinChanceReader:
				// Optional by design: a store with none keeps the stored
				// probability, which is what a store built outside the
				// composition reads. It must stay nil, never a refusal.
				if seam != nil {
					t.Fatalf("%s is set after orRefusing; an unset win chance read must stay nil", field)
				}
				return
			case WinChanceSQL:
				if seam != nil {
					t.Fatalf("%s is set after orRefusing; an unset win chance read must stay nil", field)
				}
				return
			default:
				t.Fatalf("%s is neither seam shape; teach this test how to call it", field)
			}
			if err == nil {
				t.Fatalf("%s resolved a value with nothing injected", field)
			}
			if !strings.Contains(err.Error(), field) {
				t.Errorf("the refusal should name which seam is missing, got %q", err)
			}
			if !strings.Contains(err.Error(), "installseam.Deals()") {
				t.Errorf("the refusal should name the wiring that fixes it, got %q", err)
			}
		})
	}
}
