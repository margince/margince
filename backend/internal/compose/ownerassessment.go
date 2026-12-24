// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/compose/maileval"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type ownerModel interface {
	completer
	DecideMail(context.Context, string, decision.Request, *model.Subjects) (decision.Response, error)
}

func ownerEvidence(e activities.MailEvidence) ownerInput {
	t := capture.PendingThread{Subject: e.Subject, Body: e.Authored}
	signature := t.HasSigningLink()
	local, disputed := maileval.ObserveOwnerMail(e, signature)
	flags := local.Flags
	d := e.Delivery
	direction, role := local.Direction, local.Role
	machine := e.Origin == mailMachine
	files := e.DocumentState != mailNoFiles
	subject := ownerHide(e.Subject)
	p := ownerPayload{
		Subject: textcut.Runes(subject, 240), Current: ownerHide(e.Authored), Direction: direction, Role: role,
		Origin: e.Origin, MachineSender: machine, CalendarPart: d.Calendar, Attachments: files, SigningRequest: signature,
	}
	if disputed {
		p.Direction = directionUnknown
	}
	p.Excerpt = e.Excerpt || p.Subject != subject
	rich := ownerRichPayload{
		ownerPayload: p, SenderVerified: d.Authenticated, ProviderSent: d.Sent && !disputed,
		Reply: flags["reply"], Forward: flags["forward"], MultiRecipient: role == "multiple", HeaderIndicatesService: flags["service"],
		Distribution: d.List, Document: d.Document, SignatureCorrespondence: flags["signature"], CredentialNotification: local.Flags["security"], DirectionDisputed: disputed,
	}
	if earlier := ownerHide(e.Quoted); len(earlier) > 30 {
		p.QuotedHistory, rich.QuotedHistory = true, true
		p.EarlierQuotedText = textcut.HeadTail(earlier, 640)
		p.Excerpt = p.Excerpt || p.EarlierQuotedText != earlier
		rich.EarlierQuotedText = earlier
	}
	return ownerInput{canCite: !rich.Excerpt && e.CanVerifyAct(), Local: local, Disputed: disputed, Short: p, Full: rich}
}

type ownerPass struct {
	input    ownerInput
	authored string
	clause   string
}

func runOwnerAssessment(ctx context.Context, brain completer, s activities.MailSnapshot, id ids.UUID, now time.Time, check func() error) (mailResult, error) {
	return runOwnerAssessmentFor(ctx, brain, s, id, now, check, nil)
}

// runOwnerAssessmentFor judges one mail under the reader's own guidance, nil for core alone.
func runOwnerAssessmentFor(ctx context.Context, brain completer, s activities.MailSnapshot, id ids.UUID, now time.Time, check func() error, guidance *ai.Guidance) (mailResult, error) {
	client, ok := brain.(ownerModel)
	if !ok {
		return uncertainMail(mailBlocked), errors.New("mail decision client unavailable")
	}
	pass, rank, err := rankOwnerMail(ctx, client, s, id, now, check, guidance)
	if errors.Is(err, errUnsafeMail) {
		return uncertainMail(mailAccepted), nil
	}
	if err != nil {
		return uncertainMail(mailFailed), err
	}
	return pass.assessment(s, rank, now), nil
}

