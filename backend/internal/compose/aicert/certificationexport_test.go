// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import (
	"context"
	"errors"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
)

// The verdict rule's thresholds, reached by the certification page so its
// plain-words grading summary quotes the rule rather than restating it.
const (
	CertifiedPassPercent      = certifiedPassPercent
	CertifiedPassBoundPercent = certifiedPassBoundPercent
	CasePassPercent           = casePassPercent
	VetoPassPercent           = vetoPassPercent
	ConfidenceZ               = confidenceZ
	CertifiedMinRuns          = certifiedMinRuns
	MinJudgeScores            = minJudgeScores
)

// DefaultRepeats is each case's first round unless told otherwise, and
// AdaptiveRound/AdaptiveMaxRuns how a borderline case is extended.
const (
	DefaultRepeats  = defaultRepeats
	AdaptiveRound   = adaptiveRound
	AdaptiveMaxRuns = adaptiveMaxRuns
)

// ReaskBandMargin, ReaskDisagreement and MaxJudgeOpinions are when a run is
// graded again, and JudgeScoreSDFloor the least spread an average score's bound
// assumes.
const (
	ReaskBandMargin   = reaskBandMargin
	ReaskDisagreement = reaskDisagreement
	MaxJudgeOpinions  = maxJudgeOpinions
	JudgeScoreSDFloor = judgeScoreSDFloor
)

// CaseFallsShort says a case passed fewer than casePassPercent of its runs;
// the page counts the cases that do.
func CaseFallsShort(passed, runs int) bool { return passed*100 < casePassPercent*runs }

// MajorityNumerator and MajorityDenominator are the degraded pooled majority as
// a fraction, which the page says in words.
const (
	MajorityNumerator   = majorityNumerator
	MajorityDenominator = majorityDenominator
)

// BoundRung and RungsBound are the rungs a routed run certifies a task on, which
// the page reads to say which model answers a feature and which one it falls to.
type BoundRung = boundRung

// RecordMeasures is the one rule for which record grades a rung.
var RecordMeasures = recordMeasures

func RungsBound(routing ai.RoutingConfig, task ai.Task) []BoundRung {
	return boundLadder(routing, task)
}

// RouteStampPasses is how many scripted walks a route stamp takes.
var RouteStampPasses = stampPasses

// RouteRequests is what a route stamp digests for sc: each request its case's
// chain sends over the stamping passes.
func RouteRequests(ctx context.Context, sc Scenario, census *aitasks.Registry) ([]string, error) {
	rc, ok, err := routeCaseFor(sc, census)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("aicert: scenario " + sc.Name + " runs no chain")
	}
	return chainRequests(ctx, rc)
}
