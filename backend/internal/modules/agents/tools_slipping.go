// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

// The pipeline-risk intent tools (interfaces.md §2.2): a salesperson asks
// "what's slipping?" and gets a RANKED, evidence-carrying set of at-risk
// deals — never a row dump — and can batch-draft follow-ups over the same
// set without anything leaving the workspace. Both compose over injected
// seams: the module never reads deal rows itself, and every returned item
// carries the evidence that grounds it — a deal whose risk cannot be
// evidenced from its own fields is absent, not guessed.

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/idlebase"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/baselanguage"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// SlippingDeal is one candidate at-risk deal as the lister saw it: the
// raw flags plus the fields that evidence them. The TOOL decides what is
// presentable — a flag without its grounding field is dropped here.
type SlippingDeal struct {
	CloseDateProvisional *bool
	// WinProbability is the deal's effective probability, nil where unread.
	WinProbability *int
	DealID         ids.UUID
	Name           string
	AmountMinor    *int64
	Currency       *string
	// StageID and OwnerID ride the same row-scoped list read as the rest:
	// the attention card states value, stage and ownership without a
	// second read per deal, and nothing here widens what the list already
	// showed the caller. Nil where the row carries none (an overlay-mirror
	// deal has no native stage; a deal can be ownerless).
	StageID      *ids.UUID
	OwnerID      *ids.UUID
	Stalled      bool
	CloseOverdue bool
	// NoOpenNextStep says the deal carries no open, unarchived task of its
	// own. It is the sweep's third named signal, and the only one that is an
	// ABSENCE: what the deal list carries is what a deal has, so this is
	// answered by its own read (compose.dealsWithNoOpenNextStep, which states
	// what counts).
	NoOpenNextStep bool
	LastActivityAt *time.Time
	// SeatTouch is the newest exchange with one of the deal's seats, which the
	// quiet rule measures from when it is later than LastActivityAt.
	SeatTouch *time.Time
	// LastActivityDateOnly says the activity behind LastActivityAt names only
	// a date, so days since it count from that date.
	LastActivityDateOnly bool
	CreatedAt            time.Time
	ExpectedCloseDate    *time.Time
}

// SlippingLister serves the row-scoped candidate set: open deals idle longer
// than quietDays, plus open deals past their expected close date. Compose
// implements it over the deals module's list path so RBAC and row scope apply
// unchanged.
type SlippingLister func(ctx context.Context, quietDays int, owner *ids.UUID) ([]SlippingDeal, error)

// FollowUpDrafter drafts one follow-up for a slipping deal and persists
// it as a draft activity on the deal's timeline — a proposal, never a
// send. Compose implements it over the same deterministic draft voice
// draft_email uses and the same provider write path every tool rides.
//
// IT FILES ON THE TIMELINE, where draft_email keeps its draft in the
// composer's saved drafts, and the difference is the act.
//
// This tool drafts N for later triage on the deals they are about, and the
// `draft_activity_id` it answers is how a human finds them: nobody triages ten
// drafts out of a chat scrollback, and a batch belongs where the deals are.
//
// draft_email drafts ONE first message for ONE recipient, so it leaves it in the
// saved drafts of the human the agent acts for, off the timeline, which records
// only what happened. compose.commsAdapter's DraftCompanyEmail carries that
// half of the reasoning.
type FollowUpDrafter func(ctx context.Context, deal SlippingDeal) (draftActivityID ids.UUID, summary string, err error)

// RegisterSlippingTools wires the pipeline-risk intents. No lister, no
// tools — a surface that cannot ground does not pretend to; the drafting
// tool additionally needs somewhere for its drafts to land. stalledDays is
// the deals module's stalled threshold, the window both tools ask at unless
// a caller names another. A scheduled run asks at sweepQuietDays instead, the
// window its goal names and its preflight reads.
func RegisterSlippingTools(r *Registry, list SlippingLister, draft FollowUpDrafter, stalledDays, sweepQuietDays int) {
	if list == nil {
		return
	}
	r.Register(whatsSlippingThisWeek{list: list, stalledDays: stalledDays, sweepQuietDays: sweepQuietDays, language: r.BaseLanguage()})
	if draft != nil {
		r.Register(draftFollowUpsFor{list: list, draft: draft, stalledDays: stalledDays, language: r.BaseLanguage()})
	}
}

// --- whats_slipping_this_week (🟢 read) ---

// maxQuietDays bounds the idle window a caller may ask for: a deal quiet
// for more than a year is no longer slipping, it has gone.
const maxQuietDays = 365

type whatsSlippingThisWeek struct {
	list           SlippingLister
	stalledDays    int
	sweepQuietDays int
	language       baselanguage.Resolver
}

