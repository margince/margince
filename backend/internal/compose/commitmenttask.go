// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The one writer of a commitment's task, and the effect that runs it when a
// human accepts a proposed one. The direct path and the accept path both end
// here, so a task written either way is the same row.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/carddoer"
	"github.com/margince/margince/backend/internal/compose/dueday"
	"github.com/margince/margince/backend/internal/compose/stillowed"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/approvalsubject"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// CommitmentTaskProposal is the staged payload of a commitment_task.
//
// The links are frozen at staging time: a rep confirms the proposal they were
// shown, and a relink between the two moments must not move the task.
type CommitmentTaskProposal struct {
	TaskType         *commonapi.TaskType `json:"task_type,omitempty"`
	ReconfirmSource  bool                `json:"reconfirm_source,omitempty"`
	SystemText       *systemtext.Message `json:"-"`
	ExistingTaskID   *ids.UUID           `json:"existing_task_id,omitempty"`
	SourceActivityID ids.UUID            `json:"source_activity_id"`
	Summary          string              `json:"summary"`
	// Party is who made the promise, as the source names them.
	Party string `json:"party"`
	// SeatID is the colleague the task is for: the promiser for a new task,
	// the task's holder for added recipients (approvalsubject.CommitmentAskedOf).
	SeatID *ids.UUID `json:"seat_id,omitempty"`
	// PromiserSeatID is who made the promise.
	PromiserSeatID *ids.UUID `json:"promiser_seat_id,omitempty"`
	// PromiserUnresolved marks a proposal staged before every request named its
	// promiser; nothing stages one now.
	PromiserUnresolved bool `json:"promiser_unresolved,omitempty"`
	// DueDate is a day, YYYY-MM-DD, or empty. Text rather than an instant, so a
	// reviewer edits a day and acceptance decides when that day ends.
	DueDate string `json:"due_date,omitempty"`
	// DueZone is the zone the day ends in; empty is the installation's.
	DueZone string `json:"due_zone,omitempty"`
	// OddDueDate is a stated day outside the due window, kept in DueDate so the
	// rep answers by keeping it, picking another or clearing it.
	OddDueDate string                         `json:"odd_due_date,omitempty"`
	Links      []activities.ActivityLinkInput `json:"links"`
	Quote      string                         `json:"quote"`
	Locator    string                         `json:"locator"`
	ClaimID    *ids.UUID                      `json:"claim_id,omitempty"`
	ClaimIDs   []ids.UUID                     `json:"claim_ids,omitempty"`
	Body       string                         `json:"body"`
	// PrivateTo is the one member the source mail answers to. The task is read
	// by them and its holder alone. Nil for a shared conversation.
	PrivateTo *ids.UUID `json:"private_to,omitempty"`
	// DoerID is the colleague the accepter hands the task to; empty keeps it
	// with the accepter (approvals.DoerField).
	DoerID string `json:"doer_id"`
	// Tentative marks a promise read below the firm floor; the card says so.
	Tentative bool `json:"tentative,omitempty"`
	// FollowUpOf is the customer's watched claim this task chases. It is not
	// the task's claim: deciding on the follow-up leaves the promise as it is.
	FollowUpOf *ids.UUID `json:"follow_up_of,omitempty"`
}

// commitmentTask is what the writer needs to know about one promise.
type commitmentTask struct {
	TaskType         *commonapi.TaskType
	SystemText       *systemtext.Message
	Extractor        string
	Locator          string
	Summary          string
	Body             string
	SourceActivityID ids.UUID
	Links            []activities.ActivityLinkInput
	DueDate          string
	DueZone          string
	// DueAt is a deadline already stated as an instant; DueDate is used when nil.
	DueAt *time.Time
	// DueConfirmed says a human kept DueDate when it was outside the window.
	DueConfirmed bool
	Assignee     ids.UUID
	ClaimID      *ids.UUID
	ClaimIDs     []ids.UUID
	PrivateTo    *ids.UUID
	// Origin is the taker's when a colleague or their agent took the promise over.
	Origin string
}

