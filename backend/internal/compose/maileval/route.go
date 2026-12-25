// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"errors"
	"math"
)

// OwnerStage identifies the question whose answer a replay can use.
type OwnerStage string

// These names identify recorded calls across policy revisions.
const (
	DecisionStage OwnerStage = "decision"
	StrongStage   OwnerStage = "strong"
	ReviewStage   OwnerStage = "review"
	ContextStage  OwnerStage = "context"
	CheckStage    OwnerStage = "check"
	LocateStage   OwnerStage = "locate"
	PrivacyStage  OwnerStage = "privacy"
	TopicStage    OwnerStage = "topic"
)

// RouteOwnerMail replays archives with a first decision and one full review.
func RouteOwnerMail(e OwnerEvidence, directionDisputed bool, request func(OwnerStage) (OwnerVote, error)) (Ranking, error) {
	return replayOwnerMail(e, routingOptions{directionDisputed: directionDisputed}, request)
}

type ownerRequest func(OwnerStage) (OwnerVote, error)

type routingOptions struct {
	directionDisputed, checkFirst, selectiveReview bool
}

func replayOwnerMail(e OwnerEvidence, options routingOptions, request ownerRequest) (Ranking, error) {
	if request == nil {
		return routeOwnerStages(e, options, nil)
	}
	return routeOwnerStages(e, options, func(stage, _ OwnerStage) (OwnerVote, error) { return request(stage) })
}

// SelectOwnerMail shares the replay policy with the worker. The purpose
// identifies which review a narrower independent check must address.
func SelectOwnerMail(e OwnerEvidence, disputed bool, dispatch func(stage, purpose OwnerStage) (OwnerVote, error)) (Ranking, error) {
	return routeOwnerStages(e, routingOptions{directionDisputed: disputed, checkFirst: true, selectiveReview: true}, dispatch)
}

// Only skip when neither work nor a personal action is possible.
// A disputed calendar copy needs a participant or a reply to establish work.
func (e OwnerEvidence) fixedPartial(disputed bool) bool {
	if !e.Partial || e.LocalWork || e.LocalAssignment {
		return false
	}
	if !disputed {
		return !e.MayInclude && e.broadcast() && !e.listCorrespondence() && !e.Flags["privateListReply"]
	}
	return e.Flags["calendar"] && e.Direction == labelInbound && e.Role == labelUnknown &&
		!e.Flags.has("reply", "sent", "document")
}

// routeOwnerStages asks the privacy question when wording alone protects the
// mail. A disputed direction keeps the protection, because no vote can clear it.
func routeOwnerStages(e OwnerEvidence, options routingOptions, dispatch func(stage, purpose OwnerStage) (OwnerVote, error)) (Ranking, error) {
	if dispatch == nil || !options.selectiveReview || options.directionDisputed || e.Flags["confidential"] || !e.privacyCue() {
		return e.routeStages(options, dispatch)
	}
	asked, private := false, false
	ranking, err := e.routeStages(options, func(stage, purpose OwnerStage) (OwnerVote, error) {
		vote, err := dispatch(stage, purpose)
		asked, private = true, private || e.reportsPrivate(vote)
		return vote, err
	})
	if err != nil || !asked || private {
		return ranking, err
	}
	ranking.Protection, err = privacyDecision(func(stage OwnerStage) (OwnerVote, error) { return dispatch(stage, ContextStage) })
	if err != nil {
		return Ranking{}, err
	}
	return ranking, nil
}

func (e OwnerEvidence) routeStages(options routingOptions, dispatch func(stage, purpose OwnerStage) (OwnerVote, error)) (Ranking, error) {
	if !e.valid() || e.answered() {
		return Ranking{}, errors.New("provide valid local mail evidence without model votes")
	}
	if !e.Readable || e.fixedPartial(options.directionDisputed) {
		return e.rank(), nil
	}
	if dispatch == nil {
		return Ranking{}, errors.New("provide a source of mail votes")
	}

	// A disputed direction cannot support a model's claim about who owes work.
	if options.directionDisputed {
		return e.reviewStage(ContextStage, options, dispatch)
	}
	first, err := dispatch(DecisionStage, DecisionStage)
	if err != nil {
		return Ranking{}, err
	}
	e.Decision = &first
	if !e.valid() {
		return Ranking{}, errors.New("check the first mail decision")
	}
	if e.Flags[meetingNotesCue] {
		return e.routeNotes(dispatch)
	}
	if options.selectiveReview && !e.LocalAssignment {
		switch {
		case e.accessNotice() || e.Flags["deferredWork"]:
			return e.reviewNotice(dispatch)
		case e.needsRequestReview():
			return e.reviewRequest(dispatch)
		}
	}
	return e.routeOrdinary(options, dispatch)
}

func (e OwnerEvidence) answered() bool {
	return e.Decision != nil || e.Review != nil || e.Strong != nil || e.Context != nil
}

