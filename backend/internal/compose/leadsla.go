// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The lead first-response SLA's cross-module half (formulas §18.2). The
// contacts module owns the clock and the breach mark; the escalation writes a
// task, which is an activity — a table contacts may not write — so the edge is
// injected here: a system workflow on lead.sla_breached that logs the task
// through the activities store, and the scan pass that rides the clock-
// trigger job.
//
// The RC-5 `notify_and_task` default ships both halves: the task every rep
// already works from, and — now that the durable notice transport exists
// (noticesseam.go) — the notice on the escalation target's Worklist.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// leadSLATaskSource is the (source_system) under which the escalation task
// is logged; with the lead id and breach time as source_id it makes the
// write idempotent across redelivery of the same breach event.
const leadSLATaskSource = provenance.LeadSLATaskSource

// activityKindTask is the activity kind the escalation writes.
const activityKindTask = "task"

// noticeLegWrap names the notice half in the error it reports.
//
// A CONSTANT because the atomicity case reads it: that case breaks the notice
// leg on purpose and has to know the failure it saw was the one it caused, and
// a test carrying its own copy of this string would keep passing — on the task
// leg's failure, proving nothing — the day the wording here changed.
const noticeLegWrap = "recording the notice"

// leadSLAEscalation is the §18.2 escalation: on lead.sla_breached, one
// kind=task activity linked to the lead, due now, titled after the breach.
// It goes to the event's escalation target: the owner, or the intake seat when
// the owner has left.
type leadSLAEscalation struct {
	db         *database.DB
	activities *activities.Store
	notices    *notices.Store
	now        func() time.Time
}

// newLeadSLAEscalation builds it with every store it needs.
//
// A CONSTRUCTOR rather than a struct literal at each site, because the struct
// grew a dependency and only one of its two sites grew with it: the notify half
// landed wired in production and nil in the test, which panicked in Apply — a
// nil store is not a compile error and a partial literal reads exactly like a
// complete one. Taking the database rather than the stores means the next
// dependency reaches both callers without either being edited.
func newLeadSLAEscalation(db *database.DB, now func() time.Time) leadSLAEscalation {
	return leadSLAEscalation{
		db:         db,
		activities: activities.NewStore(db),
		notices:    notices.NewStore(db),
		now:        now,
	}
}

func (leadSLAEscalation) Spec() workflow.Spec {
	return workflow.Spec{
		Name:    "lead_sla_escalation",
		Trigger: workflow.Trigger{EventType: "lead.sla_breached"},
		Tier:    mcp.TierAutoExecute,
		// The task and the notice commit in one transaction under the breach's
		// natural key. A failed Apply leaves neither, and a replay adds both once.
		ReplaysAfterFailedApply: true,
	}
}

func (leadSLAEscalation) Match(context.Context, workflow.Event) (bool, error) { return true, nil }

func (leadSLAEscalation) Plan(_ context.Context, ev workflow.Event) (workflow.Effect, error) {
	return workflow.Effect{Actions: []workflow.Action{{
		Kind: workflow.ActionCreateTask, Target: ev.Entity,
	}}}, nil
}

