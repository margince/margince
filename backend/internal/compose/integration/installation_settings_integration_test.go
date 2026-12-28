// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The installation-settings surface and the mechanism under it, end to end
// (ADR-0090/A135, ADR-0085 §7).
//
// Three things need a real database to prove, and none of them can be shown
// with a unit test:
//
//   - an UNSET setting resolves to its registered default, which is the state
//     every installation is in before anyone touches it;
//   - a change commits the row AND its audit entry together, while an
//     idempotent re-assert writes neither;
//   - the base currency stops being changeable once a deal has frozen a
//     conversion rate against it, and says how many did.
//
// The last one is the one that fails open: an unwired freeze probe simply
// leaves the currency editable, so only a test that CREATES the converted deal
// can tell a working guard from an absent one.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/currencylock"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// installationSettingsCtx builds a human principal in the env workspace with a
// specific installation_settings grant.
func (e *teamEnv) installationSettingsCtx(grant principal.ObjectGrant) context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + ids.NewV7().String(), UserID: ids.NewV7(),
		Permissions: principal.Permissions{
			Objects:  map[string]principal.ObjectGrant{"installation_settings": grant},
			RowScope: principal.RowScopeAll,
		},
	})
}

func installationAuditCount(t *testing.T, e *teamEnv) int {
	t.Helper()
	var n int
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			`SELECT count(*) FROM audit_log WHERE entity_type = 'installation_settings'`).Scan(&n)
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestInstallationSettingsReadWriteAndGate(t *testing.T) {
	t.Parallel()
	e := setupTeams(t)
	store := identity.NewInstallationSettings(e.DB(), compose.NewSettingsStore(e.Pool), compose.StoredConfig(e.Pool))

	admin := e.installationSettingsCtx(principal.ObjectGrant{Read: true, Update: true})
	rep := e.installationSettingsCtx(principal.ObjectGrant{Read: true})
	none := e.installationSettingsCtx(principal.ObjectGrant{})

	// This harness inserts its workspace directly rather than bootstrapping,
	// so no setting row exists: the read must answer with the REGISTERED
	// DEFAULTS. That is the state every installation is in before anyone
	// writes a setting, and the path that lets a new setting ship without
	// backfilling anything. (That bootstrap seeds real values instead is
	// proven where bootstrap actually runs — installation_integration_test.go.)
	got, err := store.GetInstallation(rep)
	if err != nil {
		t.Fatalf("a read grant could not read the installation settings: %v", err)
	}
	if got.Timezone != "UTC" || got.BaseCurrency != "EUR" {
		t.Errorf("unset settings read as timezone=%q currency=%q, want the registered defaults UTC/EUR",
			got.Timezone, got.BaseCurrency)
	}
	if got.BaseCurrencyLocked {
		t.Error("the base currency is locked on a fixture with no converted deals")
	}

	// No grant reads nothing.
	if _, err := store.GetInstallation(none); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("read without a grant returned %v, want ErrPermissionDenied", err)
	}
	// A read grant is not a write grant.
	newZone := "Europe/Berlin"
	if _, err := store.UpdateInstallation(rep, identity.InstallationPatch{Timezone: &newZone}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("write with only a read grant returned %v, want ErrPermissionDenied", err)
	}

	before := installationAuditCount(t, e)

	// A real change commits the row and its audit entry together.
	updated, err := store.UpdateInstallation(admin, identity.InstallationPatch{Timezone: &newZone})
	if err != nil {
		t.Fatalf("moving the installation's zone: %v", err)
	}
	if updated.Timezone != newZone {
		t.Errorf("timezone = %q after the write, want %q", updated.Timezone, newZone)
	}
	if n := installationAuditCount(t, e); n != before+1 {
		t.Errorf("audit rows = %d, want %d — a settings change is audited", n, before+1)
	}

	// Re-asserting the same value is a no-op: no second audit row. An
	// idempotent PATCH must not litter the ledger.
	if _, err := store.UpdateInstallation(admin, identity.InstallationPatch{Timezone: &newZone}); err != nil {
		t.Fatalf("re-asserting the same zone: %v", err)
	}
	if n := installationAuditCount(t, e); n != before+1 {
		t.Errorf("audit rows = %d after an unchanged write, want %d", n, before+1)
	}

	// A read reflects the write.
	reread, err := store.GetInstallation(rep)
	if err != nil {
		t.Fatal(err)
	}
	if reread.Timezone != newZone {
		t.Errorf("re-read timezone = %q, want %q", reread.Timezone, newZone)
	}
}