// writeCommitmentTask writes the task for a promise, keyed on its locator, and
// points its claim at it.
//
// A task already written under the locator — archived by a rep included — is
// handed back rather than written again (activities.replayedActivity).
func writeCommitmentTask(
	ctx context.Context, tx pgx.Tx, tasks *activities.Store, claims *contacts.Store, t commitmentTask,
) (ids.UUID, error) {
	// The reader's own pass files for the assignee; a human accepting a
	// proposal writes as themselves, so the audit row names nobody else. A
	// pass already acting for someone keeps them: a meeting reading files a
	// colleague's promise on behalf of the colleague whose meeting it read.
	execCtx := extractorContext(ctx, t.Extractor)
	if actor, ok := principal.Actor(ctx); ok && actor.Type == principal.PrincipalSystem && actor.OnBehalfOf.IsZero() {
		execCtx = onBehalfOf(execCtx, t.Assignee)
	}
	sourceSystem, sourceID := activities.CommitmentTaskSource, t.Locator
	assignee := ids.From[ids.UserKind](t.Assignee)
	sourceActivity := t.SourceActivityID
	// An unattended pass files everything but the project, which a human
	// approves; a human accepting a proposal files all of it.
	links, _ := activities.WithoutUnattendedProjectFilings(execCtx, t.Links)
	in := activities.LogActivityInput{
		TaskType:         t.TaskType,
		Kind:             string(commonapi.ActivityKindTask),
		Subject:          &t.Summary,
		SystemText:       t.SystemText,
		Body:             &t.Body,
		SourceSystem:     &sourceSystem,
		SourceID:         &sourceID,
		Source:           activities.CommitmentTaskSource,
		Links:            links,
		SourceActivityID: &sourceActivity,
		AssigneeID:       &assignee,
		Origin:           t.Origin,
		DueAt:            t.DueAt,
	}
	// The promiser's own task waits for them as a task made by hand would,
	// also before they first sign in.
	in.AdmitInvitedAssignee()
	in.ContinueFiling(sourceActivity)
	if t.DueConfirmed {
		in.AdmitConfirmedDue()
	}
	if t.PrivateTo != nil {
		in.VisibleOnlyTo(slices.Compact([]ids.UUID{t.Assignee, *t.PrivateTo})...)
	}
	if t.DueAt == nil && t.DueDate != "" {
		due, err := dueday.EndOf(ctx, tx, t.DueDate, t.DueZone)
		if err != nil {
			return ids.UUID{}, err
		}
		in.DueAt = &due
	}
	task, _, err := tasks.LogActivityTx(execCtx, tx, in)
	if err != nil {
		return ids.UUID{}, err
	}
	taskID := ids.UUID(task.Id)
	claimIDs := commitmentClaimIDs(t.ClaimID, t.ClaimIDs)
	for _, claimID := range claimIDs {
		if err := claims.SetClaimTaskTx(execCtx, tx, claimID, taskID); err != nil {
			return ids.UUID{}, err
		}
	}
	return taskID, nil
}