func (e OwnerEvidence) routeNotes(dispatch func(stage, purpose OwnerStage) (OwnerVote, error)) (Ranking, error) {
	if e.Decision.Work != labelAbstain && e.Decision.Protection != labelAbstain {
		return e.rank(), nil
	}
	return e.fullReview(ReviewStage, func(stage OwnerStage) (OwnerVote, error) { return dispatch(stage, ReviewStage) })
}

func (e OwnerEvidence) needsRequestReview() bool {
	return e.Flags.has("groupChoice", "operationalRequest", "confirmTerms", "recordedChange") ||
		e.Flags["verifyRequest"] && e.rank().Work == labelYes
}

func (e OwnerEvidence) reviewNotice(dispatch func(stage, purpose OwnerStage) (OwnerVote, error)) (Ranking, error) {
	result, err := e.fullReview(ReviewStage, func(stage OwnerStage) (OwnerVote, error) { return dispatch(stage, ReviewStage) })
	if err == nil && e.Decision.Protection == labelAbstain && result.Protection != labelYes {
		context, reviewErr := e.fullReview(ContextStage, func(stage OwnerStage) (OwnerVote, error) { return dispatch(stage, ContextStage) })
		if reviewErr != nil {
			return Ranking{}, reviewErr
		}
		result.Protection = context.Protection
	}
	return result, err
}

func (e OwnerEvidence) routeOrdinary(options routingOptions, dispatch func(stage, purpose OwnerStage) (OwnerVote, error)) (Ranking, error) {
	initial := e.rank()
	if options.selectiveReview && e.routineReply() {
		return initial, nil
	}
	if result, resolved := e.resolveFirst(initial); resolved {
		return result, nil
	}
	stage := e.followup(initial)
	if stage == "" {
		return initial, nil
	}
	return e.reviewStage(stage, options, dispatch)
}

func (e OwnerEvidence) reviewStage(stage OwnerStage, options routingOptions, dispatch func(stage, purpose OwnerStage) (OwnerVote, error)) (Ranking, error) {
	request := func(s OwnerStage) (OwnerVote, error) { return dispatch(s, stage) }
	mail := checkedMail{OwnerEvidence: e, selective: options.selectiveReview}
	if options.checkFirst && mail.canCheck(stage) {
		return mail.checked(stage, request)
	}
	return e.fullReview(stage, request)
}

func (e OwnerEvidence) fullReview(stage OwnerStage, request ownerRequest) (Ranking, error) {
	vote, err := request(stage)
	if err != nil {
		return Ranking{}, err
	}
	switch stage {
	case StrongStage:
		e.Strong = &vote
	case ReviewStage:
		e.Review = &vote
	case ContextStage:
		e.Context = &vote
	default:
		return Ranking{}, errors.New("unknown mail review stage")
	}
	if !e.valid() {
		return Ranking{}, errors.New("check the mail review vote")
	}
	return e.rank(), nil
}

func (e OwnerEvidence) followup(first Ranking) OwnerStage {
	d, f := e.Decision, e.Flags
	switch {
	case e.broadcast(), e.LocalAssignment:
		return ""
	case d.Action != "no":
		return ReviewStage
	case f["calendar"]:
		if d.Protection == labelAbstain || d.Work == labelYes && f["auto"] {
			return ContextStage
		}
		return ""
	case f["auto"] && d.Work == labelYes:
		return ReviewStage
	}
	return e.checkWork(first)
}

func (e OwnerEvidence) checkWork(first Ranking) OwnerStage {
	d, f := e.Decision, e.Flags
	switch {
	case first.Work == labelYes && first.Protection == labelYes && d.Work == labelYes:
		return ""
	case f["sent"] && f["thread"] && first.Work == labelYes && d.Work == "no":
		// Resolve disagreement about an authored thread before treating it as work.
		return StrongStage
	}
	return e.checkContext(first)
}

func (e OwnerEvidence) checkContext(first Ranking) OwnerStage {
	d, f := e.Decision, e.Flags
	switch {
	case first.Protection == labelAbstain, f["signature"], f["document"] && f.has("service", "reply"):
		return ContextStage
	case f["reply"] && !f["forward"] && (first.Work != labelYes || e.Role == roleAuthor):
		return ContextStage
	case e.Role == labelUnknown && f["authenticated"] && !f.has("auto", marketingCue) &&
		first.Protection != labelYes && d.Work == "no":
		return ContextStage
	}
	return ""
}

// RouteSample includes the cost of existing jobs for this same batch.
type RouteSample struct {
	CheckFirst, SelectiveReview bool
	RetainedMicros              int64
	Rows                        []RouteRecord
}

// RouteRecord keeps the votes separate from the facts available before inference.
type RouteRecord struct {
	Local OwnerEvidence
	// Preference records the resolved first-pass match without retaining the reader’s words.
	Preference        string
	DirectionDisputed bool
	Calls             map[OwnerStage]RecordedCall
}

