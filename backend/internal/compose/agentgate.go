// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The ADR-0055 REST admission layer. Autonomy admission is
// transport-agnostic: a mutating REST call by an AGENT (Passport)
// principal resolves to the SAME 🟢/🟡 tier declared for its MCP tool twin
// and, when 🟡, stages the SAME approval a refused tool call would —
// approved work is redeemed by repeating the identical request with the
// X-Approval-Token header. The generated agentPolicies table (from the
// contract's x-mcp-tool / x-agent-access annotations) is the op→tier map;
// a mutating route with no entry is REFUSED for agents (fail-closed), and
// human-only governance operations (consent, DSR, pipeline/stage config,
// passport issuance) reject an agent outright — each would let a
// credential widen what a credential may do. Deciding an approval is not
// one of them (ADR-0055): a passport answers on its human's authority,
// bounded by the caps they lent, and never answers the proposal it made
// itself (approvals.agentMayDecide).
//
// Human callers never enter this path: their authority is RBAC at the
// store, and a human's direct call is itself the approval.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/margince/margince/backend/internal/compose/humanonlybody"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/platform/agentvolume"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

const approvalTokenHeader = "X-Approval-Token"

// maxGatedBody bounds what the gate buffers to hash and stage a proposed
// mutation; anything larger is not a plausible contract payload.
const maxGatedBody = 1 << 20

// gatedBodyLimit widens that bound to what the operation's tool takes in one
// call, which is wider only for a tool that carries a file.
func gatedBodyLimit(spec mcp.ToolSpec) int64 {
	return max(maxGatedBody, spec.MaxArgsBytes)
}

func agentGate(reg *agents.Registry, composed *Extensions, staging agents.Approvals, stages agents.StageResolver, records datasource.SystemOfRecordProvider, imports agents.Imports, tags agents.Tags, leadReasons agents.DisqualifyReasons, invitations agents.InvitationRoster, gate *auth.Gate) func(http.Handler) http.Handler {
	// ONE set of read-side dependencies for both questions this door asks of a
	// command: what tier it runs at, and what an approval of it would bind to.
	// They were two structs while the tier had its own table to feed.
	deps := restCommandDeps{records: records, invitations: invitations, stages: stages, channels: channelKinds{composed: composed}, imports: imports, tags: tags, leadReasons: leadReasons, language: reg.BaseLanguage()}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			p, ok := principal.Actor(ctx)
			if !ok || p.Type != principal.PrincipalAgent {
				next.ServeHTTP(w, r)
				return
			}
			// Before the passes below: a tool's in-process call lands here too,
			// and an area is held to the route whichever door reached it.
			shape := routeVerbShapes[r.Method+" "+chi.RouteContext(ctx).RoutePattern()]
			marks := humanonlybody.Marks{HumanOnly: shape.HumanOnly, AgentValues: shape.AgentValues}
			if refusedOutsideAreas(w, r, reg) || humanonlybody.Refused(w, r, marks, maxGatedBody) {
				return
			}
			if servedByTheRegistry(r) || admittedByTheTool(r) {
				next.ServeHTTP(w, r)
				return
			}
			if !mutatingMethod(r.Method) {
				refuseAgentRead(w, r, next, gate, reg)
				return
			}
			spec, resolve, pol, body, ok := prepareAgentGate(w, r, reg, deps)
			if !ok {
				return
			}
			ctx, err := gate.Admit(ctx, spec, resolve)
			r = r.WithContext(ctx)
			// The counters the gate just READ on this door are paid on it too, or
			// they are counters nothing increments: a credential that only ever
			// uses /v1 would sit at zero forever and no threshold could be
			// crossed. ADR-0055's claim is that both doors are governed alike,
			// and a bound enforced on one and unpaid on the other is not alike.
			//
			// Charged where the MCP door charges: the ceiling before anything
			// happens (and refusing what it cannot count), the act after it has.
			// Charged where the call is known to RUN, which is why the condition
			// below is the one the MCP door applies (registry.go: `err == nil &&
			// res.ApprovalID.IsZero()`) spelled for this transport.
			//
			// A call asserting an approval is NOT charged here, at EITHER tier.
			// Its token may be malformed, replayed or expired, and such a call
			// runs nothing — counting it would let a caller suspend its own
			// Passport by looping a token that opens nothing, since exhausting
			// MCP-SESS-CALLS is what suspends it for the window. Both arms charge
			// after the redemption succeeds instead (ChargeRedeemedCall, in
			// runAutoExecuted and in admitAgentCall's 🟡 default), where the
			// charge is absorbed rather than refused because the human's approval
			// has committed by then.
			if err == nil && presentedApprovalToken(r) == "" {
				if chargeErr := reg.ChargeAdmittedCall(ctx, spec); chargeErr != nil {
					httperr.Write(w, r, chargeErr)
					return
				}
			}
			admitAgentCall(w, r, next, admissionOutcome{
				staging: staging, pol: pol, body: body,
				commands: deps, err: err, spec: spec, registry: reg,
			})
		})
	}
}