func TestInstallationSettingsRefuseValuesTheOwningModuleRejects(t *testing.T) {
	t.Parallel()
	e := setupTeams(t)
	store := identity.NewInstallationSettings(e.DB(), compose.NewSettingsStore(e.Pool), compose.StoredConfig(e.Pool))
	admin := e.installationSettingsCtx(principal.ObjectGrant{Read: true, Update: true})

	blank := "   "
	if _, err := store.UpdateInstallation(admin, identity.InstallationPatch{Name: &blank}); err == nil {
		t.Error("a whitespace-only company name was accepted")
	}

	notAZone := "Mars/Olympus_Mons"
	if _, err := store.UpdateInstallation(admin, identity.InstallationPatch{Timezone: &notAZone}); err == nil {
		t.Error("a zone name this server's tzdata does not know was accepted")
	}

	notACurrency := "EURO"
	_, err := store.UpdateInstallation(admin, identity.InstallationPatch{BaseCurrency: &notACurrency})
	if err == nil {
		t.Error("a four-letter base currency was accepted")
	}
	// The refusal names the setting and says what to type instead, on every
	// surface — it implements FieldFault rather than being a bare error.
	var fault apperrors.FieldFault
	if !errors.As(err, &fault) {
		t.Fatalf("refusal does not classify as a field fault: %v", err)
	}
	field, _, message := fault.FieldFault()
	if field != "installation.base_currency" {
		t.Errorf("refusal names field %q, want the setting key", field)
	}
	if !strings.Contains(message, "ISO-4217") {
		t.Errorf("refusal message %q does not say what a base currency is", message)
	}

	// The fiscal start is the one field of this patch that is not a string, so
	// it is the one whose encoding could be wrong in a way the others cannot
	// show. A month outside 1..12 must be refused by the entry, not stored.
	thirteen := 13
	_, err = store.UpdateInstallation(admin, identity.InstallationPatch{FiscalYearStartMonth: &thirteen})
	if err == nil {
		t.Fatal("a thirteenth month was accepted as a fiscal year start")
	}
	if !errors.As(err, &fault) {
		t.Fatalf("the fiscal-start refusal does not classify as a field fault: %v", err)
	}
	field, _, message = fault.FieldFault()
	if field != "installation.fiscal_year_start_month" {
		t.Errorf("the fiscal-start refusal names field %q, want the setting key", field)
	}
	// The value that was refused, quoted back. Without it the caller is told a
	// range and left to work out which of their fields was out of it.
	if !strings.Contains(message, "13") {
		t.Errorf("the fiscal-start refusal %q does not quote the month it refused", message)
	}
}

// The fiscal start travels the REAL write path — patch, encode, validate,
// store, read back.
//
// It earns its own test because every other test of this setting writes the
// `setting` row with raw SQL, so `UpdateInstallation` could be broken for this
// field alone and the report tests would stay green: they would be asserting
// against a row they had written themselves. It is also the only non-string
// field on the patch, so it is the one that proves the encoding is per-type
// rather than accidentally string-shaped.
func TestInstallationSettingsRoundTripTheFiscalYearStart(t *testing.T) {
	t.Parallel()
	e := setupTeams(t)
	store := identity.NewInstallationSettings(e.DB(), compose.NewSettingsStore(e.Pool), compose.StoredConfig(e.Pool))
	admin := e.installationSettingsCtx(principal.ObjectGrant{Read: true, Update: true})

	before, err := store.GetInstallation(admin)
	if err != nil {
		t.Fatalf("reading the installation settings: %v", err)
	}
	if before.FiscalYearStartMonth != int(time.January) {
		t.Fatalf("a fresh installation starts its year in month %d, want January — "+
			"every installation predating this setting reports by the calendar year",
			before.FiscalYearStartMonth)
	}

	april := int(time.April)
	written, err := store.UpdateInstallation(admin, identity.InstallationPatch{FiscalYearStartMonth: &april})
	if err != nil {
		t.Fatalf("setting the fiscal year start to April: %v", err)
	}
	if written.FiscalYearStartMonth != april {
		t.Errorf("the write returned month %d, want %d", written.FiscalYearStartMonth, april)
	}

	reread, err := store.GetInstallation(admin)
	if err != nil {
		t.Fatalf("re-reading the installation settings: %v", err)
	}
	if reread.FiscalYearStartMonth != april {
		t.Errorf("re-read month %d, want %d — the write did not reach the row", reread.FiscalYearStartMonth, april)
	}

	// A patch that names OTHER fields leaves this one alone. The sparse write
	// is the whole contract of this endpoint, and an encoding that treated an
	// absent field as a zero would set the month to 0 here rather than fail
	// loudly — 0 is not a month, but nothing on the read path would say so.
	zone := "Europe/Berlin"
	after, err := store.UpdateInstallation(admin, identity.InstallationPatch{Timezone: &zone})
	if err != nil {
		t.Fatalf("moving the zone: %v", err)
	}
	if after.FiscalYearStartMonth != april {
		t.Errorf("a patch naming only the zone moved the fiscal start to %d, want %d",
			after.FiscalYearStartMonth, april)
	}
}

