// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package settings is the installation-settings mechanism (ADR-0090/A135):
// one `setting` table holding one row per setting, with the CATALOG in typed
// Go rather than in the schema. The table is persistence; this package owns
// what a setting is.
//
// The split matters. Adding a setting used to cost an ALTER TABLE on
// `workspace` plus an RBAC backfill (0121_capture_auto_enrich, for one
// boolean). Here it costs an Entry — and because the Entry carries its own
// validator, RBAC object and audit verb, none of the governance the column
// form gave up is lost: per-setting audit verbs stay per-setting, and the
// object that gated the column still gates the row.
//
// This package owns the mechanism and no domain. It never learns what a
// currency or a deal is: validators are supplied by the module that owns the
// setting, and compose assembles them (shared → platform → modules →
// compose).
package settings

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Definition is the type-erased view the registry stores. Entry[T] is the
// typed form callers hold; the registry cannot be generic over a
// heterogeneous set, so registration erases and the accessors restore.
type Definition interface {
	Authorize(context.Context, principal.Action) error
	CheckChange(context.Context, pgx.Tx, json.RawMessage, json.RawMessage) error
	Changed(context.Context, pgx.Tx, ids.UUID) error
	// Key is the `<module>.<name>` storage key.
	Key() string
	// Object is the RBAC object gating reads and writes of this setting.
	Object() string
	// AuditVerb is the action written to audit_log on a change. Per-entry so
	// a settings change stays as legible in the ledger as the per-column
	// writes it replaces — one blanket "settings.updated" would be a
	// regression, not a simplification.
	AuditVerb() string
	// DefaultJSON is the value a read resolves to when no row exists.
	DefaultJSON() (json.RawMessage, error)
	// MachineryAppliedEntry reports whether this entry is admitted to the
	// ungated machinery read. It is on the interface so a batched reader can
	// ask the same question ApplyTx asks, of a definition whose value type it
	// does not know.
	MachineryAppliedEntry() bool
	// ValidateJSON checks a candidate value, decoding it to the entry's own
	// type first. A value that cannot decode is invalid, not zero.
	ValidateJSON(json.RawMessage) error
	// CanonicalJSON re-encodes a stored value through the entry's own type.
	// The write path compares against this rather than raw bytes: candidates
	// are encoded by Go, stored values come back from Postgres, and jsonb
	// normalization is its choice of key order and whitespace, not ours.
	CanonicalJSON(json.RawMessage) (json.RawMessage, error)
	// Frozen reports whether the setting has stopped being changeable, and why:
	// the owning module's sentence, and any facts a client words the refusal from.
	Frozen(context.Context, pgx.Tx) (bool, Freeze, error)
	// HasFreezeProbe reports whether an immutability probe is attached.
	HasFreezeProbe() bool
	// AuditImage renders a value for the ledger. Identity for almost every
	// setting: what changed IS the value, and an audit row that hid it would
	// answer nothing. The exception is a setting whose value is the ADDRESS of
	// a secret rather than a posture somebody chose — see AsSecretReference.
	AuditImage(json.RawMessage) json.RawMessage
	// SecretReference reports whether the value is the address of a sealed
	// secret; see AsSecretReference.
	SecretReference() bool
	// SignInRule reports whether the value decides who may sign in and how; see
	// AsSignInRule.
	SignInRule() bool
	// SurvivesDataReset reports whether this setting is part of the
	// INSTALLATION'S IDENTITY rather than its configuration. A data reset
	// returns the installation to first-boot state without re-creating it, so
	// identity outlives the wipe and configuration does not.
	//
	// False by default, deliberately: a setting added later is reset unless
	// someone declares otherwise, rather than silently escaping the wipe. That
	// is the direction the workspace row's own column list took for the columns
	// these replaced, before ADR-0091 left that row with no configuration to
	// reset and retired the list with it.
	SurvivesDataReset() bool
	// Cacheable reports whether a pooled read may be served from the
	// in-process cache for CacheLifetime.
	Cacheable() bool
}