// servedByTheRegistry reports a route whose handler runs its tool through
// Registry.Invoke, which admits the call itself. Admitting it here too would
// charge the agent twice and stage a confirm-first call twice.
func servedByTheRegistry(r *http.Request) bool {
	pattern := chi.RouteContext(r.Context()).RoutePattern()
	return agentPolicies[r.Method+" "+pattern].ServedBy == servedByRegistry
}

// refuseAgentRead answers a non-mutating agent call: its governance class
// first, then its volume.
//
// The order matters. `x-agent-access: human-only` says this route is never an
// agent's to read, and that answer must not depend on how much the agent has
// called today. A caller told it is over its ceiling would retry tomorrow
// against a route that will never be theirs.
//
// The ceiling binds both doors. A Passport that spent its window through the MCP
// surface must not keep reading the same records over /v1.
//
// The door that refuses on the ceiling also pays into it: an admitted read spends
// one call before the handler runs. A counter nothing increments bounds nobody,
// and a credential that only reads over /v1 would sit at zero.
func refuseAgentRead(w http.ResponseWriter, r *http.Request, next http.Handler, gate *auth.Gate, reg *agents.Registry) {
	if refusedAsHumanOnly(w, r) {
		return
	}
	if err := gate.AdmitRead(r.Context()); err != nil {
		httperr.Write(w, r, err)
		return
	}
	if err := reg.ChargeAdmittedRead(r.Context()); err != nil {
		httperr.Write(w, r, err)
		return
	}
	next.ServeHTTP(w, r)
}

// refusedAsHumanOnly applies x-agent-access to a NON-mutating agent call, and
// reports whether it answered the request itself. A read binds a passport as a
// mutation does. One marked human-only is refused, and so is one the table does
// not carry: every read a passport makes names its MCP verb.
func refusedAsHumanOnly(w http.ResponseWriter, r *http.Request) bool {
	pattern := chi.RouteContext(r.Context()).RoutePattern()
	pol, admitted := routeAdmitsAgents(r.Method, pattern)
	if admitted {
		return false
	}
	if pol.Op == "" {
		httperr.Write(w, r, fmt.Errorf(
			"agent gate: %s %s has no agent policy: %w", r.Method, pattern, apperrors.ErrPermissionDenied))
		return true
	}
	httperr.Write(w, r, fmt.Errorf(
		"agent gate: %s is %s: %w", pol.Op, pol.Access, apperrors.ErrPermissionDenied))
	return true
}

// routeAdmitsAgents asks whether an agent may call the route at all, and returns its policy, zero if none.
// Only a route under a tool policy admits one.
func routeAdmitsAgents(method, pattern string) (agentPolicy, bool) {
	pol, known := agentPolicies[method+" "+pattern]
	return pol, known && pol.Access == accessTool
}

