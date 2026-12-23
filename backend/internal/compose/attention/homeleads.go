// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The Leads section of GET /home/deals. The lead source answers the open leads
// the reader owns. It also answers the unassigned leads whose first reply is overdue. This
// file sorts them into rows in the order Home shows them. It folds the leads
// that owe nothing today into one line.

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// HomeLeadSource reads the leads Home lists for the reader.
type HomeLeadSource interface {
	HomeLeads(ctx context.Context, page *contacts.LeadCardWindow) ([]contacts.HomeLead, error)
}

var errHomeLeadsUnbound = errors.New("attention: the lead source of Home is not bound")

// readHomeLeads asks the lead source, as a lane the page can lose.
func (s *Service) readHomeLeads(ctx context.Context, page *contacts.LeadCardWindow) ([]contacts.HomeLead, error) {
	if s.homeLeads == nil {
		return nil, errHomeLeadsUnbound
	}
	defer timeStage(ctx, "home_lead_rows")()
	var leads []contacts.HomeLead
	err := s.degradable(ctx, "home_leads", laneBudget, func(ctx context.Context) error {
		var err error
		leads, err = s.homeLeads.HomeLeads(ctx, page)
		return err
	})
	return withoutShownContacts(leads, page.ShownContacts), err
}

// withoutShownContacts leaves out the leads whose address belongs to a contact
// one of the deal rows shows. Such a lead appears under that deal only.
func withoutShownContacts(leads []contacts.HomeLead, shown []ids.UUID) []contacts.HomeLead {
	if len(shown) == 0 {
		return leads
	}
	kept := leads[:0]
	for _, lead := range leads {
		if !slices.ContainsFunc(lead.ContactIDs, func(id ids.UUID) bool { return slices.Contains(shown, id) }) {
			kept = append(kept, lead)
		}
	}
	return kept
}

// WithHomeLeads binds the reader of Home's lead rows. Unbound, that section answers failed.
func (s *Service) WithHomeLeads(src HomeLeadSource) *Service {
	s.homeLeads = src
	return s
}

// homeLeadDay is the reader's day the lead rows are judged against.
type homeLeadDay struct {
	represented map[string]bool
	asOf        time.Time
	loc         *time.Location
	brief       *time.Time
	review      *crmcontracts.HomeReview
}

// LeadOrder shares the Home and Worklist order with the personal list,
// including quiet leads beyond the display limit.
func LeadOrder(leads []contacts.HomeLead, now time.Time, review *crmcontracts.HomeReview) []ids.UUID {
	section, folded := rankLeads(leads, homeLeadDay{asOf: now, loc: now.Location(), review: review})
	order := make([]ids.UUID, 0, len(leads))
	for _, row := range section.Rows {
		order = append(order, ids.UUID(row.Id))
	}
	if section.Waiting != nil {
		for _, row := range *section.Waiting {
			order = append(order, ids.UUID(row.Id))
		}
	}
	for _, entry := range folded {
		order = append(order, entry.lead.ID)
	}
	return order
}

func homeLeadSection(leads []contacts.HomeLead, day homeLeadDay) crmcontracts.HomeLeads {
	out, _ := rankLeads(leads, day)
	return out
}

func rankLeads(leads []contacts.HomeLead, day homeLeadDay) (crmcontracts.HomeLeads, []homeLeadEntry) {
	var shown []homeLeadEntry
	dormant := 0
	decisions := leadDecisions(day.review)
	stale := make(map[string]bool)
	var folded []homeLeadEntry
	var waiting []contacts.HomeLead
	for i := range leads {
		lead := leads[i]
		if lead.AssessmentStatus == "dormant" && lead.NextTaskDueAt == nil && lead.NextTaskSubject == nil {
			dormant++
			continue
		}
		d, assessed := decisions[lead.ID.String()]
		if assessed && leadDecisionExpired(lead, day.review.AsOf) {
			stale[lead.ID.String()] = true
			d, assessed = crmcontracts.HomeDecision{}, false
		}
		if !lead.HasEmail || lead.OwnerID == nil || lead.LastInboundAt == nil || !contacts.LeadStatus(lead.Status).Open() {
			d.SuggestDeal = nil
		}
		state, due, fresh := reviewedLeadState(lead, day, d, assessed)
		if due {
			shown = append(shown, homeLeadEntry{lead: lead, state: state, decision: d, fresh: fresh})
			continue
		}
		if repliedToday(lead, day) {
			waiting = append(waiting, lead)
			continue
		}
		priority := quietLeadPriority(lead, d, day.asOf)
		folded = append(folded, homeLeadEntry{lead: lead, decision: d, preview: priority})
	}
	if len(stale) > 0 {
		dropDecisions(day.review, "lead:", stale)
	}

	slices.SortStableFunc(folded, compareFoldedLeads)
	return presentLeads(day, shown, folded, waiting, dormant), folded
}

