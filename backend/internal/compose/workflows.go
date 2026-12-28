// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/quietreminders"
	"github.com/margince/margince/backend/internal/compose/webformlead"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/automation"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/customfields"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// NewWorkflowEngine shares the catalog executors with the worker.
func NewWorkflowEngine(db *database.DB) *automation.WorkflowEngine {
	return workflowEngineWithDrafter(db, nil)
}

// NewWorkflowEngineWithReplyDraft adds the routed reply lane to draft_email
// actions while preserving NewWorkflowEngine's deterministic default.
func NewWorkflowEngineWithReplyDraft(db *database.DB, brain completer, origin SendOrigin) *automation.WorkflowEngine {
	if brain == nil {
		return NewWorkflowEngine(db)
	}
	drafter := newReplyDrafter(db.Pool(), brain, nil, bookingLinkAt(db.Pool(), origin, nil, nil))
	return workflowEngineWithDrafter(db, drafter)
}

func workflowEngineWithDrafter(db *database.DB, drafter activities.EmailDrafter) *automation.WorkflowEngine {
	engine := automation.NewWorkflowEngine(db, IdentityService(db.Pool()))
	contactsStore := contacts.NewStore(db)
	claims := automation.NewEffectClaims(db)
	ex := automation.Executors{
		RecapDraftClaims: claims,
		MeetingRecaps:    activities.NewStore(db),
		Inquiries:        automation.NewInquiryService(db, newInquiryRouting(db)),
		Conversations:    newChatRouting(db),
		Provider:         NewProvider(db.Pool()),
		Approvals:        automationApprovalsAdapter{svc: NewApprovalsService(db)},
		// Drafts remain held until the approval send path checks delivery.
		Comms:     newCommsAdapter(db.Pool(), nil, drafter, SendPath{}),
		Notifier:  noticesNotifier{store: notices.NewStore(db)},
		Claims:    claims,
		Language:  installationLanguage(db.Pool()),
		Lists:     NewListRules(db.Pool()),
		Authority: IdentityService(db.Pool()),
	}
	engine.WithFiringFence(newInquiryFiringFence(db))
	engine.WithRulePauses(noticesNotifier{store: notices.NewStore(db)}, ex.Lists)
	for _, handler := range automation.StarterWorkflows(ex) {
		engine.RegisterWorkflow(handler)
	}
	engine.RegisterWorkflow(webformlead.RoutingWithArrival(db, contacts.LeadRoutingWorkflow(contactsStore), websiteAnnouncer(db)))
	engine.RegisterSystemWorkflow(webformlead.ClaimedWorkflow(db, websiteAnnouncer(db)))
	for _, handler := range contacts.LeadScoreWorkflows(contactsStore) {
		engine.RegisterSystemWorkflow(handler)
	}
	for _, handler := range contacts.LeadSLAWorkflows(contactsStore) {
		engine.RegisterSystemWorkflow(handler)
	}
	// The follow-up resolver closes tasks a meeting answers, which asks whether the host may write the task's record.
	activityStore := activities.NewStore(db).WithTieEnqueue(enqueueTaskComparison).WithSchedulingCalendar(newSchedulingCalendar(db.Pool(), nil))
	engine.RegisterSystemWorkflow(newLeadSLAEscalation(db, time.Now))
	for _, handler := range activities.FollowUpWorkflows(activityStore) {
		engine.RegisterSystemWorkflow(handler)
	}
	for _, handler := range activities.QuietReminderReopenWorkflows(activityStore) {
		engine.RegisterSystemWorkflow(handler)
	}
	for _, handler := range activities.OwnershipWorkflows(activityStore) {
		engine.RegisterSystemWorkflow(handler)
	}
	for _, handler := range activities.NotMineRearmWorkflows(activityStore) {
		engine.RegisterSystemWorkflow(handler)
	}
	return engine
}

// Automation requests use the approvals module's canonical staging service.
type automationApprovalsAdapter struct{ svc *approvals.Service }

func (a automationApprovalsAdapter) Stage(ctx context.Context, in automation.StageRequest) (ids.ApprovalID, error) {
	return a.svc.Stage(ctx, approvals.StageInput{
		Why:            approvals.Grounds{Sentence: in.Why},
		Kind:           in.Kind,
		ProposedChange: in.ProposedChange,
		DiffHash:       in.DiffHash,
		TargetType:     in.TargetType,
		TargetID:       in.TargetID,
		Summary:        in.Summary,
		SystemText:     in.SystemText,
		JoinPending:    in.JoinPending,
	})
}

func newAutomationHandlers(pool *pgxpool.Pool) automation.Handlers {
	db := InstallationDB(pool)
	return automation.NewHandlers(db).
		WithQuietPopulationScan(newQuietPopulationReader(db)).
		WithStageLookup(NewProviderFor(db)).
		WithInquiryRouting(newInquiryRouting(db)).
		WithChatConversations(newChatRouting(db)).
		WithFieldCatalog(customfields.NewService(pool, nil)).
		WithRecordNames(newAttentionNames(db)).
		WithRetryEngine(NewWorkflowEngine(db))
}

func newQuietPopulationReader(db *database.DB) quietreminders.Reader {
	return quietreminders.NewReader(quietScanStore(db), NewCollectionsStore(db.Pool()), deals.NewStore(db, DealsInstallation()))
}