// The group→role grant map travels the REAL write path — patch, encode,
// validate, store — and reads back through the projection that owns it,
// SignInPolicy, since who a directory group makes an admin is authentication
// administration rather than part of the every-role aggregate. The two
// refusals proven here are the validator's own: a role key the installation
// does not define, and a map past the entry's ceiling — both through
// UpdateInstallation, not by calling the validator directly, so the wiring
// from patch to entry is part of what passes.
func TestOidcGroupRoleMapRoundTripAndValidation(t *testing.T) {
	t.Parallel()
	e := setupTeams(t)
	store := identity.NewInstallationSettings(e.DB(), compose.NewSettingsStore(e.Pool), compose.StoredConfig(e.Pool))
	// Writing the map is granting roles, so it takes authentication_policy/update
	// (admin), NOT the installation_settings/update that renames the company.
	// This writer holds both: the patch's own top gate is installation_settings,
	// the map field's is authentication_policy.
	admin := e.authPolicyCtx(map[string]principal.ObjectGrant{
		"installation_settings": {Read: true, Update: true},
		"authentication_policy": {Read: true, Update: true},
	})
	admin = withAdminRole(admin, t)
	policyReader := e.authPolicyCtx(map[string]principal.ObjectGrant{
		"authentication_policy": {Read: true},
	})

	// The escalation this gate exists to refuse: a caller who administers
	// installation settings (as ops does) but only READS the sign-in policy must
	// not be able to map a group onto a role — otherwise they could map their own
	// directory group to admin and collect it at their next sign-in.
	opsShaped := e.authPolicyCtx(map[string]principal.ObjectGrant{
		"installation_settings": {Read: true, Update: true},
		"authentication_policy": {Read: true},
	})
	escalation := map[string]string{"crm-users": "admin"}
	if _, err := store.UpdateInstallation(opsShaped, identity.InstallationPatch{OidcGroupRoleMap: &escalation}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a caller without authentication_policy/update wrote the group-role map: %v, want ErrPermissionDenied", err)
	}

	saved := map[string]string{"crm-users": "rep", "crm-admins": "admin"}
	if _, err := store.UpdateInstallation(admin, identity.InstallationPatch{OidcGroupRoleMap: &saved}); err != nil {
		t.Fatalf("storing the group-role map: %v", err)
	}
	policy, err := store.SignInPolicy(policyReader)
	if err != nil {
		t.Fatalf("reading the sign-in policy back: %v", err)
	}
	if !maps.Equal(policy.GroupRoleMap, saved) {
		t.Errorf("read back %v, want %v", policy.GroupRoleMap, saved)
	}

	// An EMPTY map is a real choice — no group grants anything — and must
	// store as that choice, not read back as never-chosen.
	cleared := map[string]string{}
	if _, err := store.UpdateInstallation(admin, identity.InstallationPatch{OidcGroupRoleMap: &cleared}); err != nil {
		t.Fatalf("clearing the group-role map: %v", err)
	}
	policy, err = store.SignInPolicy(policyReader)
	if err != nil {
		t.Fatalf("re-reading the sign-in policy: %v", err)
	}
	if len(policy.GroupRoleMap) != 0 {
		t.Errorf("cleared map read back as %v, want empty", policy.GroupRoleMap)
	}

	// A role key nobody defines is refused at the write, naming the setting:
	// storing it would be storing a grant that silently grants nothing.
	unknownRole := map[string]string{"crm-users": "sysadmin"}
	_, err = store.UpdateInstallation(admin, identity.InstallationPatch{OidcGroupRoleMap: &unknownRole})
	if err == nil {
		t.Fatal("a map value that is not a defined role key was accepted")
	}
	var fault apperrors.FieldFault
	if !errors.As(err, &fault) {
		t.Fatalf("the unknown-role refusal does not classify as a field fault: %v", err)
	}
	if field, _, _ := fault.FieldFault(); field != "identity.oidc_group_role_map" {
		t.Errorf("refusal names field %q, want the setting key", field)
	}

	// And the ceiling: a 65-entry map is refused before it can be paid for on
	// every corporate sign-in.
	oversized := make(map[string]string, 65)
	for i := range 65 {
		oversized[fmt.Sprintf("group-%d", i)] = "rep"
	}
	if _, err := store.UpdateInstallation(admin, identity.InstallationPatch{OidcGroupRoleMap: &oversized}); err == nil {
		t.Fatal("a 65-entry group-role map was accepted past the 64-entry ceiling")
	}
}