// Certification and the worker must ask the same questions.
func rankOwnerMail(ctx context.Context, client ownerModel, s activities.MailSnapshot, id ids.UUID, now time.Time, check func() error, guidance *ai.Guidance) (*ownerPass, maileval.Ranking, error) {
	pass := &ownerPass{input: ownerEvidence(s.Evidence), authored: s.Evidence.Authored}
	pass.input.guidance = guidance
	pass.input.Local.Business, pass.input.Local.NotBusiness = guidance.Kinds()
	pass.input.Local.LocalWork = s.LocalAssessment(now).Work == ownerWorkLabel
	subjects := &model.Subjects{Activities: []ids.UUID{id}}
	rank, err := maileval.SelectOwnerMail(pass.input.Local, pass.input.Disputed, func(stage, purpose maileval.OwnerStage) (maileval.OwnerVote, error) {
		if err := check(); err != nil {
			return maileval.OwnerVote{}, err
		}
		switch stage {
		case maileval.DecisionStage, maileval.CheckStage, maileval.LocateStage, maileval.TopicStage:
			q, parts, err := pass.input.questions(ctx, stage, purpose)
			if err != nil {
				return maileval.OwnerVote{}, err
			}
			response, err := client.DecideMail(ctx, ownerSite(stage, purpose), q, subjects)
			if err != nil {
				return maileval.OwnerVote{}, err
			}
			return refusedAnswer(pass.readDecision(stage, q, response, parts))
		default:
			req, err := ownerReview(ctx, pass.input, stage)
			if stage == maileval.PrivacyStage && errors.Is(err, errUnsafeMail) {
				// Text too sensitive to send is private without asking.
				return maileval.OwnerVote{Work: ownerAbstain, Action: ownerAbstain, Protection: mailActionYes}, nil
			}
			if err != nil {
				return maileval.OwnerVote{}, err
			}
			req.Subjects = subjects
			response, err := client.Complete(ctx, req)
			if err != nil {
				return maileval.OwnerVote{}, err
			}
			return refusedAnswer(pass.readReview(stage, response))
		}
	})
	return pass, rank, err
}

// errMailAnswer marks an answer the chain could not read: the model failed,
// not its transport, and the mail is stored unresolved either way.
var errMailAnswer = errors.New("mail model answer refused")

func refusedAnswer(v maileval.OwnerVote, err error) (maileval.OwnerVote, error) {
	if err != nil {
		return v, fmt.Errorf("%w: %w", errMailAnswer, err)
	}
	return v, nil
}

func (p *ownerPass) kind() string {
	if p.input.Local.Direction == ownerOutbound {
		return mailPromise
	}
	return mailRequest
}

func (p *ownerPass) supportedActs() []activities.MailAct {
	// A meeting change can need everyone's answer without proving an individual assignment.
	if p.input.Local.Role == "multiple" {
		return nil
	}
	if p.clause == "" && p.input.canCite && p.input.Local.Flags["directQuestion"] {
		p.clause = maileval.OwnerQuestion(p.authored)
	}
	if p.clause == "" && p.input.Local.Flags["followup"] {
		p.clause = activities.OriginalMailClause(p.authored, maileval.OwnerFollowup(p.authored), mailPromise)
	}
	if strings.TrimSpace(p.clause) != "" {
		act := activities.MailAct{Kind: p.kind(), Actor: "counterparty", Target: mailActOwner, State: mailActOpen, Condition: "unconditional", Clause: p.clause}
		if act.Kind == mailPromise {
			act.Actor, act.Target = act.Target, act.Actor
		}
		return []activities.MailAct{act}
	}
	return nil
}

// A candidate can change only the reader's private count. The evidence
// and lifecycle checks own the final decision even after a second opinion.
func (p *ownerPass) assessment(s activities.MailSnapshot, r maileval.Ranking, now time.Time) mailResult {
	v := mailVote{Choice: ownerWorkLabel}
	// The reader named this mail's kind as not work. The action answer and the local fallback no longer reopen it.
	settled := r.Guided && r.Work == mailActionNo && r.Protection == mailActionNo && !s.Evidence.PartialMail() && s.Evidence.Wrapper == ""
	switch {
	case settled:
		v.Choice = mailNoise
		return decideMailWork(s, v, now)
	case r.Work == mailActionYes, p.input.Local.LocalWork:
	case r.Work == mailActionNo && r.Protection == mailActionNo && r.ActionCandidate == mailActionNo && !s.Evidence.PartialMail() && s.Evidence.Wrapper == "":
		v.Choice = mailNoise
		if s.Evidence.MeetingNotes() {
			v.Choice = mailAutomation
		}
	default:
		return uncertainMail(mailAccepted)
	}
	if r.ActionCandidate == mailActionYes && !p.input.Disputed {
		v.Acts = p.supportedActs()
	}
	result := decideMailWork(s, v, now)
	if r.ActionCandidate != mailActionNo && len(v.Acts) == 0 {
		result.Assessment.Suggestions.Unresolved = 1
	}
	return result
}
