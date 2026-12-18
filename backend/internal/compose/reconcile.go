// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Overnight follow-up reconciliation wiring. The deals module owns the nightly
// read pass. This file joins it to the activities store and to approvals.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/carddoer"
	"github.com/margince/margince/backend/internal/compose/stillowed"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/automation"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
)

// followUpStager fills the deals module's FollowUpStager seam. A task goes
// straight onto the deal owner's list; a drafted reply is staged for them,
// because approving it sends mail.
type followUpStager struct {
	svc   *approvals.Service
	tasks *activities.Store
	// draft composes the reply when the evidence is an email thread. Nil is a
	// real configuration rather than a missing one: a role with no send path
	// wired files the task for every candidate.
	draft followUpReplySeam
	// owner resolves the authority the DRAFT is read under. The reply carries a
	// counterparty's address and the message it answers, both of which end up
	// stored on the card — so they are read as the contact the card is for, never
	// under the sweep's own unbounded principal. Its handle is also the
	// transaction the owner is read and the follow-up filed in.
	owner dealOwnerAuthority
	// pool reads the installation's base language the drafted reply's card is
	// written in.
	pool *pgxpool.Pool
}

// HasPendingFollowUp reports a drafted reply still waiting on the deal, so a
// second email cannot stack a second one: approving both would send both. A
// task proposal staged before tasks were filed directly counts too, so its
// deal gets no second task beside it.
func (s followUpStager) HasPendingFollowUp(ctx context.Context, dealID ids.UUID) (bool, error) {
	for _, kind := range []string{deals.FollowUpReconcileKind, automation.HeldDraftKind} {
		pending, err := s.svc.HasPendingKind(ctx, kind, dealID)
		if err != nil {
			return false, err
		}
		if pending {
			return true, nil
		}
	}
	return false, nil
}

func (s followUpStager) StageFollowUp(ctx context.Context, dealID ids.UUID, proposal deals.FollowUpProposal) error {
	// An INBOUND email can be answered, so the rep gets the reply itself rather
	// than a task telling them to write one.
	//
	// Both halves of that condition matter. A call or a meeting has no thread
	// and no address, so a drafted reply to one would be a message to nobody.
	// And OUR OWN last email is not a message anybody is waiting on: the
	// address resolver deliberately answers the counterparty on an outbound
	// message too, so without the direction check the pass drafts a reply to
	// mail the rep sent — and approving it creates another outbound email,
	// which becomes the next night's latest evidence. The deal would then
	// propose a reply every night, forever.
	var draft *followUpDraft
	if s.draft != nil && answerableThread(proposal) {
		composed, ok, err := s.composeDraftedReply(ctx, dealID, proposal)
		if err != nil {
			return err
		}
		if ok {
			draft = &composed
		}
	}
	// The owner is read and the follow-up filed in one transaction, under a lock
	// a reassignment waits behind. So it cannot land with a seat the deal left.
	// The draft was composed before it: a drafting call must not hold the lock.
	return s.owner.db.Tx(ctx, func(tx pgx.Tx) error {
		owner, err := lockedDealOwner(ctx, tx, dealID)
		if err != nil {
			return err
		}
		// A draft composed for someone who no longer owns the deal is text in
		// their name. It is dropped and nothing is staged, so the deal stays
		// eligible and the next sweep drafts for the new owner.
		if draft != nil && draft.owner != owner {
			return nil
		}
		answered, err := followUpAlreadyAnswered(ctx, tx, s.svc, dealID, proposal)
		if err != nil || answered {
			return err
		}
		if draft != nil {
			filed, err := followUpAlreadyFiled(ctx, tx, proposal)
			if err != nil || filed {
				return err
			}
			return stageFollowUpDraft(onBehalfOf(ctx, owner), tx, s.svc, draft.head,
				dealID, proposal.EvidenceActivityID.UUID, proposal.EvidenceOccurredAt, draft.proposal)
		}
		// An unowned deal has nobody to follow it up, so nothing is filed.
		if owner.IsZero() {
			return nil
		}
		return writeOvernightFollowUp(ctx, tx, s.tasks, owner, proposal)
	})
}

