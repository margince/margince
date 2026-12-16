// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// The installation's own settings (ADR-0090/A135). Identity owns them because
// it owns the installation: it is the module that bootstraps the singleton
// company and resolves it on every boot (ADR-0061 §3).
//
// These moved off columns on the `workspace` row. Two of them were never
// reachable by a human at all — an installation that mistyped its base
// currency or timezone in margince.yaml on day one had no way to correct it
// through the product, which is the gap ADR-0085 §7 names.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/settings"
	"github.com/margince/margince/backend/internal/shared/kernel/currencylock"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/jurisdiction"
)

// installationSettingsObject is the RBAC object gating the installation
// settings surface. Read is broad — a rep seeing amounts in the base currency
// benefits from knowing which one it is — and write is admin/ops.
const installationSettingsObject = "installation_settings"

// installationAuditVerb is the verb an installation setting's change is audited under.
const installationAuditVerb = "update"

// authenticationPolicyObject gates the sign-in half of the installation's
// settings, read apart from the rest.
//
// Not the entry's object, and it cannot be. EnabledOidcProviders is defined on
// installationSettingsObject and the settings catalog gates BOTH verbs on an
// entry's one object (settings.Raw, settings.SetRawTx), so moving the entry here
// would make every read of the aggregate demand this grant — the name, the
// timezone and the base currency with it, which every role is meant to read.
//
// So the projection carries the gate instead: SignInPolicy checks this before
// reading the entry as the installation itself, which is the same shape the
// login screen already uses to resolve providers for an anonymous visitor.
const authenticationPolicyObject = "authentication_policy"

// SettingsObject is the same object, for compose.
//
// Exported because the installation-setup surface takes this gate itself: its
// answer must not depend on which stores happen to be composed, so the check
// lives in the transport rather than in whichever store answers first. The
// unexported spelling stays the one this package uses, so there is one value
// rather than two that happen to agree.
const SettingsObject = installationSettingsObject

// Name is the company's display name. Seeded from margince.yaml at
// bootstrap; an administrator saving the anchor company's display name writes it from
// then on (compose/installationname.go).
var Name = config.DefineStored(config.Spec[string]{
	Key:  "installation.name",
	Env:  "MARGINCE_INSTALLATION_NAME",
	Type: config.String,
	Validate: func(v string) error {
		if refused := values.CompanyNameFault("installation.name", v); refused != nil {
			return errors.New(refused.Message)
		}
		return nil
	},
	Doc: "The company's name. Set at boot, it also refuses a different name on the company profile.",
}, config.Store{Cacheable: true, RBACObject: installationSettingsObject, AuditVerb: installationAuditVerb, MachineryApplied: true, SurvivesDataReset: true})

// Timezone is the IANA reporting-period zone every period boundary is
// computed in. Distinct from a user's own timezone (app_user.timezone), which
// only affects how times are displayed to them.
//
// Database-only, unlike the settings beside it. SQL reads this row directly
// (the brief-run local day, the share frame). A boot value would split Go from
// SQL.
var Timezone = settings.Define[string](
	"installation.timezone",
	installationSettingsObject,
	"update",
	"UTC",
	func(v string) error {
		// The one zone rule: a "Local" or empty name would make the same
		// installation compute different period boundaries on different hosts.
		if err := values.ZoneName(v); err != nil {
			return fmt.Errorf("%q is not an IANA zone name this server knows — use one like Europe/Berlin", v)
		}
		return nil
	},
).AsInstallationIdentity().
	// Read ungated when a scheduler needs the clock a contact who has chosen none
	// is bookable on. Disclosure through behaviour IS the feature here: the slots
	// a public booking page offers are in this zone, and a customer reads them
	// off the page. Withholding the name while showing every time computed from
	// it protects nothing and leaves the fallback unable to work.
	MachineryApplied()