// Entry is one setting's declaration: its key, governance, default and
// validation. Modules declare these as package vars; compose registers them.
type Entry[T any] struct {
	authorize   func(context.Context, principal.Action) error
	checkChange func(context.Context, pgx.Tx, T, T) error
	changed     func(context.Context, pgx.Tx, ids.UUID) error
	key         string
	object      string
	verb        string
	def         T
	validate    func(T) error
	freeze      func(context.Context, pgx.Tx) (bool, Freeze, error)
	identity    bool
	// secretReference redacts this entry's audited image. Off by default: a
	// setting's value belongs in the ledger unless someone declares it is a
	// capability handle rather than a choice.
	secretReference bool
	// signInRule makes a change ask a stale browser session to sign in again.
	signInRule bool
	// machineryApplied admits this entry to ApplyTx, the ungated
	// in-transaction reader for machinery that must apply the posture to its
	// own write whoever the acting principal is. Off by default: an entry
	// nobody declared gets the gate.
	machineryApplied bool
	// cacheable lets a pooled read of this entry be remembered. Off by default.
	cacheable bool
}

// Define declares a setting's row; a gate holds the `<module>.` key prefix to
// the declaring module. It is internal to the configuration machinery, and
// exported only because config.DefineStored, its caller, is another package.
// A module calls it directly only for a key the census gate names as an
// exception (gates/settingsdefineexceptions_test.go).
func Define[T any](key, object, verb string, def T, validate func(T) error) *Entry[T] {
	return &Entry[T]{key: key, object: object, verb: verb, def: def, validate: validate}
}

// MachineryApplied admits this entry to settings.ApplyTx: machinery applying
// the posture to its own write may read it ungated, because the posture must
// bind whoever the acting principal happens to be. Declare it only for a
// value whose disclosure through behaviour is the feature (the capture sink
// stamping a new row's audience), never to skip a read gate for convenience.
func (e *Entry[T]) MachineryApplied() *Entry[T] {
	e.machineryApplied = true
	return e
}

// AsCacheable declares that a change may reach a reader up to CacheLifetime
// late, in this process or another. Only a cadence, a display format or a
// threshold qualifies. Nothing that decides access, privacy, consent,
// retention, sign-in, agents, AI, credentials or an automatic write does.
func (e *Entry[T]) AsCacheable() *Entry[T] {
	e.cacheable = true
	return e
}

// Cacheable reports the AsCacheable declaration.
func (e *Entry[T]) Cacheable() bool { return e.cacheable }

// AsInstallationIdentity marks this setting as part of what the installation
// IS rather than how it is configured, so a data reset spares it. Reserved for
// the values bootstrap takes from the deployment configuration — an
// installation keeps its name, currency and zone across a reset that wipes its
// data.
func (e *Entry[T]) AsInstallationIdentity() *Entry[T] {
	e.identity = true
	return e
}

// SurvivesDataReset reports whether a data reset spares this setting.
func (e *Entry[T]) SurvivesDataReset() bool { return e.identity }

// WithFreeze attaches an immutability probe, supplied by the owning module so
// this package never learns the domain predicate. Returns the entry for
// declaration-site chaining.
func (e *Entry[T]) WithFreeze(probe func(context.Context, pgx.Tx) (bool, string, error)) *Entry[T] {
	return e.WithFreezeFacts(func(ctx context.Context, tx pgx.Tx) (bool, Freeze, error) {
		frozen, why, err := probe(ctx, tx)
		return frozen, Freeze{Reason: why}, err
	})
}

// WithFreezeFacts is WithFreeze for a module that also names the facts its
// reason was worded from.
func (e *Entry[T]) WithFreezeFacts(probe func(context.Context, pgx.Tx) (bool, Freeze, error)) *Entry[T] {
	e.freeze = probe
	return e
}

