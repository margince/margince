// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The core's half of extension.Core: a unit's governed write onto the
// product's own records, made on the transaction the unit already holds.
//
// Everything here is a translation between two vocabularies and a set of
// refusals. The WRITE is the product's own — activities.LogActivityTx, the same
// entry point the HTTP handler reaches — so the RBAC gate, the row-scope check
// on every link, the audit row, the outbox event and the captured_by stamp are
// inherited rather than re-implemented. A port that re-implemented any of them
// would be a second write shape, which is the thing the tier exists to avoid.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/extdelivery"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
	"github.com/margince/margince/backend/pkg/extension/crm"
)

// extensionCore is one transaction's Core. It holds the transaction rather than
// reaching for a connection, which is the property the whole seam exists for:
// the unit's own row and the core record it writes are in the same transaction,
// so they commit together or not at all.
type extensionCore struct {
	// tx is the CALLER's transaction, held rather than taken as a parameter.
	// Every verb runs on this handle and asks for nothing else: a second
	// connection taken inside somebody's open transaction commits separately
	// and deadlocks undetectably against a lock that transaction holds. It
	// happened once in this file's own history, and the field is what
	// backend/gates/txseamacquire_test.go now reads to judge the verbs below —
	// it walks a receiver holding a pgx.Tx as well as a function taking one, so
	// a verb added here that reaches for the pool fails that gate.
	tx pgx.Tx
	// authority re-binds the INVOCATION's workspace, actor, correlation and
	// attribution onto whatever context a verb is handed. It is the Runtime's
	// own scoped, held here rather than re-derived, so the port and the unit's
	// SQL are governed by one rule.
	//
	// Without it the port's whole claim fails on one line of unit code. A
	// handler is HANDED a context per invocation, so it can keep one: an
	// admin's, from an earlier call. Passing that to a Core verb during a
	// lower-privileged call would put the admin's actor on auth.Require, on the
	// row-scope clauses and on the audit row, and the write would be one the
	// live caller could not have made. What a handler passes now contributes
	// cancellation, deadline and its own values — never an identity.
	authority func(context.Context) (context.Context, error)
	// unattended marks an invocation with nobody behind it — a scheduled job
	// tick, a bus delivery. Held rather than re-derived because the reason it
	// is refused is about the INVOCATION, not about the context the handler
	// passes in.
	unattended bool
	// actsAsSeat lifts the port's refusal of an unattended invocation. The
	// principal is the unit's service member, so each verb is checked against
	// its grants.
	actsAsSeat bool
	// notifies lets an unattended invocation send a notice, and nothing else.
	notifies bool
	deps     extensionRuntimeBinding
	// audit queues the export entries a list makes, for Tx to write once this
	// transaction has ended. Nil on a port built without one.
	audit *readAudit
	// unit is which extension this port is writing for, and it is here for one
	// reason: what a unit may name at this door is bounded by what that unit
	// DECLARED. Taken from the Runtime rather than from the request, for the
	// reason every other derived identity here is.
	unit string
}

// providerNamed reads the transport off the transcoded request, where it is
// optional. An absent field and an empty one are ONE answer — "this record
// names no transport" — because the pairing rule asks whether a transport was
// named, and a nil pointer answering differently from an empty string would be
// two spellings of one record with two outcomes.
func providerNamed(ref *commonapi.ProviderRef) string {
	if ref == nil {
		return ""
	}
	return string(*ref)
}

//nolint:ireturn // returning the published repo IS the seam: a unit holds extension.ActivityRepo, never a core type.
func (c extensionCore) Activities() extension.ActivityRepo {
	return extensionActivities{core: c}
}

type extensionActivities struct{ core extensionCore }

