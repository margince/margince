// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package approvals

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/approvalsubject"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// redemptionTTL bounds the approve→redeem window: the human's yes is a
// judgment about the world NOW, not standing authority.
const redemptionTTL = 15 * time.Minute

// RedemptionWindow is redemptionTTL for callers that must not outlive it —
// a durable handle to a decision has to stay answerable for exactly as long as
// the decision can still be acted on, and one that expired sooner would strand
// an approval a human had already granted.
const RedemptionWindow = redemptionTTL

// Redeem consumes one approved staging for exactly the call it was staged
// for: same tool, same diff_hash, same passport, and the target row still
// at the version the human saw. Single-use is enforced by the conditional
// UPDATE — two racing redemptions cannot both pass.
//
// It answers the version the approval was pinned to (nil when it carried no
// pin). This matters for the callers that redeem in one transaction and
// apply the effect in ANOTHER: the skew check here proves the row was at
// version N when the redemption committed, not that it still is when the
// effect writes. A caller that forwards the authorized call onward binds
// its own write to the returned pin, so the store re-checks it inside the
// transaction that actually mutates. Callers that can hold one transaction
// should use RedeemAndApply instead and have no window at all.
func (s *Service) Redeem(ctx context.Context, id ids.ApprovalID, tool, diffHash string) (version int64, pinned bool, err error) {
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		var rerr error
		version, pinned, rerr = s.RedeemInTx(ctx, tx, id, tool, diffHash)
		return rerr
	})
	return version, pinned, err
}

// RedeemAndApply consumes the authority object and applies its effect in the
// same transaction. Effects that can expose a half-applied state use this
// path: a failed domain write leaves the approval unconsumed and retryable.
func (s *Service) RedeemAndApply(ctx context.Context, id ids.ApprovalID, tool, diffHash string, apply func(pgx.Tx) error) error {
	return s.RedeemAndApplyAfter(ctx, id, tool, diffHash, nil, apply)
}

// RedeemAndApplyAfter is RedeemAndApply with first run in the transaction
// before the approval row is locked. An effect that reads a member's authority
// takes the authorization hold there, as that lock comes before any row.
func (s *Service) RedeemAndApplyAfter(ctx context.Context, id ids.ApprovalID, tool, diffHash string, first, apply func(pgx.Tx) error) error {
	return storekit.RetryLockCycles(ctx, func() error {
		return s.db.Tx(ctx, func(tx pgx.Tx) error {
			if first != nil {
				if err := first(tx); err != nil {
					return err
				}
			}
			if _, _, err := s.RedeemInTx(ctx, tx, id, tool, diffHash); err != nil {
				return err
			}
			return apply(tx)
		})
	})
}

// RedeemAndApplyPinned is RedeemAndApply for an effect whose write needs the
// VERSION the approval was pinned to.
//
// The pin has to reach the write, and it has to reach it INSIDE this
// transaction: a correction that carried the version across two transactions
// compared it against a row another writer could still move in between, so the
// approver's date could land on a deal they never saw. Handing the pin to the
// callback keeps the compare in the transaction that makes the change.
//
// pinned is false for an approval that carried no version — a create, or a
// target type with no version column — and the callback is expected to leave
// its own IfVersion unset in that case rather than compare against zero.
func (s *Service) RedeemAndApplyPinned(
	ctx context.Context, id ids.ApprovalID, tool, diffHash string,
	apply func(tx pgx.Tx, version int64, pinned bool) error,
) error {
	return storekit.RetryLockCycles(ctx, func() error {
		return s.db.Tx(ctx, func(tx pgx.Tx) error {
			version, pinned, err := s.RedeemInTx(ctx, tx, id, tool, diffHash)
			if err != nil {
				return err
			}
			return apply(tx, version, pinned)
		})
	})
}

// RedeemInTx validates and consumes one approval through a caller-owned
// transaction, answering the version it was pinned to. pinned is false
// for an approval that carried none — a create, or a target type with no
// version column.
func (s *Service) RedeemInTx(ctx context.Context, tx pgx.Tx, id ids.ApprovalID, tool, diffHash string) (version int64, pinned bool, err error) {
	a, err := s.redeemRow(ctx, tx, id, tool, diffHash)
	if err != nil {
		return 0, false, err
	}
	if a.TargetVersion == nil {
		return 0, false, nil
	}
	return *a.TargetVersion, true, nil
}

