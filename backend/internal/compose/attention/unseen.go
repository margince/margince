// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// WHAT THE DAY COULD NOT SEE, in the two shapes a reader needs it.
//
// A lane can fall short two ways, and telling them apart is the whole of this
// file. It can answer to its own bound — everything it returned is real, and
// there is more behind it — or it can not answer at all, because the caller may
// not read it or because it failed. The first is a limit on depth, the second a
// hole in the day.
//
// Both exist for one reason: a queue must never read as a clear day over
// something it did not actually see. That is the single lie this surface cannot
// tell, and every figure above is derived from these two answers rather than
// from a count of rows that happened to arrive.

import (
	"context"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// boundedSources names the lanes that came back exactly at their own work
// bound, and therefore may have had more behind them.
//
// A lane read to its limit cannot tell a reader how many it did not see: the
// bound is a limit on work, not a count. So the source is marked as having more
// rather than reporting a total it does not know.
//
// Under-reporting is the one way this must not fail. A source silently marked
// complete tells a rep there is no more work of that kind, and there is no
// failing row to notice — which is why every lane with a bound appears here and
// `TestEveryBoundedLaneReportsItsTruncation` fails when a new one does not.
// The bounds of the lanes whose limit lives behind their seam, where this
// package cannot reach it. They are MIRRORS: `compose.slippingScanLimit` and
// `compose.decayLaneCap` are the real numbers. `backend/gates/worklistbounds_test.go`
// fails in both directions when either side moves, because a mirror nobody
// checks is a wrong number waiting.
//
// The waiting source held a third mirror and no longer does. A mirror exists to
// be compared against a ROW COUNT, and for that source the row count is the
// wrong evidence: its seam filters after the scan, so the survivors are fewer
// than what was read and a short answer is what truncation looks like. The lane
// reports its own scan depth instead, which is the shape any source that
// filters after it scans needs.
const (
	quietDealBound = 50
	// The reconnect lane hands over five, ranked out of a wider candidate set.
	// Bounded at what the LANE returns rather than at what it scanned: read
	// against the scan depth, a page holding every row it was given still
	// reported itself complete, and the sixth relationship was gone with no
	// count saying so.
	decayBound = 5
)

func boundedSources(day crmcontracts.Attention) map[crmcontracts.WorklistItemSource]bool {
	bounded := map[crmcontracts.WorklistItemSource]bool{}
	// A lane the read never asked for is absent; a lane it asked and found
	// empty is present and false. That distinction is the difference between
	// "nothing today" and "this source was not read", and a reader cannot
	// recover it from an absence.
	atCap := func(source crmcontracts.WorklistItemSource, lane *[]crmcontracts.AttentionItem, bound int) {
		if lane == nil {
			return
		}
		bounded[source] = len(*lane) >= bound
	}
	if day.RecipientSuggestions != nil {
		bounded["recipient_suggestion"] = day.RecipientSuggestionsMoreAvailable != nil && *day.RecipientSuggestionsMoreAvailable
	}
	atCap("domain_question", day.DomainQuestions, DomainQuestionLimit)
	// The health and receipt lanes share one bound.
	atCap("failed_approval", day.DidNotRun, doneCap)
	atCap("dsr", day.Dsr, doneCap)
	atCap(sourceNoticeCase, day.NoticeCases, doneCap)
	atCap("ai_work_health", day.AiWorkHealth, doneCap)
	atCap("notice", day.Notices, doneCap)
	if day.Notices != nil && day.NoticesMoreAvailable != nil {
		bounded["notice"] = bounded["notice"] || *day.NoticesMoreAvailable
	}
	atCap("automation_run", day.AutomationHealth, doneCap)
	atCap("bounce", day.Bounces, doneCap)
	atCap("introduction_request", day.Introductions, doneCap)
	// Each of these carries its own, declared where the lane is read.
	//
	// The planned lane is TWO reads sharing one slice, so it is counted by
	// window rather than by length. Counted whole, six upcoming tasks beside an
	// empty day sat under the combined bound of twelve and the page called
	// itself complete — while a seventh had been dropped and no paging path
	// existed to find it. Either window at its own cap truncates the lane.
	bounded["task"] = plannedWindowAtCap(day.Planned)
	// The meetings that owe an answer share the planned bound, because the lane
	// reads at it. Without this a day holding twelve unsettled meetings reports
	// itself complete while the twelfth pushed a thirteenth off the page — the
	// under-reading a truncation flag exists to prevent.
	// The forward lane keeps more than its bound when the reader still has
	// meetings to prepare, so its length cannot say whether it cut one.
	if day.Meetings != nil {
		bounded[sourceMeeting] = day.MeetingsMoreAvailable == nil || *day.MeetingsMoreAvailable
	}
	atCap(sourceAtRisk, day.AtRisk, quietDealBound)
	if day.AtRisk != nil && day.AtRiskMoreAvailable != nil {
		bounded[sourceAtRisk] = bounded[sourceAtRisk] || *day.AtRiskMoreAvailable
	}
	atCap("relationship_decay", day.RelationshipDecay, decayBound)
	if day.RelationshipDecay != nil && day.RelationshipDecayMoreAvailable != nil {
		bounded[sourceDecay] = bounded[sourceDecay] || *day.RelationshipDecayMoreAvailable
	}
	atCap("conversation_claim", day.Commitments, doneCap)
	// Approvals know their exact total too, counted under the same query the
	// lane listed. The lane's length cannot answer this: pairs and suggestions
	// share its depth, so a full lane says nothing about the approvals in it.
	if day.Counts.ApprovalsOpen != nil {
		bounded[crmcontracts.WorklistItemSourceApproval] = shownFrom(day.NeedsYou, string(crmcontracts.WorklistItemSourceApproval)) < *day.Counts.ApprovalsOpen
	}
	// The duplicate pairs know their own TOTAL, so they do not guess from the
	// page, and the difference is not academic. Their read is bounded twice:
	// once by the census depth above, and again by the page the dedupe queue
	// will answer, which is smaller. A length test can see neither of those —
	// a hundred pairs read under a depth of two hundred fill no bound, and the
	// page then says nothing more is waiting over every pair it never read.
	//
	// Counts.DuplicatesOpen is that total, taken by the store under the same
	// visibility rule as the page, so the two are answering one question about
	// one reader.
	// Cases count into the same total, so both sources are judged against it.
	shownDuplicates := shownFrom(day.NeedsYou, sourceDuplicate) + shownFrom(day.NeedsYou, sourceContactCase)
	bounded[sourceDuplicate] = shownDuplicates < openPairs(day)
	bounded[sourceContactCase] = bounded[sourceDuplicate]
	// Suggestions know their total too, for the same reason, and are absent
	// when the reader may not read them.
	if day.Counts.DealSuggestionsOpen != nil {
		bounded[sourceDealSuggestion] = shownFrom(day.NeedsYou, sourceDealSuggestion) < *day.Counts.DealSuggestionsOpen
	}
	if day.Counts.TagSuggestionsOpen != nil {
		bounded[sourceTagSuggestion] = shownFrom(day.NeedsYou, sourceTagSuggestion) < *day.Counts.TagSuggestionsOpen
	}
	return bounded
}

// openPairs is how many open duplicate pairs and contact cases this reader has
// in total, which
// the lane omits entirely when it has none.
func openPairs(day crmcontracts.Attention) int {
	if day.Counts.DuplicatesOpen == nil {
		return 0
	}
	return *day.Counts.DuplicatesOpen
}

// shownFrom counts the lane's rows from one source.
func shownFrom(lane []crmcontracts.AttentionItem, source string) int {
	shown := 0
	for _, item := range lane {
		if string(item.Source) == source {
			shown++
		}
	}
	return shown
}

// unavailable turns the assembled day's withheld lanes into the queue's own
// vocabulary.
//
// The lane feed already names what a caller may not read; this widens the same
// promise to say WHY. A day cannot read as clear while something that would
// have filled it never answered, which is the one lie a worklist must not tell.
func unavailable(ctx context.Context, day crmcontracts.Attention) []crmcontracts.WorklistSourceUnavailable {
	out := []crmcontracts.WorklistSourceUnavailable{}
	// A lane that failed names its source too, so no reader of the queue takes
	// the day for complete.
	if day.LanesFailed != nil {
		for _, lane := range *day.LanesFailed {
			out = append(out, crmcontracts.WorklistSourceUnavailable{
				Source: sourceOfLane(crmcontracts.AttentionLanesOmitted(lane)),
				Reason: reasonFailed,
			})
		}
	}
	if day.LanesOmitted == nil {
		return out
	}
	// Whether the privacy lanes are withheld by the reader's ROLE — the
	// permanent fact — rather than by anything about today. Asked once here,
	// of the same grant their stores ask of, because the answer cannot change
	// between lanes of one page.
	privacyByRole := !auth.Allows(ctx, "privacy_request", principal.ActionRead)
	for _, lane := range *day.LanesOmitted {
		// A privacy lane withheld from a reader holding no privacy_request
		// grant is that permanent role fact. Naming it would put "part of your
		// day is hidden" on every rep's page forever, which drowns the warning
		// this list exists to give.
		//
		// A reader who DOES hold the grant and was still refused hit something
		// else — the notice lane's separate contact:read gate, or a non-human
		// principal on a queue that admits no machine — and that is real news
		// about a mis-set seat, which is why only the role case is suppressed.
		if privacyByRole && (lane == laneDSR || lane == laneNoticeCase) {
			continue
		}
		out = append(out, crmcontracts.WorklistSourceUnavailable{
			Source: sourceOfLane(lane),
			Reason: crmcontracts.WorklistSourceUnavailableReasonWithheld,
		})
	}
	return out
}

// sourceOfLane names a withheld lane by the source its rows carry, the word the
// categories, the readings and every client match on. Named by the lane's own
// word, a withheld meetings lane matched no reader and its zero read as a measurement.
func sourceOfLane(lane crmcontracts.AttentionLanesOmitted) string {
	if source, renamed := laneRowSource[lane]; renamed {
		return string(source)
	}
	return string(lane)
}

// laneRowSource lists the lanes whose rows carry a source spelt unlike the
// lane. A lane absent here spells both alike, or puts no row on the queue.
var laneRowSource = map[crmcontracts.AttentionLanesOmitted]crmcontracts.WorklistItemSource{
	crmcontracts.AttentionLanesOmittedMeetings:             sourceMeeting,
	crmcontracts.AttentionLanesOmittedMeetingsUnreported:   sourceMeetingOutcome,
	crmcontracts.AttentionLanesOmittedAtRisk:               sourceAtRisk,
	crmcontracts.AttentionLanesOmittedThisMorning:          sourceBriefItem,
	crmcontracts.AttentionLanesOmittedPlanned:              sourceTask,
	crmcontracts.AttentionLanesOmittedCommitments:          sourceClaim,
	crmcontracts.AttentionLanesOmittedNeedsYou:             crmcontracts.WorklistItemSourceApproval,
	crmcontracts.AttentionLanesOmittedDidNotRun:            crmcontracts.WorklistItemSourceFailedApproval,
	crmcontracts.AttentionLanesOmittedBounces:              crmcontracts.WorklistItemSourceBounce,
	crmcontracts.AttentionLanesOmittedNotices:              crmcontracts.WorklistItemSource(sourceNotice),
	crmcontracts.AttentionLanesOmittedAutomationHealth:     crmcontracts.WorklistItemSourceAutomationRun,
	crmcontracts.AttentionLanesOmittedIntroductions:        crmcontracts.WorklistItemSourceIntroductionRequest,
	crmcontracts.AttentionLanesOmittedRecipientSuggestions: crmcontracts.WorklistItemSourceRecipientSuggestion,
	crmcontracts.AttentionLanesOmittedDomainQuestions:      crmcontracts.WorklistItemSource(sourceDomainQuestion),
}

// laneDSR and laneNoticeCase are the lanes a reader without the privacy inbox
// never sees. Both are gated on the same privacy_request object, so one grant
// decides both, which is why one question above answers for the pair.
const (
	laneDSR        = crmcontracts.AttentionLanesOmitted("dsr")
	laneNoticeCase = crmcontracts.AttentionLanesOmitted(sourceNoticeCase)
)

// plannedWindowAtCap reports whether either half of the planned lane was cut.
//
// The lane is read twice — today's work to plannedCap, what is coming to
// upcomingCap — and appended into one slice. A single length test over the
// result answers neither question: it under-reports whenever one window is
// full and the other is not, which on a quiet day is the common case rather
// than the edge one.
func plannedWindowAtCap(lane []crmcontracts.AttentionItem) bool {
	today, upcoming := plannedWindowsAtCap(lane, false)
	return today || upcoming
}

// plannedWindowsAtCap reports, for each half of the planned lane, whether its
// read came back at its cap. withReminded counts reminded rows toward their
// window, because a window read may have returned them too. A count asks it
// that way: a false cut costs one count, a missed cut states a wrong total.
func plannedWindowsAtCap(lane []crmcontracts.AttentionItem, withReminded bool) (today, upcoming bool) {
	var todays, upcomings int
	for _, item := range lane {
		// The reminder read is never cut, so its rows say nothing of either cap.
		if reminded(item) && !withReminded {
			continue
		}
		if isUpcoming(item.DueGroup) {
			upcomings++
			continue
		}
		todays++
	}
	return todays >= plannedCap, upcomings >= upcomingCap
}

// isUpcoming reports whether a row came from the second read. Absent means the
// first: a row with no group is one the day's own read returned, which is every
// row on a lane an older assembly built.
func isUpcoming(group *crmcontracts.AttentionItemDueGroup) bool {
	if group == nil {
		return false
	}
	switch *group {
	case crmcontracts.AttentionItemDueGroupTomorrow,
		crmcontracts.AttentionItemDueGroupThisWeek,
		crmcontracts.AttentionItemDueGroupLater,
		crmcontracts.AttentionItemDueGroupNone:
		return true
	default:
		return false
	}
}

// Waiting customers, inquiries and plans are read beside the assembled day.
func (s *Service) sourceBounds(day crmcontracts.Attention, waiting waitingRead, moreInquiries bool) map[crmcontracts.WorklistItemSource]bool {
	bounded := boundedSources(day)
	if moreInquiries {
		bounded[sourceLeadResponse] = true
	}
	if !s.relationshipsChosen() {
		delete(bounded, sourceDecay)
	}
	if waiting.read {
		bounded[sourceWaiting] = waiting.cut
	}
	if s.planCoverage != nil {
		bounded[sourceWeeklyCommitment] = s.planCoverage.Truncated
	}
	s.followUps.bound(bounded)
	return bounded
}