// HasFreezeProbe reports whether a probe has been attached. A setting whose
// freeze is injected across a module boundary fails OPEN when the wiring is
// missing — it simply stays changeable — so the assembled catalog has to be
// able to say whether the probe is really there.
func (e *Entry[T]) HasFreezeProbe() bool { return e.freeze != nil }

// Frozen runs the owning module's probe, if it declared one. An entry with no
// probe is always changeable.
func (e *Entry[T]) Frozen(ctx context.Context, tx pgx.Tx) (bool, Freeze, error) {
	if e.freeze == nil {
		return false, Freeze{}, nil
	}
	return e.freeze(ctx, tx)
}

// Key is the `<module>.<name>` storage key.
func (e *Entry[T]) Key() string { return e.key }

// Object is the RBAC object gating this setting.
func (e *Entry[T]) Object() string { return e.object }

// MachineryAppliedEntry answers the question ApplyTx asks, for a caller holding
// the entry as a Definition rather than as its own type.
func (e *Entry[T]) MachineryAppliedEntry() bool { return e.machineryApplied }

// AuditVerb is the action a change to this setting writes to audit_log.
func (e *Entry[T]) AuditVerb() string { return e.verb }

// DefaultJSON encodes the declared default — the value a read resolves to
// while no row exists.
func (e *Entry[T]) DefaultJSON() (json.RawMessage, error) {
	raw, err := json.Marshal(e.def)
	if err != nil {
		return nil, fmt.Errorf("settings: encoding default for %s: %w", e.key, err)
	}
	return raw, nil
}

// ValidateJSON decodes a candidate to the entry's type and runs the owning
// module's validator over it.
func (e *Entry[T]) ValidateJSON(raw json.RawMessage) error {
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		// The decode failure is "wrong type for this key", not a leak-worthy
		// internal: it names the key and nothing else.
		return InvalidValue{
			Setting: e.key, Code: "setting_type_mismatch",
			Reason: "the value is not the type this setting holds",
		}
	}
	if e.validate == nil {
		return nil
	}
	if err := e.validate(v); err != nil {
		return InvalidValue{Setting: e.key, Code: CodeInvalidValue, Reason: err.Error()}
	}
	return nil
}

// CanonicalJSON re-encodes a stored value through the entry's type, so the
// write path can tell "unchanged" from "differently spelled".
func (e *Entry[T]) CanonicalJSON(raw json.RawMessage) (json.RawMessage, error) {
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		// A stored value this build cannot decode is not "different" — it is
		// unreadable, and overwriting it would destroy the evidence of
		// whatever wrote it.
		return nil, fmt.Errorf("settings: %s holds a value this build cannot decode: %w", e.key, err)
	}
	out, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("settings: re-encoding %s: %w", e.key, err)
	}
	return out, nil
}

// CodeInvalidValue is the machine code every rejected setting carries, named
// once here because a caller that spells it itself can spell it differently —
// and a client branches on this string.
const CodeInvalidValue = "setting_invalid"

// InvalidValue refuses a setting write whose value the owning module rejects.
// It implements apperrors.FieldFault so the refusal classifies as a 422
// naming the setting wherever it travels — REST and the MCP tool surface
// alike — rather than only on the transport that happens to carry it.
//
// Reason is the OWNING MODULE's sentence. That is the whole point of the
// validator living in the module: "base currency must be ISO-4217" is worth
// saying, and platform could not have said it.
type InvalidValue struct {
	Setting string
	Code    string
	Reason  string
}

func (e InvalidValue) Error() string {
	return fmt.Sprintf("setting %s: %s", e.Setting, e.Reason)
}

// FieldFault names the setting key as the offending field: the caller changes
// a setting by its key, so the key is what they must act on.
func (e InvalidValue) FieldFault() (field, code, message string) {
	return e.Setting, e.Code, e.Reason
}

