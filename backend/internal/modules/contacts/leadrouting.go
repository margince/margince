// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Lead routing (features/03 §3 AC-S5): a new lead is assigned an owner
// by the first matching rule, else round-robin across the configured
// pool — and a capacity cap is NEVER exceeded, not even by a rule hit.
// The whole decision runs inside one transaction under a per-workspace
// advisory lock, so concurrent workers rotate fairly (±1) and the cap
// check cannot race a sibling assignment. The decision reads and writes
// only the lead and the owning users — never the contact graph
// (segregation-in-scoring holds on the routing path).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/leadsource"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// candidateCompanyKey is the lead column holding the employer a lead names
// before any company record exists for it.
const candidateCompanyKey = "candidate_company_key"

// RoutingRule assigns leads whose field matches a literal value to one
// named owner — territory/segment/source routing in its V1 shape.
type RoutingRule struct {
	Field   string     `json:"field"` // one of RoutableLeadFields; an unknown name stops routing
	Equals  string     `json:"equals"`
	OwnerID ids.UserID `json:"owner_id"`
}

// RoutingConfig is the assign_lead_owner automation's params blob,
// decoded. The catalog's params_schema (automation module) is the
// editor-facing mirror of this shape; both name the same knobs.
type RoutingConfig struct {
	Owners      []ids.UserID  `json:"owners"`        // round-robin pool, in rotation order
	CapPerOwner int           `json:"cap_per_owner"` // max open leads per owner; 0 = uncapped
	Rules       []RoutingRule `json:"rules"`         // evaluated in order, before round-robin
}

// RoutableLeadFields is the closed set a routing rule may match on —
// lead-local columns only (segregation-in-scoring: routing never reads
// the contact graph). leadRoutingFacts.field must resolve exactly these
// keys, and the agents catalog mirrors this set for the editor schema.
//
// Two gates, because the halves fail differently: a name this list offers
// that `field` cannot resolve routes on the empty string and refuses
// nothing, while a set the catalog does not mirror 422s a field the engine
// supports. The mirror is TestRoutableLeadFieldVocabularyIsSingleSourced,
// in compose — the only place both modules are visible.
// Held by: TestEveryRoutableLeadFieldResolvesToItsOwnFact (backend/internal/modules/contacts/leadroutingvocab_test.go)
var RoutableLeadFields = []string{leadOriginColumn, leadCompanyColumn, candidateCompanyKey}

// Stale fields stop the whole configuration so a saved rule cannot silently
// give its leads to the round-robin pool.
func (c RoutingConfig) staleRuleFields() []string {
	var stale []string
	for _, rule := range c.Rules {
		if !slices.Contains(RoutableLeadFields, rule.Field) && !slices.Contains(stale, rule.Field) {
			stale = append(stale, rule.Field)
		}
	}
	return stale
}

// ParseRoutingConfig decodes automation params into a RoutingConfig.
// Params were validated against the catalog schema at write time; this
// decode still fails loudly on a malformed blob rather than routing on
// a half-read config.
func ParseRoutingConfig(params json.RawMessage) (RoutingConfig, error) {
	if len(params) == 0 {
		return RoutingConfig{}, nil
	}
	var cfg RoutingConfig
	if err := json.Unmarshal(params, &cfg); err != nil {
		return RoutingConfig{}, fmt.Errorf("crmcontacts: routing params: %w", err)
	}
	return cfg, nil
}

// Configured reports whether the instance can ever assign anyone.
func (c RoutingConfig) Configured() bool {
	return len(c.Owners) > 0 || len(c.Rules) > 0
}

// RoutingDecision is the audited outcome of one routing pass.
type RoutingDecision struct {
	Assigned bool
	OwnerID  ids.UserID
	Reason   string
}

// leadRoutingFacts is the lead-local slice a rule may look at.
type leadRoutingFacts struct {
	Origin              string
	CompanyName         string
	CandidateCompanyKey string
}

func (f leadRoutingFacts) field(name string) string {
	switch name {
	case leadOriginColumn:
		return f.Origin
	case leadCompanyColumn:
		return f.CompanyName
	case candidateCompanyKey:
		return f.CandidateCompanyKey
	}
	return ""
}

