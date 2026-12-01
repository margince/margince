// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// Contact tasks complete on a qualifying later email. System follow-ups also
// resolve when an activity closes their lead or quiet-account loop.

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// systemSource is the word older rows the system wrote kept in source. The
// channel trigger moves them to automation and leaves source_system as it was,
// because storekit.HumanOrImportedTaskSQL reads a task with none as current work.
const systemSource = "system"

// systemTaskSources binds the identities systemWorkSQL reads.
var systemTaskSources = provenance.SystemTaskSources()

// systemWorkSQL tests that the activity at alias is work the system opened
// under its own name. Every word the trigger maps to automation is read the
// same way, so a row answers alike before and after the correction task.
// pos binds systemTaskSources. Each caller pairs it with captured_by, which no
// client writes.
func systemWorkSQL(alias, pos string) string {
	return fmt.Sprintf("(%[1]s.source IN ('', '%[2]s', '%[3]s') AND (%[1]s.source_system IS NULL OR %[1]s.source_system = ANY(%[4]s)))",
		alias, systemSource, provenance.RecordSourceAutomation, pos)
}

// systemCapturedBy is captured_by as the workflow engine's runs stamp it:
// storekit.CapturedBy writes the authenticated principal's ID, and the
// engine binds the system principal with ID "system" (automation's
// HandleEvent). captured_by never comes from a request body, so it is the
// unforgeable half of the "the system wrote this row" predicate.
const systemCapturedBy = "system"

// systemCapturedByPattern is the LIKE pattern that matches every system
// principal, because captured_by carries the principal's ID and those IDs
// are NAMESPACED: the bus binds a bare "system", while every job binds its
// own "system:<job>" — "system:time-scan", "system:brief-overnight",
// "system:comms-send" and thirty-odd more.
//
// Comparing against the bare literal alone is what let a reminder task the
// TIME SCAN minted count as a genuine engagement: it carries
// captured_by "system:time-scan", the equality missed it, and the row the
// engine wrote reset the very clock the engine reads. A prefix match is a
// spelling test and would normally be refused here — it earns its place
// because the ':' namespace IS the convention every system actor is bound
// under, and because captured_by is server-stamped from the principal, so
// no caller can reach this pattern by writing one.
const systemCapturedByPattern = systemCapturedBy + ":%"

// NotSystemMinted is the SQL twin of principal.SystemMintedID, negated: a
// surface that attributes a task as a promise drops the product's own rows.
// Literal, so a statement planned once for every reader still reads it.
func NotSystemMinted(alias string) string {
	return "NOT " + SystemMintedExpr(alias)
}

// SystemMintedExpr is the same namespace test as a bare expression, for the
// places a statement cannot bind a parameter — an ORDER BY, or a CASE inside
// one.
//
// It is the positive form: true exactly where NotSystemMinted is false. Both
// read the two constants above, so the three spellings of this one namespace
// (here, the bound fragment, and principal.SystemMintedID in Go) move together
// or not at all.
//
// The values are formatted in as SQL literals rather than bound, which is safe
// for the same reason the pattern match itself is: both are compile-time
// constants of this package, never input, and captured_by is server-stamped
// from the authenticated principal.
func SystemMintedExpr(alias string) string {
	return fmt.Sprintf("(%[1]s.captured_by = '%[2]s' OR %[1]s.captured_by LIKE '%[3]s')",
		alias, systemCapturedBy, systemCapturedByPattern)
}

// FollowUpWorkflows returns the system handlers that complete open system
// follow-up tasks when the follow-up demonstrably happened: a real
// activity lands on the lead, or the lead leaves the open pool (promoted
// or disqualified — either way there is nothing left to follow up). The
// captured arm also closes the quiet-account reminders the activity answers
// on deals, contacts and companies (CompleteQuietRemindersReachedBy). The
// meeting arms (followupmeeting.go) close a task a meeting answers and reopen
// one it no longer answers. compose registers them via RegisterSystemWorkflow
// beside the lead-score recompute.
func FollowUpWorkflows(store *Store) []workflow.Handler {
	return append([]workflow.Handler{
		followUpAutoResolve{store: store, name: "follow_up_auto_resolve", trigger: activityCapturedTrigger, leadsFromLinks: true},
		followUpAutoResolve{store: store, name: "follow_up_auto_resolve_on_promoted", trigger: leadPromotedTrigger},
		followUpAutoResolve{store: store, name: "follow_up_auto_resolve_on_disqualified", trigger: leadDisqualifiedTrigger},
		followUpAutoResolve{store: store, name: "follow_up_auto_resolve_on_sent_proof", trigger: activityUpdatedTrigger, leadsFromLinks: true},
	}, meetingAnswersTaskWorkflows(store)...)
}

// The three triggers this file's Apply arms watch. Named together because
// they are read together (FollowUpWorkflows, Apply's leadPromotedTrigger
// check), and a third literal beside two names is the spelling that drifts.
const (
	activityCapturedTrigger = "activity.captured"
	activityUpdatedTrigger  = "activity.updated"
	// leadPromotedTrigger is the one trigger whose Apply also has to resolve
	// by CONTACT rather than by lead — see the comment on Apply for why.
	leadPromotedTrigger     = "lead.promoted"
	leadDisqualifiedTrigger = "lead.disqualified"
)