// commitmentTaskEffect executes an accepted commitment: redeem and write in ONE
// transaction, so the approval is spent if and only if the task exists.
//
// The task goes to the colleague the proposal is for, who is the only member
// who may accept it (commitmentTaskPrecheck). Accepting never makes the
// decider the owner of somebody else's promise.
func commitmentTaskEffect(
	svc *approvals.Service, tasks *activities.Store, claims *contacts.Store,
) approvals.ApprovedEffect {
	return func(ctx context.Context, approvalID ids.ApprovalID, proposedChange json.RawMessage, diffHash string) error {
		var proposal CommitmentTaskProposal
		if err := json.Unmarshal(proposedChange, &proposal); err != nil {
			return fmt.Errorf("compose: unmarshal commitment proposal: %w", err)
		}

		decider, err := commitmentDecider(ctx, proposedChange)
		if err != nil {
			return err
		}
		assignee, err := carddoer.ForPromise(proposal.DoerID, proposal.ExistingTaskID != nil, decider)
		if err != nil {
			return err
		}
		staged, err := svc.Get(ctx, approvalID)
		if err != nil {
			return err
		}
		proposal.SystemText = approvals.EffectSystemText(staged.SummaryParts)

		// The write runs as the deciding human, so each staged link meets the
		// visibility check a link they typed would. One they cannot see refuses
		// the whole acceptance, and the approval stays unspent.
		gone := ""
		err = svc.RedeemAndApply(ctx, approvalID, CommitmentTaskKind, diffHash, func(tx pgx.Tx) error {
			// Asked again here. A promise settled or dismissed since the
			// precheck redeems the card with nothing written. The decider is
			// told why.
			if open, err := commitmentStillOpenTx(ctx, tx, claims, proposal); err != nil || !open {
				if err == nil {
					gone = promiseClosedReason
				}
				return err
			}
			privateTo, err := privateWorkHeldNow(ctx, tx, proposal, assignee)
			if err != nil {
				return err
			}
			writer := ctx
			if heldByAnotherThanOwner(privateTo, assignee) {
				// Every record a private thread is filed under is its owner's, so
				// the holder could attach none of them. The links and claims are
				// the extractor's and cannot be edited, so the reader files them.
				writer = principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalSystem, ID: signalScanActor})
			}
			if proposal.ExistingTaskID != nil {
				return attachCommitmentRecipients(writer, tx, tasks, claims, proposal)
			}
			// The same question the precheck asked, so the two cannot disagree.
			links, err := tasks.FilingLinksTx(writer, tx, proposal.SourceActivityID, proposal.Links)
			if err != nil {
				return err
			}
			task := commitmentTask{
				TaskType: proposal.TaskType,
				Locator:  proposal.Locator,
				Summary:  proposal.Summary, Body: proposal.Body, SystemText: proposal.SystemText,
				SourceActivityID: proposal.SourceActivityID, Links: links,
				DueDate: proposal.DueDate, DueZone: proposal.DueZone, DueConfirmed: proposal.DueDate != "" && proposal.DueDate == proposal.OddDueDate,
				Assignee: assignee, ClaimID: proposal.ClaimID, ClaimIDs: proposal.ClaimIDs,
				PrivateTo: privateTo, Origin: activities.OriginAgent,
			}
			if heldByAnotherThanOwner(privateTo, assignee) {
				task.Extractor = signalScanActor
			}
			_, err = writeCommitmentTask(writer, tx, tasks, claims, task)
			return err
		})
		return obsoleteOr(gone, err)
	}
}

// commitmentTaskDeclineEffect withdraws the customer claims a turned-down
// proposal filed, in the rejection's own transaction. The claims are the
// extractor's, so the extractor withdraws them: a decider who may not write the
// customer's record can still say no.
func commitmentTaskDeclineEffect() approvals.DeclinedEffect {
	return func(ctx context.Context, tx pgx.Tx, _ ids.ApprovalID, proposedChange json.RawMessage) error {
		var proposal CommitmentTaskProposal
		if err := json.Unmarshal(proposedChange, &proposal); err != nil {
			return fmt.Errorf("compose: unmarshal commitment proposal: %w", err)
		}
		extractor := principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalSystem, ID: signalScanActor})
		return contacts.WithdrawClaimsTx(extractor, tx, commitmentClaimIDs(proposal.ClaimID, proposal.ClaimIDs))
	}
}

// privateWorkHeldNow is who the source mail is private to now, once it is
// known that the holder may still hold work from it. A sent copy turned back to
// received mail since staging refuses the acceptance. Read from the rows as
// they stand, never from the staged payload.
func privateWorkHeldNow(ctx context.Context, tx pgx.Tx, proposal CommitmentTaskProposal, holder ids.UUID) (*ids.UUID, error) {
	privateTo, err := sourcePrivateToNow(ctx, tx, proposal.SourceActivityID, proposal.PrivateTo)
	if err != nil {
		return nil, err
	}
	may, err := auth.SeatMayHoldPrivateWorkTx(ctx, tx, proposal.SourceActivityID, privateTo, holder)
	if err != nil {
		return nil, err
	}
	if !may {
		return nil, fmt.Errorf("a commitment read out of private mail is for a colleague who may open that mail: %w",
			apperrors.ErrPermissionDenied)
	}
	return privateTo, nil
}

// heldByAnotherThanOwner reports a task from private mail held by somebody
// other than the mailbox owner, such as the colleague who sent the message.
func heldByAnotherThanOwner(privateTo *ids.UUID, holder ids.UUID) bool {
	return privateTo != nil && *privateTo != holder
}

