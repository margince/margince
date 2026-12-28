// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"fmt"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// currentRequest is the readable current request, whether or not we replied
// to it. The activities owner admits current requests before limiting the result.
func currentRequest(f facts) (commonapi.Activity, bool) {
	return readableRequest(f.currentRequests)
}

// unansweredInbound is the current request still owed our reply. One we
// replied to after it reads as ourReply instead.
func unansweredInbound(f facts) (commonapi.Activity, bool) {
	request, ok := currentRequest(f)
	if !ok || ourReplyOn(request) != nil {
		return commonapi.Activity{}, false
	}
	return request, true
}

// ourReplyOn is the activities owner's one rule for "we replied after the
// request", as it stamped the row: nil while their message is the newest.
func ourReplyOn(request commonapi.Activity) *commonapi.RequestReply {
	if request.EmailSummary == nil {
		return nil
	}
	return request.EmailSummary.OurReply
}

// ourReplyOnCard is the card's our_reply, read fresh for every reader: the
// reminder it names is gated by who reads it.
func ourReplyOnCard(f facts) *commonapi.RequestReply {
	if request, ok := currentRequest(f); ok {
		return ourReplyOn(request)
	}
	return nil
}

// repliedMove offers the reminder for completion once we replied. It opens the
// reminder rather than drafting a second reply, and the card draws its Done.
func repliedMove(said statusCopy, f facts, request commonapi.Activity, reply commonapi.RequestReply) dealsapi.DealStatusCardMove {
	return ruleMove(ruleRequestReplied, said.repliedReason(f, reply),
		map[string]any{argActivityID: *reply.ReminderId},
		evidenceOf(request, fmt.Sprintf(said.Say(statusWords.Request), said.subjectOf(request))))
}

// repliedReason says who replied and when, then what is left. That is the ask
// the settlement pass quoted, or the reminder to mark done. A reader who may
// not change the reminder learns only that the request is open.
func (said statusCopy) repliedReason(f facts, reply commonapi.RequestReply) string {
	when := said.since(f.now, occurredday.Moment{At: reply.RepliedAt, DateOnly: occurredday.IsDay(reply.RepliedPrecision)}, f.loc)
	who := statusWords.RepliedTeam
	if reply.ByReader {
		who = statusWords.RepliedYou
	}
	rest := said.Say(statusWords.RepliedOpen)
	switch {
	case reply.StillAsked != nil:
		rest = fmt.Sprintf(said.Say(statusWords.RepliedAsked), *reply.StillAsked)
	case reply.ReminderId != nil:
		rest = said.Say(statusWords.RepliedMarkDone)
	}
	return fmt.Sprintf(said.Say(who), when) + " " + rest
}

// requestMove answers a buyer's request: a reply already sent with its
// reminder, the reminder itself, or a task to accept the request.
func requestMove(said statusCopy, f facts, request commonapi.Activity, current bool) dealsapi.DealStatusCardMove {
	if reply := ourReplyOn(request); current && reply != nil && reply.ReminderId != nil {
		return repliedMove(said, f, request, *reply)
	}
	if request.EmailSummary != nil && request.EmailSummary.RequestHasReminder != nil && *request.EmailSummary.RequestHasReminder {
		reason := said.Say(statusWords.Reminder)
		if reply := ourReplyOn(request); current && reply != nil {
			reason = said.repliedReason(f, *reply)
		}
		if !current {
			reason = fmt.Sprintf(said.Say(statusWords.ReviewReply), said.subjectOf(request))
		}
		return ruleMove(ruleRequestReminder, reason, map[string]any{argActivityID: request.Id},
			evidenceOf(request, fmt.Sprintf(said.Say(statusWords.Request), said.subjectOf(request))))
	}
	reason := fmt.Sprintf(said.Say(statusWords.OwnReply), said.subjectOf(request))
	if !current {
		reason = fmt.Sprintf(said.Say(statusWords.ReviewReply), said.subjectOf(request))
	}
	//nolint:goconst // "source" is the record's provenance KEY, and the Go census
	// (backend/gates/recordsourcespelling_test.go) reads that key as a string literal
	// at each site. A shared constant here would be a key the census cannot see.
	return ruleMove(ruleAcceptRequest, reason,
		map[string]any{"subject": said.subjectOf(request), "request_activity_id": request.Id, "source": provenance.RecordSourceManual},
		evidenceOf(request, fmt.Sprintf(said.Say(statusWords.Request), said.subjectOf(request))))
}
