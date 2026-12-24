// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Wiring the machinery's receipt.
//
// The one edge that needs explaining is the brief: the window this surface
// reports over defaults to when the night last READ the records, which is what
// the reader has already seen. That instant lives in compose/briefs, a sibling
// package, so it arrives through a seam rather than an import.

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/briefs"
	"github.com/margince/margince/backend/internal/compose/capturehealth"
	"github.com/margince/margince/backend/internal/compose/completedchanges"
	"github.com/margince/margince/backend/internal/compose/magic"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/automation"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// newMagicService assembles the receipt's read.
//
// The staged queue arrives as an argument rather than being built here because
// the inbox decides through that same engine: a proposal counted on this
// receipt and a row in that inbox are one queue, not two readings of it.
func newMagicService(
	pool *pgxpool.Pool, staged *approvals.Service, now func() time.Time,
) *magic.Service {
	db := InstallationDB(pool)
	return magic.NewService(pool, magicBriefCutoff{
		engine: briefs.NewBriefEngine(pool, nil).WithWinChances(chances.WinChances),
		now:    now,
	}, now).
		WithTroubledRuns(automation.NewAutomationStore(db)).
		WithPendingDecisions(magicPendingDecisions{svc: staged}).
		WithSourceHealth(magicSourceHealth{registry: capturehealth.Registry(db)}).
		WithDecidedReceipts(HomeDecidedReceipts(pool, staged)).
		WithReferenceNames(newAttentionNames(db))
}

// HomeDecidedReceipts is the Done for you source Home reads.
//
//nolint:ireturn // magic.Service takes the source through its DecidedReceipts seam, and this is that source.
func HomeDecidedReceipts(pool *pgxpool.Pool, staged *approvals.Service) magic.DecidedReceipts {
	db := InstallationDB(pool)
	return magicDecidedReceipts{receipts: attentionReceipts{
		tasks: activities.NewStore(db).WithRecordZone(installationZoneTx), svc: staged, deals: deals.NewStore(db, DealsInstallation()),
	}}
}

type magicDecidedReceipts struct{ receipts attentionReceipts }

func (m magicDecidedReceipts) DecidedSince(ctx context.Context, since time.Time, limit int) ([]magic.DecidedReceipt, bool, error) {
	recent, more, err := m.receipts.RecentWithMore(ctx, since, limit)
	if err != nil {
		return nil, false, err
	}
	out := make([]magic.DecidedReceipt, 0, len(recent))
	for _, receipt := range recent {
		completedchanges.Remember(ctx, receipt)
		out = append(out, magic.DecidedReceipt{
			ID: receipt.ID, Kind: receipt.Kind, Summary: receipt.Summary, OccurredAt: receipt.OccurredAt, ListedAt: receipt.ListedAt,
			TargetType: receipt.TargetType, TargetID: receipt.TargetID, TargetLabel: receipt.TargetLabel,
			Approval: receipt.Source == attention.ReceiptFromApproval,
			Undo:     decidedUndo(receipt),
		})
	}
	return out, more, nil
}

// decidedUndo is the way back a correction's own review allows, judged as the
// done-for-you list judges it; an approval has none here.
func decidedUndo(receipt attention.Receipt) *crmcontracts.MagicUndo {
	if receipt.Source != attention.ReceiptFromCorrection || receipt.Undo == nil {
		return nil
	}
	if receipt.TargetType == entityTypeActivity && attention.IsTaskReceipt(receipt.Kind) && !receipt.Undo.Reversed {
		undo := magicOffer(receipt.Undo.AuditLogID)
		undo.Version = &receipt.Undo.Version
		return undo
	}
	review := receipt.Review
	switch {
	case receipt.Undo.Reversed || (review != nil && review.Reversed):
		return magicRefusal(string(ReasonAlreadyUndone))
	case review == nil:
		return magicRefusal(string(ReasonNotRestorableByThisPath))
	case !review.Writable:
		return magicRefusal(string(ReasonNotWritableByCaller))
	case !review.CanUndo:
		return magicRefusal(string(ReasonSuperseded))
	}
	undo := magicOffer(receipt.Undo.AuditLogID)
	undo.Version = &review.Version
	return undo
}

// Home uses the owning inbox policy for both authority and explicit responsibility.
type magicPendingDecisions struct{ svc *approvals.Service }

// stagedAndUndecided is the status the inbox filter takes, in the contract's
// own spelling rather than a literal of this package's.
var stagedAndUndecided = string(crmcontracts.ApprovalStatusPending)