// answerableThread reports whether the evidence is a message somebody is
// waiting for a reply to.
func answerableThread(proposal deals.FollowUpProposal) bool {
	return proposal.EvidenceKind == string(crmcontracts.ActivityKindEmail) &&
		proposal.EvidenceDirection == string(crmcontracts.ActivityDirectionInbound)
}

// followUpDraft is a drafted reply composed for one owner, waiting to be
// staged for them.
type followUpDraft struct {
	owner    ids.UUID
	head     draftedReplyHead
	proposal automation.HeldDraftProposal
}

// composeDraftedReply drafts the reply, and reports whether there is one. A
// thread with no answerable counterparty falls back to the task. The rep is
// still told about the deal; they get a task instead of a draft to send.
func (s followUpStager) composeDraftedReply(
	ctx context.Context, dealID ids.UUID, proposal deals.FollowUpProposal,
) (followUpDraft, bool, error) {
	// The draft is composed under the DEAL OWNER's authority, not the sweep's.
	//
	// ReplyAddress resolves the counterparty's email off the contact record,
	// behind an object grant AND a row scope that a system principal walks
	// straight past — auth.Require and auth.ScopeClauseFor both pass it
	// unconditionally. That address is then stored in proposed_change, where
	// the card's own decide grant (activity:create plus deal visibility) is
	// what governs reading it back, and contact:read is not in that set.
	//
	// The message the draft answers is NOT the same question: the reconciler
	// only ever picks evidence with audience = 'workspace', so its subject and
	// body are readable by every decider already. The address has no such
	// filter behind it, which is what makes this the field that needed the
	// owner's authority.
	//
	// A deal nobody owns, or one whose owner is no longer live, gets the TASK
	// instead of a draft. The rep is still told about the deal; there
	// is simply no authority under which a reply may be composed.
	ownerCtx, err := s.owner.contextFor(ctx, dealID)
	if err != nil {
		if errors.Is(err, errNoDealOwner) || errors.Is(err, apperrors.ErrNotFound) {
			return followUpDraft{}, false, nil
		}
		return followUpDraft{}, false, err
	}
	draft, answerable, err := draftFollowUpReply(ownerCtx, s.draft, proposal)
	if ownerMayNotRead(err) {
		// The owner may not read what a reply would have to quote. That is the
		// gate working rather than a fault: composing under their authority is
		// exactly what stops a card carrying a read they could not have made.
		// It is also SETTLED — a grant, not an outage — so retrying tomorrow
		// changes nothing, and the rep gets the task instead.
		//
		// draftFollowUpReply itself treats a denial as a failure, correctly: it
		// is handed an authority and cannot know whose. Only here is it known
		// to be the deal owner's, which is what makes a refusal ordinary.
		return followUpDraft{}, false, nil
	}
	if err != nil || !answerable {
		return followUpDraft{}, false, err
	}
	recipient, err := replyRecipientName(ownerCtx, s.draft, proposal.EvidenceActivityID.UUID)
	if err != nil {
		return followUpDraft{}, false, err
	}
	head := draftedReplyHeadline(approvalSummaryCopyOver(ctx, s.pool), recipient, draft.Subject)
	// Filed for exactly the contact whose authority wrote it. The caller stages
	// it only while that contact still owns the deal.
	owner, ok := principal.Actor(ownerCtx)
	if !ok || owner.UserID.IsZero() {
		return followUpDraft{}, false, nil
	}
	return followUpDraft{owner: owner.UserID, head: head, proposal: draft}, true, nil
}

// onBehalfOf stamps one member as the human a staging acts for, leaving the
// acting principal the sweep's own.
//
// Both halves are load-bearing, which is why this is one function rather than a
// line at each call site. The actor stays the sweep, so the row remains a server
// proposal with a NULL passport that the release executor may run, and its
// provenance stays honest — no rep asked for this card. on_behalf_of names who
// it is FOR, and that is what approvals narrows the decision to.
func onBehalfOf(sweepCtx context.Context, owner ids.UUID) context.Context {
	sweep, ok := principal.Actor(sweepCtx)
	if !ok {
		return sweepCtx
	}
	sweep.OnBehalfOf = owner
	return principal.WithActor(sweepCtx, sweep)
}

