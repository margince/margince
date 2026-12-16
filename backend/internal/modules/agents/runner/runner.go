// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package runner is the Surface-B reason-act-observe loop
// (architecture/07): the model PROPOSES, the governed tool surface
// DECIDES. The runner reaches every action through the same
// Registry.Invoke an inbound A2 agent hits — no back door, no
// privileged registry, one audit stream (the two-directions invariant,
// ADR-0009 Decision 5). A 🟡 refusal suspends the run on the staged
// approval; scope and budget refusals are fed back as observations so
// the model re-plans within authority.
package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
	"github.com/margince/margince/backend/internal/shared/ports/model"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// Invoker is the runner's ONLY path to an action: the governed tool
// surface. agents.Registry satisfies it; nothing else may.
type Invoker interface {
	Invoke(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error)
	// Runnable is the catalog this caller may invoke: the scope-filtered set,
	// listed externally or not. The job's allowlist narrows it to what the run
	// is shown. A verb the passport cannot spend would only be refused, and the
	// whole listing rides in the system prompt, which elision never touches.
	Runnable(ctx context.Context) []mcp.ToolSpec
	// Specs is the WHOLE catalog, and it is a separate question. It names which
	// tools an observation may be attributed to, which is about what already
	// happened rather than what may be chosen next — see sourceVocabulary.
	Specs() []mcp.ToolSpec
	// Explain is what the run's model is told about a refused call. A fault no
	// taxonomy recognises is one fixed sentence.
	Explain(ctx context.Context, tool string, err error) string
}

// Meta names the model identity a completion was served with — the
// RUNNER-AC-4 replay evidence the trace step records.
type Meta struct {
	ModelID string
	Tier    string
	// Reject reports that the runner refused this reply, so a brain that keeps
	// answers never serves it again. Nil for a brain that keeps none.
	Reject func()
}

// Brain is one completion call. Compose adapts ai.Router into this so
// the runner rides tiered routing, budget bands and secret-stripping
// without importing a sibling module; Meta carries the served model
// identity so the trace records what answered without re-calling it.
type Brain interface {
	Complete(ctx context.Context, req model.Request) (model.Response, Meta, error)
	// PromptWindow is the largest prompt the provider currently bound to this
	// lane will carry, in tokens, or 0 for a binding with no limit worth
	// eliding a transcript against.
	//
	// It belongs on THIS interface because the window is a property of whatever
	// answers the call, which is exactly what Brain hides. Asked per step and
	// not once per run: a routing rebind or a budget demotion changes the
	// answer between two steps of one run, and a prompt sized for a provider no
	// longer serving it is the case that overflows.
	PromptWindow() int
}

type Outcome string

const (
	OutcomeCompleted        Outcome = "completed"
	OutcomeDegraded         Outcome = "degraded"
	OutcomeAwaitingApproval Outcome = "awaiting_approval"
)

// Result is what a run produced. Degraded runs still carry the best
// partial state (§4 — budget exhaustion is not a crash), and a
// suspended run carries everything needed to resume.
type Result struct {
	Outcome       Outcome
	Final         json.RawMessage
	DegradeReason string
	// DegradeCause is the underlying error behind DegradeReason, and it is for
	// an OPERATOR surface only: it carries the model provider's own message and
	// the parser's, so it is never persisted to agent_run.degrade_reason and
	// never serialized to a client. Empty when the runner authored the whole
	// reason — a budget guarantee has no cause but itself.
	DegradeCause string
	Pending      *Pending
	Steps        []Step
	StepsUsed    int
	OutputTokens int
	calls        []Call
}

// NothingToJudge is the result of a run closed before its first model call,
// because its goal had nothing to work on. summary is what the rail shows.
func NothingToJudge(summary string) (Result, error) {
	final, err := json.Marshal(struct {
		Summary string `json:"summary"`
	}{summary})
	if err != nil {
		return Result{}, fmt.Errorf("runner: marshal the nothing-to-judge summary: %w", err)
	}
	return Result{Outcome: OutcomeCompleted, Final: final, Steps: []Step{}}, nil
}