// sourcePrivateToNow is the member the proposal's source mail is private to as
// the extractor's rule reads it at acceptance. It fails closed: a source
// message gone or held, or a mail thread the rule no longer reads, refuses the
// acceptance rather than writing a task whose audience nobody can decide. A
// thread made private since staging narrows the task to its owner, and a
// narrowing set at staging is never widened.
func sourcePrivateToNow(ctx context.Context, tx pgx.Tx, source ids.UUID, staged *ids.UUID) (*ids.UUID, error) {
	var kind string
	var key *string
	var gone, captured bool
	err := tx.QueryRow(ctx, `
		SELECT kind, thread_key, archived_at IS NOT NULL OR restricted_at IS NOT NULL, captured_by LIKE 'connector:%'
		  FROM activity WHERE id = $1`, source).Scan(&kind, &key, &gone, &captured)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && gone) {
		return nil, fmt.Errorf("the conversation this commitment was read from is gone: %w",
			apperrors.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("compose: reading a commitment's source thread: %w", err)
	}
	if kind != string(commonapi.ActivityKindEmail) || key == nil {
		return staged, nil
	}
	reader, err := threadReaderNow(ctx, tx, *key)
	if err != nil {
		return nil, err
	}
	owner := reader.privateTo
	if !reader.offered || !reader.everyMessageOpen {
		return nil, unreadableSourceRefusal(ctx, tx, *key, captured)
	}
	if staged != nil || owner.IsZero() {
		return staged, nil
	}
	return &owner, nil
}

// commitmentDecider is the member deciding this proposal, when the proposal is
// for them. A proposal for somebody else, or for nobody, is refused as a
// conflict, and the card stays pending.
func commitmentDecider(ctx context.Context, proposal json.RawMessage) (ids.UUID, error) {
	decider, ok := principal.Actor(ctx)
	if !ok {
		return ids.Nil, errors.New("compose: commitment proposal decided without a deciding principal")
	}
	asked, named := approvalsubject.CommitmentAskedOf(proposal)
	if !named || asked != decider.UserID {
		return ids.Nil, fmt.Errorf("only the colleague who made this promise may accept it: %w",
			apperrors.ErrConflict)
	}
	return asked, nil
}

// commitmentTaskPrecheck refuses a proposal that is not the decider's. It also
// refuses one from private mail the decider may no longer hold work from, and
// one filed under a record the decider cannot see. It runs before the decision,
// so the card stays pending. The effect asks again as it writes.
func commitmentTaskPrecheck(db *database.DB, tasks *activities.Store) approvals.ReleasePrecheck {
	return func(ctx context.Context, staged, edited json.RawMessage) error {
		var proposal CommitmentTaskProposal
		if err := json.Unmarshal(staged, &proposal); err != nil {
			return fmt.Errorf("compose: unmarshal staged commitment proposal: %w", err)
		}
		decider, err := commitmentDecider(ctx, staged)
		if err != nil {
			return err
		}
		if err := refuseCommitmentEdit(staged, edited); err != nil {
			return err
		}
		if len(edited) > 0 {
			if err := json.Unmarshal(edited, &proposal); err != nil {
				return &approvals.InvalidEditError{Cause: err}
			}
		}
		holder, err := carddoer.ForPromise(proposal.DoerID, proposal.ExistingTaskID != nil, decider)
		if err != nil {
			return err
		}
		var privateTo *ids.UUID
		if err := db.Tx(ctx, func(tx pgx.Tx) error {
			if open, err := commitmentStillOpenTx(ctx, tx, contacts.NewStore(db), proposal); err != nil || !open {
				return obsoleteOr(promiseClosedReason, err)
			}
			if holder != decider {
				if err := carddoer.EnsureMayHold(ctx, tx, holder, proposal.Links, colleagueAuthority(db)); err != nil {
					return err
				}
			}
			var heldErr error
			privateTo, heldErr = privateWorkHeldNow(ctx, tx, proposal, holder)
			return heldErr
		}); err != nil {
			return err
		}
		if !heldByAnotherThanOwner(privateTo, holder) {
			if _, err := tasks.FilingLinks(ctx, proposal.SourceActivityID, proposal.Links); err != nil {
				return err
			}
		}
		return nil
	}
}