// The freeze is the one guard that fails OPEN: with the probe unwired the
// currency simply stays editable, and nothing else in the system notices. Only
// a test that creates a deal carrying a frozen conversion rate can tell a
// working guard from an absent one.
func TestBaseCurrencyFreezesOnceADealHasConvertedAgainstIt(t *testing.T) {
	t.Parallel()
	e := setupTeams(t)
	store := identity.NewInstallationSettings(e.DB(), compose.NewSettingsStore(e.Pool), compose.StoredConfig(e.Pool))
	admin := e.installationSettingsCtx(principal.ObjectGrant{Read: true, Update: true})

	// Changeable first — this is the case ADR-0085 §7 exists to serve: an
	// installation that chose wrong in configuration and noticed in week one.
	chf := "CHF"
	if _, err := store.UpdateInstallation(admin, identity.InstallationPatch{BaseCurrency: &chf}); err != nil {
		t.Fatalf("the base currency was refused before any deal converted: %v", err)
	}

	// A deal with a frozen rate against the base. Its pipeline and stage are
	// seeded explicitly rather than selected from the fixture: an
	// INSERT..SELECT that matches nothing SUCCEEDS, so a missing fixture would
	// leave this test asserting a freeze that never had a deal to fire on —
	// passing or failing for the wrong reason either way.
	pipeline := e.SeedID(t, `
		INSERT INTO pipeline (id, name, is_default) VALUES ($1, 'Freeze fixture', false)`)
	stage := e.SeedID(t, `
		INSERT INTO stage (id, pipeline_id, name, position, semantic, win_probability)
		VALUES ($1, $2, 'Won', 1, 'won', 100)`, pipeline)
	// Every CHECK on `deal` has to be satisfied for the row to land, and the
	// row landing is the whole point of this fixture:
	//   deal_amount_currency_pair — amount and currency are set together
	//   deal_closed_at            — a non-open deal carries closed_at
	//   deal_closed_fx            — a closed deal with an amount carries the rate
	//   deal_lost_reason          — not reached; 'won', not 'lost'
	// The frozen rate is the one this test actually needs; the rest are the
	// price of a valid closed deal.
	e.SeedID(t, `
		INSERT INTO deal (id, name, pipeline_id, stage_id, source, captured_by, amount_minor, currency, fx_rate_to_base, status, closed_at)
		VALUES ($1, 'Converted deal', $2, $3, 'manual', 'system:test',
		        100000, 'EUR', 1.0850000000, 'won', now())`,
		pipeline, stage)

	// Prove the fixture landed before trusting what the probe says about it.
	var converted int
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			`SELECT count(*) FROM deal WHERE fx_rate_to_base IS NOT NULL`).Scan(&converted)
	}); err != nil {
		t.Fatal(err)
	}
	if converted != 1 {
		t.Fatalf("%d deals carry a frozen rate, want 1 — the fixture did not land, so the freeze below would prove nothing", converted)
	}

	// The read now reports it locked, WITH the reason — that is what lets the
	// client render the field read-only instead of discovering the refusal.
	got, err := store.GetInstallation(admin)
	if err != nil {
		t.Fatal(err)
	}
	if !got.BaseCurrencyLocked {
		t.Fatal("the base currency is still reported changeable after a deal froze a rate against it")
	}
	if want := (currencylock.Lock{Reason: currencylock.RatesFrozen, Count: 1}); !reflect.DeepEqual(withoutBreakdown(got.BaseCurrencyLock), want) {
		t.Errorf("lock = %+v, want %+v", got.BaseCurrencyLock, want)
	}
	if prose := got.BaseCurrencyLock.Prose(); !strings.Contains(prose, "1 record(s) (closed deals: 1) have") {
		t.Errorf("lock reason = %q, want it to name how many records converted, and only the deal", prose)
	}

	// And the write is refused, as a field fault naming the setting.
	usd := "USD"
	_, err = store.UpdateInstallation(admin, identity.InstallationPatch{BaseCurrency: &usd})
	if err == nil {
		t.Fatal("the base currency was changed after deals had converted against it")
	}
	var fault apperrors.FieldFault
	if !errors.As(err, &fault) {
		t.Fatalf("the freeze refusal does not classify as a field fault: %v", err)
	}
	field, code, _ := fault.FieldFault()
	if field != "installation.base_currency" || code != "setting_frozen" {
		t.Errorf("refusal = %s/%s, want installation.base_currency/setting_frozen", field, code)
	}
	wantFacts := map[string]string{"reason": "rates_frozen", "count": "1"}
	wantFrozenFacts(t, "the write", err, wantFacts, got.BaseCurrencyLock)

	settingsStore := compose.NewSettingsStore(e.Pool)
	err = database.WithTx(admin, e.Pool, func(tx pgx.Tx) error {
		_, err := settingsStore.DeleteRawTx(admin, tx, identity.BaseCurrency.Key())
		return err
	})
	if err == nil {
		t.Fatal("the base currency was reset to its default after deals had converted against it")
	}
	wantFrozenFacts(t, "the removal", err, wantFacts, got.BaseCurrencyLock)

	// Everything else on the surface still changes — the freeze is scoped to
	// the one value whose history is at stake.
	zone := "Europe/Berlin"
	if _, err := store.UpdateInstallation(admin, identity.InstallationPatch{Timezone: &zone}); err != nil {
		t.Errorf("the freeze on one setting blocked another: %v", err)
	}
}