func reviewedLeadState(lead contacts.HomeLead, day homeLeadDay, d crmcontracts.HomeDecision, assessed bool) (crmcontracts.HomeLeadRowState, bool, *time.Time) {
	state, due := homeLeadState(lead, day)
	if assessed && lead.NextTaskDueAt == nil {
		if reviewDefersLead(lead, d, day.review.Coverage) {
			due = false
		}
		// Waiting for a buyer still leaves the seller free to review a deal internally.
		if !due && (actionable(d) || d.SuggestDeal != nil && *d.SuggestDeal) {
			state, due = crmcontracts.HomeLeadRowStateAttemptDue, true
		}
	}
	fresh := freshInquiry(lead, day.asOf)
	if d.LeadIntent != nil && *d.LeadIntent == crmcontracts.LeadIntentSpam {
		fresh = nil
		state, due = taskState(lead, day)
	} else if fresh != nil && !due {
		state, due = crmcontracts.HomeLeadRowStateAnswered, true
	}
	return state, due, fresh
}

func presentLeads(day homeLeadDay, shown, folded []homeLeadEntry, waiting []contacts.HomeLead, dormant int) crmcontracts.HomeLeads {
	slices.SortFunc(shown, compareHomeLeads)
	out := crmcontracts.HomeLeads{
		Rows: make([]crmcontracts.HomeLeadRow, 0, len(shown)), Folded: homeLeadFold(folded, day.loc), Waiting: homeLeadWaiting(waiting),
	}
	if len(shown) == 0 {
		out.Prospects = reviewedProspects(folded, day.loc)
	}
	if dormant > 0 {
		out.DormantCount = &dormant
	}
	for rank, entry := range shown {
		out.Rows = append(out.Rows, homeLeadRow(entry, rank, day))
		if day.represented != nil && entry.state == crmcontracts.HomeLeadRowStateAttemptDue && entry.lead.NextTaskID != nil {
			day.represented[entry.lead.NextTaskID.String()] = true
		}
	}
	// A review cannot displace a newer inquiry with an old recommendation.
	firstOlder := 0
	for firstOlder < len(shown) && shown[firstOlder].fresh != nil {
		firstOlder++
	}
	orderReviewedLeads(out.Rows[firstOlder:], day.review)
	for i := range out.Rows {
		out.Rows[i].Rank = i
	}
	return out
}

type homeLeadEntry struct {
	lead     contacts.HomeLead
	state    crmcontracts.HomeLeadRowState
	decision crmcontracts.HomeDecision
	preview  int
	fresh    *time.Time
}

// ReviewLead keeps today's replies for context even when no action is due.
func ReviewLead(lead contacts.HomeLead, now time.Time) (crmcontracts.HomeLeadRowState, bool) {
	day := homeLeadDay{asOf: now, loc: now.Location()}
	state, due := homeLeadState(lead, day)
	if !due && freshInquiry(lead, now) != nil {
		return crmcontracts.HomeLeadRowStateAnswered, true
	}
	return state, due || repliedToday(lead, day)
}

// homeLeadState says whether the lead owes an action today, and which one.
// A lead that was answered, whose attempt is not due, is folded.
func homeLeadState(lead contacts.HomeLead, day homeLeadDay) (crmcontracts.HomeLeadRowState, bool) {
	switch {
	case lead.AssessmentStatus == "delivery_failed":
		return crmcontracts.HomeLeadRowStateAttemptDue, true
	case lead.AssessmentStatus == "waiting" || lead.AssessmentStatus == "automatic_reply":
		return taskState(lead, day)
	case lead.OwesReply:
		return crmcontracts.HomeLeadRowStateReplyDue, true
	case lead.LastInboundAt != nil && lead.LastOutboundAt != nil && lead.LastInboundAt.After(*lead.LastOutboundAt):
		return crmcontracts.HomeLeadRowStateAnswered, true
	}
	return taskState(lead, day)
}

