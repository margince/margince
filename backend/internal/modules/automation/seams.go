// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package automation

// The seams ApplyActions drives each typed action through (AUTO-T05,
// AUTO-T07, features/03 §5): every one is declared with ids/json/stdlib
// types only, so this module never imports the module that actually
// backs it (ADR-0054 §9, "a module never imports a sibling"); compose
// owns every adapter that maps a seam here onto the real implementation.

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
	"github.com/margince/margince/backend/internal/shared/ports/baselanguage"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// ErrDateFieldUnavailable is DateFieldScan's honest "this ONE instance has
// nothing to scan right now" answer — the same posture
// errRenewalScanParamsMissing (timescan.go) already takes for an instance
// that was never configured, extended to cover an instance that WAS
// configured against a real column at save time but no longer resolves to
// one: a workspace admin can retire a custom field after an automation
// instance already names it (customfields.Retire), and save-time validation
// (validateRenewalDateFieldParam, automations_catalog_renewal.go) only
// checks non-emptiness, not live existence. Compose's adapter
// (dateFieldScanAdapter.Candidates, compose/timescan.go) maps
// customfields.ErrUnknownDateColumn onto this sentinel — the translation
// point where both the customfields error type and this seam are in scope —
// so scanDateFieldInstanceCandidates can skip the one broken instance
// without this module importing customfields to recognize its error
// (ADR-0054 §9). A misconfigured renewal_reminder must never take down
// no_activity_reminder/check_in_cadence in the same ScanWorkspace pass.
var ErrDateFieldUnavailable = errors.New("automation: the configured date field is not available to scan")

// Approvals is the staging dependency ApplyActions holds: a 🟡 action
// stages here and ApplyActions returns workflow.StagedApprovalError
// carrying the resulting id back to the caller, which runOne then writes
// onto the parked run row. Redemption (resuming a staged action with an
// approval token) is a later slice — runOne always calls Apply with a
// nil token today, so no Redeem method is declared here; adding one with
// no caller would be speculative.
type Approvals interface {
	Stage(ctx context.Context, in StageRequest) (ids.ApprovalID, error)
}

// StageRequest is what ApplyActions hands the approvals seam for one
// staged 🟡 action: enough for the inbox to show a human what the
// automation wants to do and for the action to be identified again once
// decided.
type StageRequest struct {
	Why            *systemtext.Component
	SystemText     *systemtext.Message
	Kind           string          // the action kind being staged, e.g. "send_email"
	ProposedChange json.RawMessage // the action's args, as the approver will see them
	DiffHash       string
	TargetType     string
	TargetID       ids.UUID
	Summary        string
	// JoinPending asks the approvals seam to collapse an identical live
	// proposal instead of inserting a second one.
	//
	// A firing reaches staging more than once — the bus is at-least-once and a
	// scan can re-evaluate the same candidate — and without this an identical
	// re-stage mints a second inbox row. The identical diff hash does NOT
	// prevent that on its own: it is what the join MATCHES on, not what
	// performs the join, and the run claim that stops most redeliveries sits
	// upstream of Apply rather than of this seam.
	JoinPending bool
}

// Comms is the draft_email seam onto activities' deterministic draft
// compute (compose's commsAdapter, the same path the MCP draft_email
// tool proposes over — agents.Comms.DraftEmail structurally satisfies
// this interface, so compose reuses the one adapter rather than
// wrapping it a second time). Applying draft_email means the draft was
// computed and STAGED for a human, never transmitted: the send is the
// approval-gated completion of the action (AUTO-NOTE-1), and it happens
// when a human releases it, not as a side effect of this call.
type Comms interface {
	DraftEmail(ctx context.Context, anchor ids.UUID, intent string) (subject, body string, err error)
	// ReplyAddress answers the one address a reply to this anchor goes to.
	//
	// Staging resolves it rather than leaving it to the release, because the
	// addressee is half of what a human is being asked to approve: a draft
	// that shows its words and hides its recipient is not something anybody
	// can meaningfully say yes to. It also fails the firing HERE, where the
	// run records a visible outcome an operator can act on, instead of
	// discovering at release time that the automation was pointed at a thread
	// with no counterparty on it.
	ReplyAddress(ctx context.Context, anchor ids.UUID) (string, error)
}