// followUpAutoResolve is one trigger's arm of the auto-resolve invariant.
// leadsFromLinks says the fired entity is an ACTIVITY whose linked leads
// are the ones to resolve; false means the fired entity IS the lead.
type followUpAutoResolve struct {
	store          *Store
	name           string
	trigger        string
	leadsFromLinks bool
}

func (w followUpAutoResolve) Spec() workflow.Spec {
	return workflow.Spec{
		Name:    w.name,
		Trigger: workflow.Trigger{EventType: w.trigger},
		Tier:    mcp.TierAutoExecute,
		// Completion is one-way and the query only sees open tasks: after a
		// first pass there is nothing left is_done=false to close.
		RedrivableWithoutDuplicating: true,
	}
}

// Match declines captured TASKS: the follow-up task the automation just
// minted arrives as its own activity.captured, and counting it as "the
// follow-up happened" would complete every reminder the moment it was
// created. A human capturing a task is a plan, not contact, and declines
// for the same reason. Every other captured kind (a call, an email, a
// meeting, a note) is the touch the reminder was waiting for. Apply skips the
// website form's own note on the lead. Lead triggers always match.
func (w followUpAutoResolve) Match(_ context.Context, ev workflow.Event) (bool, error) {
	if !w.leadsFromLinks {
		return true, nil
	}
	if w.trigger == activityUpdatedTrigger {
		var updated crmcontracts.PublicEventActivityUpdated
		if err := json.Unmarshal(ev.Payload, &updated); err != nil {
			return false, fmt.Errorf("activities: decoding sent proof: %w", err)
		}
		return updated.ChangedFields.OutboundAttested != nil && *updated.ChangedFields.OutboundAttested, nil
	}
	captured, err := decodeCaptured(ev.Payload)
	if err != nil {
		return false, err
	}
	return captured.Kind != string(crmcontracts.ActivityKindTask), nil
}

func decodeCaptured(payload []byte) (crmcontracts.PublicEventActivityCaptured, error) {
	var captured crmcontracts.PublicEventActivityCaptured
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &captured); err != nil {
			return captured, fmt.Errorf("activities: decoding the captured activity kind: %w", err)
		}
	}
	return captured, nil
}

// answersLead reports whether the fired activity is the team reaching the
// lead. The note a website form writes is the visitor's enquiry: the very
// thing the lead's follow-up task asks someone to answer.
func (w followUpAutoResolve) answersLead(ev workflow.Event) (bool, error) {
	if w.trigger != activityCapturedTrigger {
		return true, nil
	}
	captured, err := decodeCaptured(ev.Payload)
	if err != nil {
		return false, err
	}
	return captured.SourceSystem == nil || *captured.SourceSystem != provenance.WebFormSource, nil
}

func (w followUpAutoResolve) Plan(_ context.Context, ev workflow.Event) (workflow.Effect, error) {
	// The concrete task ids are Apply's query — the envelope does not
	// carry links, so Plan states the invariant (system follow-ups on
	// this entity's leads complete) the same way the lead-score
	// recompute's Plan does.
	args, err := json.Marshal(map[string]any{auditFieldIsDone: true})
	if err != nil {
		return workflow.Effect{}, fmt.Errorf("activities: encoding the auto-resolve effect: %w", err)
	}
	return workflow.Effect{Actions: []workflow.Action{{
		Kind: workflow.ActionUpdateRecord, Target: ev.Entity, Args: args,
	}}}, nil
}