// An offer freezes fx_rate_to_base at SEND, and by then the figure has reached
// a customer in a PDF. The probe counted only deals, so a workspace that had
// sent offers and closed nothing could still change its base and restate every
// one of them — the freeze looked correct and was half-blind.
func TestBaseCurrencyFreezesOnASentOfferWithNoClosedDeal(t *testing.T) {
	t.Parallel()
	e := setupTeams(t)
	store := identity.NewInstallationSettings(e.DB(), compose.NewSettingsStore(e.Pool), compose.StoredConfig(e.Pool))
	admin := e.installationSettingsCtx(principal.ObjectGrant{Read: true, Update: true})

	// An OPEN deal — it carries no frozen rate itself, so anything the probe
	// reports here comes from the offer and not from the deal it hangs off.
	pipeline := e.SeedID(t, `
		INSERT INTO pipeline (id, name, is_default) VALUES ($1, 'Offer fixture', false)`)
	stage := e.SeedID(t, `
		INSERT INTO stage (id, pipeline_id, name, position, semantic, win_probability)
		VALUES ($1, $2, 'Qualified', 1, 'open', 40)`, pipeline)
	deal := e.SeedID(t, `
		INSERT INTO deal (id, name, pipeline_id, stage_id, source, captured_by, amount_minor, currency, status)
		VALUES ($1, 'Open deal', $2, $3, 'manual', 'system:test', 100000, 'EUR', 'open')`,
		pipeline, stage)
	e.SeedID(t, `
		INSERT INTO offer (id, deal_id, offer_number, currency, status,
		                   fx_rate_to_base, fx_rate_date, source, captured_by)
		VALUES ($1, $2, 'A-2026001', 'EUR', 'sent', 1.0850000000, current_date, 'manual', 'system:test')`,
		deal)

	// Prove the fixture is the one this test claims: no deal froze anything.
	var dealsFrozen int
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			`SELECT count(*) FROM deal WHERE fx_rate_to_base IS NOT NULL`).Scan(&dealsFrozen)
	}); err != nil {
		t.Fatal(err)
	}
	if dealsFrozen != 0 {
		t.Fatalf("%d deals carry a frozen rate, want 0 — this test must fire on the offer alone", dealsFrozen)
	}

	got, err := store.GetInstallation(admin)
	if err != nil {
		t.Fatal(err)
	}
	if !got.BaseCurrencyLocked {
		t.Fatal("a sent offer holds a rate against this base, and the surface still reports it changeable")
	}
	usd := "USD"
	if _, err := store.UpdateInstallation(admin, identity.InstallationPatch{BaseCurrency: &usd}); err == nil {
		t.Fatal("the base currency changed out from under a sent offer's frozen rate")
	}
}

// Each fx_rate row records the base it converts INTO. Changing the base does
// not rewrite them and nobody can restate a USD→EUR rate as a USD→CHF one, so
// the sheet would go on being served beside a base it does not convert to.
// Unlike a frozen rate this is repairable, and the reason has to say so.
func TestBaseCurrencyWillNotMoveOutFromUnderAPricedRateSheet(t *testing.T) {
	t.Parallel()
	e := setupTeams(t)
	store := identity.NewInstallationSettings(e.DB(), compose.NewSettingsStore(e.Pool), compose.StoredConfig(e.Pool))
	admin := e.installationSettingsCtx(principal.ObjectGrant{Read: true, Update: true})

	base, err := store.GetInstallation(admin)
	if err != nil {
		t.Fatal(err)
	}
	e.SeedID(t, `
		INSERT INTO fx_rate (id, from_currency, to_currency, rate, rate_date)
		VALUES ($1, 'USD', $2, 0.9150000000, current_date)`, base.BaseCurrency)

	chf := "CHF"
	_, err = store.UpdateInstallation(admin, identity.InstallationPatch{BaseCurrency: &chf})
	if err == nil {
		t.Fatal("the base moved while the sheet was still priced against the old one")
	}
	var fault apperrors.FieldFault
	if !errors.As(err, &fault) {
		t.Fatalf("the refusal does not classify as a field fault: %v", err)
	}
	field, code, message := fault.FieldFault()
	if field != "installation.base_currency" || code != "setting_frozen" {
		t.Errorf("refusal = %s/%s, want installation.base_currency/setting_frozen", field, code)
	}
	// Repairable, so the reason names the repair. A message that only said "no"
	// would leave an operator with a currency they cannot correct and no idea why.
	if !strings.Contains(message, "remove every currency from the rate sheet") {
		t.Errorf("reason = %q, want it to name the repair", message)
	}
	refusal := err

	read, err := store.GetInstallation(admin)
	if err != nil {
		t.Fatal(err)
	}
	if want := (currencylock.Lock{Reason: currencylock.RateSheet, Count: 1, BaseCurrency: base.BaseCurrency}); !reflect.DeepEqual(withoutBreakdown(read.BaseCurrencyLock), want) {
		t.Errorf("lock = %+v, want %+v", read.BaseCurrencyLock, want)
	}
	wantFrozenFacts(t, "the write", refusal,
		map[string]string{"reason": "rate_sheet", "count": "1", "base_currency": base.BaseCurrency}, read.BaseCurrencyLock)

	// Re-asserting the base already in force is not a change, so a priced sheet
	// does not break an idempotent patch.
	if _, err := store.UpdateInstallation(admin, identity.InstallationPatch{BaseCurrency: &base.BaseCurrency}); err != nil {
		t.Fatalf("re-setting the base already in force: %v", err)
	}
}

