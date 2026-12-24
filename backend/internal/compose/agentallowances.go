// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"fmt"
	"slices"
	"time"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/agentvolume"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// toAgentAllowances reports the plan as it stands at now. A change that already
// took over reads as the length in force, not as one still waiting.
func toAgentAllowances(p agentvolume.Policy, roles []identity.RoleAllowance, now time.Time) identityapi.AgentAllowanceSettings {
	current := p.Window.At(now)
	out := identityapi.AgentAllowanceSettings{
		AgentWritesPerWindow: p.Limits.Writes,
		AgentEgressPerWindow: p.Limits.Egress,
		AgentCallsPerWindow:  p.Limits.Calls,
		AgentWindowHours:     int(current.Hours()),
		AgentWindowResetsAt:  agentvolume.ResetAfter(now, current),
		Defaults: identityapi.AgentAllowanceDefaults{
			AgentWritesPerWindow: agentvolume.DefaultWrites,
			AgentEgressPerWindow: agentvolume.DefaultEgress,
			AgentCallsPerWindow:  agentvolume.DefaultCalls,
			AgentWindowHours:     int(agentvolume.DefaultWindow.Hours()),
			AdminWritesPerWindow: identity.AdminAllowancePreset.Writes,
			AdminCallsPerWindow:  identity.AdminAllowancePreset.Calls,
		},
		Roles:                   toRoleAllowances(p, roles),
		McpCallsPerMinute:       mcpCallsPerMinute,
		McpStreamOpensPerMinute: mcpStreamOpensPerMinute,
	}
	if p.Window.Pending(now) {
		hours, from := int(p.Window.Next.Hours()), p.Window.NextFrom
		out.AgentWindowNextHours, out.AgentWindowNextStartsAt = &hours, &from
	}
	return out
}

// toRoleAllowances reports what each role gives per count and where it comes
// from. The order is the role's own value, a kept installation value, the
// Admin preset, then the installation value it inherits.
func toRoleAllowances(p agentvolume.Policy, roles []identity.RoleAllowance) []identityapi.AgentRoleAllowance {
	installation := p.Limits
	out := make([]identityapi.AgentRoleAllowance, 0, len(roles))
	for _, r := range roles {
		value := func(c agentvolume.Counter) identityapi.AgentRoleAllowanceValue {
			out := identityapi.AgentRoleAllowanceValue{IfUnset: ifUnset(installation, r, c)}
			switch {
			case r.Own.Of(c) > 0:
				out.Value, out.Source = r.Own.Of(c), identityapi.AgentRoleAllowanceValueSourceRole
			case slices.Contains(r.Kept, c):
				out.Value, out.Source = installation.Of(c), identityapi.AgentRoleAllowanceValueSourceInstallationKept
			case r.Preset.Of(c) > 0:
				out.Value, out.Source = r.Preset.Of(c), identityapi.AgentRoleAllowanceValueSourceAdminPreset
			default:
				out.Value, out.Source = installation.Of(c), identityapi.AgentRoleAllowanceValueSourceInstallation
			}
			return out
		}
		out = append(out, identityapi.AgentRoleAllowance{
			RoleKey: r.Key, RoleName: r.Name, System: r.System, HoldsPreset: r.HoldsPreset,
			AgentWritesPerWindow: value(agentvolume.Writes),
			AgentEgressPerWindow: value(agentvolume.Egress),
			AgentCallsPerWindow:  value(agentvolume.Calls),
			PacedPerMinute:       p.Paced([]string{r.Key}),
		})
	}
	return out
}

// ifUnset is what a count gives once the role's own value is given up: the
// preset where it would bind, else the installation value.
func ifUnset(installation agentvolume.Limits, r identity.RoleAllowance, c agentvolume.Counter) identityapi.AgentRoleAllowanceFallback {
	if preset := r.PresetIfUnset.Of(c); preset > 0 {
		return identityapi.AgentRoleAllowanceFallback{Value: preset, Source: identityapi.AgentRoleAllowanceFallbackSourceAdminPreset}
	}
	return identityapi.AgentRoleAllowanceFallback{Value: installation.Of(c), Source: identityapi.AgentRoleAllowanceFallbackSourceInstallation}
}

// unsetCounters names the counter each unset property gives up.
var unsetCounters = map[identityapi.AgentRoleAllowanceSetUnset]agentvolume.Counter{
	identityapi.AgentRoleAllowanceSetUnsetAgentWritesPerWindow: agentvolume.Writes,
	identityapi.AgentRoleAllowanceSetUnsetAgentEgressPerWindow: agentvolume.Egress,
	identityapi.AgentRoleAllowanceSetUnsetAgentCallsPerWindow:  agentvolume.Calls,
}

// roleAllowanceSets carries a save of some roles' values onto the store's
// shape. An unset naming no count is refused, since dropping it would answer
// 200 for a change never made.
func roleAllowanceSets(sets []identityapi.AgentRoleAllowanceSet) ([]identity.RoleAllowanceSet, error) {
	out := make([]identity.RoleAllowanceSet, 0, len(sets))
	for _, set := range sets {
		next := identity.RoleAllowanceSet{RoleKey: set.RoleKey, Set: map[agentvolume.Counter]int{}}
		for counter, value := range map[agentvolume.Counter]*int{
			agentvolume.Writes: set.AgentWritesPerWindow, agentvolume.Egress: set.AgentEgressPerWindow,
			agentvolume.Calls: set.AgentCallsPerWindow,
		} {
			if value != nil {
				next.Set[counter] = *value
			}
		}
		var unset []identityapi.AgentRoleAllowanceSetUnset
		if set.Unset != nil {
			unset = *set.Unset
		}
		for _, property := range unset {
			counter, known := unsetCounters[property]
			if !known {
				return nil, httperr.Validation("agent_role_allowances", "invalid",
					fmt.Sprintf("unset names %q, which is not a count; name agent_writes_per_window, agent_egress_per_window or agent_calls_per_window", property))
			}
			next.Unset = append(next.Unset, counter)
		}
		out = append(out, next)
	}
	return out, nil
}

// agentAllowancePatch carries the request's agent counts and role values onto
// the store's patch.
func agentAllowancePatch(req *identityapi.UpdateInstallationSettingsRequest) (identity.AgentAllowancePatch, error) {
	patch := identity.AgentAllowancePatch{
		WritesPerWindow: req.AgentWritesPerWindow,
		EgressPerWindow: req.AgentEgressPerWindow,
		CallsPerWindow:  req.AgentCallsPerWindow,
		WindowHours:     req.AgentWindowHours,
		ToDefaults:      req.AgentAllowancesToDefaults != nil && *req.AgentAllowancesToDefaults,
	}
	if req.AgentRoleAllowances == nil {
		return patch, nil
	}
	roles, err := roleAllowanceSets(*req.AgentRoleAllowances)
	if err != nil {
		return identity.AgentAllowancePatch{}, err
	}
	patch.Roles = &roles
	return patch, nil
}