// NewFollowUpReconciler assembles the nightly follow-up reconciler for
// the worker process role.
func NewFollowUpReconciler(pool *pgxpool.Pool, log *slog.Logger) *deals.FollowUpReconciler {
	db := InstallationDB(pool)
	// The drafting seam is the same adapter the workflow executors compose
	// through, so an overnight reply and an automation's draft are one drafting
	// engine. The zero SendPath matches that surface: nothing here sends, the
	// held-draft release does, through the fully wired path it builds itself.
	// No system-of-record seam: this adapter is built for DraftEmail alone and
	// its empty SendPath reaches no send, so the guard that would need one is
	// unreachable from here. It refuses rather than passes if that ever changes.
	drafter := newCommsAdapter(pool, nil, nil, SendPath{})
	stager := followUpStager{
		svc:   NewApprovalsService(db),
		tasks: activities.NewStore(db),
		draft: drafter,
		owner: dealOwnerAuthority{db: db, users: identityServiceFor(db)},
		pool:  pool,
	}
	return deals.NewFollowUpReconciler(db, stager, log).WithBaseLanguage(installationLanguage(pool))
}

// followUpPrecheck refuses a DECISION whose payload the effect could not use.
//
// It exists because the two halves are not one transaction: the approval
// commits, then the effect runs, and a failed effect never un-decides it. So a
// payload the effect chokes on produces an approved row nothing can decide
// again and no surface can re-drive — the rep sees their yes recorded, no task
// appears, and nothing says why. Refusing BEFORE the decision leaves the row
// pending, which is the state a human can act on: fix the date, approve again.
//
// The due date is the reachable case rather than a theoretical one. The card
// lets a human edit the proposal, and this is the field the effect parses.
//
// It checks the payload about to be committed — the edit when there is one, the
// staged proposal otherwise — because those are different documents and only
// one of them is what the effect will read.
//
// The refusal is approvals' own InvalidEditError so it lands on 422 naming the
// field, the way the send precheck's refusals already do. An untyped error here
// reaches the generic mapper and reads as 500 internal, which tells the rep
// their approval broke the server rather than that the date needs fixing —
// leaving them nothing to act on and no reason to try again.
func followUpPrecheck(db *database.DB, now func() time.Time) approvals.ReleasePrecheck {
	return func(ctx context.Context, staged, edited json.RawMessage) error {
		payload := staged
		if len(edited) > 0 {
			payload = edited
		}
		proposal, err := deals.UnmarshalFollowUpProposal(payload)
		if err != nil {
			return &approvals.InvalidEditError{Cause: err}
		}
		if _, err := time.Parse(time.DateOnly, proposal.DueDate); err != nil {
			return &approvals.InvalidEditError{Cause: fmt.Errorf(
				"the due date %q is not a date — write it as YYYY-MM-DD", proposal.DueDate)}
		}
		doer, err := carddoer.Chosen(proposal.DoerID)
		if err != nil {
			return err
		}
		deal := []activities.ActivityLinkInput{{EntityType: entityDeal, EntityID: proposal.DealID.UUID}}
		return db.Tx(ctx, func(tx pgx.Tx) error {
			if gone, err := stillowed.FollowUpTx(ctx, tx, proposal.DealID.UUID, now().UTC()); err != nil || gone != "" {
				return obsoleteOr(gone, err)
			}
			if doer.IsZero() {
				return nil
			}
			return carddoer.EnsureMayHold(ctx, tx, doer, deal, colleagueAuthority(db))
		})
	}
}

// followUpDoer is who does an approved follow-up: the colleague the accepter
// chose, else the deal's owner as the effect writes. So a handover after the
// decision still reaches the new owner. A deal nobody owns falls back to the
// human who approved the card.
func followUpDoer(ctx context.Context, tx pgx.Tx, proposal deals.FollowUpProposal, decider ids.UUID) (*ids.UserID, error) {
	chosen, err := carddoer.Chosen(proposal.DoerID)
	if err != nil {
		return nil, err
	}
	if !chosen.IsZero() {
		return new(ids.From[ids.UserKind](chosen)), nil
	}
	owner, err := lockedDealOwner(ctx, tx, proposal.DealID.UUID)
	if err != nil {
		return nil, err
	}
	if owner.IsZero() {
		owner = decider
	}
	if owner.IsZero() {
		return nil, nil //nolint:nilnil // a nil assignee is how LogActivityInput files the task as unassigned
	}
	return new(ids.From[ids.UserKind](owner)), nil
}