// refuseCommitmentEdit refuses an edit that reaches past the promise's
// wording and its day. Everything else is what the reviewer agreed to. The
// locator is the key that remembers the promise: edited, it would let a task
// escape that memory or block another.
func refuseCommitmentEdit(staged, edited json.RawMessage) error {
	if len(edited) == 0 {
		return nil
	}
	var before, after CommitmentTaskProposal
	if err := json.Unmarshal(staged, &before); err != nil {
		return fmt.Errorf("compose: unmarshal staged commitment proposal: %w", err)
	}
	if err := json.Unmarshal(edited, &after); err != nil {
		return &approvals.InvalidEditError{Cause: err}
	}
	if strings.TrimSpace(after.Summary) == "" {
		return &approvals.InvalidEditError{Cause: errors.New("a task needs a summary — say what was committed to")}
	}
	if _, err := time.Parse(time.DateOnly, after.DueDate); after.DueDate != "" && err != nil {
		return &approvals.InvalidEditError{Cause: fmt.Errorf(
			"the due date %q is not a date — write it as YYYY-MM-DD", after.DueDate)}
	}
	if before.ExistingTaskID == nil {
		after.Summary, after.DueDate = before.Summary, before.DueDate
	}
	if _, err := carddoer.ForPromise(after.DoerID, after.ExistingTaskID != nil, ids.Nil); err != nil {
		return err
	}
	after.DoerID = before.DoerID
	pinned, err := json.Marshal(after)
	if err != nil {
		return fmt.Errorf("compose: marshal edited commitment proposal: %w", err)
	}
	original, err := json.Marshal(before)
	if err != nil {
		return fmt.Errorf("compose: marshal staged commitment proposal: %w", err)
	}
	if string(pinned) != string(original) {
		return &approvals.InvalidEditError{Cause: errors.New("only the promise's wording, its due date and who does it may be edited")}
	}
	return nil
}

func commitmentClaimIDs(single *ids.UUID, plural []ids.UUID) []ids.UUID {
	named := slices.Clone(plural)
	if single != nil && !slices.Contains(named, *single) {
		named = append(named, *single)
	}
	return named
}

func attachCommitmentRecipients(ctx context.Context, tx pgx.Tx, tasks *activities.Store, claims *contacts.Store, proposal CommitmentTaskProposal) error {
	target, err := commitmentRecipientTarget(ctx, tx, tasks, proposal)
	if err != nil {
		return err
	}
	for _, claim := range commitmentClaimIDs(proposal.ClaimID, proposal.ClaimIDs) {
		if err := claims.SetClaimTaskTx(ctx, tx, claim, target); err != nil {
			return err
		}
	}
	return nil
}

func commitmentRecipientTarget(ctx context.Context, tx pgx.Tx, tasks *activities.Store, proposal CommitmentTaskProposal) (ids.UUID, error) {
	target, err := tasks.OpenCommitmentTaskTx(ctx, tx, proposal.Locator, proposal.PrivateTo)
	if err != nil {
		return ids.Nil, err
	}
	if proposal.ExistingTaskID == nil || target.ID.IsZero() || target.ID != *proposal.ExistingTaskID || derefSeat(target.Assignee) != derefSeat(proposal.SeatID) {
		return ids.Nil, apperrors.ErrVersionSkew
	}
	return target.ID, nil
}

// promiseClosedReason tells the decider why an accepted promise wrote nothing.
const promiseClosedReason = "This promise was settled or dismissed since the card was made, so there is nothing to accept."

// commitmentStillOpenTx is stillowed.PromiseTx for one staged proposal and
// the claim a follow-up chases.
func commitmentStillOpenTx(ctx context.Context, tx pgx.Tx, claims *contacts.Store, proposal CommitmentTaskProposal) (bool, error) {
	if proposal.ReconfirmSource {
		return false, nil
	}
	return stillowed.PromiseTx(ctx, tx, claims, commitmentClaimIDs(proposal.FollowUpOf, commitmentClaimIDs(proposal.ClaimID, proposal.ClaimIDs)),
		proposal.SourceActivityID, proposal.Locator)
}

// obsoleteOr is the answer for a card's work. It is the read error when there
// is one, else the reason the work is no longer owed. It is nil while it is.
func obsoleteOr(reason string, err error) error {
	if err != nil || reason == "" {
		return err
	}
	return &approvals.ObsoleteError{Reason: reason}
}