func (w leadSLAEscalation) Apply(ctx context.Context, ev workflow.Event, eff workflow.Effect, _ *workflow.ApprovalToken) (workflow.RunResult, error) {
	var payload crmcontracts.PublicEventLeadSlaBreached
	if err := json.Unmarshal(ev.Payload, &payload); err != nil {
		return workflow.RunResult{}, fmt.Errorf("decode lead.sla_breached: %w", err)
	}
	sourceSystem := leadSLATaskSource
	sourceID := ev.Entity.ID.String() + ":" + payload.Deadline.UTC().Format(time.RFC3339)
	due := w.now().UTC()
	in := activities.LogActivityInput{
		Kind:         activityKindTask,
		OccurredAt:   &due,
		DueAt:        &due,
		SourceSystem: &sourceSystem,
		SourceID:     &sourceID,
		Links:        []activities.ActivityLinkInput{{EntityType: entityLead, EntityID: ev.Entity.ID}},
		Source:       provenance.RecordSourceAutomation,
		// Work the product files about the lead, not a touch of it: a human
		// origin would make the breach read as the lead's latest activity.
		Origin: activities.OriginSystemRemediation,
	}
	if payload.EscalationTarget != nil {
		target := ids.From[ids.UserKind](ids.UUID(*payload.EscalationTarget))
		in.AssigneeID = &target
	}
	// ONE TRANSACTION, because the task and the notice are one escalation. The
	// engine claims its run BEFORE Apply, so nothing redelivers a half that
	// fails: a task committed beside a lost notice asks a rep to work a breach
	// with nothing on their Worklist saying why, and no later delivery supplies
	// the missing line. Either the breach is recorded whole or it is not
	// recorded, and a run that answers an error is a breach still unescalated
	// — visible as such, and re-drivable by an operator.
	//
	// A RE-DRIVE IS SAFE, which is the other half of why this shape works. Both
	// halves carry the breach's natural key — the task's
	// (source_system, source_id) and the notice's dedupe key are the same
	// string — so running Apply again over a breach already escalated rewrites
	// nothing and adds nothing, whether the second run comes from the
	// at-least-once bus or from an operator re-driving a failed one.
	//
	// The outer wrap is for the transaction itself — a begin, an acquire or a
	// commit failing belongs to neither leg, and would otherwise reach the run
	// ledger saying nothing about which automation produced it.
	if err := w.db.Tx(ctx, func(tx pgx.Tx) error {
		// The notice and the task are stored, so they speak the
		// installation's language rather than the language of whoever's
		// breach tripped the rule.
		language := identity.BaseLanguageForRecord(ctx, tx)
		words := mailcopy.For(string(language))
		subject := words.NoticeSLASubject
		in.Subject = &subject
		in.SystemText = &systemtext.Message{Subject: systemtext.Sentence("notice.NoticeSLASubject")}
		noticeText, noticeSubject, err := leadSLANoticeHead(payload, subject, language)
		if err != nil {
			return err
		}
		noticeText.Body = systemtext.Sentence("notice.NoticeSLABody")
		if err := in.SayWhy(contacts.BreachReason(payload), language); err != nil {
			return err
		}
		seat, addressed, err := deliverableSeat(ctx, tx, in.AssigneeID)
		if err != nil {
			return err
		}
		task := in
		task.AssigneeID = nil
		if addressed {
			task.AssigneeID = &seat
		}
		if _, _, err := w.activities.LogActivityTx(ctx, tx, task); err != nil {
			return fmt.Errorf("logging the task: %w", err)
		}
		// A breach with no seat to address still writes its task; there is
		// nobody to address the notice to, and inventing one would misdeliver it.
		if !addressed {
			return nil
		}
		if _, err := w.notices.CreateTx(ctx, tx, notices.NewNotice{
			SystemText: noticeText,
			Recipient:  seat,
			Kind:       noticeKindLeadSLA,
			Subject:    noticeSubject,
			Body:       words.NoticeSLABody,
			DedupeKey:  leadSLATaskSource + ":" + sourceID,
			Target:     notices.Target{Type: entityLead, ID: ev.Entity.ID},
		}); err != nil {
			return fmt.Errorf(noticeLegWrap+": %w", err)
		}
		return nil
	}); err != nil {
		return workflow.RunResult{}, fmt.Errorf("lead sla escalation: %w", err)
	}
	return workflow.RunResult{Applied: eff.Actions}, nil
}

// leadSLANoticeHead names the waiting lead first when the breach carries its name.
func leadSLANoticeHead(breach crmcontracts.PublicEventLeadSlaBreached, general string, language textlang.Lang) (*systemtext.Message, string, error) {
	if breach.LeadName == nil || *breach.LeadName == "" {
		return &systemtext.Message{Subject: systemtext.Sentence("notice.NoticeSLASubject")}, general, nil
	}
	named := systemtext.Sentence("notice.lead_sla.subject", systemtext.Text(*breach.LeadName))
	subject, err := named.Render(language)
	return &systemtext.Message{Subject: named}, subject, err
}

// deliverableSeat is the seat the task and notice go to: the event's target
// while it is an active colleague, else the intake seat, else nobody.
//
// The target was chosen when the scan ran, and the run is delivered later, so
// the seat may have changed in between. A refused task write aborts the
// transaction and loses the breach, so the scan's own rule is asked again.
func deliverableSeat(ctx context.Context, tx pgx.Tx, named *ids.UserID) (ids.UserID, bool, error) {
	if named == nil {
		return ids.UserID{}, false, nil
	}
	answers, err := contacts.SeatAnswersBreach(ctx, tx, named.UUID)
	if err != nil || answers {
		return *named, err == nil, err
	}
	intake, configured, err := contacts.IntakeSeat(ctx, tx)
	if err != nil || !configured {
		return ids.UserID{}, false, err
	}
	return ids.From[ids.UserKind](intake), true, nil
}

func (leadSLAEscalation) IdempotencyKey(ev workflow.Event) string {
	return "lead_sla_escalation:" + ev.ID.String()
}

// scanLeadSLA is the per-workspace breach pass the clock-trigger job runs
// after the automation scan: it marks every newly breached lead and emits
// lead.sla_breached for each, which the escalation above consumes.
func scanLeadSLA(ctx context.Context, db *database.DB, now func() time.Time, log *slog.Logger) error {
	wsCtx := principal.SystemActing(ctx, "system:lead-sla-scan")
	breaches, err := contacts.NewStore(db).ScanLeadSLA(wsCtx, now().UTC())
	if err != nil {
		return fmt.Errorf("lead sla scan: %w", err)
	}
	if len(breaches) > 0 {
		log.InfoContext(wsCtx, "lead sla scan: breaches escalated", "count", len(breaches))
	}
	return nil
}

// closeColleagueTests is the pass that closes a colleague's test
// of the website form once it is a week old. It runs with the lead SLA scan
// because both sweep the open leads of a workspace on the same clock.
func closeColleagueTests(ctx context.Context, db *database.DB, now func() time.Time, log *slog.Logger) error {
	wsCtx := principal.SystemActing(ctx, "system:colleague-test-close")
	closed, err := contacts.NewStore(db).CloseColleagueTests(wsCtx, now().UTC())
	if closed > 0 {
		log.InfoContext(wsCtx, "colleague tests: closed", "count", closed)
	}
	if err != nil {
		return fmt.Errorf("colleague test close: %w", err)
	}
	return nil
}