// Create files one activity through the product's own write path.
func (a extensionActivities) Create(ctx context.Context, in crm.CreateActivityRequest) (crm.Activity, error) {
	// The unattended refusal is FIRST, before anything is bound or read,
	// because it is about what the invocation IS rather than about anything it
	// asked for: there is no caller here whose authority a core write could be
	// checked against, so nothing later in this function has a question to
	// answer.
	if err := a.core.refuseUnattended(); err != nil {
		return crm.Activity{}, err
	}
	ctx, err := a.core.authorised(ctx)
	if err != nil {
		return crm.Activity{}, err
	}
	// The caller's own grant for the write. The store checks it again and that
	// check is the invariant; this one is about ordering.
	if err := auth.Require(ctx, "activity", principal.ActionCreate); err != nil {
		return crm.Activity{}, portRefusal(err)
	}
	request, transcodeErr := transcode[activitiesapi.CreateActivityRequest](in)
	err = transcodeErr
	if err != nil {
		return crm.Activity{}, fmt.Errorf("%w: %s", extension.ErrInvalid, err)
	}
	// The SAME rule the ingress door applies, because a unit has two ways to
	// write an activity and the rule is about the unit, not about the door. This
	// one is the dangerous half: the published request carries channel_provider,
	// so without this a unit could name a core connector's transport and mint a
	// valid send anchor for a conversation it does not own.
	if err := refuseUndeclaredTransport(a.core.deps.composed, a.core.unit, string(request.Kind), providerNamed(request.ChannelProvider)); err != nil {
		return crm.Activity{}, err
	}
	mapped, err := activities.LogActivityInputFrom(request)
	if err != nil {
		return crm.Activity{}, portRefusal(err)
	}
	// The store is built here rather than bound at boot, from the same pool the
	// transaction came off: it is a value over a handle, activities.NewStore is
	// what every other composition site does with it, and deriving it means no
	// role can wire the port half-way.
	store := activities.NewStore(InstallationDB(a.core.deps.pool)).WithDealFiling(NewActivityDealFiling(InstallationDB(a.core.deps.pool))).WithTaskRecommendation(taskRecommendationReader(a.core.deps.pool))
	logged, _, err := store.LogActivityTx(ctx, a.core.tx, mapped)
	if err != nil {
		return crm.Activity{}, portRefusal(err)
	}
	published, err := transcode[crm.Activity](logged)
	if err != nil {
		return crm.Activity{}, fmt.Errorf("compose: an activity the store wrote does not fit the published shape: %w", err)
	}
	return published, nil
}

var (
	errNoAuthority = errors.New("compose: this core port was built without the invocation's authority, so no call can be checked against it")
	errCoreRefused = errors.New("extension: the core refused this call")
)

// authorised re-binds the invocation's authority onto the context a verb was
// handed, and refuses on a Runtime the call has finished with.
func (c extensionCore) authorised(ctx context.Context) (context.Context, error) {
	return c.invocationCtx(ctx)
}

// invocationCtx is authorised under a name no other receiver in this package
// shares. A reader census matches callees by name, and a shared name would make
// it mistake the door's reads for the ledger's.
func (c extensionCore) invocationCtx(ctx context.Context) (context.Context, error) {
	if c.authority == nil {
		return nil, errNoAuthority
	}
	bound, err := c.authority(ctx)
	if err != nil {
		return nil, err
	}
	return bound, nil
}

// refuseUnattended refuses the invocation that has no caller behind it.
func (c extensionCore) refuseUnattended() error {
	if c.unattended && !c.actsAsSeat {
		// A job tick, and a delivery to a unit with no service member, run with
		// nobody behind them. A core read or write is checked against a caller's
		// live RBAC, and there is none. A system principal passes every check
		// ever written, so the door answers a refusal instead.
		return fmt.Errorf("%w: a scheduled job, and a bus delivery to a unit with no service member, run with no caller, and a core read or write is checked against the caller's own permissions", extension.ErrForbidden)
	}
	return nil
}