// followUpConfirmEffect executes a follow-up proposal staged before the pass
// filed its tasks directly. It redeems, then creates, like every 🟡 executor.
// The task goes through the activities store, the RBAC-gated write a rep's own
// "add task" takes. The single-use redemption claims it once, and the write is
// idempotent on (source_system, source_id) keyed to the approval. So a
// re-driven decision creates nothing twice. It runs as the overnight agent
// acting for the deciding human, under that human's grants.
func followUpConfirmEffect(svc *approvals.Service, store *activities.Store, now func() time.Time) approvals.ApprovedEffect {
	return func(ctx context.Context, approvalID ids.ApprovalID, proposedChange json.RawMessage, diffHash string) error {
		proposal, err := deals.UnmarshalFollowUpProposal(proposedChange)
		if err != nil {
			return err
		}
		staged, err := svc.Get(ctx, approvalID)
		if err != nil {
			return err
		}
		metadata := approvals.EffectSystemText(staged.SummaryParts)

		task, err := followUpTaskInput(metadata, proposal, approvalID.String())
		if err != nil {
			return err
		}
		// The approver, also when somebody else re-drives a failed effect.
		approver, ok := approvals.ReleasedBy(ctx)
		if !ok {
			return errors.New("compose: follow-up effect without the member who approved it")
		}
		// Redemption and the write in ONE transaction. Consuming the approval
		// first and writing after leaves the two able to disagree: the approval
		// reads as redeemed while no task exists, and the audit row asserts a
		// redemption for a write that never landed. Here a failed write rolls
		// the redemption back with it, so redeemed and created stay the same
		// fact.
		//
		// The rollback also keeps a failed effect re-drivable: the approval is
		// still unconsumed, so deciding it again runs this effect again
		// (approvals.effectIsStillOwed).
		var gone string
		err = redeemForApprover(ctx, svc, approvalID, deals.FollowUpReconcileKind, diffHash, overnightAgent,
			func(execCtx context.Context, tx pgx.Tx) error {
				// Asked again here: a next step or a close landing between the
				// precheck and this write makes the follow-up unneeded. The
				// redemption commits with nothing written, and the decider is
				// told why.
				var err error
				if gone, err = stillowed.FollowUpTx(ctx, tx, proposal.DealID.UUID, now().UTC()); err != nil || gone != "" {
					return err
				}
				doer, err := followUpDoer(ctx, tx, proposal, approver)
				if err != nil {
					return err
				}
				task.AssigneeID = doer
				if proposal.DoerID == "" {
					return logTaskOrUnassignedTx(execCtx, tx, store, task)
				}
				// A chosen colleague is the accepter's word: refused, the
				// approval stays unspent rather than landing on nobody.
				_, _, err = store.LogActivityTx(execCtx, tx, task)
				return err
			})
		return obsoleteOr(gone, err)
	}
}

// overnightAgent writes a released follow-up proposal, acting for the decider,
// so the task reads as the agent's suggestion and not as something a rep typed.
const overnightAgent = provenance.OvernightAgent

// overnightSweep is the overnight pass itself, which acts for no one. The
// tasks it files directly carry it.
const overnightSweep = provenance.OvernightSweep