// FrozenValue refuses a change to a setting that has become immutable. Like
// InvalidValue it implements apperrors.FieldFault, so the refusal names the
// setting and carries the owning module's reason on every surface — the
// operator learns WHY it is locked, which a flat 409 would not tell them.
type FrozenValue struct {
	Setting string
	Freeze
}

// Freeze is why a setting cannot change: the owning module's sentence, and the
// facts a client words the refusal from.
type Freeze struct {
	Reason string
	Params map[string]string
}

func (e FrozenValue) Error() string {
	return fmt.Sprintf("setting %s is no longer changeable: %s", e.Setting, e.Reason)
}

// FieldFault classifies the refusal as a 422 naming the setting.
func (e FrozenValue) FieldFault() (field, code, message string) {
	return e.Setting, "setting_frozen", e.Reason
}

// FieldParams carries the owning module's facts, or none when it names none.
func (e FrozenValue) FieldParams() map[string]string { return e.Params }

// UnsetValue refuses a read of a setting that has no stored value, for the
// readers that may not fall back to the registered default (RequireTx).
//
// It is a MessageFault, not ErrNotFound, and the distinction is the whole
// point: on a store path this repo spells 404 to mean "no such row, and we
// are not saying whether it exists" — so returning ErrNotFound here would
// answer a deal close, an offer send or an fx write with "that deal does not
// exist", for a caller that just read it. This is server-side configuration
// missing, which is the same class as MissingFxRateError: nothing the caller
// sent is wrong, and no field of theirs can fix it.
type UnsetValue struct {
	Setting string
}

func (e UnsetValue) Error() string {
	return fmt.Sprintf("setting %s has no stored value", e.Setting)
}

// MessageFault names the condition and no field: the caller supplied no input
// that could be corrected, so pointing at one would send them after an
// argument they never made.
func (e UnsetValue) MessageFault() (code, message string) {
	return "installation_setting_unset", e.Error() +
		" — an admin must set it on the installation settings screen before this operation can succeed"
}

// AsSecretReference declares that this setting's value is the ADDRESS of a
// secret, not a posture, and must not be written verbatim into audit_log.
//
// The ref is not the secret — it is opaque, workspace-bound, and the vault
// refuses one presented under another workspace. But it is the unguessable
// capability half of the handle, which is why keyvault.refLogSafe strips it
// from every error the vault raises and why the data reset refuses to name one
// in a log line. audit_log is a log sink like any other: admin-readable over
// /audit-log and exportable. A ref that is careful everywhere else and verbatim
// here is careful nowhere.
//
// What the ledger keeps is the fact and the actor and the moment, which is what
// a reader of this row actually needs — "the seal changed", not which byte.
func (e *Entry[T]) AsSecretReference() *Entry[T] {
	e.secretReference = true
	return e
}

// SecretReference reports whether the entry was declared AsSecretReference.
func (e *Entry[T]) SecretReference() bool { return e.secretReference }

// AsSignInRule declares that this setting decides who may sign in, or how. A
// change to it, like sealing a secret, needs a recent sign-in.
func (e *Entry[T]) AsSignInRule() *Entry[T] {
	e.signInRule = true
	return e
}

// SignInRule reports whether the entry was declared AsSignInRule.
func (e *Entry[T]) SignInRule() bool { return e.signInRule }

// AuditImage renders a value for the ledger, redacting it for an entry declared
// AsSecretReference. Set and unset stay distinguishable, because "a credential
// was sealed for the first time" and "a sealed credential was repointed" are
// different events and the row is the only place either is recorded.
func (e *Entry[T]) AuditImage(raw json.RawMessage) json.RawMessage {
	if !e.secretReference {
		return raw
	}
	switch string(raw) {
	// "{}" among them: a setting whose value is a STRUCT holding a ref reads as
	// an empty object once removed, and rendering that as a sealed reference
	// would record a removal as though a credential still stood behind it.
	case "", "null", `""`, "{}":
		return json.RawMessage(`"none"`)
	default:
		return json.RawMessage(`"a sealed reference (redacted)"`)
	}
}