// Step is one trace entry: proposal → admission outcome → observation,
// plus the model identity and per-step spend the run was served with. The
// ordered list is the §6 replayable record — RUNNER-AC-4 requires it to
// reconstruct model identity WITHOUT re-calling the model.
type Step struct {
	// TerminalRefusal is the runner's own permanent-refusal decision.
	TerminalRefusal bool `json:"terminal_refusal,omitempty"`
	Tool            string
	Args            json.RawMessage
	Observation     string
	ModelID         string
	Tier            string
	TokensIn        int
	TokensOut       int
	Admission       string // "executed" | AdmissionRefused | "staged" | "rejected"
}

// Pending snapshots a run suspended on a 🟡 staging: the approval to
// watch, the exact call to re-submit, the window to resume from, and
// the budget already consumed (the resumed run continues the SAME
// budget — suspension is not a refill).
type Pending struct {
	ApprovalID ids.ApprovalID
	Tool       string
	Args       json.RawMessage
	Window     []model.Message
	// Fence is the boundary the window's untrusted spans were written
	// with. It travels WITH the window: a resumed run that minted a
	// fresh marker would be telling the model to honour a boundary its
	// own stored text does not carry.
	Fence promptfence.Fence
	// TranscriptVersion records the rules the stored Window's spans were
	// written under. The fence alone does not say whether they hold: a
	// transcript bounded with Wrap rather than WrapAuthored carries a marker
	// the model was free to close, so it may ALREADY contain prompt-voice
	// text inside what looks like a span. Absent (zero) means it predates
	// that fix and cannot be told apart from an escaped one after the fact.
	TranscriptVersion int
	StepsUsed         int
	OutputTokens      int
	// Calls carries what the job's outcome check has read so far, so a resumed
	// run is judged on its whole history. Empty for a job with no check.
	Calls []Call `json:"calls,omitempty"`
}

// neutralisedObservations is the current transcript version: every observation
// bounded with [promptfence.Fence.WrapAuthored], so nothing the model wrote can
// end its own span. Bump this whenever a change makes an OLD transcript unsafe
// to resume — the resume path refuses anything older rather than guessing.
const neutralisedObservations = 1

type Runner struct {
	tools Invoker
	brain Brain
}

func New(tools Invoker, brain Brain) *Runner {
	return &Runner{tools: tools, brain: brain}
}

// Run executes a fresh job until terminal answer, suspension, or a
// budget guarantee fires.
func (r *Runner) Run(ctx context.Context, job Job) (Result, error) {
	ctx = principal.WithUnattended(ctx)
	if len(job.Tools) == 0 {
		return r.degrade(Result{}, unscopedJobReason), nil
	}
	admitted := r.tools.Runnable(ctx)
	if missing := unfundedTools(job, admitted); len(missing) > 0 {
		// Before the first completion, so a misconfigured agent costs no
		// model spend on its way to failing.
		return r.degrade(Result{}, "this agent's passport does not admit "+
			strings.Join(missing, ", ")+" — grant the scope those tools need, or narrow the agent's catalog entry"), nil
	}
	win := newWindow(job, job.Narrow(admitted), r.tools.Specs())
	return r.loop(ctx, job, win, Result{})
}

// Decision is a human approval outcome fed back into a suspended run.
type Decision struct {
	Pending  Pending
	Approved bool
}

