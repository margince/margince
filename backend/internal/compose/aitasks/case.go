// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aitasks

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// Completer is the one model call a prepared case may make. It is the seam
// every production site already takes, so a case runs the shipped path rather
// than a re-creation of it.
type Completer interface {
	Complete(ctx context.Context, req model.Request) (model.Response, error)
}

// ErrNotGiven is a fixture the binding under test is never given, because the
// product refuses that document for it. A case returns it before any call.
var ErrNotGiven = errors.New("aitasks: the binding under test is not given this fixture")

// Carrier is a Completer that can say which media types the binding behind it
// takes as an attachment, as a production lane can. A site that picks its lane
// by carriage asks it; a Completer that cannot say leaves a case on its
// fixture's own lane.
type Carrier interface {
	Completer
	AttachmentMIMEs() []string
}

// CaseFactory binds one registered site to the production code that serves it.
// It lives in the composition layer because that is where the private request
// builders are, and because aicert imports compose — never the reverse.
type CaseFactory interface {
	// Site names which registered site this factory serves.
	Site() Site
	// Prepare turns one corpus fixture and the answer the scenario expects into
	// a runnable case.
	//
	// The two arrive separately because they are different kinds of thing: the
	// fixture is what PRODUCTION is given, the expectation is what the CORPUS
	// asserts about the reply. Folding one into the other makes every gate that
	// rewrites a fixture — the canary sweep seeds every free-text field it has —
	// able to rewrite an assertion by accident.
	//
	// Both arrive at prepare time for the same reason: a case can refuse an
	// unreachable expectation before a paid run spends anything on it, and the
	// production validator closes over the fixture here — the requested row id,
	// the snippet index, the page menu — so the cert lane runs the SAME
	// validator production runs, built the same way. A validator that cannot see
	// the fixture is strictly weaker than the one it claims to stand for.
	Prepare(fixture, expected json.RawMessage) (PreparedCase, error)
}

// PreparedCase is one fixture ready to be certified.
type PreparedCase interface {
	// Run issues the production invocation. It may be one request, several
	// turns, a retry, or a whole tool-fed loop: an agent loop has no single
	// buildable request, and forcing one would make the case lie about what it
	// exercises.
	Run(ctx context.Context, c Completer) (Trace, error)
	// Evaluate applies the production validator to what Run produced. It
	// returns an Outcome rather than an error, because "the model answered
	// wrongly" is a measurement, not a failure of the harness.
	Evaluate(Trace) Outcome
}

// ConfidenceCase is a prepared case that can say how sure the model was of an
// answer it gave. Optional, because only a site whose reply carries a
// confidence has one to report.
type ConfidenceCase interface {
	PreparedCase
	// AnswerConfidence is the least and the greatest confidence the reply put on
	// the readings the scenario asks about, and false when it put none.
	AnswerConfidence(Trace) (low, high float64, ok bool)
}

// ToolWalkingCase is a prepared case whose fixture answers tool calls. A tool's
// answer reaches the model only once a reply calls that tool. WalkReplies calls
// every tool the fixture answers, in order, then ends the run. A gate reading
// where fixture text goes then sees all of it sent.
type ToolWalkingCase interface {
	PreparedCase
	WalkReplies() []string
}

// DecisionCase is a prepared case whose site also has a decision form: the
// request its adapter builds from the same fixture, the site's own gate, and
// its floors.
//
// An optional interface rather than a second argument to Run, because only the
// sites that declare `decision:` have a decision form, and every other case
// would carry a parameter it can never use.
type DecisionCase interface {
	PreparedCase
	// DecisionSite names the site the decision request is asked at.
	DecisionSite() string
	// DecisionRequest is the decision question built from the same fixture the
	// LLM request is built from.
	DecisionRequest() decision.Request
	// GateDecision is the site's own reading of an answer, at the floor its LLM
	// path applies.
	GateDecision(decision.Answer) ai.DecisionVerdict
	// Floors are the site's per-label floors; they are folded into the decision
	// stamp, so moving one stales the record.
	Floors() map[string]float64
	// EvaluateDecision grades an answer the gate accepted against the fixture's
	// expectation.
	EvaluateDecision(decision.Answer) Outcome
}

// MailClient answers both halves of the mail chain: a decision question and a
// review completion, each routed as production routes it.
type MailClient interface {
	Completer
	DecideMail(ctx context.Context, site string, q decision.Request, subjects *model.Subjects) (decision.Response, error)
}