// prepareAgentGate resolves the admission inputs for a mutating agent call:
// the op→tier policy for the route, its ToolSpec, the buffered body (reset
// onto the request for the downstream handler), and the lazy tier-resolver
// input. It writes the refusal and reports ok=false when the route is
// unknown, human-only, unresolvable, or over the body cap (fail-closed).
func prepareAgentGate(w http.ResponseWriter, r *http.Request, reg *agents.Registry, deps restCommandDeps) (mcp.ToolSpec, func() (mcp.TierResolverInput, error), agentPolicy, []byte, bool) {
	ctx := r.Context()
	// The generated table is keyed by the chi route pattern the contract
	// router registered; a mutating route it doesn't know is refused, never
	// admitted ungated (ADR-0055 §2).
	pattern := chi.RouteContext(ctx).RoutePattern()
	pol, admitted := routeAdmitsAgents(r.Method, pattern)
	if pol.Op == "" {
		httperr.Write(w, r, fmt.Errorf(
			"agent gate: %s %s carries no autonomy tier: %w", r.Method, pattern, apperrors.ErrPermissionDenied))
		return mcp.ToolSpec{}, nil, agentPolicy{}, nil, false
	}
	if !admitted {
		// human-only governance (the credential class: lending authority,
		// recording consent, moving what the tiers read) and the
		// session/bootstrap machinery: an agent principal is rejected
		// outright, whatever its scope or seat.
		httperr.Write(w, r, fmt.Errorf(
			"agent gate: %s is %s: %w", pol.Op, pol.Access, apperrors.ErrPermissionDenied))
		return mcp.ToolSpec{}, nil, agentPolicy{}, nil, false
	}
	spec, registered, ok := operationSpec(pol, reg)
	if !ok {
		// Two faults reach here and an operator fixes them in different
		// places: an unregistered verb is a registry/contract disagreement,
		// a tier mismatch is a resolver nobody wired.
		reason := "declares a dynamic tier with no resolvable tool"
		if !registered {
			reason = "declares an agent tool the registry does not serve"
		}
		httperr.Write(w, r, fmt.Errorf(
			"agent gate: %s %s: %w", pol.Op, reason, apperrors.ErrPermissionDenied))
		return mcp.ToolSpec{}, nil, agentPolicy{}, nil, false
	}
	body, err := readGatedBody(w, r, gatedBodyLimit(spec))
	if err != nil {
		httperr.Write(w, r, err)
		return mcp.ToolSpec{}, nil, agentPolicy{}, nil, false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return spec, tierInput(ctx, spec, pol, deps, r, body), pol, body, true
}

// readGatedBody reads the body the gate judges. A body over its limit, whether this
// one or the route's own ceiling, is told the limit that stopped it.
func readGatedBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if tooLarge, over := errors.AsType[*http.MaxBytesError](err); over {
		return nil, httperr.BodyTooLargeRefusal("the request body exceeds the " + httperr.Megabytes(tooLarge.Limit) + " limit; send a smaller one")
	}
	if err != nil {
		return nil, httperr.Validation("body", "unreadable", "the request body could not be read; send it again")
	}
	return body, nil
}

// admissionOutcome carries the result of the autonomy gate's Admit call
// (err) plus the fields needed to act on it.
type admissionOutcome struct {
	staging agents.Approvals
	// commands carries what a staged call's own resolver needs to answer for
	// itself, so the target the REST door stages is the one the tool door would
	// have staged for the same operation.
	commands restCommandDeps
	pol      agentPolicy
	body     []byte
	err      error
	// spec and registry are what the effect below is charged against — the
	// tool twin this call admitted as, and the surface that owns the counters.
	spec     mcp.ToolSpec
	registry *agents.Registry
}

// admitAgentCall dispatches a mutating agent call on the admission outcome:
// admitted 🟢 work runs (runAutoExecuted); a 🟡 refusal stages or redeems the
// approval; any other admission error is surfaced as-is.
//
// BOTH admitted arms redeem an X-Approval-Token the call presents, and each
// charges its own call ceiling once — the arms differ only in where that charge
// falls, because only one of them has a human's approval already committed
// behind it.
func admitAgentCall(w http.ResponseWriter, r *http.Request, next http.Handler, outcome admissionOutcome) {
	if outcome.registry != nil {
		if asked, applies := outcome.registry.AskToContinue(r.Context(), outcome.spec, outcome.err); applies {
			httperr.Write(w, r, asked)
			return
		}
	}
	switch {
	case outcome.err == nil:
		runAutoExecuted(w, r, next, outcome)
	case !errors.Is(outcome.err, apperrors.ErrRequiresApproval) || outcome.staging == nil:
		httperr.Write(w, r, outcome.err)
	default:
		stageOrRunReleased(w, r, next, outcome)
	}
}

// stageOrRunReleased is the 🟡 arm. A redemption reaches the handler and a
// fresh staging does not, so only a call that ran is charged.
func stageOrRunReleased(w http.ResponseWriter, r *http.Request, next http.Handler, outcome admissionOutcome) {
	var hold agents.EgressHold
	if presentedApprovalToken(r) != "" {
		var err error
		// Held before redemption, so a refusal spends no approval.
		if hold, err = outcome.registry.HoldEgress(r.Context(), outcome.spec); err != nil {
			httperr.Write(w, r, err)
			return
		}
		r = r.WithContext(agentvolume.WithEffectTally(r.Context()))
	}
	performed := &effectRecorder{ResponseWriter: w}
	ran := stageOrRedeem(performed, r, next, outcome.staging, outcome.commands, outcome.pol, outcome.body)
	hold.Settle(r.Context(), ran && performed.done())
	if !ran {
		return
	}
	// The redemption committed before the handler ran, so this charge is
	// absorbed rather than refused. See chargeCall's refusable.
	outcome.registry.ChargeRedeemedCall(r.Context(), outcome.spec)
	if performed.done() {
		outcome.registry.ChargeEffect(r.Context(), outcome.spec)
	}
}