func (w followUpAutoResolve) Apply(ctx context.Context, ev workflow.Event, eff workflow.Effect, _ *workflow.ApprovalToken) (workflow.RunResult, error) {
	leads := []ids.LeadID{ids.From[ids.LeadKind](ev.Entity.ID)}
	if w.leadsFromLinks {
		var err error
		leads, err = w.linkedLeads(ctx, ids.From[ids.ActivityKind](ev.Entity.ID))
		if err != nil {
			return workflow.RunResult{}, err
		}
	}
	completed := 0
	if w.leadsFromLinks {
		done, err := w.store.completeContactTasksAnsweredBy(ctx, ids.From[ids.ActivityKind](ev.Entity.ID))
		if err != nil {
			return workflow.RunResult{}, err
		}
		completed += done
		done, err = w.store.CompleteQuietRemindersReachedBy(ctx, ids.From[ids.ActivityKind](ev.Entity.ID))
		if err != nil {
			return workflow.RunResult{}, err
		}
		completed += done
	}
	complete := w.store.CompleteOpenSystemTasksForLead
	if w.leadsFromLinks {
		complete = w.store.CompleteFollowUpsTouchingLead
	}
	answers, err := w.answersLead(ev)
	if err != nil {
		return workflow.RunResult{}, err
	}
	if !answers {
		leads = nil
	}
	for _, leadID := range leads {
		done, err := complete(ctx, leadID)
		if err != nil {
			return workflow.RunResult{}, fmt.Errorf("resolving follow-ups on lead %s: %w", leadID, err)
		}
		completed += done
	}
	// A PROMOTED lead is a different shape from a disqualified one.
	// carryLeadActivities (contacts/promote.go) moves the follow-up task's
	// link from the lead onto the contact it became, inside the SAME
	// transaction that emits this event — so the lead-keyed completion above
	// never finds it once a lead has genuinely promoted; only the payload
	// still names where the task went.
	//
	// It names the CARRIED ACTIVITIES, which is what makes both outcomes
	// answerable by one rule. Completing "every open system task on the
	// contact" is exact for a freshly created contact and wrong for a merge:
	// the survivor can already carry its own open system-minted reminders —
	// no_activity_reminder and check_in_cadence anchor on a contact the same
	// way a lead's follow-up does — so that reading would tick off work this
	// promotion never touched, with an audit row claiming a follow-up
	// happened that did not. Completing the ids the promotion actually moved
	// is exact for both, because it is a fact about the promotion rather than
	// about the contact.
	//
	// The contact-keyed path stays for a payload written before the ids were
	// carried, and stays gated on "created" there for exactly the reason
	// above. A replayed old event is then no worse than it was.
	if w.trigger == leadPromotedTrigger {
		promoted, err := decodeLeadPromoted(ev.Payload)
		if err != nil {
			return workflow.RunResult{}, fmt.Errorf("decoding the promoted contact: %w", err)
		}
		done, err := w.completePromoted(ctx, promoted)
		if err != nil {
			return workflow.RunResult{}, err
		}
		completed += done
	}
	if completed == 0 {
		return workflow.RunResult{}, nil
	}
	return workflow.RunResult{Applied: eff.Actions}, nil
}

// completePromoted resolves the follow-ups one promotion carried.
//
// By the carried ids when the payload names them, and by the contact only when
// it does not — see the call site for why the second is gated on a freshly
// created contact and the first needs no gate at all.
func (w followUpAutoResolve) completePromoted(
	ctx context.Context, promoted promotedLead,
) (int, error) {
	if len(promoted.CarriedActivityIDs) > 0 {
		done, err := w.store.CompleteCarriedSystemTasks(ctx, promoted.CarriedActivityIDs)
		if err != nil {
			return 0, fmt.Errorf("resolving the follow-ups carried onto contact %s: %w",
				promoted.ContactID, err)
		}
		return done, nil
	}
	if promoted.DedupeOutcome != dedupeOutcomeCreated {
		return 0, nil
	}
	done, err := w.store.CompleteOpenSystemTasksForContact(ctx, promoted.ContactID)
	if err != nil {
		return 0, fmt.Errorf("resolving follow-ups on contact %s: %w", promoted.ContactID, err)
	}
	return done, nil
}

// dedupeOutcomeCreated is contacts.QualifyLead's own spelling
// (promote.go) for "a fresh contact, not a merge into a survivor" — the one
// outcome where completing every open system task on the contact cannot reach
// anything this promotion did not itself just carry there.
const dedupeOutcomeCreated = "created"

// promotedLead is what a lead.promoted payload says about where a lead's
// tasks went, and whether that contact existed before this promotion.
type promotedLead struct {
	ContactID     ids.ContactID
	DedupeOutcome string
	// CarriedActivityIDs are the activities this promotion moved from the lead
	// onto the contact. Empty on a payload written before the event carried
	// them, which is the one case the contact-keyed reading still serves.
	CarriedActivityIDs []ids.UUID
}

// decodeLeadPromoted reads a lead.promoted payload — the only place, once
// carryLeadActivities has run, that still says where its tasks went.
func decodeLeadPromoted(payload json.RawMessage) (promotedLead, error) {
	var body crmcontracts.PublicEventLeadPromoted
	if err := json.Unmarshal(payload, &body); err != nil {
		return promotedLead{}, fmt.Errorf("activities: decoding lead.promoted's payload: %w", err)
	}
	out := promotedLead{
		ContactID:     ids.From[ids.ContactKind](ids.UUID(body.PromotedContactId)),
		DedupeOutcome: body.DedupeOutcome,
	}
	if body.CarriedActivityIds != nil {
		for _, carried := range *body.CarriedActivityIds {
			out.CarriedActivityIDs = append(out.CarriedActivityIDs, ids.UUID(carried))
		}
	}
	return out, nil
}

func (w followUpAutoResolve) IdempotencyKey(ev workflow.Event) string {
	return w.name + ":" + ev.ID.String()
}

// linkedLeads answers which leads the captured activity touches — usually
// none, and then the firing is a cheap no-op. The lead-score recompute in
// contacts spells the same query over the same table; it is not shared
// because a module cannot import a sibling, and the table (activity_link)
// is this module's own — this side is the owner's copy.
func (w followUpAutoResolve) linkedLeads(ctx context.Context, activityID ids.ActivityID) ([]ids.LeadID, error) {
	var leads []ids.LeadID
	err := w.store.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT lead_id FROM activity_link WHERE activity_id = $1 AND lead_id IS NOT NULL`, activityID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id ids.LeadID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			leads = append(leads, id)
		}
		return rows.Err()
	})
	return leads, err
}