func (m magicPendingDecisions) PendingApprovals(
	ctx context.Context, limit int,
) ([]crmcontracts.Approval, error) {
	status := stagedAndUndecided
	rows, _, err := m.svc.ListWire(ctx, approvals.ListInput{Status: &status, Actionable: true, Limit: limit, RequestedForReader: true})
	return rows, err
}

// magicSourceHealth binds the watching lane to capture's own per-user read; the
// human-only arm lives there, and its refusal is what the lane renders as
// withheld.
//
// attentionCaptureHealth is the same conversion for the feed. They cannot share
// a body: each converts into its OWN consumer package's row type, and neither
// consumer may depend on the other.
type magicSourceHealth struct{ registry *capture.Registry }

func (m magicSourceHealth) CaptureConcerns(ctx context.Context) ([]magic.CaptureConcern, error) {
	concerns, err := m.registry.HealthConcerns(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]magic.CaptureConcern, 0, len(concerns))
	for _, concern := range concerns {
		out = append(out, magic.CaptureConcern{
			ConnectionID: concern.ConnectionID,
			Kind:         concern.Kind,
			Provider:     concern.Provider,
			AccountLabel: concern.AccountLabel,
			FailingSince: concern.FailingSince,
		})
	}
	return out, nil
}

// magicBriefCutoff answers when the acting rep's night last read the records.
//
// The run's as_of, not its generated_at. A run written at 06:42 over records
// read at 06:00 has a 42-minute window in which the machinery kept working, and
// reporting from the write time would hide exactly the overnight work this
// surface exists to show.
type magicBriefCutoff struct {
	engine *briefs.BriefEngine
	now    func() time.Time
}

// CutoffFor answers the cutoff and whether a run exists at all.
//
// No run is not a failure: the reader simply has no brief to date the window
// from, and the service falls back to a day. The refusal is reported as
// not-found rather than as an error for the same reason — a rep who has never
// had a brief is an ordinary state, not a broken read.
func (m magicBriefCutoff) CutoffFor(ctx context.Context) (time.Time, bool, error) {
	asOf, err := m.engine.LatestCutoff(ctx, m.now())
	if errors.Is(err, apperrors.ErrNotFound) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return asOf, true, nil
}

// magicUndoJudge answers the receipt's "can this be taken back".
//
// TWO PATHS, asked in this order, because the product has two reversals and the
// generic one cannot see the other. A close-date correction is refused by
// undoability — it writes close_date_provisional, which the ordinary update
// shape cannot spell — while deals.RevertCorrection restores it perfectly. Ask
// only the generic evaluator and every correction this receipt exists to
// surface reads "cannot be undone", which is the exact defect the hardcoded
// false already was.
//
// The generic evaluator is still asked for everything else, from the SAME seam
// the restore route uses: the line offering an Undo and the write performing it
// must agree, and two constructions of one judgment drift.
type magicUndoJudge struct {
	seam RestoreSeam
	// corrections answers whether an audit row is a machine correction with its
	// own reversal. Nil is a real state — an installation wired without it
	// simply has no corrections to offer.
	corrections *deals.Store
}

// JudgeUndoPage answers a whole page.
//
// The object grants are asked ONCE per record type and grant rather than per
// line: they are properties of the caller, and asking them a hundred times over
// is a hundred round trips for a handful of answers.
func (j magicUndoJudge) JudgeUndoPage(
	ctx context.Context, tx pgx.Tx, subjects []magic.UndoSubject,
) (map[ids.UUID]*crmcontracts.MagicUndo, error) {
	out := make(map[ids.UUID]*crmcontracts.MagicUndo, len(subjects))
	if len(subjects) == 0 {
		return out, nil
	}
	grants := undoGrants{}
	for _, subject := range subjects {
		answer, err := j.judgeOne(ctx, tx, subject, grants)
		if err != nil {
			return nil, err
		}
		if answer != nil {
			out[subject.AuditID] = answer
		}
	}
	return out, nil
}

// undoGrants remembers, for one page, which object grants the caller holds,
// keyed by record type and grant.
type undoGrants map[string]bool

// holds answers whether the caller holds the object grant the undo of this
// entry writes with, on the entry's OWN record type. Without it a rep who owns
// the row but holds no grant is offered a control that can only 403 — row
// authority alone is not the question the writer asks.
func (g undoGrants) holds(ctx context.Context, row AuditRow) bool {
	grant := undoGrantFor(row)
	key := row.EntityType + "/" + string(grant)
	held, asked := g[key]
	if !asked {
		held = auth.AllowsUndoGrant(ctx, row.EntityType, grant)
		g[key] = held
	}
	return held
}