func taskState(lead contacts.HomeLead, day homeLeadDay) (crmcontracts.HomeLeadRowState, bool) {
	if lead.NextTaskDueAt != nil && !deadline.DayPassed(day.asOf, *lead.NextTaskDueAt, day.loc) {
		return crmcontracts.HomeLeadRowStateAttemptDue, true
	}
	return "", false
}

// repliedToday says the reader answered a message of the lead on the reader's
// day and the lead has not written since. Its first-reply deadline is met, so
// it owes nothing and shows only as waiting for an answer.
func repliedToday(lead contacts.HomeLead, day homeLeadDay) bool {
	sent := lead.LastOutboundAt
	if sent == nil || lead.LastInboundAt == nil || !sent.After(*lead.LastInboundAt) {
		return false
	}
	return sent.In(day.loc).Format(time.DateOnly) == day.asOf.In(day.loc).Format(time.DateOnly)
}

// homeLeadWaiting lists the leads that wait for an answer, the oldest reply first.
func homeLeadWaiting(waiting []contacts.HomeLead) *[]crmcontracts.HomeLeadWaiting {
	if len(waiting) == 0 {
		return nil
	}
	slices.SortFunc(waiting, func(a, b contacts.HomeLead) int {
		return cmp.Or(a.LastOutboundAt.Compare(*b.LastOutboundAt), slices.Compare(a.ID[:], b.ID[:]))
	})
	out := make([]crmcontracts.HomeLeadWaiting, 0, len(waiting))
	for _, lead := range waiting {
		out = append(out, crmcontracts.HomeLeadWaiting{
			Id: openapi_types.UUID(lead.ID), Name: lead.Name, Company: lead.Company, RepliedAt: *lead.LastOutboundAt,
		})
	}
	return &out
}

// ReviewLeadOrder gives the review's limited space to first replies and then
// the same leads Home would show before their assessments arrive.
func ReviewLeadOrder(leads []contacts.HomeLead, now time.Time) []contacts.HomeLead {
	latest := func(l contacts.HomeLead) *time.Time {
		if newestFirst(l.LastInboundAt, l.LastOutboundAt) < 0 {
			return l.LastInboundAt
		}
		return l.LastOutboundAt
	}
	pending := func(l contacts.HomeLead) homeLeadEntry {
		return homeLeadEntry{lead: l, preview: quietLeadPriority(l, crmcontracts.HomeDecision{}, now)}
	}
	out := slices.Clone(leads)
	slices.SortStableFunc(out, func(a, b contacts.HomeLead) int {
		_, activeA := ReviewLead(a, now)
		_, activeB := ReviewLead(b, now)
		if activeA != activeB {
			return leadRank(activeA) - leadRank(activeB)
		}
		if activeA {
			return cmp.Or(firstReplyOrder(replyOrder{a.OwesReply, a.Deadline}, replyOrder{b.OwesReply, b.Deadline}), newestFirst(latest(a), latest(b)))
		}
		return compareFoldedLeads(pending(a), pending(b))
	})
	return out
}

func leadRank(preferred bool) int {
	if preferred {
		return 0
	}
	return 1
}

type replyOrder struct {
	owed     bool
	deadline *time.Time
}

func firstReplyOrder(a, b replyOrder) int {
	if a.owed && b.owed {
		return compareTimes(a.deadline, b.deadline)
	}
	return leadRank(a.owed) - leadRank(b.owed)
}

// A repeat inquiry deserves a day in view even when it calls for no sales reply.
func freshInquiry(l contacts.HomeLead, now time.Time) *time.Time {
	at := l.LastInboundAt
	if at == nil || at.After(now) || !at.After(now.Add(-24*time.Hour)) || (l.LastOutboundAt != nil && !at.After(*l.LastOutboundAt)) {
		return nil
	}
	if l.FirstResponseAt != nil && !at.After(*l.FirstResponseAt) {
		return nil
	}
	return at
}

func compareHomeLeads(a, b homeLeadEntry) int {
	if c := newestFirst(a.fresh, b.fresh); c != 0 {
		return c
	}
	waitingA, waitingB := a.state == crmcontracts.HomeLeadRowStateReplyDue, b.state == crmcontracts.HomeLeadRowStateReplyDue
	if c := firstReplyOrder(replyOrder{waitingA, a.lead.Deadline}, replyOrder{waitingB, b.lead.Deadline}); c != 0 {
		return c
	}
	if !waitingA {
		if c := compareTimes(a.lead.NextTaskDueAt, b.lead.NextTaskDueAt); c != 0 {
			return c
		}
	}
	return cmp.Or(
		cmp.Compare(b.lead.Score, a.lead.Score),
		a.lead.CreatedAt.Compare(b.lead.CreatedAt),
		slices.Compare(a.lead.ID[:], b.lead.ID[:]),
	)
}