func (s *Service) redeemRow(ctx context.Context, tx pgx.Tx, id ids.ApprovalID, tool, diffHash string) (row, error) {
	p, ok := principal.Actor(ctx)
	if !ok {
		return row{}, errors.New("crmapprovals: no actor bound to context")
	}
	owner, ownerP, underPolicy, err := bindForRedemption(ctx, tx, id)
	if err != nil {
		return row{}, err
	}
	a, err := get(ctx, tx, id)
	if err != nil {
		// An unknown approval id reads as an invalid token, not a 404:
		// the caller is asserting authority, not browsing.
		return row{}, fmt.Errorf("no such approval: %w", apperrors.ErrApprovalTokenInvalid)
	}
	if err := validateRedemption(a, redeemerFor(ctx, a, p), tool, diffHash, s.now()); err != nil {
		return row{}, err
	}

	if err := s.validateRedemptionTarget(ctx, tx, a); err != nil {
		return row{}, err
	}
	if underPolicy {
		if err := stillUnderPolicy(owner, tx, ownerP, a); err != nil {
			return row{}, err
		}
	}

	tag, err := tx.Exec(ctx,
		`UPDATE approval SET consumed_at = now() WHERE id = $1 AND consumed_at IS NULL`, id)
	if err != nil {
		return row{}, err
	}
	if tag.RowsAffected() != 1 {
		return row{}, &alreadyRedeemedError{}
	}
	if _, err := storekit.AuditWithEvidence(ctx, tx, "update", entityApproval, id.UUID,
		map[string]any{approvalKeyRedeemed: false},
		map[string]any{approvalKeyRedeemed: true},
		map[string]any{approvalKeyKind: a.Kind}); err != nil {
		return row{}, err
	}
	return a, nil
}

// alreadyRedeemedError is a redemption refused because another call spent the
// approval first. It answers as an invalid token, and recordEffectFailure tells
// it apart: the work belongs to the call that redeemed.
type alreadyRedeemedError struct{}

func (*alreadyRedeemedError) Error() string { return "approval already redeemed" }
func (*alreadyRedeemedError) Unwrap() error { return apperrors.ErrApprovalTokenInvalid }

// redemptionLapsed reports whether the window to redeem a decided approval has
// closed. Both a redemption and the offer to re-run an effect ask it.
func redemptionLapsed(a row, now time.Time) bool {
	return a.DecidedAt != nil && now.Sub(*a.DecidedAt) > redemptionTTL
}

func validateRedemption(a row, p principal.Principal, tool, diffHash string, now time.Time) error {
	switch {
	case a.Kind != tool:
		return fmt.Errorf("approval is for %s, not %s: %w", a.Kind, tool, apperrors.ErrApprovalTokenInvalid)
	case a.DiffHash != diffHash:
		return fmt.Errorf("call differs from the approved change: %w", apperrors.ErrApprovalTokenInvalid)
	case !p.PassportID.IsZero() && a.PassportID == nil:
		return fmt.Errorf("approval is not bound to a passport: %w", apperrors.ErrApprovalTokenInvalid)
	case !p.PassportID.IsZero() && !sameAgent(a, p):
		return fmt.Errorf("approval was staged by a different agent: %w", apperrors.ErrApprovalTokenInvalid)
	// Undecided is not a bad token, and the two must not share a sentinel. An
	// agent whose retry lands before the human clicks is told the token is
	// INVALID by any answer that wraps ErrApprovalTokenInvalid, and the only
	// recovery it can infer from that is to ask the question again — which
	// stages a second authority object for the same call, then a third. The
	// honest answer is the one the staging already gave: this call still
	// requires the approval, and the id to spend is the one it is holding.
	//
	// AFTER every check that does not depend on the decision — the tool, the
	// hash, the passport binding — because "retry this exact call" is only true
	// advice for a caller whose call IS the staged one AND whose credential could
	// spend it. Told to wait on any of those, a caller waits, retries, is refused
	// for a reason that was already true before the human clicked, and stages the
	// question again: the same wrong-advice loop, one branch over.
	case a.effectiveStatus(now) == statusPending:
		return fmt.Errorf(
			"approval %s has not been decided yet — do not stage another, wait for a human and retry this exact call with the same approval_id: %w",
			a.ID, apperrors.ErrRequiresApproval)
	case a.Status != approvalStatusApproved:
		return fmt.Errorf("approval is %s: %w", a.effectiveStatus(now), apperrors.ErrApprovalTokenInvalid)
	case a.ConsumedAt != nil:
		return &alreadyRedeemedError{}
	case redemptionLapsed(a, now):
		return fmt.Errorf("approval expired %s after decision: %w", redemptionTTL, apperrors.ErrApprovalTokenInvalid)
	default:
		return nil
	}
}