func (t whatsSlippingThisWeek) Spec() mcp.ToolSpec {
	return mcp.ToolSpec{
		Name: "whats_slipping_this_week", Title: "What is slipping this week", Version: toolVersionV1,
		ProductMadeAnswer: true,
		Description:       whatsSlippingCopy.render(),
		Instead:           whatsSlippingCopy.Instead,
		RequiredScope:     principal.ScopeRead, Tier: mcp.TierAutoExecute,
		Unlisted:  true,
		OpenAPIOp: "listSlippingDeals",
		InputSchema: schema(fmt.Sprintf(`{"type":"object","properties":{
			"owner_id":{"type":"string","format":"uuid","description":"Narrow to deals owned by this member; existing read scope still applies"},
			"quiet_days":{"type":"integer","minimum":1,"maximum":%d,"default":%d,"description":"Days without recorded activity after which a deal counts as gone quiet; omit it for the product-wide stalled threshold"},
			"limit":{"type":"integer","minimum":1,"maximum":50,"description":"Cap the ranked set; omit for the full evidenced set"}},
			"additionalProperties":false}`, maxQuietDays, t.stalledDays)),
		OutputSchema: schemaFor[WhatsSlippingResult](),
	}
}

func (t whatsSlippingThisWeek) Handle(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	var args struct {
		QuietDays int       `json:"quiet_days"`
		Owner     *ids.UUID `json:"owner_id"`
		Limit     int       `json:"limit"`
	}
	if err := decodeArgs(in, &args); err != nil {
		return nil, err
	}
	// Zero is "not supplied": the registry holds a supplied value to the
	// schema's minimum of 1 before the handler runs.
	quietDays := args.QuietDays
	if quietDays == 0 {
		quietDays = t.defaultQuietDays(ctx)
	}
	candidates, err := t.list(ctx, quietDays, args.Owner)
	if err != nil {
		return nil, err
	}
	ranked := rankSlipping(langcopy.For(string(t.language.Resolve(ctx))), candidates)
	if args.Limit > 0 && len(ranked) > args.Limit {
		ranked = ranked[:args.Limit]
	}
	// The ranked items carry names, amounts and evidence snippets read off deals
	// this call does not hand over, so the answer is tainted with their content.
	noteDerivedContent(ctx)
	items := make([]SlippingDealItem, 0, len(ranked))
	for i, it := range ranked {
		noteEvidence(ctx, datasource.EntityDeal, it.deal.DealID)
		items = append(items, it.wire(i+1))
	}
	return json.Marshal(WhatsSlippingResult{Deals: items})
}

// defaultQuietDays is the window an omitted quiet_days asks at. A scheduled
// run asks at the sweep's window, so the tool and the run's preflight read
// the same list.
func (t whatsSlippingThisWeek) defaultQuietDays(ctx context.Context) int {
	if _, scheduled := principal.AgentRunID(ctx); scheduled {
		return t.sweepQuietDays
	}
	return t.stalledDays
}

// --- draft_follow_ups_for (🟢 draft — proposes, never sends) ---

// maxFollowUpDrafts bounds how many deals ONE call may write to. This tool
// is the surface's only auto-execute bulk writer: the caller asks for one
// thing and N records change, each draft a persisted activity that bumps
// its deal's last_activity_at and so clears the stalled flag the segment
// is computed from. The ceiling is enforced server-side, not merely
// declared, so a lister that later returns a wider candidate set cannot
// widen the blast radius on its own.
const maxFollowUpDrafts = 25

type draftFollowUpsFor struct {
	list        SlippingLister
	draft       FollowUpDrafter
	stalledDays int
	language    baselanguage.Resolver
}

func (t draftFollowUpsFor) Spec() mcp.ToolSpec {
	return mcp.ToolSpec{
		Name: "draft_follow_ups_for", Title: "Draft follow-ups", Version: toolVersionV1,
		Description:   draftFollowUpsForCopy.render(),
		Instead:       draftFollowUpsForCopy.Instead,
		RequiredScope: principal.ScopeDraft, Tier: mcp.TierAutoExecute, Unlisted: true,
		OpenAPIOp: "draftDealFollowUps",
		InputSchema: schema(`{"type":"object","required":["segment"],"properties":{
			"segment":{"type":"string","enum":["slipping"],"description":"The deal set to draft follow-ups for; drafts land on each deal's timeline and are NEVER sent"},
			"limit":{"type":"integer","minimum":1,"maximum":25,"description":"How many of the top-ranked deals to draft for; omit it for 25, the server-side ceiling on records one call may write"}},
			"additionalProperties":false}`),
		OutputSchema: schemaFor[DraftFollowUpsResult](),
	}
}