// BaseCurrency is the ISO-4217 currency every money roll-up converts to.
//
// It freezes once a deal has frozen a conversion rate against it (ADR-0085
// §7). Before that point it is freely changeable — which is the case this
// serves: an installation that chose wrong in its configuration on day one and
// noticed in week one. After it, changing the base would silently re-mean
// every historical roll-up.
//
// Identity declares the entry because it owns the installation, but it does
// NOT own the freeze predicate: what makes a conversion rate "frozen" is the
// deals module's business, and identity may not read its tables. Compose
// injects the probe, the way every cross-module edge is wired (ADR-0054).
// Until it does, this setting is changeable — which is why the injection is
// asserted by a fitness test rather than left to wiring discipline.
//
// Database-only like Timezone: rollup views and the freeze probe read this row
// in SQL, so a boot value would split Go from SQL.
var BaseCurrency = settings.Define[string](
	"installation.base_currency",
	installationSettingsObject,
	"update",
	"EUR",
	func(v string) error {
		if !values.AssignableCurrency(v) {
			return errors.New("a base currency is three uppercase ISO-4217 letters, like EUR")
		}
		return nil
	},
).AsInstallationIdentity().
	// Read ungated when a list orders deals by value. Every converted figure
	// already shows the base currency. The gate would protect nothing and
	// refuse a seat that may read the deals.
	MachineryApplied()

// baseCurrencyLockProbe is the deals module's answer to why BaseCurrency cannot
// change. Nil until compose injects it, and nil reads as changeable.
var baseCurrencyLockProbe func(context.Context, pgx.Tx) (currencylock.Lock, bool, error)

// BaseCurrencyLockWired reports whether the read has a probe. HasFreezeProbe
// sees only the write's slot, and a read without one reports "changeable".
func BaseCurrencyLockWired() bool { return baseCurrencyLockProbe != nil }

// LockBaseCurrencyWith wires one probe into both the read and the write, so a
// client is shown the same facts a PATCH is refused on.
func LockBaseCurrencyWith(probe func(context.Context, pgx.Tx) (currencylock.Lock, bool, error)) {
	baseCurrencyLockProbe = probe
	BaseCurrency.WithFreezeFacts(func(ctx context.Context, tx pgx.Tx) (bool, settings.Freeze, error) {
		lock, locked, err := probe(ctx, tx)
		if err != nil || !locked {
			return false, settings.Freeze{}, err
		}
		return true, settings.Freeze{Reason: lock.Refusal(), Params: lock.Params()}, nil
	})
}

// Country is where this installation's default legal entity is established, as
// a lower-case ISO 3166-1 alpha-2 code. Empty means unstated.
//
// It selects the data-protection rules: request deadlines, the controller and
// privacy-contact disclosures of mail the default entity sends, and the
// retention floor. Marketing rules do not follow it; they follow each
// recipient's country (consent/ruleselectors.go). A wrong value here is a
// compliance fact, not a cosmetic one, which is why it validates as a code
// rather than accepting free text.
//
// Lower-case because that is the spelling jurisdiction.Code carries and a pack
// declares; accepting either case here would make "DE" and "de" two
// installations as far as rule lookup is concerned.
var Country = config.DefineStored(config.Spec[string]{
	Key:     "installation.country",
	Env:     "MARGINCE_INSTALLATION_COUNTRY",
	Type:    config.String,
	Default: config.Some(""),
	Validate: func(v string) error {
		if v == "" {
			return nil
		}
		code := jurisdiction.Code(v)
		if err := code.Validate(); err != nil {
			return err
		}
		// A code no compiled-in pack answers would select a jurisdiction that
		// applies nothing, while the screen says it applies.
		if _, ok := jurisdiction.For(code); !ok {
			return fmt.Errorf("no jurisdiction pack for %q is compiled into this build", v)
		}
		return nil
	},
	Doc: "Where the installation is established, as a two-letter ISO 3166-1 code in small letters; empty for none.",
	// MachineryApplied because the send path reads it while applying the
	// posture to its own write, the case that declaration exists for. A send
	// runs under whatever credential asked for it. Which rules bind that
	// message is not a fact the asker's read grants may vary.
	//
	// Without it CountryOf's settings.ApplyTx refuses, and every send job fails
	// with "installation.country is not declared MachineryApplied" — which is
	// what it did: the entry landed with #3976 reading it through ApplyTx and
	// not declaring it, so the send lane was dead on main.
	//
	// It discloses a jurisdiction code through behaviour, which is the weakest
	// thing this flag can leak and is already public: an installation's country
	// is inferable from the rules its own outbound mail obeys.
}, config.Store{RBACObject: installationSettingsObject, AuditVerb: installationAuditVerb, MachineryApplied: true, SurvivesDataReset: true})