// RecordedCall includes every attempt, even if only the last supplied the vote.
type RecordedCall struct {
	Vote     *OwnerVote
	Attempts []Attempt
}

// RouteReport records the chosen stages so a replay can audit each charge.
type RouteReport struct {
	RetainedMicros, ExtraLimitMicros, ExtraMicros, TotalMicros int64
	Attempts                                                   int
	Routes                                                     [][]OwnerStage
	Rankings                                                   []Ranking
}

func (row RouteRecord) validateCalls(checkFirst bool) error {
	if !valid(row.Preference, "", "no", labelYes) {
		return errors.New("invalid recorded work preference")
	}
	if !row.Local.Readable && len(row.Calls) > 0 {
		return errors.New("cannot supply calls for unreadable mail")
	}
	for stage := range row.Calls {
		switch stage {
		case DecisionStage, StrongStage, ReviewStage, ContextStage:
		case CheckStage, LocateStage, PrivacyStage, TopicStage:
			if !checkFirst {
				return errors.New("enable checks for the entire mail sample")
			}
		default:
			return errors.New("unknown recorded mail stage")
		}
	}
	return nil
}

// ReplayOwnerRoutes charges every attempt of each requested stage, including
// failed retries. An incomplete archive cannot demonstrate a saving.
func ReplayOwnerRoutes(sample RouteSample) (RouteReport, error) {
	base := sample.RetainedMicros
	limit := base / 4
	if sample.SelectiveReview {
		if !sample.CheckFirst {
			return RouteReport{}, errors.New("enable checks before selecting reviews")
		}
		limit = base / 5
	}
	if len(sample.Rows) == 0 || base <= 0 || base > math.MaxInt64-limit {
		return RouteReport{}, errors.New("provide mail and a positive retained cost that fits the budget")
	}
	report := RouteReport{RetainedMicros: base, ExtraLimitMicros: limit}
	var charges Usage
	for _, row := range sample.Rows {
		if err := row.validateCalls(sample.CheckFirst); err != nil {
			return RouteReport{}, err
		}
		stages := make([]OwnerStage, 0, 2)
		options := routingOptions{
			directionDisputed: row.DirectionDisputed,
			checkFirst:        sample.CheckFirst,
			selectiveReview:   sample.SelectiveReview,
		}
		// A recorded inclusion proves that the reader had a rule to include with.
		row.Local.MayInclude = row.Local.MayInclude || row.Preference == labelYes
		ranking, err := replayOwnerMail(row.Local, options, func(stage OwnerStage) (OwnerVote, error) {
			call := row.Calls[stage]
			if call.Vote == nil || len(call.Attempts) == 0 {
				return OwnerVote{}, errors.New("supply the requested vote and its full attempt history")
			}
			charges.addAttempts(call.Attempts)
			if charges.Unpriced != 0 || charges.KnownMicros > report.ExtraLimitMicros {
				return OwnerVote{}, errors.New("routed mail costs are unknown or exceed the sample budget")
			}
			stages = append(stages, stage)
			return *call.Vote, nil
		})
		if err != nil {
			return RouteReport{}, err
		}
		if len(stages) > 0 && stages[0] == DecisionStage && !row.Local.LocalWork && !row.Local.VerifiedNotice && !row.Local.Flags.has("service", meetingNotesCue) {
			ranking.Work = PreferredWork(ranking.Work, ranking.ActionCandidate, row.Preference, row.Local.Partial)
		}
		report.Routes = append(report.Routes, stages)
		report.Rankings = append(report.Rankings, ranking)
	}
	report.Attempts = charges.Attempts
	report.ExtraMicros = charges.KnownMicros
	report.TotalMicros = base + charges.KnownMicros
	return report, nil
}

func (e OwnerEvidence) reviewRequest(dispatch func(stage, purpose OwnerStage) (OwnerVote, error)) (Ranking, error) {
	request := func(stage OwnerStage) (OwnerVote, error) { return dispatch(stage, ReviewStage) }
	mail := checkedMail{OwnerEvidence: e, selective: true}
	vote, check, err := mail.readCheck(request, CheckStage, true)
	if err != nil {
		return Ranking{}, err
	}
	confirmed := vote.Work == labelYes && vote.Action == labelYes && check.Action >= .85 && (check.Cited || check.End > check.Start)
	rejected := vote.Work == labelYes && e.Decision.Action == "no" && vote.Action == "no" && check.Absent >= .9 && !check.Cited && check.End == 0
	if confirmed || rejected {
		e.Review = &vote
		result := e.rank()
		mail.Context = &vote
		result.Protection, err = mail.checkedProtection(ReviewStage, result.Protection, check, request)
		return result, err
	}
	result, err := e.fullReview(ReviewStage, request)
	if vote.Protection == labelYes && err == nil {
		result.Protection = labelYes
	}
	return result, err
}