// The refusal's params and the read's base_currency_lock spell one lock, so
// they carry the same keys and values for every reason.
func TestARefusedBaseCurrencyCarriesTheFactsTheReadShows(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		lock    func(*testing.T, *apptest.AppEnv, string)
		reason  string
		named   bool
		message string
	}{
		"a converted deal": {convertADeal, "rates_frozen", false, "1 record(s) (closed deals: 1) have already frozen"},
		"a priced sheet":   {priceTheSheet, "rate_sheet", true, "remove every currency from the rate sheet"},
	} {
		t.Run(name, func(t *testing.T) {
			e := apptest.SetupApp(t)
			e.BootstrapWorkspace(t)
			base, to := baseCurrency(t, e), "CHF"
			if base == to {
				to = "JPY"
			}
			tc.lock(t, e, base)

			lock := wireBaseCurrencyLock(t, e)
			want := map[string]string{"reason": tc.reason, "count": "1"}
			if tc.named {
				want["base_currency"] = base
			}
			if !maps.Equal(lock, want) {
				t.Fatalf("base_currency_lock = %v, want %v", lock, want)
			}

			var refused struct {
				Details struct {
					Errors []httperr.FieldError `json:"errors"`
				} `json:"details"`
			}
			if status := e.Call(t, http.MethodPatch, "/v1/installation/settings",
				map[string]any{"base_currency": to}, nil, &refused); status != http.StatusUnprocessableEntity {
				t.Fatalf("PATCH base_currency under a lock → %d, want 422", status)
			}
			faults := refused.Details.Errors
			if len(faults) != 1 || faults[0].Field != "installation.base_currency" || faults[0].Code != "setting_frozen" {
				t.Fatalf("field errors = %+v, want one setting_frozen on installation.base_currency", faults)
			}
			if !strings.Contains(faults[0].Message, tc.message) {
				t.Errorf("message = %q, want the English reason %q kept beside the facts", faults[0].Message, tc.message)
			}
			if !maps.Equal(faults[0].Params, lock) {
				t.Errorf("params = %v, want the read's base_currency_lock %v", faults[0].Params, lock)
			}
		})
	}
}

// wireBaseCurrencyLock is the GET's base_currency_lock with every value as the
// text a refusal's params would carry.
func wireBaseCurrencyLock(t *testing.T, e *apptest.AppEnv) map[string]string {
	t.Helper()
	var read struct {
		Lock map[string]json.RawMessage `json:"base_currency_lock"`
	}
	if status := e.Call(t, http.MethodGet, "/v1/installation/settings", nil, nil, &read); status != http.StatusOK {
		t.Fatalf("GET /installation/settings → %d, want 200", status)
	}
	lock := make(map[string]string, len(read.Lock))
	for key, raw := range read.Lock {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			text = string(raw)
		}
		lock[key] = text
	}
	return lock
}

func priceTheSheet(t *testing.T, e *apptest.AppEnv, base string) {
	t.Helper()
	from := "USD"
	if base == from {
		from = "GBP"
	}
	if status := e.Call(t, http.MethodPost, "/v1/fx-rates",
		map[string]any{"from_currency": from, "rate": "0.92"}, nil, nil); status != http.StatusCreated {
		t.Fatalf("POST /fx-rates → %d, want 201", status)
	}
}