// Resume continues a suspended run. Approved: the identical staged call
// is re-submitted with the approval id — the gate re-validates against
// the CURRENT target (version skew rejects; the world cannot have
// silently changed under an approved diff). Rejected: the refusal is
// observed and the model re-plans without that action.
func (r *Runner) Resume(ctx context.Context, job Job, dec Decision) (Result, error) {
	ctx = principal.WithUnattended(ctx)
	if len(job.Tools) == 0 {
		return r.degrade(Result{StepsUsed: dec.Pending.StepsUsed, OutputTokens: dec.Pending.OutputTokens},
			unscopedJobReason), nil
	}
	admitted := r.tools.Runnable(ctx)
	// The same shortfall check Run makes, at the same strength. A resumed run
	// whose entry the passport can no longer fund is as misconfigured as a
	// fresh one, and a half-authorised resume is the worse of the two: it
	// carries a transcript that reads like progress.
	if missing := unfundedTools(job, admitted); len(missing) > 0 {
		return r.degrade(Result{StepsUsed: dec.Pending.StepsUsed, OutputTokens: dec.Pending.OutputTokens},
			"this agent's passport does not admit "+strings.Join(missing, ", ")+
				" — the run cannot resume under an entry its passport cannot fund"), nil
	}
	win, err := windowFromSnapshot(job, job.Narrow(admitted), r.tools.Specs(),
		dec.Pending.Window, dec.Pending.Fence, dec.Pending.TranscriptVersion)
	if err != nil {
		return Result{}, err
	}
	carried := Result{StepsUsed: dec.Pending.StepsUsed, OutputTokens: dec.Pending.OutputTokens, calls: dec.Pending.Calls}

	if !dec.Approved {
		win.observeThen(dec.Pending.Tool, "", "the human REJECTED this proposed action; re-plan without it")
		// A rejection is a human action, not a model call: ModelID/Tier stay
		// empty and tokens zero — the trace records honestly that no model
		// served this step.
		carried.Steps = append(carried.Steps, Step{
			Tool: dec.Pending.Tool, Args: dec.Pending.Args, Observation: "rejected by human",
			Admission: "rejected",
		})
		return r.loop(ctx, job, win, carried)
	}

	args, err := withApprovalID(dec.Pending.Args, dec.Pending.ApprovalID)
	if err != nil {
		return Result{}, err
	}
	// The allowlist is re-checked HERE and not only in the loop. A staged
	// call redeems before the resumed loop takes its first step, so a tool
	// the catalog entry no longer names would otherwise execute on the
	// strength of an approval granted while it still did. The human's yes
	// authorised an action, never an authority that outlives the entry —
	// the same posture Resume already takes when the passport died while
	// the run was parked.
	out, err := r.invokePermitted(ctx, job, dec.Pending.Tool, args)
	observation, recorded := string(out), string(out)
	admission := "executed"
	if err != nil {
		// Version skew, expiry, or any other redemption failure is an
		// observation, not a crash: the model re-plans against current
		// state (a re-staging is a fresh human decision). The step records
		// "refused" — replay must never claim a mutation that the gate did
		// not apply.
		observation = "approved action could not be applied: " + r.refusalText(ctx, dec.Pending.Tool, err)
		recorded = "approved action could not be applied: " + err.Error()
		admission = AdmissionRefused
	} else {
		carried.recordCall(job, dec.Pending.Tool, dec.Pending.Args, out)
	}
	win.observe(dec.Pending.Tool, observation)
	// The approved staged call redeems here with no fresh model completion —
	// the model identity was recorded on the step that proposed it before
	// suspension, so this redemption step leaves ModelID/Tier empty and
	// tokens zero rather than re-attributing a call that never happened.
	carried.Steps = append(carried.Steps, Step{
		Tool: dec.Pending.Tool, Args: dec.Pending.Args, Observation: truncate(recorded),
		Admission: admission,
	})
	return r.loop(ctx, job, win, carried)
}

// consecutiveInvalidLimit ends a run whose model cannot produce a valid
// step: retry-with-error-feedback twice, then degrade honestly
// (ai-operational-spec §5.2 — never a partial fabrication).
const consecutiveInvalidLimit = 3

// raisedOutputCeiling is the one larger cap a step cut off at the ordinary
// ceiling is retried with. It mirrors the reasoning-output size the AI module
// uses for its own long answers; a module may not import that sibling.
const raisedOutputCeiling = 8192

// maxToolNameLen bounds a proposed tool name. Generous next to the longest
// registered name, short enough that the field cannot carry prose.
const maxToolNameLen = 64