// compareTimes puts the earlier instant first and a missing one last.
func compareTimes(a, b *time.Time) int {
	if a == nil || b == nil {
		return leadRank(a != nil) - leadRank(b != nil)
	}
	return a.Compare(*b)
}

func newestFirst(a, b *time.Time) int {
	if a == nil || b == nil {
		return compareTimes(a, b)
	}
	return b.Compare(*a)
}

const sharedThreadPriority = 1

// A shared thread comes after buyer messages and promises. It adds no work.
func quietLeadPriority(lead contacts.HomeLead, d crmcontracts.HomeDecision, now time.Time) int {
	switch {
	case outsideSales(d.LeadIntent), contacts.LeadNotice(crmcontracts.LeadAssessmentStatus(lead.AssessmentStatus)):
		return 0
	case lead.RecentEnquiry(now) && (lead.LastOutboundAt == nil || lead.LastInboundAt.After(*lead.LastOutboundAt)):
		return 4
	case lead.NextTaskDueAt != nil, lead.NextTaskSubject != nil, lead.UpcomingMeeting != nil:
		return 3
	case lead.RecentEnquiry(now):
		return 2
	case lead.SharedEmailAt != nil && d.Action != crmcontracts.HomeDecisionActionSkip:
		return sharedThreadPriority
	}
	return 0
}

func compareFoldedLeads(a, b homeLeadEntry) int {
	if a.preview != b.preview {
		return cmp.Compare(b.preview, a.preview)
	}
	if a.lead.SharedEmailAt != nil && b.lead.SharedEmailAt != nil && a.preview == sharedThreadPriority {
		if c := b.lead.SharedEmailAt.Compare(*a.lead.SharedEmailAt); c != 0 {
			return c
		}
	}
	if a.preview > 0 {
		if c := cmp.Or(compareTimes(a.lead.NextTaskDueAt, b.lead.NextTaskDueAt), newestFirst(a.lead.LastInboundAt, b.lead.LastInboundAt)); c != 0 {
			return c
		}
	}
	return cmp.Or(quietPriority(a)-quietPriority(b), cmp.Compare(b.lead.Score, a.lead.Score),
		colleagueLeadRank(a.decision)-colleagueLeadRank(b.decision),
		newestFirst(a.lead.LastActivityAt, b.lead.LastActivityAt),
		b.lead.CreatedAt.Compare(a.lead.CreatedAt), slices.Compare(a.lead.ID[:], b.lead.ID[:]))
}

func homeLeadFold(folded []homeLeadEntry, loc *time.Location) *crmcontracts.HomeLeadsFolded {
	if len(folded) == 0 {
		return nil
	}
	out := &crmcontracts.HomeLeadsFolded{Count: len(folded)}
	const limit = contacts.QuietCardLimit
	entries := make([]crmcontracts.HomeQuietLead, 0, min(len(folded), limit))
	for _, entry := range folded {
		lead := entry.lead
		if len(entries) < limit {
			row := leadSummary(entry)
			row.Preview = new(entry.preview > 0)
			row.Title = lead.Title
			if lead.LastActivityAt != nil {
				row.ActivityYear = new(lead.LastActivityAt.In(loc).Year())
			}
			row.PreviewBasis = previewBasis(entry)
			if entry.preview == sharedThreadPriority {
				row.SharedEmailAt, row.SharedEmailPrecision = lead.SharedEmailAt, lead.SharedEmailPrecision
			}
			entries = append(entries, row)
		}
		if lead.NextTaskDueAt != nil && (out.NextDueAt == nil || lead.NextTaskDueAt.Before(*out.NextDueAt)) {
			due := *lead.NextTaskDueAt
			out.NextDueAt = &due
		}
	}
	out.Entries = &entries
	return out
}