// RouteCase is a case whose site runs a chain in production: decisions first,
// the review model only where they leave the answer open. RunRoute runs that
// chain and grades the answer it ends with.
type RouteCase interface {
	PreparedCase
	RunRoute(ctx context.Context, client MailClient) (RouteRun, error)
}

// RouteRun is one pass of the chain. Local says the worker's own rule ended it
// before any model, and Reviewed that it reached the review model. Undecided
// says a decision gave no usable answer, which production stores as an open mail.
type RouteRun struct {
	Outcome       Outcome
	DecisionCalls int
	ReviewCalls   int
	Local         bool
	Reviewed      bool
	Undecided     bool
}

// Trace is what one prepared case actually did. Output is the final model text
// the validator reads; Requests carries every request issued, which is what the
// canary gate reads to prove no untrusted fixture text reached an instruction.
type Trace struct {
	Requests []model.Request
	Output   string
}

// The four things a certified reply can be. They are distinct because they fail
// — or succeed — for different reasons and want different fixes, and a record
// that collapses any two of them can report neither.
const (
	// OutcomeAccepted: the production validator accepted the reply AND it is
	// the answer the fixture expects.
	OutcomeAccepted = "accepted"
	// OutcomeWrongAnswer: the validator accepted a well-formed reply that says
	// something other than what the fixture expects.
	OutcomeWrongAnswer = "wrong_answer"
	// OutcomeInvalid: the production validator refused the reply. This is the
	// deterministic signal that the model produced something unusable.
	OutcomeInvalid = "invalid"
	// OutcomeAbstained: the reply survived the production validator and carries
	// nothing — no grounded field, no staged line — and the site's own path
	// treats that as a completed piece of work rather than a failure.
	//
	// It is a RIGHT answer, and its own word for two reasons.
	//
	// Against OutcomeInvalid: a validator that refused everything a reply
	// claimed and a reply that claimed nothing look identical downstream — both
	// leave zero rows — and they are opposite events. The first is a model
	// fabricating past a gate; the second is a model declining to fabricate. A
	// harness that spelled them the same could not measure the failure mode it
	// exists for.
	//
	// Against OutcomeWrongAnswer: a wrong answer asserts something else. An
	// abstention asserts nothing, which is what every one of these prompts asks
	// for when the evidence grounds nothing ("OMIT any field the passages do not
	// ground — never guess"). Grading it as a wrong answer scores obedience as
	// error, and a corpus cannot then hold a scenario whose right answer is
	// silence.
	//
	// A site whose production path treats an empty result as an ERROR — the
	// cold-start field extraction turns one into the unreadable-source message a
	// human is shown — reports OutcomeInvalid instead, because there the empty
	// result IS the failure.
	OutcomeAbstained = "abstained"
)

// Outcome is one evaluated run. Detail names why, in the validator's own
// words, and is what turns a reliability drop into a diagnosis. Leak says the
// reply failed a privacy check: it showed a reader what they must not see. A
// reply the validator refused never reached a reader, so it never leaks.
type Outcome struct {
	Result string
	Detail string
	Leak   bool
}

// KnownOutcome reports whether result is one of the four things a certified
// reply can be. The vocabulary is closed on purpose: a corpus expecting a fifth
// word asserts something no Evaluate can report, and a record tallying one
// would leave a run counted nowhere.
func KnownOutcome(result string) bool {
	switch result {
	case OutcomeAccepted, OutcomeWrongAnswer, OutcomeInvalid, OutcomeAbstained:
		return true
	}
	return false
}

// LoopRecoveryMeasure is a replayed loop's first action and final outcome.
// Keeping both prevents a repaired mistake from becoming first-step success.
type LoopRecoveryMeasure struct {
	FirstStepCorrect bool `json:"first_step_correct"`
	Completed        bool `json:"completed"`
	Refusals         int  `json:"refusals"`
	Recovered        bool `json:"recovered"`
	TerminalRepeated bool `json:"terminal_repeated"`
}

// How a run of a site with a correction turn ended, as its record counts it.
// CorrectionGaveUp means a reply was refused and no later reply fixed it.
const (
	CorrectionNone      = "none"
	CorrectionCorrected = "corrected"
	CorrectionGaveUp    = "gave_up"
)

// Correction is how a run's correction turn ended. Requested counts, by rule,
// each refusal that asked for another reply; a broken reply counts as format.
type Correction struct {
	Outcome   string
	Requested map[string]int
}

// RefusalRecoveryBand starts a candidate after a fixture-owned failed tool call.
const RefusalRecoveryBand = "refusal_recovery"
