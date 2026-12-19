// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/compose/maileval"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const (
	ownerShort    = "short_check"
	ownerAbstain  = "abstain"
	ownerClassify = "classification"
	ownerAction   = "action_check"
	ownerContext  = "context_check"
	ownerPassage  = "passage"
	ownerPrivacy  = "privacy"
)

func ownerSite(stage, purpose maileval.OwnerStage) string {
	switch stage {
	case maileval.DecisionStage:
		return ownerClassify
	case maileval.LocateStage:
		return ownerPassage
	case maileval.TopicStage:
		return ownerPrivacy
	}
	if purpose == maileval.ReviewStage {
		return ownerAction
	}
	if purpose == maileval.StrongStage {
		return ownerShort
	}
	return ownerContext
}

func ownerLabel(label string) string {
	if label == ownerUndecided || label == "" {
		return ownerAbstain
	}
	return label
}

func (p *ownerPass) readDecision(stage maileval.OwnerStage, q decision.Request, response decision.Response, parts []string) (maileval.OwnerVote, error) {
	if ai.MailVerdict(q, response) != ai.DecisionAccepted {
		return maileval.OwnerVote{}, errors.New("invalid mail decisions")
	}
	a := response.Answers
	work, protection, action := a[ownerWorkLabel], a["protection"], a[mailActionKey]
	v := maileval.OwnerVote{Work: ownerLabel(work.Choice), Action: ownerLabel(action.Choice), Protection: ownerLabel(protection.Choice)}
	switch stage {
	case maileval.DecisionStage:
		v.Confidence = &maileval.OwnerConfidence{Work: work.Confidence, Protection: protection.Confidence, Action: action.Confidence}
		return v, nil
	case maileval.TopicStage:
		v.Topic = a["topic"].Choice
		return v, nil
	case maileval.CheckStage:
		protection.Confidence = min(a["private"].Confidence, a["restricted"].Confidence)
		v.Protection = mailActionYes
		if a["private"].Choice == ownerNoneLabel && a["restricted"].Choice == ownerNoneLabel {
			v.Protection = mailActionNo
		}
	}
	c := &maileval.OwnerCheck{Protection: protection.Confidence, Action: action.Confidence}
	v.Check = c
	if action.Choice == "" {
		if v.Work == mailActionYes {
			v.Topic = mailBusinessTopic
		}
		return v, nil
	}
	selected := a["clause"]
	if selected.Choice == ownerNoneLabel {
		c.Absent = selected.Confidence
	}
	for i, part := range parts {
		if selected.Choice == fmt.Sprintf("s%02d", i+1) {
			p.cite(part, c, v.Action)
			break
		}
	}
	return v, nil
}

func (p *ownerPass) cite(part string, check *maileval.OwnerCheck, action string) {
	x := p.input.Short
	if part == "" || strings.Count(x.Current, part) != 1 {
		return
	}
	clause := activities.OriginalMailClause(p.authored, part, p.kind())
	check.Cited = clause != "" || x.Origin != activities.OriginHuman || x.Attachments || x.Excerpt
	if !check.Cited && action == mailActionYes {
		check.Start = strings.Index(x.Current, part)
		check.End = check.Start + len(part)
	}
	if !x.Excerpt && !x.Attachments && x.Origin == activities.OriginHuman {
		p.clause = clause
	}
}

func (p *ownerPass) readReview(stage maileval.OwnerStage, response model.Response) (maileval.OwnerVote, error) {
	if response.ServedModel != ai.MailReviewModel || !strings.EqualFold(response.FinishReason, "stop") || response.InputTokens <= 0 {
		return maileval.OwnerVote{}, errors.New("incomplete mail review")
	}
	return p.parseReview(stage, response.Text)
}

func (h ownerHypothesis) valid() bool {
	return slices.Contains(ownerTopicList, h.Topic) && slices.Contains(ownerLabelList, h.Work) &&
		slices.Contains(ownerLabelList, h.Action) && slices.Contains(ownerLabelList, h.Protection) &&
		slices.Contains([]string{ownerNoneLabel, ownerUnclear, mailPromise, mailRequest}, h.Kind)
}

func (p *ownerPass) parseReview(stage maileval.OwnerStage, text string) (maileval.OwnerVote, error) {
	body := ai.Unfence(text)
	if body != mailReply(text) {
		return maileval.OwnerVote{}, errors.New("expected a single mail review")
	}
	if stage == maileval.PrivacyStage {
		v := maileval.OwnerVote{Work: ownerAbstain, Action: ownerAbstain}
		switch body {
		case "1":
			v.Protection = mailActionYes
		case "0":
			v.Protection = mailActionNo
		default:
			return maileval.OwnerVote{}, errors.New("invalid privacy decision")
		}
		return v, nil
	}
	var h ownerHypothesis
	d := json.NewDecoder(strings.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(&h) != nil || !errors.Is(d.Decode(&struct{}{}), io.EOF) || !h.valid() {
		return maileval.OwnerVote{}, errors.New("invalid mail review")
	}
	p.clause = ""
	if stage != maileval.ContextStage && h.Action == mailActionYes && h.Kind == p.kind() && h.Clause != "" && strings.Count(p.input.Short.Current, h.Clause) == 1 {
		p.clause = activities.OriginalMailClause(p.authored, h.Clause, h.Kind)
	}
	return maileval.OwnerVote{Work: ownerLabel(h.Work), Protection: ownerLabel(h.Protection), Action: ownerLabel(h.Action), Topic: h.Topic}, nil
}