// ExtensionOverwritesEditedFields holds, per composed unit name, whether that
// unit's feed may overwrite a field a user last edited. A unit absent from
// the map reads false: the feed leaves what a user edited and reports it.
//
// Machinery-applied because the ingress landing reads it under the feed's own
// service-member authority, which holds no installation_settings grant. The
// value shapes how the write behaves and is answered to no one.
var ExtensionOverwritesEditedFields = settings.Define[map[string]bool](
	"identity.extension_overwrites_edited_fields", installationSettingsObject, installationAuditVerb, map[string]bool{}, nil,
).MachineryApplied()

// ExtensionOverwritesEditedFieldsOf answers whether one unit may overwrite a
// field a user last edited, through the settings read gate.
func ExtensionOverwritesEditedFieldsOf(ctx context.Context, store *settings.Store, unit string) (bool, error) {
	perUnit, err := settings.Get(ctx, store, ExtensionOverwritesEditedFields)
	return perUnit[unit], err
}

// SetExtensionOverwritesEditedFields saves one unit's choice and keeps every
// other unit's. An admin's act alone: it decides whether a feed may undo what
// a colleague typed. The map is read under the write lock so two admins
// changing two units cannot lose one change.
func SetExtensionOverwritesEditedFields(ctx context.Context, store *settings.Store, unit string, on bool) error {
	if err := auth.RequireAdmin(ctx); err != nil {
		return err
	}
	return store.WriteTx(ctx, func(tx pgx.Tx) error {
		return setOverwritesTx(ctx, store, tx, unit, on)
	})
}

func setOverwritesTx(ctx context.Context, store *settings.Store, tx pgx.Tx, unit string, on bool) error {
	if err := settings.LockForWrite(ctx, tx, ExtensionOverwritesEditedFields.Key()); err != nil {
		return err
	}
	perUnit, err := settings.ApplyTx(ctx, tx, ExtensionOverwritesEditedFields)
	if err != nil {
		return err
	}
	next := maps.Clone(perUnit)
	if next == nil {
		next = map[string]bool{}
	}
	next[unit] = on
	return settings.SetTx(ctx, store, tx, ExtensionOverwritesEditedFields, next)
}

// ExtensionSettingValues holds the values an admin gave the settings the
// composed units declare, keyed "<unit>/<setting key>". A setting absent from
// the map reads as its declared default. The read gate is the installation
// settings object, so only an admin sees them: no unit or feed reads them.
var ExtensionSettingValues = settings.Define[map[string]string](
	"identity.extension_setting_values", installationSettingsObject, installationAuditVerb, map[string]string{}, nil,
)

// ExtensionSettingValuesOf reads every stored unit setting value, through the
// settings read gate.
func ExtensionSettingValuesOf(ctx context.Context, store *settings.Store) (map[string]string, error) {
	return settings.Get(ctx, store, ExtensionSettingValues)
}

// SetExtensionSettings saves one unit's governance switch and the given values
// of its declared settings in one transaction. A form is saved whole or not at
// all. Every other value stays as it was. Only an admin may call it. Each
// map is read under its write lock. Two admins changing two settings cannot
// lose one change.
func SetExtensionSettings(ctx context.Context, store *settings.Store, unit string, overwrites bool, changes map[string]string) error {
	if err := auth.RequireAdmin(ctx); err != nil {
		return err
	}
	return store.WriteTx(ctx, func(tx pgx.Tx) error {
		if err := setOverwritesTx(ctx, store, tx, unit, overwrites); err != nil {
			return err
		}
		if len(changes) == 0 {
			return nil
		}
		if err := settings.LockForWrite(ctx, tx, ExtensionSettingValues.Key()); err != nil {
			return err
		}
		stored, err := settings.GetTx(ctx, tx, ExtensionSettingValues)
		if err != nil {
			return err
		}
		next := maps.Clone(stored)
		if next == nil {
			next = map[string]string{}
		}
		for key, value := range changes {
			next[unit+"/"+key] = value
		}
		return settings.SetTx(ctx, store, tx, ExtensionSettingValues, next)
	})
}