// writeOvernightFollowUp puts the follow-up task on the deal owner's list, when
// the owner still works here.
//
// The source is the deal and the interaction the task answers. A later pass over
// that interaction gets the first task back, even one the rep finished or
// deleted. So a task they cleared is not written again. A new interaction is a
// new source, and gets a new task.
func writeOvernightFollowUp(
	sweepCtx context.Context, tx pgx.Tx, tasks *activities.Store, owner ids.UUID, proposal deals.FollowUpProposal,
) error {
	var live bool
	if err := tx.QueryRow(sweepCtx, `SELECT EXISTS (SELECT 1 FROM app_user WHERE id = $1 AND `+
		workforce.LiveHumanSQL("")+`)`, owner).Scan(&live); err != nil || !live {
		return err
	}
	metadata := systemtext.ForWrite(sweepCtx, proposal.SystemText, proposal.Subject, proposal.Body)
	in, err := followUpTaskInput(metadata, proposal, followUpSourceID(proposal))
	if err != nil {
		return err
	}
	assignee := ids.From[ids.UserKind](owner)
	in.AssigneeID = &assignee
	return logTaskOrUnassignedTx(onBehalfOf(extractorContext(sweepCtx, overnightSweep), owner), tx, tasks, in)
}

// followUpAlreadyAnswered reports a proposal for this interaction that a rep
// approved or declined before tasks were filed directly. Their answer stands:
// a declined follow-up is not filed, and an approved one already has its task.
func followUpAlreadyAnswered(
	ctx context.Context, tx pgx.Tx, svc *approvals.Service, dealID ids.UUID, proposal deals.FollowUpProposal,
) (bool, error) {
	offers, err := svc.OffersForTx(ctx, tx, deals.FollowUpReconcileKind, dealID)
	if err != nil {
		return false, err
	}
	for _, offer := range offers {
		if !offer.Approved() && !offer.Rejected() {
			continue
		}
		var staged struct {
			EvidenceActivityID ids.ActivityID `json:"evidence_activity_id"`
		}
		if err := json.Unmarshal(offer.Change, &staged); err != nil {
			return false, fmt.Errorf("compose: read a staged follow-up: %w", err)
		}
		if staged.EvidenceActivityID == proposal.EvidenceActivityID {
			return true, nil
		}
	}
	return false, nil
}

// followUpAlreadyFiled reports a task an earlier pass filed for this
// interaction, done or deleted included. The rep already has it, so a reply
// address that resolves later does not add a drafted reply on top. A held
// (restricted) task counts as absent, as it does for every other reader.
func followUpAlreadyFiled(ctx context.Context, tx pgx.Tx, proposal deals.FollowUpProposal) (bool, error) {
	var filed bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM activity WHERE source_system = $1 AND source_id = $2 AND restricted_at IS NULL)`,
		provenance.OvernightReconcileSource, followUpSourceID(proposal)).Scan(&filed)
	return filed, err
}

// followUpSourceID names one follow-up by its deal and the interaction behind it.
func followUpSourceID(proposal deals.FollowUpProposal) string {
	return provenance.FollowUpSourceID(proposal.DealID.UUID, proposal.EvidenceActivityID.UUID)
}

// followUpTaskInput is the task the overnight pass files on a deal. The pass
// writes it itself, or a rep approves a proposal staged for it earlier.
func followUpTaskInput(
	metadata *systemtext.Message, proposal deals.FollowUpProposal, sourceID string,
) (activities.LogActivityInput, error) {
	due, err := time.Parse(time.DateOnly, proposal.DueDate)
	if err != nil {
		return activities.LogActivityInput{}, fmt.Errorf("compose: follow-up due date: %w", err)
	}
	subject, body := proposal.Subject, proposal.Body
	sourceSystem := provenance.OvernightReconcileSource
	var evidence *ids.UUID
	if !proposal.EvidenceActivityID.UUID.IsZero() {
		evidence = &proposal.EvidenceActivityID.UUID
	}
	return activities.LogActivityInput{
		Kind:         string(crmcontracts.ActivityKindTask),
		SystemText:   metadata,
		Subject:      &subject,
		Body:         &body,
		DueAt:        &due,
		SourceSystem: &sourceSystem,
		SourceID:     &sourceID,
		Source:       provenance.OvernightReconcileSource,
		// The mail the quiet deal followed, so the task can draft a reply in its thread.
		SourceActivityID: evidence,
		Links:            []activities.ActivityLinkInput{{EntityType: string(recordTypeDeal), EntityID: proposal.DealID.UUID}},
	}, nil
}
