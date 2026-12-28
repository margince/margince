// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The coldstart ACCEPT executor (features/07 §1): a human approval of a
// staged read-back now WRITES the accepted fields onto the company
// the source URL names — the follow-on effect that closes the
// stage→approve loop. Redeem-then-execute like every 🟡 executor: the
// single-use redemption is the exactly-once claim, so a replayed or
// re-driven decision applies nothing twice.

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/dealchange"
	"github.com/margince/margince/backend/internal/compose/duequestion"
	"github.com/margince/margince/backend/internal/compose/editaccess"
	"github.com/margince/margince/backend/internal/compose/employerchange"
	"github.com/margince/margince/backend/internal/compose/mailshare"
	"github.com/margince/margince/backend/internal/compose/proposalstage"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// approvalsHandlersWithEffects adds the HTTP volume releaser, error logger,
// and website-lead notice lane to the shared decision effects.
func approvalsHandlersWithEffects(
	pool *pgxpool.Pool, volume approvals.VolumeReleaser, log *slog.Logger, queues *storeQueues,
) (approvals.Handlers, *siteLeadNoticeLane) {
	notices := newSiteLeadNoticeLane()
	return approvals.NewHandlers(approvalsServiceTelling(pool, notices, queues).WithVolumeReleaser(volume).WithLogger(log)).WithSettings(StoredConfig(pool)).WithLocks(loadedLocks), notices
}

// NewApprovalsServiceWithEffects wires the decision effects used by automatic
// approval runs, which queue no follow-up work. Website-lead decisions need the
// HTTP notice lane instead.
func NewApprovalsServiceWithEffects(pool *pgxpool.Pool) *approvals.Service {
	return approvalsServiceTelling(pool, &siteLeadNoticeLane{}, nil)
}

// approvalsServiceTelling is NewApprovalsServiceWithEffects with the lane a website
// lead is told through and the queues its stores enqueue through. An empty lane
// refuses every site lead, which is right for the services that only stage.
func approvalsServiceTelling(pool *pgxpool.Pool, notices *siteLeadNoticeLane, queues *storeQueues) *approvals.Service {
	captureConfig := CaptureConfig{}
	if loaded := config.ProcessBound(); loaded != nil {
		captureConfig = CaptureConfigFromDeploy(loaded, slog.Default())
	}
	captureConfig.queues = queues
	svc := NewApprovalsService(InstallationDB(pool)).
		WithUndoableRelease(undoableAgentRelease(activities.FilingsStayUndoable))
	store := newCounterpartyStoreAt(pool, time.Now, queues)
	svc.WithEffect("coldstart", coldstartAcceptEffect(svc, store))
	svc.WithEffect(enrichProposalKind, scrapeAcceptEffect(svc, store))
	svc.WithEffect(deepReadProposalKind, deepReadAcceptEffect(svc, store))
	svc.WithEffect(siteLeadProposalKind,
		siteLeadAcceptEffect(svc, newCaptureSink(pool, captureConfig), pool, notices))
	svc.WithPrecheck(siteLeadProposalKind, siteLeadPrecheck(notices))
	svc.WithEffect(counterpartyProposalKind, counterpartyAcceptEffect(svc, store, newConnectorTagFiler(pool), capture.NewPendingStore(InstallationDB(pool)), newDomainTriageTrigger(pool, slog.Default(), captureConfig.SkipReservedDomainProposals)))
	svc.WithPrecheck(counterpartyProposalKind, counterpartyPrecheck(store))
	svc.WithEffect(companyNameProposalKind, companyNameAcceptEffect(svc, store))
	svc.WithEffect(captureCollisionKind, captureCollisionAcceptEffect(svc, store))
	svc.WithEffect(linkedInMatchKind, linkedInMatchAcceptEffect(svc, store))
	svc.WithPrecheck(linkedInMatchKind, linkedInMatchPrecheck(store))
	// Both halves, like the held message above. The card's subject already sits
	// in a state, which a card that only dismissed it would leave unheard.
	svc.WithDeclinedEffect(linkedInMatchKind, linkedInMatchDeclineEffect(store))
	svc.WithEffect(lifecycleProposalKind, lifecycleAcceptEffect(svc, store, time.Now))
	svc.WithEffect(vcardCreateKind, vcardCreateAcceptEffect(svc,
		newContactsStore(InstallationDB(pool)).WithShareRequests(contactShareRequests(pool))))
	svc.WithEffect(contactShareKind, contactShareAcceptEffect(svc, identityServiceFor(InstallationDB(pool))))
	editaccess.Register(svc, InstallationDB(pool), identityServiceFor(InstallationDB(pool)))
	mailshare.Register(svc, InstallationDB(pool), shareThreadWith(pool, queues))
	// Both halves: the colleague who asked is told how their request ended.
	transfers := newOwnershipTransfers(pool)
	svc.WithEffect(ownershipTransferKind, ownershipTransferAcceptEffect(svc, transfers))
	svc.WithPrecheck(ownershipTransferKind, transfers.transferPrecheck())
	svc.WithDeclinedEffect(ownershipTransferKind, declineTransferEffect())
	svc.WithPrecheck(vcardCreateKind, vcardCreatePrecheck(newContactsStore(InstallationDB(pool))))
	// A held message registers both halves, because its subject is already
	// waiting. Accept re-arms it and Reject abandons it; a dismissal alone would
	// report a decision the message never heard.
	if sendStore, timer, delivery, ok := heldSendActors(pool); ok {
		svc.WithEffect(heldScheduledSendKind, heldAcceptEffect(svc, sendStore, timer, consentGateFor(pool), delivery))
		svc.WithPrecheck(heldScheduledSendKind, heldAcceptPrecheck(sendStore, consentGateFor(pool), delivery))
		svc.WithDeclinedEffect(heldScheduledSendKind, heldDeclineEffect(sendStore))
	}
	// The provider is rebuilt as workflows.go builds the one an automation
	// writes through, so a released reassignment reaches the same record surface.
	svc.WithEffect(string(workflow.ActionAssignOwner), assignOwnerReleaseEffect(svc,
		NewProvider(pool), InstallationDB(pool)))
	svc.WithEffect(deals.CloseDateCorrectionKind, closeDateConfirmEffect(svc, deals.NewStore(InstallationDB(pool), DealsInstallation())))
	dealchange.Register(svc, deals.NewStore(InstallationDB(pool), DealsInstallation()))
	proposalstage.Register(svc, InstallationDB(pool), deals.NewStore(InstallationDB(pool), DealsInstallation()))
	svc.WithEffect(deals.FollowUpReconcileKind, followUpConfirmEffect(svc, activities.NewStore(InstallationDB(pool)), time.Now))
	svc.WithPrecheck(deals.FollowUpReconcileKind, followUpPrecheck(InstallationDB(pool), time.Now))
	commitmentTasks := activities.NewStore(InstallationDB(pool)).WithSourceAuthority(workPrincipalTx)
	duequestion.Register(svc, InstallationDB(pool), commitmentTasks, time.Now)
	employerchange.Register(svc, store)
	svc.WithEffect(CommitmentTaskKind, commitmentTaskEffect(svc, commitmentTasks, newContactsStore(InstallationDB(pool))))
	svc.WithPrecheck(CommitmentTaskKind, commitmentTaskPrecheck(InstallationDB(pool), commitmentTasks))
	svc.WithDeclinedEffect(CommitmentTaskKind, commitmentTaskDeclineEffect())
	svc.WithEffect(fxRateProposalKind, fxRateAcceptEffect(svc, deals.NewStore(InstallationDB(pool), DealsInstallation())))
	return svc
}