func (t draftFollowUpsFor) Handle(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	var args struct {
		Segment string `json:"segment"`
		Limit   int    `json:"limit"`
	}
	if err := decodeArgs(in, &args); err != nil {
		return nil, err
	}
	if args.Segment != "slipping" {
		return nil, &BadArgsError{
			Cause:    fmt.Errorf("segment %q is not a known deal segment", args.Segment),
			Guidance: `the only segment this tool serves is "slipping"`,
		}
	}
	if args.Limit < 0 {
		return nil, &BadArgsError{
			Cause:    fmt.Errorf("limit %d is negative", args.Limit),
			Guidance: fmt.Sprintf("omit it, or ask for 1..%d", maxFollowUpDrafts),
		}
	}
	candidates, err := t.list(ctx, t.stalledDays, nil)
	if err != nil {
		return nil, err
	}
	// Draft only over the evidenced set: a deal that would not appear in
	// whats_slipping_this_week gets no follow-up either.
	ranked := rankSlipping(langcopy.For(string(t.language.Resolve(ctx))), candidates)
	if ceiling := followUpCap(args.Limit); len(ranked) > ceiling {
		ranked = ranked[:ceiling]
	}
	noteDerivedContent(ctx)
	drafts := make([]FollowUpDraft, 0, len(ranked))
	for _, it := range ranked {
		activityID, summary, err := t.draft(ctx, it.deal)
		if err != nil {
			return nil, err
		}
		noteEvidence(ctx, datasource.EntityDeal, it.deal.DealID)
		noteEvidence(ctx, datasource.EntityActivity, activityID)
		drafts = append(drafts, FollowUpDraft{
			DealID:          it.deal.DealID,
			DraftActivityID: activityID,
			Summary:         summary,
			Evidence:        it.evidence,
		})
	}
	return json.Marshal(DraftFollowUpsResult{Segment: args.Segment, Drafts: drafts})
}

// followUpCap resolves the write ceiling for one call: the caller may ask
// for fewer than maxFollowUpDrafts, never for more, and omitting the
// argument does not mean unbounded.
func followUpCap(limit int) int {
	if limit <= 0 || limit > maxFollowUpDrafts {
		return maxFollowUpDrafts
	}
	return limit
}

// --- the shared ranking + evidence gate ---

type slippingItem struct {
	deal      SlippingDeal
	idleSince *time.Time
	evidence  []SlippingEvidence
}

func (it slippingItem) wire(rank int) SlippingDealItem {
	return SlippingDealItem{
		Rank:        rank,
		DealID:      it.deal.DealID,
		Name:        it.deal.Name,
		AmountMinor: it.deal.AmountMinor,
		Currency:    it.deal.Currency,
		Evidence:    it.evidence,
	}
}

// rankSlipping applies the no-guess gate and the deterministic order.
// Evidence rule: a stalled claim must ground on the idle-since timestamp
// (last_activity_at, else created_at), an overdue claim on the close
// date; a candidate whose flags survive neither is dropped. Order: idle
// longest first, then amount descending, then id — stable and clock-free.
func rankSlipping(said langcopy.Spoken, candidates []SlippingDeal) []slippingItem {
	items := make([]slippingItem, 0, len(candidates))
	for _, d := range candidates {
		it := slippingItem{deal: d, idleSince: idleSince(d)}
		if d.Stalled && it.idleSince != nil {
			source := idleSource(d)
			it.evidence = append(it.evidence, SlippingEvidence{
				Source:  source,
				Snippet: fmt.Sprintf(said.Say(slippingWords.Idle), it.idleSince.UTC().Format("2006-01-02")),
			})
		}
		if d.CloseOverdue && d.ExpectedCloseDate != nil {
			it.evidence = append(it.evidence, SlippingEvidence{
				Source:  "deal.expected_close_date",
				Snippet: fmt.Sprintf(said.Say(slippingWords.Overdue), d.ExpectedCloseDate.UTC().Format("2006-01-02")),
			})
		}
		// The one claim grounded in an ABSENCE, so the source names the read
		// rather than a field: there is no column whose value evidences that
		// nothing is there. The no-guess gate below still applies — a deal
		// reaches the answer on this flag alone only because the flag IS the
		// finding, which the two above are not.
		if d.NoOpenNextStep {
			it.evidence = append(it.evidence, SlippingEvidence{
				Source:  "activity.task",
				Snippet: said.Say(slippingWords.NoNextStep),
			})
		}
		if len(it.evidence) == 0 {
			continue
		}
		items = append(items, it)
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		switch {
		case a.idleSince != nil && b.idleSince != nil && !a.idleSince.Equal(*b.idleSince):
			return a.idleSince.Before(*b.idleSince)
		case (a.idleSince != nil) != (b.idleSince != nil):
			return a.idleSince != nil
		}
		if av, bv := amountOrZero(a.deal), amountOrZero(b.deal); av != bv {
			return av > bv
		}
		return a.deal.DealID.String() < b.deal.DealID.String()
	})
	return items
}

// idleSince is the moment the stalled claim measures from, read
// through idlebase.Since so it is the instant the stalled rule itself
// measured from. A candidate the lister gave neither timestamp has no
// idle claim to make, and the tool drops the flag rather than dating
// it from zero.
func idleSince(d SlippingDeal) *time.Time {
	if d.LastActivityAt == nil && d.CreatedAt.IsZero() {
		return nil
	}
	since := idlebase.SinceTouched(d.CreatedAt, d.LastActivityAt, d.SeatTouch)
	return &since
}

// idleSource names the field the idle date comes from.
func idleSource(d SlippingDeal) string {
	switch {
	case d.SeatTouch != nil && !d.SeatTouch.Before(idlebase.Since(d.CreatedAt, d.LastActivityAt)):
		return "activity.stakeholder"
	case d.LastActivityAt == nil:
		return "deal.created_at"
	}
	return "deal.last_activity_at"
}

func amountOrZero(d SlippingDeal) int64 {
	if d.AmountMinor == nil {
		return 0
	}
	return *d.AmountMinor
}
