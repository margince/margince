// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"net/http"

	agentsapi "github.com/margince/margince/backend/internal/contracts/agents"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// ListAgentTools exposes the composed tool registry to the operator UI. It is a
// compose-level method (not a module handler) because the registry is a
// cross-module composition artifact — no single module owns the full surface.
func (s Server) ListAgentTools(w http.ResponseWriter, _ *http.Request) {
	body := agentsapi.AgentToolListResponse{Data: listedAgentTools(s.toolRegistry)}
	httperr.WriteJSON(w, http.StatusOK, body)
}

// listedAgentTools is the catalog worded as tools/list words it.
func listedAgentTools(registry *agents.Registry) []agentsapi.AgentTool {
	return agentToolsFromSpecs(registry.ListedSpecs())
}

func agentToolsFromSpecs(specs []mcp.ToolSpec) []agentsapi.AgentTool {
	out := make([]agentsapi.AgentTool, 0, len(specs))
	for _, spec := range specs {
		if spec.HumanOnly {
			// Not an agent capability — it requests no agent authority, so
			// there is nothing here for an operator to review. Registry.Specs()
			// (which this reads from) stays unfiltered for in-process readers
			// that need the full registered set; this is the one rendering
			// surface that would otherwise show fabricated governance (tierWire
			// maps an unset Tier to confirmation_required, and AgentTool.tier is
			// a required wire field — "list it with empty governance" was never
			// representable).
			continue
		}
		if spec.Unlisted {
			// Never offered to a client, so this mirror does not show it.
			continue
		}
		out = append(out, agentsapi.AgentTool{
			// Name doubles as the action verb in this registry (e.g.
			// "search_records", "send_email"); OpenAPIOp is the
			// underlying REST operationId/family the tool maps to, not
			// the verb.
			Name: spec.Name,
			// Title and Description are what an MCP client is told, rendered by
			// the SAME function tools/list renders them with. This endpoint's
			// own contract promises it "mirrors exactly what an MCP client sees
			// from tools/list", and while it served the governance fields alone
			// it did not: an operator reading this console could not see the
			// text their agents actually select on.
			Title:         spec.Title,
			Description:   agents.DescribeForClient(spec),
			RequiredScope: new(string(spec.RequiredScope)),
			Tier:          tierWire(spec.Tier),
			Egress:        spec.Egress,
			Actions:       actionsWire(spec.Actions),
		})
	}
	return out
}

// actionsWire lists a router's actions with each verb's tier, or nothing for a
// tool that is not a router.
func actionsWire(actions []mcp.ToolAction) *[]agentsapi.AgentToolAction {
	if len(actions) == 0 {
		return nil
	}
	out := make([]agentsapi.AgentToolAction, 0, len(actions))
	for _, a := range actions {
		out = append(out, agentsapi.AgentToolAction{Action: a.Action, Verb: a.Verb, Tier: tierWire(a.Tier)})
	}
	return &out
}

// tierWire maps the closed AutoExecute/ConfirmationRequired/Dynamic RiskTier set (the only
// tiers RiskTier's definition currently admits) onto the wire enum. The
// fallthrough below is a conservative ConfirmationRequired floor for the unreachable
// case, not a fitness guarantee: TestTierWireIsExhaustive only checks
// today's three known tiers and would not catch a new 4th RiskTier value
// going unhandled here — adding one requires updating this switch by hand.
func tierWire(t mcp.RiskTier) agentsapi.AgentToolTier {
	switch t {
	case mcp.TierAutoExecute:
		return agentsapi.AgentToolTierAutoExecute
	case mcp.TierConfirmationRequired:
		return agentsapi.AgentToolTierConfirmationRequired
	case mcp.TierDynamic:
		return agentsapi.AgentToolTierDynamic
	}
	return agentsapi.AgentToolTierConfirmationRequired // unreachable; conservative floor if a tier is added without updating this switch
}