func convertADeal(t *testing.T, e *apptest.AppEnv, _ string) {
	t.Helper()
	tag, err := e.Owner.Exec(context.Background(), `
		WITH pipeline AS (
		    INSERT INTO pipeline (id, name, is_default) VALUES ($1, 'Freeze fixture', false) RETURNING id
		), stage AS (
		    INSERT INTO stage (id, pipeline_id, name, position, semantic, win_probability)
		    SELECT $2, id, 'Won', 1, 'won', 100 FROM pipeline RETURNING id, pipeline_id
		)
		INSERT INTO deal (id, name, pipeline_id, stage_id, source, captured_by, amount_minor, currency, fx_rate_to_base, status, closed_at)
		SELECT $3, 'Converted deal', pipeline_id, id, 'manual', 'system:test', 100000, 'EUR', 1.0850000000, 'won', now()
		FROM stage`, ids.NewV7(), ids.NewV7(), ids.NewV7())
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("seeding a converted deal: %d rows, %v", tag.RowsAffected(), err)
	}
}

// Every table that carries a frozen rate adds to the one count the reader is
// shown. The number names all that changing the base would re-mean.
func TestTheFrozenRateCountSumsEveryKindOfRecord(t *testing.T) {
	t.Parallel()
	e := setupTeams(t)
	store := identity.NewInstallationSettings(e.DB(), compose.NewSettingsStore(e.Pool), compose.StoredConfig(e.Pool))
	admin := e.installationSettingsCtx(principal.ObjectGrant{Read: true, Update: true})

	pipeline := e.SeedID(t, `INSERT INTO pipeline (id, name, is_default) VALUES ($1, 'Census fixture', false)`)
	stage := e.SeedID(t, `
		INSERT INTO stage (id, pipeline_id, name, position, semantic, win_probability)
		VALUES ($1, $2, 'Won', 1, 'won', 100)`, pipeline)
	deal := e.SeedID(t, `
		INSERT INTO deal (id, name, pipeline_id, stage_id, source, captured_by, amount_minor, currency, fx_rate_to_base, status, closed_at)
		VALUES ($1, 'Converted deal', $2, $3, 'manual', 'system:test', 100000, 'EUR', 1.0850000000, 'won', now())`,
		pipeline, stage)
	e.SeedID(t, `
		INSERT INTO offer (id, deal_id, offer_number, currency, status, fx_rate_to_base, fx_rate_date, source, captured_by)
		VALUES ($1, $2, 'A-2026002', 'EUR', 'sent', 1.0850000000, current_date, 'manual', 'system:test')`, deal)
	company := e.SeedID(t, `INSERT INTO company (id, display_name, source, captured_by) VALUES ($1, 'Census GmbH', 'seed', 'system:test')`)
	e.SeedID(t, `
		INSERT INTO contract (id, company_id, title, value_minor, currency, status, fx_rate_to_base, fx_rate_date, source, captured_by)
		VALUES ($1, $2, 'MSA', 4100000, 'EUR', 'active', 1.0850000000, current_date, 'seed', 'system:test')`, company)
	connection := e.SeedID(t, `
		INSERT INTO finance_connection (id, provider, captured_by)
		VALUES ($1, 'lexoffice', 'system:test')`)
	e.SeedID(t, `
		WITH directory AS (
		    INSERT INTO finance_external_customer (connection_id, external_customer_id, display_name, sync_hash, source, captured_by)
		    VALUES ($2::uuid, 'cust-census', 'Census GmbH', '', 'seed', 'system:test') RETURNING external_customer_id
		), link AS (
		    INSERT INTO finance_customer_link (connection_id, company_id, external_customer_id, captured_by)
		    SELECT $2::uuid, $3::uuid, external_customer_id, 'system:test' FROM directory RETURNING id
		)
		INSERT INTO finance_invoice (id, connection_id, company_id, customer_link_id, external_id, issued_at, status, currency,
		                             net_minor, gross_minor, fx_rate_to_base, fx_rate_date, sync_hash, source, captured_by)
		SELECT $1::uuid, $2::uuid, $3::uuid, link.id, 'ext-census', current_date, 'open', 'EUR', 1000, 1190, 1.0850000000,
		       current_date, 'hash', 'lexoffice', 'system:test' FROM link`, connection, company)
	e.SeedID(t, `
		INSERT INTO commission_entry (id, deal_id, partner_company_id, attribution_at_accrual, basis_amount_minor,
		                              rate_bps, amount_minor, currency, fx_rate_to_base, captured_by)
		VALUES ($1, $2, $3, 'sourced', 100000, 1000, 10000, 'EUR', 1.0850000000, 'system:test')`, deal, company)

	got, err := store.GetInstallation(admin)
	if err != nil {
		t.Fatal(err)
	}
	if want := (currencylock.Lock{Reason: currencylock.RatesFrozen, Count: 5}); !reflect.DeepEqual(withoutBreakdown(got.BaseCurrencyLock), want) {
		t.Errorf("lock = %+v, want one count over all five kinds: %+v", got.BaseCurrencyLock, want)
	}
	for _, kind := range []string{"closed deals: 1", "sent offers: 1", "mirrored invoices: 1", "contracts: 1", "commission entries: 1"} {
		if !strings.Contains(got.BaseCurrencyLock.Prose(), kind) {
			t.Errorf("lock reason = %q, want it to name %q", got.BaseCurrencyLock.Prose(), kind)
		}
	}
}