func (s *Service) validateRedemptionTarget(ctx context.Context, tx pgx.Tx, a row) error {
	if err := checkPin(ctx, tx, a.TargetType, a.TargetID, a.TargetVersion, "record"); err != nil {
		return err
	}
	// The SECOND row, where the proposal declared one. A tag merge names two
	// words and the human judged both, so both have to still be what they were
	// — the retired side has always been checked here, and the survivor being
	// exempt is what let a rename slip between the card and the merge.
	if err := checkPin(ctx, tx, a.CoTargetType, a.CoTargetID, a.CoTargetVersion, "second record"); err != nil {
		return err
	}
	return s.checkContextPin(ctx, tx, a)
}

// checkPin re-reads one pinned row and refuses if it has moved since the
// approval was staged. A pin that is not set short-circuits, which is every
// approval that rests on a single row.
func checkPin(
	ctx context.Context, tx pgx.Tx,
	entityType *string, id *ids.UUID, pinned *int64, record string,
) error {
	if pinned == nil || id == nil || entityType == nil {
		return nil
	}
	current, err := targetVersion(ctx, tx, *entityType, *id)
	if err != nil {
		return err
	}
	if current != *pinned {
		return &apperrors.VersionSkewError{Message: fmt.Sprintf(
			"The %s this approval names changed after it was approved (version %d, now %d), so nothing was changed. "+
				"Stage the change again for a fresh approval.", record, *pinned, current)}
	}
	return nil
}

// versionTables whitelists the tables a target_version re-check may read:
// every entity type a staging can target whose own table both carries a
// version column and BUMPS it on every write (storekit's guarded patch),
// under its own table name. A type outside this set (e.g. the partner
// extension, which audits on its company row) cannot be
// version-pinned — stagers must leave TargetVersion nil for it rather
// than mint a pin redemption could never verify.
//
// Membership is what makes the whole binding real for a type, in both
// directions: resolveTargetVersion reads the row's version into the staged
// approval, validateRedemptionTarget re-checks it at redemption, and the
// gate forwards it as the released call's own If-Match. A type missing
// here stages with a NULL pin, and every one of those three steps
// short-circuits silently — the human approves a row that anyone may then
// change before the authorized call lands.
var versionTables = map[string]bool{
	"stage":      true,
	tableContact: true, tableCompany: true, tableDeal: true, tableLead: true, objectActivity: true,
	targetOffer: true, targetProduct: true, tableList: true, targetTag: true, targetRelationship: true,
	tableProject: true, targetSavedView: true, targetOfferTemplate: true, targetWebhookSubscription: true,
	targetImportRun: true,
}