// portRefusal maps a core error onto the published refusal classes.
//
// It maps rather than wraps, and that is the point: a unit is other contacts's
// code, so the core's own error text — a table name, a constraint, a SQL state,
// the shape of an internal type — must not reach it. What survives is the
// class, which is the only part a unit can act on.
func portRefusal(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, apperrors.ErrPermissionDenied):
		return extension.ErrForbidden
	case errors.Is(err, apperrors.ErrInvalidArgument):
		return extension.ErrInvalid
	case errors.Is(err, apperrors.ErrNotFound):
		return extension.ErrNotFound
	case errors.Is(err, apperrors.ErrVersionSkew), errors.Is(err, apperrors.ErrConflict):
		return extension.ErrConflict
	}
	// A field refusal is the contract's own "this request is malformed" — the
	// same interface httperr turns into a 422 — so it maps to the same class
	// here. Its MESSAGE does not travel: the three strings it carries are
	// written for the product's own clients, and a unit is not one.
	if _, ok := errors.AsType[apperrors.FieldFault](err); ok {
		return extension.ErrInvalid
	}
	// A write that refuses several keys at once, such as the custom fields of
	// a record, carries the plural form of the same refusal.
	if _, ok := errors.AsType[apperrors.FieldFaults](err); ok {
		return extension.ErrInvalid
	}
	// A list's own refusals (an unknown custom field, a bad sort or cursor) are
	// not FieldFaults, and each is the caller's mistake.
	if _, ok := errors.AsType[*storekit.PredicateError](err); ok {
		return extension.ErrInvalid
	}
	if _, ok := errors.AsType[*storekit.SortError](err); ok {
		return extension.ErrInvalid
	}
	if _, ok := errors.AsType[*storekit.MalformedCursorError](err); ok {
		return extension.ErrInvalid
	}
	if _, ok := errors.AsType[*storekit.CursorSortMismatchError](err); ok {
		return extension.ErrInvalid
	}
	// A fault with no class is the core's own — a broken connection, a
	// constraint nobody mapped. The unit is told the write failed and nothing
	// about how; the detail goes to the core's log, so an operator can find it.
	slog.Warn("extension core: a refusal with no published class", "error", err)
	return errCoreRefused
}

// transcode carries a value between the internal contract types and the
// published ones through their shared JSON shape.
//
// The two are generated from the SAME schema in backend/api/crm.yaml — the
// internal set from the whole contract, the published set from the subset in
// pkg/extension/crm — so their JSON is identical by construction and a field
// added to the contract appears on both sides at once. That is what makes this
// safer than a hand-written mapper here, which would compile perfectly while
// silently dropping the new field.
//
//craft:ignore naked-any the source IS a generated contract value of either set; naming one would defeat the point of a bridge between them
func transcode[T any](src any) (T, error) {
	var out T
	encoded, err := json.Marshal(src)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(encoded, &out); err != nil {
		return out, err
	}
	return out, nil
}

// SetCustomFields writes the custom values a landed company record would get,
// on the transaction the unit holds, and names those a user owns.
func (c extensionCompanies) SetCustomFields(ctx context.Context, id string, values map[string]any) ([]string, error) {
	if err := c.core.refuseUnattended(); err != nil {
		return nil, err
	}
	ctx, err := c.core.authorised(ctx)
	if err != nil {
		return nil, err
	}
	tx, unit := c.core.tx, c.core.unit
	// The write is the unit's, not the member's: audited as the unit's
	// connector, as Ingest does, so a later delivery may replace it.
	if acting, ok := principal.Actor(ctx); ok {
		acting.Type = principal.PrincipalConnector
		acting.ID = ingressPrincipalPrefix + unit
		acting.OnBehalfOf = acting.UserID
		ctx = principal.WithActor(ctx, acting)
	}
	return extdelivery.CompanyDoor{
		Tx: tx, Catalog: c.core.catalog(), Store: c.store(), Refuse: portRefusal,
		Overwrites: func(ctx context.Context) (bool, error) { return overwritesEditedFieldsIn(ctx, tx, unit) },
		Held: func(ctx context.Context, company ids.UUID, patch json.RawMessage) ([]string, error) {
			return humanOwnedConflictsIn(ctx, tx, string(recordTypeCompany), company, patch)
		},
	}.SetCustomFields(ctx, id, values)
}

type extensionMembers struct{ core extensionCore }

//nolint:ireturn // returning the published repo IS the seam: a unit holds extension.MemberRepo, never a core type.
func (c extensionCore) Members() extension.MemberRepo { return extensionMembers{core: c} }

// List answers the active members a role holds, to a unit that declared the
// members need. A tick, or a delivery with no service member, is refused.
func (m extensionMembers) List(ctx context.Context, q extension.MemberQuery) ([]extension.Member, error) {
	if err := extdelivery.RequireNeed(m.core.deps.composed.Units(), m.core.unit, extension.CapabilityMembers); err != nil {
		return nil, err
	}
	ctx, err := m.core.beginRead(ctx)
	if err != nil {
		return nil, err
	}
	found, err := extdelivery.Roster(ctx, m.core.tx, q)
	return found, portRefusal(err)
}
