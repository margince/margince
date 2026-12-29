// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// ToolGate answers whether a Gated tool exists for the caller in ctx. A tool it
// refuses is neither listed nor callable, and a call by name gets the same
// answer as a name that was never registered.
type ToolGate func(ctx context.Context) bool

// WithToolGate injects the predicate that decides who a Gated tool exists for.
// The tool list and the call path read the same predicate.
func WithToolGate(gate ToolGate) RegistryOption {
	return func(r *Registry) { r.toolGate = gate }
}

func (r *Registry) offersGated(ctx context.Context) bool {
	return r.toolGate != nil && r.toolGate(ctx)
}

// gatedFor lists the Gated tools the gate offers this caller. Runnable skips
// them, so a scheduled run never holds one.
func (r *Registry) gatedFor(ctx context.Context, all []mcp.ToolSpec) []mcp.ToolSpec {
	var out []mcp.ToolSpec
	for _, spec := range all {
		if r.gateAdmits(ctx, spec) {
			out = append(out, r.asSeenBy(ctx, spec))
		}
	}
	return out
}

// gateAdmits reports a Gated tool the gate offers this caller.
func (r *Registry) gateAdmits(ctx context.Context, spec mcp.ToolSpec) bool {
	p, _ := principal.Actor(ctx)
	return spec.Gated && invocableByCaller(ctx, spec) && auth.AreasAdmit(p, spec) && r.permitsGated(ctx, spec)
}

// assertGatedShape refuses a Gated tool that is listed: the tool list and the
// operator console skip only Unlisted tools, so the gate would hide nothing.
func assertGatedShape(spec mcp.ToolSpec) {
	if spec.Gated && !spec.Unlisted {
		//craft:ignore panic-in-domain composition-time registration assertion — fires only while cmd wiring runs, never on a request path
		panic(fmt.Sprintf("crmagents: %s is Gated but listed; a Gated tool must be Unlisted, or every caller sees it", spec.Name))
	}
}

// assertProtocolOnlyShape holds ProtocolOnly to what it is for. The flag skips
// both REST parity gates. It is refused on a listed tool, and on a tool that
// names a REST route it should be held to.
func assertProtocolOnlyShape(spec mcp.ToolSpec) {
	if !spec.ProtocolOnly {
		return
	}
	if !spec.Gated || !spec.Unlisted || spec.OpenAPIOp != "" {
		//craft:ignore panic-in-domain composition-time registration assertion — fires only while cmd wiring runs, never on a request path
		panic(fmt.Sprintf("crmagents: %s is ProtocolOnly, which needs Gated, Unlisted and no OpenAPIOp: "+
			"a verb with a REST route is held to it, and a listed verb is not a protocol probe", spec.Name))
	}
}

// WithGatedAccess narrows the evaluation audience separately for each operation.
func WithGatedAccess(check func(context.Context, mcp.ToolSpec) bool) RegistryOption {
	return func(r *Registry) { r.gatedAccess = check }
}

func (r *Registry) permitsGated(ctx context.Context, spec mcp.ToolSpec) bool {
	return r.offersGated(ctx) && (r.gatedAccess == nil || r.gatedAccess(ctx, spec))
}

type atomicApproval interface {
	WithApprovalTx(context.Context, func(context.Context) error) error
}

func (r *Registry) runApproved(ctx context.Context, t mcp.Tool, spec mcp.ToolSpec, res reserved) (json.RawMessage, int, error) {
	writer, ok := t.(atomicApproval)
	if !ok || res.ApprovalID.IsZero() {
		return r.runClaimed(ctx, t, spec, res)
	}
	var result json.RawMessage
	var count int
	err := writer.WithApprovalTx(ctx, func(held context.Context) error {
		var err error
		result, count, err = r.runClaimed(held, t, spec, res)
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	return result, count, nil
}

// GatedSpec keeps the wire shapes of an evaluation tool tied to its typed handler.
func GatedSpec[Input, Output any](name, title, description string) mcp.ToolSpec {
	return mcp.ToolSpec{
		Name: name, Title: title, Description: description, Version: toolVersionV1,
		RequiredScope: principal.ScopeRead, Tier: mcp.TierAutoExecute, Unlisted: true, Gated: true,
		InputSchema: derivedSchema[Input](), OutputSchema: derivedSchema[Output](),
	}
}