// wantFrozenFacts holds a setting_frozen refusal to the facts it should name,
// and to the facts the read's lock reports.
func wantFrozenFacts(t *testing.T, path string, err error, want map[string]string, read currencylock.Lock) {
	t.Helper()
	var named interface{ FieldParams() map[string]string }
	if !errors.As(err, &named) {
		t.Fatalf("%s's refusal names no facts: %v", path, err)
	}
	if got := named.FieldParams(); !maps.Equal(got, want) || !maps.Equal(got, read.Params()) {
		t.Errorf("%s's refusal params = %v, want %v, the facts of the read's lock %+v", path, got, want, read)
	}
}

// withoutBreakdown is a lock without the per-table counts, so a test can
// compare the facts it states as a whole.
func withoutBreakdown(lock currencylock.Lock) currencylock.Lock {
	lock.Frozen = nil
	return lock
}

// A sheet with no stored base still locks the currency. The facts leave the
// base unnamed, not the default the read falls back to.
func TestARateSheetWithNoStoredBaseLocksWithoutNamingOne(t *testing.T) {
	t.Parallel()
	e := setupTeams(t)
	store := identity.NewInstallationSettings(e.DB(), compose.NewSettingsStore(e.Pool), compose.StoredConfig(e.Pool))
	admin := e.installationSettingsCtx(principal.ObjectGrant{Read: true, Update: true})

	if _, err := e.Owner.Exec(context.Background(), `DELETE FROM setting WHERE key = $1`, identity.BaseCurrency.Key()); err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{"USD", "GBP"} {
		e.SeedID(t, `
			INSERT INTO fx_rate (id, from_currency, to_currency, rate, rate_date)
			VALUES ($1, $2, 'EUR', 0.9150000000, current_date)`, from)
	}

	got, err := store.GetInstallation(admin)
	if err != nil {
		t.Fatal(err)
	}
	if !got.BaseCurrencyLocked {
		t.Fatal("a priced sheet with no stored base left the currency changeable")
	}
	if want := (currencylock.Lock{Reason: currencylock.RateSheet, Count: 2}); !reflect.DeepEqual(withoutBreakdown(got.BaseCurrencyLock), want) {
		t.Errorf("lock = %+v, want %+v", got.BaseCurrencyLock, want)
	}
}

// withAdminRole names the acting principal an Admin, which the grants alone do
// not make them.
func withAdminRole(ctx context.Context, t *testing.T) context.Context {
	t.Helper()
	actor, ok := principal.Actor(ctx)
	if !ok {
		t.Fatal("no principal to make an admin")
	}
	actor.Permissions.RoleKeys = []string{"admin"}
	return principal.WithActor(ctx, actor)
}

// A delegated sign-in policy editor may not map a group onto a role above their
// own. They may still edit around the entries an admin stored.
func TestTheGroupRoleMapHandsOutOnlyRolesItsWriterMayAssign(t *testing.T) {
	t.Parallel()
	e := setupTeams(t)
	store := identity.NewInstallationSettings(e.DB(), compose.NewSettingsStore(e.Pool), compose.StoredConfig(e.Pool))
	delegate := e.authPolicyCtx(map[string]principal.ObjectGrant{
		"installation_settings": {Read: true, Update: true},
		"authentication_policy": {Read: true, Update: true},
	})
	admin := withAdminRole(delegate, t)
	if _, err := e.Owner.Exec(context.Background(),
		`INSERT INTO role (key, name, is_system, permissions) VALUES ('admin', 'Admin', true, '{}') ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}

	toAdmin := map[string]string{"crm-users": "admin"}
	if _, err := store.UpdateInstallation(delegate, identity.InstallationPatch{OidcGroupRoleMap: &toAdmin}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a delegate mapped a group to admin: %v, want ErrPermissionDenied", err)
	}
	if _, err := store.UpdateInstallation(admin, identity.InstallationPatch{OidcGroupRoleMap: &toAdmin}); err != nil {
		t.Fatalf("an admin storing the map: %v", err)
	}
	removed := map[string]string{}
	if _, err := store.UpdateInstallation(delegate, identity.InstallationPatch{OidcGroupRoleMap: &removed}); err != nil {
		t.Fatalf("a delegate removing a mapping: %v", err)
	}
}