// contextTargetKinds are the staging kinds whose target_entity names what the
// proposal is ABOUT rather than the row its effect writes to. Their stagings
// carry no version pin, and the value is the reason why.
//
// The pin binds an approval to the exact content state of the row it
// authorizes an operation against — what stops a confirmed "send this offer"
// executing over an offer that changed underneath it. A proposal that CREATES
// something has no such row, and pinning it anyway binds the approval to a row
// that unrelated writes bump.
//
// This is keyed on the KIND rather than declared per service instance,
// because staging and deciding do not always run through the same instance:
// a declaration attached to the wiring was silently absent wherever a second
// service was constructed, which is the failure it exists to prevent.
// TestEveryContextTargetKindIsExplained holds each entry to its rationale.
var contextTargetKinds = map[string]string{
	"site_lead": "A lead read off a company's website is FILED under that company so the " +
		"inbox can group and filter it, but creating the lead reads none of the " +
		"company's own fields. Pinning it bound the approval to a row that unrelated " +
		"writes bump — and the same enrichment run that discovers the leads writes " +
		"the company's profile fields, so the pin went stale before any human saw " +
		"the lead and every accept failed for the row's lifetime.",
	kindDealFollowUp: "A reconciled follow-up is filed under the deal it is about, but the " +
		"effect CREATES an activity and reads none of the deal's own fields. Its stager " +
		"has always said it carries no pin, and stopped being right when the pin moved " +
		"server-side: an overnight proposal waits until someone works their morning " +
		"inbox, which is exactly the window a rep moves the stage, edits the amount or " +
		"corrects the close date in — and any one of those cancelled the follow-up they " +
		"had just approved.",
	approvalsubject.KindCounterparty: "The proposal is filed under the ACTIVITY that carried the " +
		"unrecognized sender, because that message is the evidence a human judges it on. " +
		"The effect creates a contact and a company and closes the capture " +
		"disposition; it never writes the activity. Pinning bound the answer to a row " +
		"that relinking, a participant correction or a subject fix bumps — every one of " +
		"which is ordinary inbox work on the very message the question is about.",
	approvalsubject.KindContactShare: "A share request is filed under the CONTACT it asks for, " +
		"because that is the record its owner decides about. The effect writes a record " +
		"grant and never the contact's own fields. Pinning bound the answer to a row that " +
		"every edit and every captured message bumps while the request waits in the inbox.",
	approvalsubject.KindEditAccess: "An edit access request is filed under the RECORD it asks for, because " +
		"that is the record its owner decides about. The effect writes a record grant and never the " +
		"record's own fields. The owner keeps working the record while the request waits, and every edit " +
		"would cancel it. The accept re-reads the owner and refuses when the owner it names has moved.",
	approvalsubject.KindMailShare: "A mail share request is filed under the holder's oldest message of the " +
		"CONVERSATION, so every colleague asking about it reaches one request. The effect writes the holder's " +
		"thread verdict and never the activity's own fields, and every captured reply bumps the activity " +
		"while the request waits for its holder.",
	approvalsubject.KindEmployerChange: "An employer change is filed under the CONTACT it is about. The effect " +
		"writes only the contact's employment edges, and every captured message bumps the contact while the " +
		"question waits. The effect refuses when the employment it would end is no longer current.",
	approvalsubject.KindTaskDueDate: "A due-date question is filed under the TASK it is about. The effect " +
		"writes only the task's due date, and the task's other fields change while the question waits.",
	kindCommitmentTask: "A promise read out of a conversation is filed under the ACTIVITY " +
		"it was said in — the message or the meeting — because those words are the evidence " +
		"a human judges it on. The effect CREATES a task activity and never writes the " +
		"source. Pinning would bind the answer to a row that relinking or a subject fix bumps " +
		"while the proposal waits in the inbox.",
	kindHeldDraft: "An automation-composed reply is filed under the ACTIVITY it answers, " +
		"because that message is the thread a human reads the draft against. The effect " +
		"CREATES a new outbound activity and never writes the anchor — the send only READS " +
		"it, for threading. Pinning bound the release to a row that relinking, a participant " +
		"correction or a subject fix bumps, which is ordinary inbox work on the very message " +
		"the draft is a reply to, and the draft sits there until somebody works their inbox. " +
		"A stale pin does not fail safely here: the human has already approved, the decision " +
		"is spent, and the redemption window is minutes — so the send is lost with no way to " +
		"re-release it. The anchor is still guarded, and more tightly than a version pin " +
		"guarded it: the send re-reads it under a row lock and refuses if it is no longer " +
		"live (activities.SendOrigin.lockAnchorLive).",
}

