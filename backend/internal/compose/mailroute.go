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

	"github.com/margince/margince/backend/internal/compose/maileval"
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
	mailSpam          = "spam"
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
	preference, protection string
	run                    *ai.MailRun
	cheap                  mailStage
	floor                  float64
	answer                 decision.Response
	reviews                []model.Response
}

var recordedQuestions = map[string]decision.Question{
	decisionQuestionKey: choiceQuestion("Category", map[string]string{
		ownerWorkLabel: "work", mailAutomation: "automation", ownerMarketingTopic: ownerMarketingTopic, mailSpam: mailSpam, confidentialityPersonal: confidentialityPersonal, mailNoise: "noise", mailUncertain: "uncertain",
	}),
	mailActionKey: choiceQuestion("Action", map[string]string{mailActionYes: mailActionYes, mailActionNo: mailActionNo}),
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
	if e.Forwarded || e.BodyState != "complete" && !e.Excerpt || e.Authored == "" && e.HasContext && e.DocumentState == mailNoFiles {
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
	local := localMail(s, now)
	if local.Stop == mailWaiting {
		return uncertainMail(mailIncomplete)
	}
	if local.Stop != mailDisabled || !(r.floor > 0 && r.floor <= 1) {
		return local
	}
	e := s.Evidence
	name, retryStage := mailDecisionStage, ""
	var work mailVote
	for {
		vote, reason, known := r.attempt(e, name, retryStage)
		if !known {
			return uncertainMail(reason)
		}
		if reason == mailAccepted {
			return decideMailWork(s, r.guidedVote(vote), now)
		}
		if reason == mailUncertain {
			if name == mailStrongStage {
				return unresolvedReview(s, work, vote, now)
			}
			work, name = vote, mailStrongStage
			continue
		}
		if retryStage != "" || reason == mailRefused {
			return uncertainMail(reason)
		}
		retryStage = name
	}
}

func (r *mailReplay) guidedVote(vote mailVote) mailVote {
	if r.preference == "" || len(vote.Acts) > 0 || vote.Choice == mailRequest || vote.Choice == mailPromise {
		return vote
	}
	work := mailActionNo
	if vote.Choice == ownerWorkLabel {
		work = mailActionYes
	}
	if choice := maileval.PreferredWork(work, mailActionNo, r.protection, r.preference); choice != work {
		vote.Choice = mailNoise
		if choice == mailActionYes {
			vote.Choice = ownerWorkLabel
		}
	}
	return vote
}

// An inconclusive actor check cannot erase independently established work.
func unresolvedReview(s activities.MailSnapshot, work, vote mailVote, now time.Time) mailResult {
	if work.Choice != ownerWorkLabel || vote.Choice != mailUncertain && vote.Choice != ownerWorkLabel {
		return uncertainMail(mailUncertain)
	}
	result := decideMailWork(s, work, now)
	result.Assessment.Suggestions.Unresolved = 1
	return result
}

func (r *mailReplay) attempt(e activities.MailEvidence, name, retryStage string) (mailVote, string, bool) {
	hold, stop := r.reserve(ai.MailAttemptKey{Digest: e.Digest, Stage: name}, retryStage)
	if stop != "" {
		return mailVote{}, stop, false
	}
	vote, usage, reason := r.vote(name, e.PartialMail())
	if reason == mailAccepted && (contradictsMail(e, vote) || name == mailDecisionStage && vote.Choice == ownerWorkLabel && e.NeedsActReview()) {
		reason = mailUncertain
	}
	known := hold.Finish(reason, usage)
	if !known && (reason == mailAccepted || reason == mailUncertain) {
		reason = mailFailed
	}
	return vote, reason, known
}

func (r *mailReplay) reserve(key ai.MailAttemptKey, retryStage string) (ai.MailReservation, string) {
	stage, input, output := r.cheap, r.answer.InputTokens, 0
	if key.Stage == mailStrongStage {
		stage, input, output = mailStage{"gemini", ai.GeminiMailReviewModel}, 0, mailResponseLimit
		if len(r.reviews) > 0 {
			input = r.reviews[0].InputTokens
		}
	}
	if !ai.MailStageSupported(stage.Provider, stage.Model, key.Stage) {
		return ai.MailReservation{}, mailBlocked
	}
	if retryStage == key.Stage {
		key.Number = 1
	}
	// Missing usage holds two tokens per evidence byte plus the instruction budget.
	if input <= 0 {
		input = 2*12000 + 2048
	}
	hold, ok := r.run.Reserve(key, stage.Provider, stage.Model, input, output)
	if !ok {
		return hold, "deferred"
	}
	return hold, ""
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
	case mailAutomation, mailNoise, mailSpam, ownerMarketingTopic, confidentialityPersonal:
		return len(v.Acts) > 0 || e.Wrapper != "" && e.Authored != "" || v.Choice == mailNoise && e.Origin == activities.OriginHuman && len(e.Prior) != 0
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
	// what remains to do. Only independently verifiable clauses can support a request.
	if s.Evidence.PartialMail() {
		if work != ownerWorkLabel {
			return uncertainMail(mailIncomplete)
		}
		if !s.Evidence.MeetingNotes() && (len(v.Acts) == 0 || !s.Evidence.CanVerifyAct()) {
			d.Suggestions.Unresolved = 1
			return mailResult{Assessment: d, Stop: mailAccepted}
		}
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

func (v mailVote) knownChoice() bool {
	return v.Choice == mailRequest || v.Choice == mailPromise || recordedQuestions[decisionQuestionKey].Criteria[v.Choice] != ""
}

func readStrongMail(resp model.Response, floor float64) (mailVote, ai.Usage, string) {
	u := ai.Usage{TokensIn: resp.InputTokens, TokensOut: resp.OutputTokens, ReasoningTokens: resp.ReasoningTokens, CachedTokens: resp.CachedTokens, CacheWriteTokens: resp.CacheWriteTokens}
	if resp.FinishReason == model.FinishReasonLength {
		return mailVote{}, u, "length"
	}
	if resp.ServedModel != "" && !ai.SameServedModel(ai.GeminiMailReviewModel, resp.ServedModel) || resp.FinishReason != "" && !strings.EqualFold(resp.FinishReason, "stop") {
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
	if d.Decode(&v) != nil || !errors.Is(d.Decode(&struct{}{}), io.EOF) || !v.knownChoice() || len(v.Acts) > 16 || v.Confidence < 0 || v.Confidence > 1 {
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