// chooseOwner is the pure routing decision: first matching rule wins if
// its owner is active and under cap; otherwise round-robin — the
// active, under-cap pool member with the fewest open leads, ties broken
// by pool order. Counting open leads (instead of a stored rotation
// pointer) is what makes the rotation self-correcting: a promoted or
// disqualified lead frees capacity, and the distribution stays within
// ±1 across eligible owners.
func chooseOwner(cfg RoutingConfig, lead leadRoutingFacts, openLoad map[ids.UserID]int, active map[ids.UserID]bool) (ids.UserID, string, bool) {
	if len(cfg.staleRuleFields()) > 0 {
		return ids.UserID{}, "stale_rules", false
	}
	underCap := func(id ids.UserID) bool {
		return cfg.CapPerOwner <= 0 || openLoad[id] < cfg.CapPerOwner
	}
	for i, rule := range cfg.Rules {
		if !slices.Contains(RoutableLeadFields, rule.Field) || !ruleMatches(rule, lead.field(rule.Field)) {
			continue
		}
		// The cap outranks the rule (AC-S5: caps are never exceeded): a
		// full or inactive rule owner falls through to later rules and
		// then the round-robin pool.
		if active[rule.OwnerID] && underCap(rule.OwnerID) {
			return rule.OwnerID, fmt.Sprintf("rule:%d:%s", i, rule.Field), true
		}
	}
	chosen, ok := RoundRobin(cfg.Owners, openLoad, func(id ids.UserID) bool { return active[id] && underCap(id) })
	if !ok {
		return ids.UserID{}, routeNoCapacity, false
	}
	return chosen, "round_robin", true
}

// routeNoCapacity is the routing reason when no pool member may take the lead.
const routeNoCapacity = "no_capacity"

// RoundRobin is the pool member who may take work and holds the least of it,
// ties broken by pool order. Counting held work, not a stored pointer, keeps
// the spread within one even after work is closed or moved.
func RoundRobin(pool []ids.UserID, held map[ids.UserID]int, mayTake func(ids.UserID) bool) (ids.UserID, bool) {
	var chosen ids.UserID
	for _, id := range pool {
		if !mayTake(id) {
			continue
		}
		if chosen.IsZero() || held[id] < held[chosen] {
			chosen = id
		}
	}
	return chosen, !chosen.IsZero()
}

// RouteLead runs one routing decision for an unowned lead and persists
// the assignment with audit + lead.updated in the same transaction. A
// lead that is gone, already owned, or terminal is left alone; an
// unroutable lead (everyone capped or inactive) stays unowned and the
// decision is still audit-logged — AC-S5 wants the decision on record,
// and no event fires because nothing on the lead changed.
func (s *Store) RouteLead(ctx context.Context, leadID ids.LeadID, cfg RoutingConfig) (RoutingDecision, error) {
	return s.RouteLeadAs(ctx, ctx, leadID, cfg)
}

// RouteLeadAs keeps the authorizer's write scope while the audit records the executor.
func (s *Store) RouteLeadAs(ctx, admit context.Context, leadID ids.LeadID, cfg RoutingConfig) (RoutingDecision, error) {
	if err := auth.Require(admit, "lead", principal.ActionUpdate); err != nil {
		return RoutingDecision{}, err
	}
	var decision RoutingDecision
	err := s.tx(ctx, func(tx pgx.Tx) error {
		// One routing decision at a time per workspace: the advisory lock
		// serializes rotation (fairness stays ±1 under concurrent workers)
		// and makes the cap count race-free — the count and the assignment
		// commit as one unit.
		if err := lockLeadRouting(ctx, tx); err != nil {
			return err
		}

		lock, err := storekit.LockRow(ctx, tx, "lead", leadID.UUID, storekit.LiveOnly)
		if errors.Is(err, apperrors.ErrNotFound) {
			decision = RoutingDecision{Reason: "lead_gone"} // archived or erased before routing ran
			return nil
		}
		if err != nil {
			return err
		}

		decision, err = planLeadRouting(ctx, admit, tx, leadID, cfg)
		if err != nil {
			return err
		}
		if !decision.Assigned {
			if decision.Reason != routeNoCapacity && decision.Reason != "stale_rules" {
				return nil
			}
			_, err := storekit.Audit(ctx, tx, "assign", "lead", leadID.UUID,
				map[string]any{"owner_id": nil},
				map[string]any{"owner_id": nil, "routed": false, "reason": decision.Reason})
			return err
		}
		chosen, reason := decision.OwnerID, decision.Reason

		p := storekit.NewPatch()
		p.Set("owner_id", nil, chosen)
		// Routing starts the §18 first-response clock.
		stampArrival(p, chosen, time.Now().UTC())
		if err := p.ApplyLocked(ctx, tx, lock); err != nil {
			return err
		}
		auditID, err := storekit.Audit(ctx, tx, "assign", "lead", leadID.UUID,
			map[string]any{"owner_id": nil},
			map[string]any{"owner_id": chosen, "routed": true, "reason": reason})
		if err != nil {
			return err
		}
		if err := storekit.EmitEvent(ctx, tx, auditID, leadID.UUID, crmcontracts.PublicEventLeadUpdated{
			ChangedFields: map[string]any{eventKeyDelta: map[string]any{"owner_id": chosen}},
		}); err != nil {
			return err
		}
		decision = RoutingDecision{Assigned: true, OwnerID: chosen, Reason: reason}
		return nil
	})
	return decision, err
}