func (r *Runner) loop(ctx context.Context, job Job, win *window, acc Result) (Result, error) {
	budget := job.Budget.withDefaults()
	retry := newOutputRetry()
	for {
		if err := ctx.Err(); err != nil {
			// Wall clock is the third guarantee (§4): the scheduler cancels
			// the context and the loop unwinds here.
			return r.degradeFromCause(acc, job, reasonWallClockExceeded, err), nil
		}
		if acc.StepsUsed >= budget.MaxSteps {
			return r.degrade(acc, reasonStepBudgetExhausted), nil
		}
		if acc.OutputTokens >= budget.MaxOutputTokens {
			return r.degrade(acc, reasonOutputTokenBudgetExhausted), nil
		}
		acc.StepsUsed++

		callCap := min(budget.MaxOutputTokens-acc.OutputTokens, retry.ceiling)
		if job.Home != nil && acc.StepsUsed == budget.MaxSteps {
			callCap = budget.MaxOutputTokens - acc.OutputTokens
		}
		req, err := job.request(ctx, win, callCap, r.brain.PromptWindow(), acc.StepsUsed)
		if err != nil {
			return Result{}, err
		}
		resp, meta, err := r.brain.Complete(ctx, req)
		if err != nil {
			if job.Home != nil {
				return Result{}, fmt.Errorf("review provider: %w", err)
			}
			return r.degradeFromCause(acc, job, modelCallReason(err), err), nil
		}
		acc.OutputTokens += resp.OutputTokens

		step, parseErr := job.parse(resp.Text, acc.StepsUsed)
		if parseErr != nil {
			if meta.Reject != nil {
				meta.Reject()
			}
			if reason, giveUp := retry.refuse(win, callCap, resp, parseErr); giveUp {
				return r.degradeFromCause(acc, job, reason, parseErr), nil
			}
			continue
		}
		retry.accepted()

		if step.Final != nil {
			refused, err := refuseFinal(job, win, acc.calls, meta)
			if err != nil {
				return Result{}, err
			}
			if refused {
				continue
			}
			acc.Outcome = OutcomeCompleted
			acc.Final = step.Final
			return acc, nil
		}

		var parked bool
		acc, parked = r.applyStep(ctx, job, win, acc, step, meta, resp)
		if parked {
			return acc, nil
		}
	}
}

func (r *Runner) applyStep(ctx context.Context, job Job, win *window, acc Result, step modelStep, meta Meta, resp model.Response) (Result, bool) {
	out, err := r.invokePermitted(ctx, job, step.Tool, step.Args)
	if job.Home != nil && err == nil {
		if len(out) > 16000 || requestTokens(win.system, win.schema, win.msgs)+len(out)/4+256 > HomeInputLimit {
			out = json.RawMessage(`{"omitted":"record too large to inspect, treat as unknown"}`)
		}
		out = json.RawMessage(job.Home.Observation(string(out)))
	}
	var staged *workflow.StagedApprovalError
	switch {
	case errors.As(err, &staged) && staged.AlreadyApproved:
		// A human has ALREADY answered this exact call, so there is nothing
		// to wait for — and waiting here strands the run for good: a
		// suspended run is resumed by the approval.decided event
		// (compose/runnerservice.go), which for this approval fired before
		// this step ever ran. Spend it now, exactly as Resume spends the
		// decision it was woken for.
		out, err = r.retryWithApproval(ctx, job, step, staged.ApprovalID)
		if err == nil {
			acc.recordCall(job, step.Tool, step.Args, out)
			win.observe(step.Tool, string(out))
			acc.Steps = append(acc.Steps, Step{
				Tool: step.Tool, Args: step.Args, Observation: truncate(string(out)),
				ModelID: meta.ModelID, Tier: meta.Tier, TokensIn: resp.InputTokens, TokensOut: resp.OutputTokens,
				Admission: "executed",
			})
			return acc, false
		}
		// The release did not hold after all — the decision lapsed, the
		// target moved, the passport died. That is a refusal the model can
		// re-plan around, not a run to park on an id nothing will resume.
		acc.Steps = append(acc.Steps, observeRefusal(win, step, r.refusalText(ctx, step.Tool, err), err, meta, resp))
	case errors.As(err, &staged):
		// 🟡 mid-loop: the proposal is durably staged; suspend, never
		// block (§5). The snapshot makes the run resumable.
		return suspend(acc, staged.ApprovalID, step, win, meta, resp), true
	case err != nil:
		// Refusals (scope, tier, seat, unknown tool, bad args) feed
		// back as observations — the model learns it cannot do that
		// and re-plans; agent ≤ human holds without the loop knowing
		// the policy.
		acc.Steps = append(acc.Steps, observeRefusal(win, step, r.refusalText(ctx, step.Tool, err), err, meta, resp))
	default:
		acc.recordCall(job, step.Tool, step.Args, out)
		win.observe(step.Tool, string(out))
		acc.Steps = append(acc.Steps, Step{
			Tool: step.Tool, Args: step.Args, Observation: truncate(string(out)),
			ModelID: meta.ModelID, Tier: meta.Tier, TokensIn: resp.InputTokens, TokensOut: resp.OutputTokens,
			Admission: "executed",
		})
	}
	return acc, false
}

