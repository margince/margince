// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const (
	mailRequest       = "request"
	mailUncertain     = "uncertain"
	mailUnresolved    = "unresolved"
	mailRefused       = "refused"
	mailUserRole      = "user"
	ownerWorkLabel    = "work"
	ownerNoneLabel    = "none"
	mailLowThinking   = "low"
	mailNoise         = "noise"
	mailBusinessTopic = "business"
	mailActOpen       = "open"
	mailActOwner      = "owner"
	ownerUndecided    = "unknown"
	ownerOutbound     = "outbound"
	ownerInbound      = "inbound"
	ownerUnclear      = "unclear"

	mailDisabled      = "disabled"
	mailAccepted      = "accepted"
	mailLocal         = "deterministic"
	mailBlocked       = "blocked"
	mailFailed        = "failed"
	mailMalformed     = "malformed"
	mailMachine       = "machine"
	mailPromise       = "promise"
	mailAutomation    = "automation"
	mailNoFiles       = "none"
	mailDecisionStage = "decision"
	mailStrongStage   = "strong"
)

const (
	mailResponseLimit = 2048
	mailActionKey     = "action"
	mailActionYes     = "yes"
	mailActionNo      = "no"
)

type mailStage struct{ Provider, Model string }

// The offline grader consumes saved answers only. It never needs a provider
// client, a second prompt format, or an export of the message.
type mailReplay struct {
	run     *ai.MailRun
	cheap   mailStage
	floor   float64
	answer  decision.Response
	reviews []model.Response
}

var recordedQuestions = map[string]decision.Question{
	decisionQuestionKey: choiceQuestion("Category", map[string]string{
		ownerWorkLabel: "work", mailAutomation: "automation", "marketing": "marketing", "spam": "spam", "personal": "personal", mailNoise: "noise", mailUncertain: "uncertain",
	}),
	mailActionKey: choiceQuestion("Action", map[string]string{mailActionYes: "yes", mailActionNo: "no"}),
}

type mailResult struct {
	Assessment activities.MailAssessment
	Stop       string
}
type mailVote struct {
	Choice     string               `json:"choice"`
	Confidence float64              `json:"confidence"`
	Acts       []activities.MailAct `json:"acts"`
}

func localMail(s activities.MailSnapshot, now time.Time) mailResult {
	e := s.Evidence
	if s.Version > 0 && (s.Decision.Fresh || s.Decision.Origin != mailMachine) {
		return mailResult{Assessment: s.Decision, Stop: "reuse"}
	}
	local := s.LocalAssessment(now)
	if local.Work != mailUnresolved && local.Suggestions.Unresolved == 0 {
		return mailResult{Assessment: local, Stop: mailLocal}
	}
	// Only subject and body facts have a guaranteed wake-up on edit.
	if e.Forwarded || e.BodyState != "complete" && !e.Excerpt {
		return uncertainMail(mailWaiting)
	}
	if e.Digest == "" || (e.DocumentState != mailNoFiles && e.DocumentState != "unread") || e.Authored == "" {
		return uncertainMail(mailIncomplete)
	}
	return mailResult{Assessment: local, Stop: mailDisabled}
}

// Bound each offline reservation by the recorded input. An absent token
// count must still pass through Finish so the run records an unknown bill.
func (r *mailReplay) assess(s activities.MailSnapshot, now time.Time) mailResult {
	if local := localMail(s, now); local.Stop != mailDisabled || !(r.floor > 0 && r.floor <= 1) {
		if local.Stop == mailWaiting {
			local.Stop = mailIncomplete
		}
		return local
	}
	e := s.Evidence
	strong, retried := false, false
	retryStage := ""
	var work mailVote
	for {
		stage, name, output := r.cheap, mailDecisionStage, 0
		inputLimit := r.answer.InputTokens
		if strong {
			stage, name, output = mailStage{"gemini", ai.MailReviewModel}, mailStrongStage, mailResponseLimit
			inputLimit = 0
			if len(r.reviews) > 0 {
				inputLimit = r.reviews[0].InputTokens
			}
		}
		if !ai.MailStageSupported(stage.Provider, stage.Model, name) {
			return uncertainMail(mailBlocked)
		}
		key := ai.MailAttemptKey{Digest: e.Digest, Stage: name}
		if retryStage == name {
			key.Number = 1
		}
		// Missing usage holds the recorded format's full allowance
		// of two tokens per evidence byte plus the instruction budget.
		if inputLimit <= 0 {
			inputLimit = 2*12000 + 2048
		}
		hold, ok := r.run.Reserve(key, stage.Provider, stage.Model, inputLimit, output)
		if !ok {
			return uncertainMail("deferred")
		}
		vote, usage, reason := r.vote(name, e.PartialMail())
		if reason == mailAccepted && (contradictsMail(e, vote) || !strong && !e.PartialMail() && e.NeedsActReview()) {
			reason = mailUncertain
		}
		known := hold.Finish(reason, usage)
		if !known {
			if reason == mailAccepted {
				reason = mailFailed
			}
			return uncertainMail(reason)
		}
		if reason == mailAccepted {
			return decideMailWork(s, vote, now)
		}
		if reason == mailUncertain && strong && work.Choice == ownerWorkLabel && (vote.Choice == mailUncertain || vote.Choice == ownerWorkLabel) {
			// An inconclusive actor check cannot erase independently established work.
			result := decideMailWork(s, work, now)
			result.Assessment.Suggestions.Unresolved = 1
			return result
		}
		if reason == mailUncertain && !strong {
			work = vote
			strong = true
			continue
		}
		if retried || !retryableMail(reason) {
			return uncertainMail(reason)
		}
		retried = true
		retryStage = name
	}
}