// unpinnedKinds are the staging kinds whose target IS the row their effect
// writes — so contextTargetKinds does not describe them — but for which the pin
// protects nothing, and therefore only ever cancels the approval when the row
// moves for an unrelated reason. The value is the reason why.
//
// Two waivers rather than one because they make different claims, and a reader
// has to be able to tell which is being made. contextTargetKinds says the target
// is context the proposal is merely ABOUT; this one says the target is the
// operand and the pin still binds nothing. Filing a kind under the wrong one
// leaves a label that reads true and is not, which is worse than the pin it
// removes. TestEveryUnpinnedKindIsExplained holds each entry to its rationale,
// and TestNoKindIsBothContextOnlyAndUnpinned holds the two maps apart.
var unpinnedKinds = map[string]string{
	approvalsubject.KindOwnershipTransfer: "A transfer is about WHO owns the record, never its fields, " +
		"and a record waits in the inbox for days while its owner keeps working it, so " +
		"every edit and every captured message would cancel the request. The accept re-reads " +
		"the owner under the record's row lock and refuses when the owner it names has moved.",
	kindDealProposalStage: "The question is \"this deal may move to the proposal stage\", and no edit to the deal " +
		"makes that false: the owner keeps working the deal while the question waits, and every edit or " +
		"captured message would cancel it. The accept re-reads under the deal's row lock that the deal is " +
		"still open, off legal hold, and that the target is still a later open stage (deals.ApplyProposalStageTx).",
	kindLinkedInMatch: "The proposal's claim is \"this imported connection is this contact\", and no " +
		"field edit on the contact can make that claim false — the founder decision is " +
		"explicitly that editing a contact must not cancel a LinkedIn match waiting to be " +
		"decided. The profile link it writes is an additive, idempotent contact_social insert. " +
		"The title and employer a human may tick are patches, and each is guarded on its own: " +
		"the card carries the title and the current primary employment it was staged against, " +
		"and the apply refuses a ticked box under the contact lock when that field has moved " +
		"(contacts.checkLinkedInMatchFields). A whole-contact pin would add nothing to that and " +
		"would cancel the match for an unrelated edit. Pinning also broke the second of two " +
		"matches onto one contact, because applying the first bumps that contact's version.",
}

// TargetIsContextOnly reports whether this kind's target names context rather
// than the row the effect operates on.
func TargetIsContextOnly(kind string) bool {
	_, ok := contextTargetKinds[kind]
	return ok
}

// TargetVersionUnpinned reports whether this kind operates on its target but
// declines the version pin, per unpinnedKinds.
func TargetVersionUnpinned(kind string) bool {
	_, ok := unpinnedKinds[kind]
	return ok
}

// ContextTargetKinds reports the declared kinds and their rationales, so a
// fitness test can hold each one to an explanation.
func ContextTargetKinds() map[string]string {
	return copyRationales(contextTargetKinds)
}

// UnpinnedKinds reports the declared kinds and their rationales, for the same
// reason ContextTargetKinds does.
func UnpinnedKinds() map[string]string {
	return copyRationales(unpinnedKinds)
}

func copyRationales(declared map[string]string) map[string]string {
	out := make(map[string]string, len(declared))
	maps.Copy(out, declared)
	return out
}

// TargetVersionCheckable reports whether a staged approval against this
// entity type can carry a target_version pin that Redeem is able to
// re-verify (ADR-0036 §2).
func TargetVersionCheckable(entityType string) bool {
	return entityType == objectUserAdmin || versionTables[entityType]
}

func targetVersion(ctx context.Context, tx pgx.Tx, table string, id ids.UUID) (int64, error) {
	// The account editor uses the roster’s exact microsecond revision.
	if table == objectUserAdmin {
		var revision int64
		err := tx.QueryRow(ctx, `SELECT (extract(epoch FROM updated_at) * 1000000)::bigint FROM app_user WHERE id = @id AND archived_at IS NULL AND removed_at IS NULL`, pgx.StrictNamedArgs{"id": id}).Scan(&revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, apperrors.ErrNotFound
		}
		return revision, err
	}
	if !versionTables[table] {
		return 0, fmt.Errorf("crmapprovals: %q is not a versioned target", table)
	}
	var v int64
	err := tx.QueryRow(ctx, `SELECT version FROM `+table+` WHERE id = $1`, id).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, apperrors.ErrNotFound
	}
	return v, err
}