// suspend records the staged proposal and the state a Resume needs: the
// transcript, the boundary that transcript's untrusted spans were written
// with, and the budget already spent — suspension is not a refill.
func suspend(acc Result, approvalID ids.ApprovalID, step modelStep, win *window, meta Meta, resp model.Response) Result {
	acc.Outcome = OutcomeAwaitingApproval
	acc.Steps = append(acc.Steps, Step{
		Tool: step.Tool, Args: step.Args, Observation: "staged for approval " + approvalID.String(),
		ModelID: meta.ModelID, Tier: meta.Tier, TokensIn: resp.InputTokens, TokensOut: resp.OutputTokens,
		Admission: "staged",
	})
	acc.Pending = &Pending{
		ApprovalID:        approvalID,
		Tool:              step.Tool,
		Args:              step.Args,
		Window:            win.snapshot(),
		Fence:             win.fence,
		TranscriptVersion: neutralisedObservations,
		StepsUsed:         acc.StepsUsed,
		OutputTokens:      acc.OutputTokens,
		Calls:             acc.calls,
	}
	return acc
}

// retryWithApproval re-makes one step's call presenting the approval a human has
// already granted for it, through the same allowlisted door every other call in
// this package takes — an approved id is authority to perform an action, never
// authority to reach a verb this run's catalog entry does not name.
func (r *Runner) retryWithApproval(ctx context.Context, job Job, step modelStep, id ids.ApprovalID) (json.RawMessage, error) {
	args, err := withApprovalID(step.Args, id)
	if err != nil {
		return nil, err
	}
	return r.invokePermitted(ctx, job, step.Tool, args)
}

// withApprovalID re-forms the staged call with the redemption id — the
// same canonical bytes plus approval_id, exactly what a human-driven
// retry would send.
func withApprovalID(args json.RawMessage, id ids.ApprovalID) (json.RawMessage, error) {
	var m map[string]any
	if err := json.Unmarshal(args, &m); err != nil {
		return nil, fmt.Errorf("runner: pending args: %w", err)
	}
	m["approval_id"] = id.String()
	return json.Marshal(m)
}

// traceObservationLimit bounds trace observations: the trace is a record of
// what happened, not a second copy of every payload.
const traceObservationLimit = 2000

// truncationMarker names the elision, and its own length counts against the
// cap — a caller reserving room for a suffix has to reserve for this too.
const truncationMarker = "…[truncated]"

// truncate bounds one trace observation at the default limit.
func truncate(s string) string { return truncateTo(s, traceObservationLimit) }

// truncateTo bounds s so the RESULT is at most limit bytes, marker included —
// which is what lets a caller reserve room for a suffix inside the same cap
// rather than overrun it. The bound holds for every limit, including one too
// small to carry the marker: a function that exists to enforce a cap must not
// exceed it while saying it does.
func truncateTo(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	if limit <= len(truncationMarker) {
		// No room to say "elided" without breaking the bound; the bound wins.
		return textcut.Bytes(s, limit)
	}
	return textcut.Bytes(s, limit-len(truncationMarker)) + truncationMarker
}