// Notifier is the notify seam onto the delivery transport — the durable
// notice row compose wires (a notice with its own read-state on the
// recipient's Worklist; recording the row is the delivery). ApplyActions'
// notify case still checks for nil and answers ErrNoNotificationTransport:
// a composition that forgets the seam surfaces as a visible skipped run,
// never a silent no-op.
type Notifier interface {
	// target is the record the notice is about, when the firing named one.
	// It is the ACTION's target rather than the event's: the two agree today
	// for the stage-change rule, and a handler that plans a notice about a
	// different record than the one that moved is planning exactly what the
	// action's own field is for.
	//
	// The zero value is a notice about no record — the honest answer for a
	// firing with nothing to open — and the transport writes no target at all.
	Notify(ctx context.Context, recipient ids.UUID, subject, body string, target datasource.EntityRef, dedupe string, origin *commonapi.NoticeOrigin) error
}

// ErrNoNotificationTransport is notify's honest answer when no Notifier
// is wired: the firing matched and would have delivered, but this
// environment has nowhere to send it. runOne (engine.go) maps it to
// a 'skipped' run with a readable reason — distinct from a Match/Plan
// condition-declined skip and distinct from 'failed' (nothing went
// wrong; delivery is simply out of scope for this run), so a rep reading
// run history sees why nothing was sent instead of a silent gap or a
// fabricated success.
var ErrNoNotificationTransport = errors.New("automation: no notification transport configured")

// ErrNoApprovalStaging refuses a firing that composed something needing a human
// decision in a composition that wired no staging seam.
//
// Unlike the notification case this is a WIRING defect rather than an
// out-of-scope environment: every process role that runs automations injects
// the approvals seam, so reaching this means a composition changed and a draft
// would otherwise have nowhere to wait. It is a 'failed' run and not a
// 'skipped' one for that reason — silently discarding a composed message and
// calling the run healthy is the one outcome that must not happen.
var ErrNoApprovalStaging = errors.New("automation: no approval staging configured, so a drafted message cannot be held for review")

// EffectClaims is the effect-level idempotency claim the create executor
// takes before writing (applyCreate): the engine fires a handler once per
// enabled instance, the per-instance run claim keys on the automation id,
// and so two instances of one starter with identical params both apply the
// same create against one occurrence. This claim keys on (handler,
// occurrence key, effect fingerprint) instead — the identical effect applies once,
// while genuinely different params (a different due date) fingerprint
// apart and each still apply. Claim answers false when another firing
// already holds the row. Backed by the module's own automation_effect_claim
// table (NewEffectClaims); a seam so ApplyActions stays drivable without a
// database in unit tests (effectclaims_test.go drives both fold and win
// through a scripted implementation).
// The claim is TWO-PHASE: Claim takes it, Confirm records that the create it
// guards has landed. A claim taken and never confirmed is what a crash between
// the two leaves behind, and the store's lease is what lets a later firing
// reclaim it — without that, the lost create could never be repaired, because
// the sibling folds against a write that never happened.
type EffectClaims interface {
	Claim(ctx context.Context, handler, occurrenceKey, fingerprint string) (bool, error)
	Confirm(ctx context.Context, handler, occurrenceKey, fingerprint string) error
}

// ErrNoEffectClaims refuses an engine-driven create in a composition that
// wired no claim store. Like ErrNoApprovalStaging this is a WIRING defect,
// not an out-of-scope environment: without the claim, N enabled instances
// mint N copies of one record, which is exactly the corruption the claim
// exists to stop — so the firing fails loudly rather than applying
// unguarded.
var ErrNoEffectClaims = errors.New("automation: no effect claim store configured, so a create cannot be deduplicated across instances")

// RecapDraftClaims stages a meeting recap draft once per occurrence.
type RecapDraftClaims interface {
	StageOnce(context.Context, string, string, string, func(context.Context) (ids.ApprovalID, error)) (ids.ApprovalID, error)
}

// MeetingRecapReader reports whether a meeting is ready for a recap.
type MeetingRecapReader interface {
	ReadyForRecap(context.Context, ids.ActivityID, time.Time) (bool, error)
}

// Executors bundles every seam ApplyActions may drive a typed action
// through. One struct rather than a five-parameter signature: adding a
// seam is one field here, not a break at every existing call site.
type Executors struct {
	MeetingRecaps    MeetingRecapReader
	RecapDraftClaims RecapDraftClaims
	Inquiries        *InquiryService
	// Conversations hands out business chat reply tasks; nil refuses them.
	Conversations ChatConversations
	Provider      datasource.SystemOfRecordProvider
	Approvals     Approvals
	Comms         Comms
	Notifier      Notifier // the durable notice transport
	Claims        EffectClaims
	// Language is the installation's base language every staged summary is
	// written in; nil writes English.
	Language baselanguage.Resolver
	// Lists backs the list trigger and add_to_shortlist; nil refuses both.
	Lists Lists
	// Authority resolves a rule owner's live grants, so a list firing reads
	// and writes only what its owner could.
	Authority authz.Resolver
}