// effectRecorder answers whether the handler behind this door actually
// performed the effect, which is the only thing worth charging.
//
// The status is the honest signal available here: this middleware forwards to a
// generated handler it cannot otherwise ask. A handler that writes no header at
// all answered 200 by the stdlib's own rule, so an unset status counts as done —
// the alternative would leave every 200-by-default mutation free.
type effectRecorder struct {
	http.ResponseWriter
	status int
}

func (e *effectRecorder) WriteHeader(status int) {
	e.status = status
	e.ResponseWriter.WriteHeader(status)
}

// Unwrap exposes the wrapped writer so http.NewResponseController still reaches
// the real connection through this layer — an embedded-only wrapper silently
// swallows Flush and SetWriteDeadline, which the MCP route depends on.
func (e *effectRecorder) Unwrap() http.ResponseWriter { return e.ResponseWriter }

// done reports a 2xx, and treats "no header written" as the 200 it is.
func (e *effectRecorder) done() bool {
	return e.status == 0 || (e.status >= http.StatusOK && e.status < http.StatusMultipleChoices)
}

// operationSpec resolves the ToolSpec the gate admits against. The
// contract annotation may only TIGHTEN the tool's declared tier (the
// A34/ADR-0026 tighten-only rule): an op annotated 🟡 stays 🟡 even where
// the verb's base tier is 🟢 (archive-by-DELETE over update_record). A
// verb with no registered tool is REFUSED, and a dynamic annotation without
// a registered dynamic tool likewise → fail closed.
//
// This function used to synthesize a spec for an unregistered verb, and that
// invention was the defect: it had to guess a cap, and the guess was `write`,
// so verbs that fetch the web or deliver to a counterparty ran on internal
// authority. There is nothing left to guess. Every verb the contract declares
// has a registered tool — TestEveryDeclaredToolVerbIsRegistered fails the build
// otherwise — so reaching this branch means the registry and the contract
// disagree at runtime, and refusing is the only honest answer to that.
// The second result reports whether a tool was registered at all, so the
// caller can name which of the two faults it met rather than blaming a tier
// resolver for a missing tool.
func operationSpec(pol agentPolicy, reg *agents.Registry) (spec mcp.ToolSpec, registered, ok bool) {
	spec, registered = reg.Spec(pol.Tool)
	if !registered {
		return mcp.ToolSpec{}, false, false
	}
	if pol.Tier == tierDynamic && spec.Tier != mcp.TierDynamic {
		return mcp.ToolSpec{}, true, false
	}
	if pol.Tier == tierConfirmationRequired && spec.Tier != mcp.TierConfirmationRequired {
		spec.Tier, spec.TierResolver = mcp.TierConfirmationRequired, nil
	}
	return spec, true, true
}

// tierInput supplies the lazy TierResolverInput for the admitted spec.
//
// A STATIC tier passes the body through: nothing is read to decide it, so there
// is no record for the input to describe. A DYNAMIC tier is answered by the
// operation's own command — the decode restCommands already performs is the one
// parse of this request, and the call it produces answers what the tier gate is
// shown (agents.DynamicTierInput). A second table keyed by the same operations
// used to answer this, and two tables free to disagree is how one door came to
// judge a deal move by its destination alone while the other judged both ends.
//
// Both faults the dynamic path can meet are answered by the CLOSURE rather than
// by a miss the caller reports: an operation with no decoder and a command that
// answers no tier are equally "this door cannot tell whether the call needs a
// human", and the gate refuses on the error rather than admitting at a tier
// nobody resolved.
func tierInput(ctx context.Context, spec mcp.ToolSpec, pol agentPolicy, deps restCommandDeps, r *http.Request, body []byte) func() (mcp.TierResolverInput, error) {
	if spec.Tier != mcp.TierDynamic {
		return func() (mcp.TierResolverInput, error) { return mcp.TierResolverInput{Args: body}, nil }
	}
	return func() (mcp.TierResolverInput, error) {
		decode, described := restCommands[pol.Op]
		if !described {
			return mcp.TierResolverInput{}, fmt.Errorf(
				"agent gate: %s decodes into no governed call, so nothing can say whether it needs a human: %w",
				pol.Op, apperrors.ErrPermissionDenied)
		}
		call, err := decode(pol, deps, r, body)
		if err != nil {
			return mcp.TierResolverInput{}, err
		}
		return agents.DynamicTierInput(ctx, call, body)
	}
}

func mutatingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}