// Definitions is identity's share of the settings registry that the
// configuration registry does not hold.
func Definitions() []settings.Definition {
	return []settings.Definition{
		Timezone, BaseCurrency, AgentWindowNextHours, AgentWindowNextFrom, SMTPPasswordRef, LicenseTokenRef,
		ExtensionOverwritesEditedFields, ExtensionSettingValues,
	}
}

// Settings is identity's contribution to the configuration registry.
func Settings() []config.Any {
	out := []config.Any{
		Name, Country, BaseLanguage, DateFormat, TimeFormat, FiscalYearStartMonth, DeadWorkBannerHours, PaymentLongOverdueDays,
		ForecastForwardMeasure, EnabledOidcProviders, RequireSSO, RequireMFA, OidcGroupRoleMap,
		GoogleDirectoryCredential, OAuthAccessTokenTTLMinutes, DynamicClientRegistration, MetadataDocumentClients, McpClientCheck,
		CallWhatsApp, CallTelegram, CallZalo, IndividualPerformance, ForecastSelfCorrecting,
		ForecastLikelyThreshold,
	}
	for _, s := range ScheduleSettings() {
		out = append(out, s)
	}
	return slices.Concat(out, sendPacingSettings(), agentAllowanceSettings())
}

// BaseCurrencyOf resolves the installation's reporting currency inside a
// transaction the caller already holds.
//
// It lives here because identity OWNS the setting: the modules that convert
// money may not import this package, so compose injects this function into
// them (ADR-0054) — but the one spelling of "how the base currency is read"
// belongs with the entry that declares it, not copied into each wiring site.
//
// An absent row refuses instead of reading as the registered default, because
// every caller of this is converting or freezing money against the answer.
//
// ReadForDecision rather than RequireTx: a caller here is about to write a
// figure that is only correct against this base — a frozen rate, a converted
// amount — and the base may not move between their reading it and their
// commit. The shared lock makes a write of the base wait for them, so the
// freeze probe that write runs sees the row they wrote and refuses.
//
// It is taken HERE and not at the five freeze sites because this is the one
// spelling of how the base currency is read: a path that freezes a rate without
// resolving the base does not exist, so there is no site left to forget it.
func BaseCurrencyOf(ctx context.Context, tx pgx.Tx) (string, error) {
	return settings.ReadForDecision(ctx, tx, BaseCurrency)
}

// timezoneOf is the gated read of the installation's IANA zone, used by the
// calendar change on the settings surface. It is unexported so any other
// derivation of a day or window uses TimezoneAppliedTx.
//
// RequireTx, like BaseCurrencyOf: an absent row is an error, never a silent UTC.
// storekit.EffectiveZone says when a stored name Go cannot load reads as UTC.
func timezoneOf(ctx context.Context, tx pgx.Tx) (string, error) {
	stored, err := settings.RequireTx(ctx, tx, Timezone)
	if err != nil {
		return "", err
	}
	return storekit.EffectiveZone(ctx, stored), nil
}

// BaseCurrencyShownTx is BaseCurrencyOf for a read that only shows amounts in
// it. Nothing is written against it, so it does not hold the row.
func BaseCurrencyShownTx(ctx context.Context, tx pgx.Tx) (string, error) {
	return settings.RequireTx(ctx, tx, BaseCurrency)
}

// BaseCurrencyAppliedTx resolves the base currency for a read that only
// orders by it. It skips the installation_settings.read gate and the lock
// BaseCurrencyOf takes, because nothing is frozen or written against it.
func BaseCurrencyAppliedTx(ctx context.Context, tx pgx.Tx) (string, error) {
	return settings.ApplyTx(ctx, tx, BaseCurrency)
}

// TimezoneAppliedTx resolves the installation's zone for an INTERNAL date
// derivation — a "today" computed while executing an operation the caller is
// already authorized for — WITHOUT the installation_settings.read gate.
//
// ApplyTx, not the gated timezoneOf: deriving which calendar day it is is
// infrastructure, not the settings-management surface the object gate protects.
// A contract writer holds `contract`, not `installation_settings`, and the zone
// is disclosed by every date it is ever shown anyway — WorkingHoursOf reads it
// the same way for the same reason. An unset zone reads as the registered UTC
// default rather than erroring, so a fresh installation still writes.
func TimezoneAppliedTx(ctx context.Context, tx pgx.Tx) (string, error) {
	stored, err := settings.ApplyTx(ctx, tx, Timezone)
	if err != nil {
		return "", err
	}
	return storekit.EffectiveZone(ctx, stored), nil
}

