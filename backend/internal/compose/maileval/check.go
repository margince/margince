// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import "errors"

// OwnerCheck records the scores for sensitivity, action and a missing passage.
// Cited locates wording in the current message. It cannot verify an assignment.
type OwnerCheck struct {
	Protection, Action, Absent float64
	Cited                      bool
	Start, End                 int
}

type checkedMail struct {
	OwnerEvidence
	selective bool
}

func (e checkedMail) canCheck(stage OwnerStage) bool {
	switch stage {
	case ReviewStage:
		if !e.automatedOrUnknownRole() {
			return true
		}
		d := e.Decision
		return e.selective && e.Direction == labelInbound && d.Work == labelYes && d.Action == labelYes &&
			d.Protection != labelAbstain && !e.Flags.has("document", "forward")
	case ContextStage:
		return e.Role != labelUnknown || e.Flags["sent"] || e.selective && e.Flags["document"]
	case StrongStage:
		return e.Role == roleAuthor
	default:
		return false
	}
}

func (e checkedMail) checked(stage OwnerStage, request ownerRequest) (Ranking, error) {
	action := stage == ReviewStage
	if action && !e.automatedOrUnknownRole() && e.resolvedAction() {
		return e.rank(), nil
	}
	vote, check, err := e.readCheck(request, CheckStage, action)
	if err != nil {
		return Ranking{}, err
	}
	if action {
		return e.checkedAction(vote, check, request)
	}
	// A short reply can deliver the work even when both classifiers say no.
	if stage == ContextStage && vote.Work != labelYes && e.Flags["reply"] && !e.Flags["auto"] && valid(e.Role, roleDirect, "copy") {
		return e.fullReview(ContextStage, request)
	}
	e.Context = &vote
	result := e.rank()
	if e.forwardedLegalDocument() {
		result.Work = labelYes
	}
	result.Protection, err = e.checkedProtection(stage, result.Protection, check, request)
	if err != nil {
		return Ranking{}, err
	}
	return result, nil
}

func (e OwnerEvidence) forwardedLegalDocument() bool {
	return e.Role == roleAuthor && e.Flags["sent"] && e.Flags["document"] && e.Flags["forward"] && e.Flags["legal"]
}

func (e checkedMail) checkedProtection(stage OwnerStage, protection string, check OwnerCheck, request ownerRequest) (string, error) {
	if protection == labelYes {
		return protection, nil
	}
	if stage == StrongStage && e.Context.Work != labelYes {
		topic, err := request(TopicStage)
		if err != nil {
			return "", err
		}
		evidence := e
		evidence.Context = &topic
		if !evidence.valid() || topic.Action != labelAbstain || topic.Topic == "" {
			return "", errors.New("supply an independent topic without an action")
		}
		if evidence.protection() == labelYes {
			return labelYes, nil
		}
	}
	if check.Protection >= .8 || e.confirmsOrdinary() {
		return protection, nil
	}
	// Uncertain sensitivity and disputed direction cannot clear a private reply.
	if e.selective && e.Decision == nil && e.Flags["reply"] {
		return labelYes, nil
	}
	return privacyDecision(request)
}

func privacyDecision(request ownerRequest) (string, error) {
	privacy, err := request(PrivacyStage)
	if err != nil {
		return "", err
	}
	if privacy != (OwnerVote{Work: labelAbstain, Action: labelAbstain, Protection: privacy.Protection}) || !valid(privacy.Protection, "no", labelYes) {
		return "", errors.New("supply only a privacy decision")
	}
	return privacy.Protection, nil
}

func (e OwnerEvidence) confirmsOrdinary() bool {
	d := e.Decision
	return e.Context.Protection == "no" && d != nil && d.Protection == "no" && d.Confidence != nil && d.Confidence.Protection >= .85
}

func (e OwnerEvidence) resolvedAction() bool {
	d := e.Decision
	if e.indirect() {
		return d.Work == labelYes && d.Protection == labelYes
	}
	return e.Role == roleAuthor && e.Direction == labelOutbound && e.Flags["sent"] && e.Flags["followup"] &&
		!e.Flags.has("forward", "calendar") && d.Action == labelYes && d.Work == labelYes && d.Protection != labelAbstain
}

func (e checkedMail) validPassage(v OwnerVote, c OwnerCheck) bool {
	if c.Start == 0 && c.End == 0 {
		return true
	}
	return e.selective && v.Action == labelYes && !c.Cited && c.Absent == 0 && c.Start >= 0 && c.Start < c.End
}

func (e checkedMail) readCheck(request ownerRequest, stage OwnerStage, action bool) (OwnerVote, OwnerCheck, error) {
	v, err := request(stage)
	if err != nil {
		return OwnerVote{}, OwnerCheck{}, err
	}
	c := v.Check
	if c == nil || !v.validLabels() || v.Confidence != nil || !c.valid(action) || !action && v.Action != labelAbstain {
		return OwnerVote{}, OwnerCheck{}, errors.New("check the independent mail answers and evidence")
	}
	if !e.validPassage(v, *c) {
		return OwnerVote{}, OwnerCheck{}, errors.New("supply a valid passage for a positive candidate")
	}
	v.Check = nil
	return v, *c, nil
}

func (c OwnerCheck) valid(action bool) bool {
	if !(c.Protection > 0 && c.Protection <= 1) {
		return false
	}
	if !action {
		return c.Action == 0 && c.Absent == 0 && !c.Cited
	}
	return c.Action > 0 && c.Action <= 1 && c.Absent >= 0 && c.Absent <= 1 && (!c.Cited || c.Absent == 0)
}

func (e checkedMail) checkedAction(v OwnerVote, check OwnerCheck, request ownerRequest) (Ranking, error) {
	if e.automatedOrUnknownRole() && !e.confirmedCandidate(v, check) {
		return e.fullReview(ReviewStage, request)
	}
	if e.Flags["groupChoice"] && e.indirect() {
		return e.fullReview(ReviewStage, request)
	}
	if e.indirect() || e.Decision.Action == labelYes && v.Action == labelYes && check.Cited {
		e.Review = &v
		return e.rank(), nil
	}
	if e.Decision.Action != labelYes && (v.Action != "no" || check.Cited) {
		return e.fullReview(ReviewStage, request)
	}
	return e.checkPassage(v, check, request)
}

func (e checkedMail) checkPassage(v OwnerVote, check OwnerCheck, request ownerRequest) (Ranking, error) {
	loc, proof, err := e.readCheck(request, LocateStage, true)
	if err != nil {
		return Ranking{}, err
	}
	confirmed := proof.Cited && (v.Action == labelYes || loc.Action == labelYes)
	switch {
	case e.Decision.Action == labelYes && (confirmed || e.samePassage(check, proof)):
		v.Action = labelYes
	case loc.Action == "no" && e.rejectAction(v, check, proof):
		v.Action = "no"
	default:
		return e.fullReview(ReviewStage, request)
	}
	e.Review = &v
	return e.rank(), nil
}

func (e OwnerEvidence) noClause(a, b OwnerCheck) bool {
	if a.Cited || b.Cited {
		return false
	}
	if e.Decision.Action == labelAbstain && a.Absent > 0 && b.Absent > 0 && a.Action >= .5 && b.Action >= .5 {
		return true
	}
	if e.Role != roleDirect || e.Direction != labelInbound {
		return false
	}
	delivery := e.Flags["humanFile"] && e.Flags["authenticated"] && !e.Flags["reply"]
	if delivery && a.Action >= .5 && b.Action >= .5 {
		return true
	}
	return (a.Absent+b.Absent)/2 >= .95
}