// ListRef is what a list rule needs to know about one list.
type ListRef struct {
	ID         ids.UUID
	Name       string
	EntityType string
	Live       bool
	Archived   bool
	Version    int64
	// Invalid says the list's latest check could not evaluate its filter.
	Invalid bool
	// Unavailable says no installed extension declares the list's kind.
	Unavailable bool
}

// ListChange is one record a Live List's check saw joining or leaving.
type ListChange struct {
	EventID ids.UUID
	Record  datasource.EntityRef
	Action  string
}

// Lists is the seam onto the collections module's lists. Every call answers
// for the principal on ctx: a list or record that principal cannot find reads
// as apperrors.ErrNotFound.
type Lists interface {
	Find(ctx context.Context, id ids.UUID) (ListRef, error)
	// ObservedChanges answers the entered or left events (actions) one check
	// recorded at checkedAt under version, of records the caller can see now:
	// at most limit of them, and how many there are in all.
	ObservedChanges(ctx context.Context, id ids.UUID, version int64, checkedAt time.Time, actions []string, limit int, includeImported ...bool) ([]ListChange, int, error)
	// CheckShortlist says whether the caller may change the Shortlist's
	// membership for records of entityType.
	CheckShortlist(ctx context.Context, id ids.UUID, entityType string) error
	// AddMember puts record on the Shortlist, admitted as the principal on
	// admit and written as the one on ctx; false when it was already there.
	AddMember(ctx, admit context.Context, id ids.UUID, record datasource.EntityRef) (bool, error)
}

// EntityAnchor is one ActivityScan candidate: an entity whose most recent
// touch is stale enough to be plausibly "no activity for N days", carrying
// that touch as Anchor — the timestamp a clock handler's IdempotencyKey
// must derive its key from (Task 12's occurrence-key contract, engine_run.go's
// runKey doc): the firing re-arms exactly when Anchor moves and stays quiet
// while it doesn't.
type EntityAnchor struct {
	Ref    datasource.EntityRef
	Anchor time.Time
}

// ActivityScan is the read seam TimeScanner (timescan.go) drives every
// no_activity_for_n_days clock candidate through. Declared with only
// ids/datasource/stdlib types, like every seam in this file, so this
// module never imports activities directly (ADR-0054 §9) — reads MUST
// go through here rather than a direct SQL query against activities'
// tables: tableownership_test only gates WRITES, so a cross-module READ
// would otherwise slip through unnoticed, and this seam is exactly why it
// doesn't. Compose's adapter sources LastTouchBefore from the activities
// module's own tables (activities.Store.LastTouchBefore).
type ActivityScan interface {
	LastTouchBefore(ctx context.Context, cutoff time.Time, limit int, reminder string) ([]EntityAnchor, error)
}

// DateFieldAnchor is one DateFieldScan candidate: an entity whose
// watched cf_* date column falls inside the scan window, carrying the
// OCCURRENCE date this pass measures against as Anchor — for a
// recurring field, already projected onto the current scan window's
// year (customfields.Service.DateFieldCandidates does that projection,
// never this module: renewal_reminder's Match/Plan/IdempotencyKey stay
// unchanged whatever year Anchor lands in); for a one-time field, the
// field's own stored value verbatim.
type DateFieldAnchor struct {
	Ref    datasource.EntityRef
	Anchor time.Time
}

// DateFieldScan is the read seam TimeScanner drives every
// date_field_approaching clock candidate through (renewal_reminder,
// handlers_clock.go). Declared with only ids/datasource/stdlib types,
// like ActivityScan above, so this module never imports customfields
// directly (ADR-0054 §9) — the (object, column) pair is workspace-
// controlled input riding an automation instance's own params, and
// customfields.Service.DateFieldCandidates is where that pair is
// validated against the workspace's own field catalog before it ever
// reaches SQL; this seam only carries the already-validated call
// through. Compose's adapter sources Candidates from the customfields
// module's own Service (compose/timescan.go).
type DateFieldScan interface {
	// Candidates returns entities of object whose column (a real cf_*
	// date column) falls in [from, to]. When recurring is true,
	// column's MONTH/DAY is matched against [from, to]'s month/day
	// (which may wrap a year boundary near Dec 31 → Jan 1), and each
	// Anchor carries the CURRENT scan window's occurrence of that
	// month/day rather than the stored value's own year.
	Candidates(ctx context.Context, object, column string, from, to time.Time, recurring bool, limit int) ([]DateFieldAnchor, error)
}