// ZoneAppliedTx is TimezoneAppliedTx resolved to a location. A compose read
// uses it to get the zone a calendar day or "N days ago" is counted in.
func ZoneAppliedTx(ctx context.Context, tx pgx.Tx) (*time.Location, error) {
	name, err := TimezoneAppliedTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	return storekit.LoadZone(name)
}

// NameOf resolves the installation's display name inside a transaction the
// caller already holds.
//
// RequireTx here too, though the name is display rather than arithmetic: an
// offer snapshot names its issuer, and an offer that went out identifying the
// installation as "" is not better than one that refused to go out. The three
// installation-identity settings are seeded together at bootstrap, so a tree
// where one is unset has the other two unset as well.
func NameOf(ctx context.Context, tx pgx.Tx) (string, error) {
	return config.StoredRequireTx(ctx, tx, config.Bound(ctx), Name)
}

// InstallationNameOf reads the installation's own display label inside a
// transaction the caller already holds.
//
// The setting row is read directly rather than through platform/settings:
// this answers surfaces that run with no principal to judge the
// installation_settings object gate — the login that has not built one
// yet, and the public preference page, which has no seat at all. The name
// is the installation's own label, not tenant data.
//
// Coalesced to the empty string rather than an error, for the same reason
// the login does it: this is a display label, and an installation with no
// stored name is a misconfiguration that must not turn a working page
// into a 500.
func InstallationNameOf(ctx context.Context, tx pgx.Tx) (string, error) {
	// A name a boot source sets answers without the row.
	if name, ok := config.BootVal(ctx, config.Bound(ctx), Name); ok {
		return name, nil
	}
	var name string
	err := tx.QueryRow(
		ctx,
		`SELECT coalesce((SELECT value #>> '{}' FROM setting WHERE key = $1), '')`, Name.Key(),
	).Scan(&name)
	return name, err
}

// InstallationNameForPublicPage answers the installation's label for a
// surface holding only a pool — the public preference centre's seam.
func InstallationNameForPublicPage(ctx context.Context, pool *pgxpool.Pool) (string, error) {
	var name string
	err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		var err error
		name, err = InstallationNameOf(ctx, tx)
		return err
	})
	return name, err
}

// CountryOf resolves where the installation is established inside a
// transaction the caller already holds — the code that selects which
// jurisdiction's messaging rules an outbound decision is taken under.
//
// ApplyTx rather than RequireTx, unlike its three siblings above. Those three
// are seeded at bootstrap and an unset row means a broken installation; this
// one is not, because it arrived after installations already existed. An
// upgraded installation has no row until somebody sets one, and refusing there
// would stop every outbound message on a tree that sent mail perfectly well the
// day before. So an absent row reads as the registered default — the empty
// string — which resolves to no jurisdiction and therefore adds no
// jurisdiction-specific permission to anybody's mail.
func CountryOf(ctx context.Context, tx pgx.Tx) (jurisdiction.Code, error) {
	code, err := config.StoredApplyTx(ctx, tx, config.Bound(ctx), Country)
	if err != nil {
		return "", err
	}
	return jurisdiction.Code(code), nil
}

// LanguageOf is the language this installation's controller mail is written in,
// read on the caller's transaction.
//
// MachineryApplied for the reason Country is: the confirm-details and
// double-opt-in mails are rendered inside the transaction that mints their
// link, and through the gated reader the language would be refused to any
// principal without the installation_settings object — a narrow seat asking a
// contact to confirm their details would silently get English while the
// installation's own screens are German. A language a narrow principal could
// not read would simply not apply to what they send, which is the opposite of
// a setting.
//
// Nothing is widened. The value is the installation's own label, chosen by an
// administrator and shown on a settings screen; it is not tenant data, and the
// language a message is written in is not a fact about its recipient.
//
// An absent row reads as the registered default, which is English — the same
// answer mailcopy falls back to, so an installation that has never chosen gets
// what it got before this existed.
func LanguageOf(ctx context.Context, tx pgx.Tx) (string, error) {
	return config.StoredApplyTx(ctx, tx, config.Bound(ctx), BaseLanguage)
}