// judgeOne answers for one entry, or declines to answer at all.
//
// A nil answer means "not judged" and the page reads it as not-evaluated. That
// is deliberate for a subject this path does not serve: inventing a verdict for
// an entry it never looked at is how a greyed control acquires a reason that is
// not true.
func (j magicUndoJudge) judgeOne(
	ctx context.Context, tx pgx.Tx, subject magic.UndoSubject, grants undoGrants,
) (*crmcontracts.MagicUndo, error) {
	if !servesRecordType(subject.EntityType) {
		return magicRefusal(string(ReasonUnsupportedRecordType)), nil
	}
	var row AuditRow
	err := tx.QueryRow(ctx, `
		SELECT id, entity_type, entity_id, action, before, after, evidence, occurred_at
		  FROM audit_log
		 WHERE id = $1`, subject.AuditID).
		Scan(&row.ID, &row.EntityType, &row.EntityID, &row.Action,
			&row.Before, &row.After, &row.Evidence, &row.OccurredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return magicRefusal(string(ReasonUnsupportedRecordType)), nil
	}
	if err != nil {
		return nil, err
	}
	if !grants.holds(ctx, row) {
		return magicRefusal(string(ReasonNotWritableByCaller)), nil
	}
	// A scope MISS is an answer — no control for a record this reader cannot
	// change — while a broken read is not. Collapsing both into a silent "no"
	// would hide a failing gate behind a greyed button nobody questions.
	if err := j.seam.visible(ctx, tx, row.EntityType, row.EntityID); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) || errors.Is(err, apperrors.ErrPermissionDenied) {
			return magicRefusal(string(ReasonUnsupportedRecordType)), nil
		}
		return nil, err
	}
	served, err := privacy.HistoryServesEntry(ctx, tx, row.EntityType, row.EntityID, subject.AuditID)
	if err != nil {
		return nil, err
	}
	if !served {
		return magicRefusal(string(ReasonUnsupportedRecordType)), nil
	}
	// THE CORRECTION PATH FIRST. A machine correction has its own reversal, and
	// the generic evaluator refuses exactly those rows — so asking it first
	// would answer "cannot be undone" for the changes this receipt exists to
	// show.
	if answer, decided, err := j.judgeCorrection(ctx, tx, subject.AuditID); err != nil || decided {
		return answer, err
	}
	verdict, err := j.seam.evaluator.Evaluate(ctx, tx, row, Advisory)
	if err != nil {
		return nil, err
	}
	if verdict.Undoable {
		return magicOffer(subject.AuditID), nil
	}
	return magicRefusal(string(verdict.Reason)), nil
}

// judgeCorrection answers for a machine correction, and says whether it was one.
func (j magicUndoJudge) judgeCorrection(
	ctx context.Context, tx pgx.Tx, auditID ids.UUID,
) (*crmcontracts.MagicUndo, bool, error) {
	if j.corrections == nil {
		return nil, false, nil
	}
	correction, err := j.corrections.CorrectionForAudit(ctx, tx, auditID)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if correction.Reversed() {
		return magicRefusal(string(ReasonAlreadyUndone)), true, nil
	}
	key := deals.AppliedChangeKey{DealID: correction.DealID, ChangeID: auditID}
	reviews, err := j.corrections.AppliedChangeReviewsTx(ctx, tx, []deals.AppliedChangeKey{key})
	if err != nil {
		return nil, false, err
	}
	review, ok := reviews[key]
	switch {
	case !ok:
		return magicRefusal(string(ReasonNotRestorableByThisPath)), true, nil
	case !review.Writable:
		return magicRefusal(string(ReasonNotWritableByCaller)), true, nil
	case !review.CanUndo:
		return magicRefusal(string(ReasonSuperseded)), true, nil
	}
	return magicOffer(auditID), true, nil
}

func magicOffer(auditID ids.UUID) *crmcontracts.MagicUndo {
	id := openapi_types.UUID(auditID)
	return &crmcontracts.MagicUndo{Undoable: true, AuditId: &id}
}

func magicRefusal(reason string) *crmcontracts.MagicUndo {
	return &crmcontracts.MagicUndo{Undoable: false, Reason: &reason}
}