func leadSummary(entry homeLeadEntry) crmcontracts.HomeQuietLead {
	lead := entry.lead
	row := crmcontracts.HomeQuietLead{
		Id: openapi_types.UUID(lead.ID), Name: lead.Name, Company: lead.Company, Score: lead.Score,
		ScoreHidden: lead.ScoreHidden, ScoreReason: lead.ScoreReason, ScoreOverrideReason: lead.ScoreOverrideReason, LeadIntent: entry.decision.LeadIntent, LeadEngagement: entry.decision.LeadEngagement,
		ArrivedAt: &lead.CreatedAt, LastInboundAt: lead.LastInboundAt, LastInboundPrecision: lead.LastInboundPrecision,
	}
	if status := crmcontracts.LeadAssessmentStatus(lead.AssessmentStatus); status.Valid() {
		row.AssessmentStatus = &status
	}
	if entry.decision.Why != "" {
		row.AssessmentReason = &entry.decision.Why
	}
	return row
}

func outsideSales(intent *crmcontracts.LeadIntent) bool {
	if intent == nil {
		return false
	}
	switch *intent {
	case crmcontracts.LeadIntentNonSales, crmcontracts.LeadIntentRecruitment, crmcontracts.LeadIntentVendor, crmcontracts.LeadIntentSpam:
		return true
	}
	return false
}

func homeLeadRow(entry homeLeadEntry, rank int, day homeLeadDay) crmcontracts.HomeLeadRow {
	lead := entry.lead
	summary := leadSummary(entry)
	row := crmcontracts.HomeLeadRow{
		Id: summary.Id, Version: lead.Version, Name: summary.Name, Company: summary.Company,
		State: entry.state, Rank: rank, Unassigned: lead.OwnerID == nil, Score: summary.Score,
		ScoreHidden: summary.ScoreHidden, ScoreReason: summary.ScoreReason, ScoreOverrideReason: summary.ScoreOverrideReason,
		AssessmentStatus: summary.AssessmentStatus, AssessmentReason: summary.AssessmentReason, LeadIntent: summary.LeadIntent, LeadEngagement: summary.LeadEngagement, SuggestDeal: entry.decision.SuggestDeal,
		ArrivedAt: lead.CreatedAt, LastInboundAt: summary.LastInboundAt, LastInboundPrecision: summary.LastInboundPrecision,
		NewSinceBrief: day.brief != nil && (lead.CreatedAt.After(*day.brief) || entry.fresh != nil && entry.fresh.After(*day.brief)),
		Channels:      crmcontracts.HomeLeadChannels{Email: lead.HasEmail, Call: lead.HasPhone},
		Action:        crmcontracts.HomeLeadAction{Kind: homeLeadAction(lead)},
	}
	if len(lead.InboundIDs) > 0 {
		row.LastInboundId = new(openapi_types.UUID(lead.InboundIDs[0]))
	}
	if outsideSales(summary.LeadIntent) || (entry.decision.Why != "" && lead.NextTaskDueAt == nil) {
		row.Action.Kind = crmcontracts.HomeLeadActionKindOpenLead
	}
	if lead.Phone != "" {
		row.Channels.Phone = &lead.Phone
	}
	row.Source.Channel, row.Source.Origin = lead.Source, lead.Origin
	if lead.Deadline != nil && lead.SLAState != nil {
		row.Reply = &crmcontracts.HomeLeadReply{SlaDeadlineAt: *lead.Deadline, State: crmcontracts.HomeLeadReplyState(*lead.SLAState)}
	}
	if lead.NextTaskDueAt != nil || lead.NextTaskSubject != nil {
		row.NextAttempt = &crmcontracts.HomeLeadAttempt{At: lead.NextTaskDueAt, HasTime: lead.NextTaskHasTime, Subject: lead.NextTaskSubject}
	}
	return row
}

// homeLeadAction is the one main action: write when an address is on file,
// else call, else open the lead.
func homeLeadAction(lead contacts.HomeLead) crmcontracts.HomeLeadActionKind {
	switch {
	case contacts.LeadNotice(crmcontracts.LeadAssessmentStatus(lead.AssessmentStatus)):
		return crmcontracts.HomeLeadActionKindOpenLead
	case lead.HasEmail:
		return crmcontracts.HomeLeadActionKindEmail
	case lead.HasPhone:
		return crmcontracts.HomeLeadActionKindCall
	}
	return crmcontracts.HomeLeadActionKindOpenLead
}

func addHiddenLeadCounts(leads *crmcontracts.HomeLeads, page contacts.LeadCardWindow) {
	if page.Folded > 0 {
		if leads.Folded == nil {
			leads.Folded = &crmcontracts.HomeLeadsFolded{}
		}
		leads.Folded.Count += page.Folded
	}
	if page.Dormant > 0 {
		if leads.DormantCount == nil {
			leads.DormantCount = new(int)
		}
		*leads.DormantCount += page.Dormant
	}
}