// candidateOwners is the deduplicated union of the pool and every rule
// target — the set whose activity and load the decision needs.
func candidateOwners(cfg RoutingConfig) []ids.UserID {
	seen := map[ids.UserID]bool{}
	var out []ids.UserID
	add := func(id ids.UserID) {
		if !id.IsZero() && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range cfg.Owners {
		add(id)
	}
	for _, rule := range cfg.Rules {
		add(rule.OwnerID)
	}
	return out
}

// ownerCapacity answers, for each candidate, whether the user can take
// work (active, unarchived) and how many open leads they already hold —
// the cap counts open (new/contacted/engaged), live leads, however they were assigned.
// The eligibility half here says the same thing auth.EnsureAssignee says on
// the manual path — a live human seat that can do the work — and the two are
// deliberately kept in step: a pool that could route to a seat a manager is
// forbidden to assign to would let the machine place work no contact could
// have placed. The SCOPE half of EnsureAssignee has no meaning here, because
// routing runs as the system principal and the pool is the configuration's
// own list.
func ownerCapacity(ctx context.Context, tx pgx.Tx, candidates []ids.UserID) (active map[ids.UserID]bool, openLoad map[ids.UserID]int, err error) {
	active = map[ids.UserID]bool{}
	openLoad = map[ids.UserID]int{}
	if len(candidates) == 0 {
		return active, openLoad, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT u.id, count(l.id)
		  FROM app_user u
		  LEFT JOIN lead l ON l.owner_id = u.id
		       AND l.status IN ('new','contacted','engaged') AND l.archived_at IS NULL
		       AND l.colleague_test_at IS NULL
		 WHERE u.id = ANY($1) AND `+auth.AssigneeEligibleSQL("u")+`
		 GROUP BY u.id`, candidates)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.UserID
		var load int
		if err := rows.Scan(&id, &load); err != nil {
			return nil, nil, err
		}
		active[id] = true
		openLoad[id] = load
	}
	return active, openLoad, rows.Err()
}

// assignLeadOwnerName is the catalog key compose registers this handler
// under. Named "assign_lead_owner" — NOT "route_lead" — per AUTO-NOTE-2
// (§3.5): this handler ASSIGNS AN OWNER, a different act from "route a
// new lead to a task" (the automation module's own route_lead starter,
// handlers_event.go), which the spec's user-reachable vocabulary
// (AUTO-PARAM-5) reserves for the create_task reading of those words.
// Duplicated as a bare literal in automation's own catalog entry
// (automations_catalog.go) rather than imported: a module never
// imports a sibling (ADR-0054 §9), so the two sides of "same handler
// name, two modules" are kept in lockstep by CatalogEntry.Key's own
// invariant (equal the backing handler's Spec().Name), proven by a
// compose-level fitness test, not by a shared symbol.
const assignLeadOwnerName = "assign_lead_owner"

// LeadRoutingWorkflow returns the assign_lead_owner handler compose
// registers as a catalog automation (instance-gated, parameterized):
// the params carry the pool, caps, and rules; the transactional
// decision lives in the store so the count-and-assign is one atomic
// unit.
func LeadRoutingWorkflow(store *Store) workflow.Handler {
	return leadRouting{store: store}
}

type leadRouting struct {
	store *Store
}

func (leadRouting) Spec() workflow.Spec {
	return workflow.Spec{
		Name:    assignLeadOwnerName,
		Trigger: workflow.Trigger{EventType: "lead.created"},
		Tier:    mcp.TierAutoExecute,
		// Re-driving this costs nothing: RouteLead reads owner_id under the
		// lead's row lock and returns already_owned without writing once
		// anybody holds it, so a repeat cannot take a lead off the human who
		// claimed it in between.
		RedrivableWithoutDuplicating: true,
	}
}

// Match declines an unconfigured instance: with no pool and no rules
// there is no decision to make or record.
//
// It also declines a lead nobody asked us for — a name read off a public web
// page. Assigning one hands a rep a stranger who has never written to them, and
// the assignment is not only a label: it stamps routed_at, which starts the
// first-response clock and lands the lead in that rep's "owes a reply" lane.
//
// The same rule gates the follow-up task in the automation module. Both read it
// from the kernel rather than each spelling it, because they run on one event
// with no ordering between them: two copies would disagree about a source the
// day one of them learned a new one.
func (leadRouting) Match(_ context.Context, ev workflow.Event) (bool, error) {
	cfg, err := ParseRoutingConfig(ev.Params)
	if err != nil {
		return false, err
	}
	if !cfg.Configured() {
		return false, nil
	}
	if len(ev.Payload) == 0 {
		return true, nil
	}
	var payload crmcontracts.PublicEventLeadCreated
	if err := json.Unmarshal(ev.Payload, &payload); err != nil {
		return false, err
	}
	if payload.SourceSystem == nil {
		return true, nil
	}
	return !leadsource.IsPassiveDiscovery(*payload.SourceSystem), nil
}

// Plan declares the assignment; the concrete owner is chosen inside the
// Apply transaction, because a pick made outside it could exceed a cap
// by the time it lands.
func (leadRouting) Plan(_ context.Context, ev workflow.Event) (workflow.Effect, error) {
	return workflow.Effect{Actions: []workflow.Action{{
		Kind: workflow.ActionAssignOwner, Target: ev.Entity, Args: ev.Params,
	}}}, nil
}

func (w leadRouting) Apply(ctx context.Context, ev workflow.Event, eff workflow.Effect, _ *workflow.ApprovalToken) (workflow.RunResult, error) {
	cfg, err := ParseRoutingConfig(ev.Params)
	if err != nil {
		return workflow.RunResult{}, err
	}
	decision, err := w.store.RouteLead(ctx, ids.From[ids.LeadKind](ev.Entity.ID), cfg)
	if err != nil {
		return workflow.RunResult{}, err
	}
	if !decision.Assigned {
		// Not a failure and not a silent success: routing looked and placed
		// nobody, and WHY is the answer a manager needs when they find the
		// lead still sitting in the unassigned queue. An empty result recorded
		// a clean run and threw the reason away.
		//
		// The reasons are this package's own closed vocabulary, so none of
		// them can carry a database message to a reader.
		return workflow.RunResult{}, workflow.Declined(routingDeclineReason(decision.Reason))
	}
	return workflow.RunResult{Applied: eff.Actions}, nil
}

// IdempotencyKey is the LEAD, not the envelope: a redelivered
// lead.created must not re-route.
func (leadRouting) IdempotencyKey(ev workflow.Event) string {
	return assignLeadOwnerName + ":" + ev.Entity.ID.String()
}

// routingDeclineReason renders one of RouteLead's decision reasons as the
// sentence a reader meets on the run.
//
// A closed switch rather than the raw reason: the decisions are this package's
// vocabulary and a reader is not owed "no_capacity". An unrecognised reason
// falls through to the general sentence rather than being printed, so a reason
// added later cannot leak an internal spelling by being forgotten here.
func routingDeclineReason(reason string) string {
	switch reason {
	case "stale_rules":
		return "routing stopped: a saved rule uses an unsupported field. Replace source with origin where needed; assign this lead by hand, then new leads can route."
	case routeNoCapacity:
		return "no eligible owner had capacity for this lead"
	case "already_owned":
		return "somebody already owns this lead"
	case "terminal_status":
		return "this lead is no longer open"
	case "colleague_test":
		return "a colleague tested the website form with their own address, so this lead is not routed"
	case "lead_gone":
		return "this lead was archived before routing ran"
	default:
		return "routing placed no owner on this lead"
	}
}

func lockLeadRouting(ctx context.Context, tx pgx.Tx) error {
	installation, err := storekit.Workspace(ctx, tx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('lead_routing:' || $1::text, 0))`, installation)
	return err
}

// ruleMatches compares a rule's value with a lead fact, ignoring case. The
// company key is compared in its stored form, so a Unicode spelling and its
// punycode twin are one key.
func ruleMatches(rule RoutingRule, fact string) bool {
	if rule.Field == candidateCompanyKey {
		return strings.EqualFold(owndomain.KeyForm(rule.Equals), owndomain.KeyForm(fact))
	}
	return strings.EqualFold(rule.Equals, fact)
}
