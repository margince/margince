// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contact360

import (
	"context"
	"fmt"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// awaitingReplyMoment: we wrote last, recently, and owe them nothing read out
// of a conversation. The next move is theirs. A meeting the contact accepted
// after our latest mail answers it as a reply does, and mail that never
// reached them asks nothing (lastMailAwaitsNothing).
//
// A commitment we made keeps its own card even after an unrelated mail of
// ours. Our reply on its thread is what asks whether it is done.
func (said momentCopy) awaitingReplyMoment(_ context.Context, now time.Time, page *contactsapi.Contact360) (commonapi.ContactMoment, bool) {
	if page.LastOutboundAt == nil {
		return commonapi.ContactMoment{}, false
	}
	outbound := *page.LastOutboundAt
	if heardSince(page) || said.lastMailAwaitsNothing {
		return commonapi.ContactMoment{}, false
	}
	if owesCommitment(page) {
		return commonapi.ContactMoment{}, false
	}
	waiting := occurredday.DaysSince(occurredday.Moment{At: outbound, DateOnly: occurredday.IsStatedDay(page.LastOutboundPrecision)}, now, said.zone)
	if waiting >= goneQuietAfterDays {
		return commonapi.ContactMoment{}, false
	}
	evidence := said.outboundEvidence(page, outbound, page.LastOutboundPrecision)
	return commonapi.ContactMoment{
		ClaimKey:            "moment:awaiting_reply",
		Rule:                commonapi.ContactMomentRuleAwaitingReply,
		RuleVersion:         new(ruleVersion),
		EvidenceFingerprint: fingerprintOf(evidence),
		Headline:            said.Say(momentWords.Awaiting),
		WhyNow:              said.awaitingWhyNow(waiting),
		Confidence:          commonapi.ContactMomentConfidenceObservedFact,
		Evidence:            evidence,
		FreshnessAt:         &outbound,
		RecommendedAction:   said.replyAction(said.Say(momentWords.FollowUp), "follow_up", page.LastOutboundActivityId),
	}, true
}

// owesCommitment reports whether an open promise read out of a conversation
// stands on the page, as a claim or as the task written for one. Other tasks
// are the rep's own reminders, such as chasing a reply, and keep the wait.
func owesCommitment(page *contactsapi.Contact360) bool {
	if page.Claims != nil {
		for _, claim := range *page.Claims {
			if claim.Kind == contactsapi.ConversationClaimKindCommitmentOurs &&
				claim.Status == contactsapi.ConversationClaimStatusOpen && !claim.NeedsReview {
				return true
			}
		}
	}
	if page.NextSteps != nil {
		for _, task := range page.NextSteps.Data {
			if task.SourceSystem != nil && *task.SourceSystem == activities.CommitmentTaskSource {
				return true
			}
		}
	}
	return false
}

// awaitingWhyNow names how long ago our message went out and when the wait
// turns into a follow-up.
func (said momentCopy) awaitingWhyNow(waiting int) string {
	switch waiting {
	case 0:
		return fmt.Sprintf(said.Say(momentWords.AwaitingToday), goneQuietAfterDays)
	case 1:
		return fmt.Sprintf(said.Say(momentWords.AwaitingYesterday), goneQuietAfterDays)
	default:
		return fmt.Sprintf(said.Say(momentWords.AwaitingWhy), waiting, goneQuietAfterDays)
	}
}

// theyWroteSince reports whether their latest message leaves the move ours:
// our latest mail does not answer it. The caller has our latest mail.
func theyWroteSince(page *contactsapi.Contact360) bool {
	return page.LastInboundAt != nil && !occurredday.Answers(lastOutbound(page),
		occurredday.Moment{At: *page.LastInboundAt, DateOnly: occurredday.IsStatedDay(page.LastInboundPrecision)})
}

// heardSince reports whether anything after our latest mail ends the wait on
// them: their reply, or a meeting or call held since. Our mail is itself the
// newest exchange at its own instant, so only a later one is news.
func heardSince(page *contactsapi.Contact360) bool {
	return theyWroteSince(page) || page.LastContactAt != nil && page.LastContactAt.After(*page.LastOutboundAt)
}

func lastOutbound(page *contactsapi.Contact360) occurredday.Moment {
	return occurredday.Moment{At: *page.LastOutboundAt, DateOnly: occurredday.IsStatedDay(page.LastOutboundPrecision)}
}