func uncertainMail(stop string) mailResult {
	return mailResult{Assessment: activities.MailAssessment{Work: mailUnresolved, Origin: mailMachine, Reason: mailUncertain}, Stop: stop}
}

func contradictsMail(e activities.MailEvidence, v mailVote) bool {
	switch v.Choice {
	case mailRequest:
		return e.Role.Role != "direct" || len(v.Acts) == 0
	case mailPromise:
		return e.Role.Role != "author" || len(v.Acts) == 0
	case mailAutomation, mailNoise, "spam", "marketing", "personal":
		return len(v.Acts) > 0 || e.Wrapper != "" && e.Authored != ""
	}
	return false
}

func decideMailWork(s activities.MailSnapshot, v mailVote, now time.Time) mailResult {
	work := v.Choice
	if work == mailRequest || work == mailPromise {
		work = ownerWorkLabel
	}
	d := activities.MailAssessment{Work: work, Origin: mailMachine, Reason: mailDecisionStage, Confidence: int(math.Round(100 * v.Confidence))}
	// Missing files cannot invalidate explicit business evidence, but can change
	// what remains to do. Never dismiss mail or infer a task from a partial view.
	if s.Evidence.PartialMail() {
		if work != ownerWorkLabel {
			return uncertainMail(mailIncomplete)
		}
		d.Suggestions.Unresolved = 1
		return mailResult{Assessment: d, Stop: mailAccepted}
	}
	if len(v.Acts) > 0 {
		w := activities.MailWorkWindow{
			Digest: s.Evidence.Digest, AsOf: now, Admission: s.Admission, OwnerVisible: true,
			LifecycleKnown: s.ProposalsAllowed(),
		}
		d.Suggestions = activities.CurrentMailSuggestions(s.Evidence, v.Acts, w)
	}
	return mailResult{Assessment: d, Stop: mailAccepted}
}

func (r *mailReplay) vote(stage string, partial bool) (mailVote, ai.Usage, string) {
	if stage == mailStrongStage {
		if len(r.reviews) == 0 {
			return mailVote{}, ai.Usage{}, "transport"
		}
		resp := r.reviews[0]
		r.reviews = r.reviews[1:]
		return readStrongMail(resp, r.floor)
	}
	q := decision.Request{Model: r.cheap.Model, Questions: recordedQuestions}
	answer := r.answer
	u := ai.Usage{TokensIn: answer.InputTokens}
	vote, status := ai.MailVote(q, answer, decisionQuestionKey, r.floor)
	action, actionStatus := ai.MailVote(q, answer, mailActionKey, r.floor)
	if status == ai.DecisionOffEnum || actionStatus == ai.DecisionOffEnum {
		return mailVote{}, u, mailMalformed
	}
	// A stronger model cannot verify a task from evidence it has not seen.
	needsAction := actionStatus != ai.DecisionAccepted || action.Choice == mailActionYes
	if status != ai.DecisionAccepted {
		return mailVote{}, u, mailUncertain
	}
	accepted := mailVote{Choice: vote.Choice, Confidence: vote.Confidence}
	if needsAction && (!partial || vote.Choice != ownerWorkLabel) {
		return accepted, u, mailUncertain
	}
	return accepted, u, mailAccepted
}

func readStrongMail(resp model.Response, floor float64) (mailVote, ai.Usage, string) {
	u := ai.Usage{TokensIn: resp.InputTokens, TokensOut: resp.OutputTokens, ReasoningTokens: resp.ReasoningTokens, CachedTokens: resp.CachedTokens, CacheWriteTokens: resp.CacheWriteTokens}
	if resp.FinishReason == model.FinishReasonLength {
		return mailVote{}, u, "length"
	}
	if resp.ServedModel != "" && resp.ServedModel != ai.MailReviewModel || resp.FinishReason != "" && !strings.EqualFold(resp.FinishReason, "stop") {
		return mailVote{}, u, mailRefused
	}
	text := resp.Text
	var v mailVote
	body := ai.Unfence(text)
	if body != mailReply(text) {
		return mailVote{}, u, mailMalformed
	}
	d := json.NewDecoder(bytes.NewBufferString(body))
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || !errors.Is(d.Decode(&struct{}{}), io.EOF) || (v.Choice != mailRequest && v.Choice != mailPromise && recordedQuestions[decisionQuestionKey].Criteria[v.Choice] == "") || len(v.Acts) > 16 || v.Confidence < 0 || v.Confidence > 1 {
		return mailVote{}, u, mailMalformed
	}
	if v.Choice == mailUncertain || v.Confidence < floor {
		return v, u, mailUncertain
	}
	return v, u, mailAccepted
}

// Picking a single document from conflicting answers can turn a refusal into an action.
func mailReply(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasSuffix(text, "```") && strings.HasPrefix(text, "```") && strings.Count(text, "```") == 2 {
		inner := strings.TrimSuffix(strings.TrimPrefix(text, "```"), "```")
		return strings.TrimSpace(strings.TrimPrefix(inner, "json"))
	}
	return text
}

func retryableMail(reason string) bool { return reason != mailUncertain && reason != mailRefused }