// expiringApprovalsService is the engine the clock's sweep runs on: every
// expiry effect a kind registers, and nothing else. Split from the deciding
// registration because the two services run in different processes — the
// sweep is a worker job — and a hook registered only on the deciding one
// would be absent exactly where the expiry happens.
func expiringApprovalsService(pool *pgxpool.Pool) *approvals.Service {
	return mailshare.RegisterExpiry(editaccess.RegisterExpiry(NewApprovalsService(InstallationDB(pool)).
		WithExpiredEffect(ownershipTransferKind, expireTransferEffect())))
}

// coldstartAcceptEffect builds the approvals.ApprovedEffect compose
// injects for kind "coldstart".
func coldstartAcceptEffect(svc *approvals.Service, store *contacts.Store) approvals.ApprovedEffect {
	return func(ctx context.Context, approvalID ids.ApprovalID, proposedChange json.RawMessage, diffHash string) error {
		sourceURL, fields, err := contacts.UnmarshalColdStartFields(proposedChange)
		if err != nil {
			return err
		}
		// The write executes as the coldstart agent acting for the human whose
		// approval released it, under that human's grants: captured_by =
		// agent:coldstart. This row carries the machine provenance the 360
		// renders as "read from your site". A company the decider may not
		// write refuses the apply, and the approval records the failure.
		// The single-use redemption IS the idempotency claim: whoever consumes
		// the approval executes; anyone else finds it consumed. Redeemed in the
		// write's OWN transaction, so a failed apply leaves the approval
		// unconsumed and retryable — spent first, a write that then fails loses
		// the change with no path back.
		//
		// Redeemed under the DECIDER's context and applied under the executor's:
		// the redemption asserts that human's authority, the write carries the
		// machine provenance.
		return redeemForApprover(ctx, svc, approvalID, "coldstart", diffHash, "agent:coldstart", func(execCtx context.Context, tx pgx.Tx) error {
			_, err := store.ApplyColdStartProfileTx(execCtx, tx, contacts.ApplyColdStartProfileInput{
				SourceURL: sourceURL,
				Fields:    fields,
			})
			return err
		})
	}
}
