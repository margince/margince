// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

// The prompt and answer-schema overrides a unit declares in
// api/ai-task-overrides.yaml. The boot registers them once, before any surface
// serves. The router applies the entry for a request's task and site just
// before the request goes to a provider. An override changes only the system
// text and adds answer fields. The user message, the parser, the validators,
// the confidence floors and the routing stay core's.

import (
	"cmp"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/ports/model"
	"github.com/margince/margince/backend/pkg/extension"
)

type overrideKey struct {
	task Task
	site string
}

var siteOverrides = struct {
	mu sync.RWMutex
	by map[overrideKey]extension.AITaskOverride
}{by: map[overrideKey]extension.AITaskOverride{}}

// OverridableSites lists the task/site pairs a unit may override, sorted.
func OverridableSites() []string {
	var out []string
	for _, task := range AllTasks() {
		for _, site := range SitesFor(task) {
			if site.Overridable {
				out = append(out, string(task)+"/"+site.Name)
			}
		}
	}
	slices.Sort(out)
	return out
}

// CheckSiteOverride holds one override to the rules the core's tables decide.
// The build and the boot both call it, so what builds is what registers.
func CheckSiteOverride(o extension.AITaskOverride) error {
	if err := o.Validate(); err != nil {
		return err
	}
	task := Task(o.Task)
	var site *Site
	sites := SitesFor(task)
	for i := range sites {
		if sites[i].Name == o.Site {
			site = &sites[i]
		}
	}
	switch {
	case !slices.Contains(AllTasks(), task):
		return fmt.Errorf("task %q is not a core AI task", o.Task)
	case site == nil:
		return fmt.Errorf("task %s has no site %q", o.Task, o.Site)
	case !site.Overridable:
		return fmt.Errorf("site %s/%s is not overridable; the overridable sites are %v", o.Task, o.Site, OverridableSites())
	}
	if o.AnswerSchema == "" {
		return nil
	}
	core, ok := CoreAnswerSchema(task, o.Site)
	if !ok {
		return fmt.Errorf("site %s/%s declares no answer schema to extend", o.Task, o.Site)
	}
	if _, err := MergeAnswerSchema(core, []byte(o.AnswerSchema)); err != nil {
		return fmt.Errorf("answer_schema: %w", err)
	}
	return nil
}

// RegisterSiteOverrides adds the declared overrides. It checks every one first
// and applies none if one is refused. Two units may not override one site.
func RegisterSiteOverrides(defs []extension.AITaskOverride) error {
	seen := map[overrideKey]extension.Name{}
	for _, o := range defs {
		if err := CheckSiteOverride(o); err != nil {
			return fmt.Errorf("ai: override of %s/%s by %s: %w", o.Task, o.Site, o.Unit, err)
		}
		k := overrideKey{Task(o.Task), o.Site}
		if other, dup := seen[k]; dup {
			return fmt.Errorf("ai: %s/%s is overridden by both %s and %s", o.Task, o.Site, other, o.Unit)
		}
		seen[k] = o.Unit
	}
	siteOverrides.mu.Lock()
	defer siteOverrides.mu.Unlock()
	for _, o := range defs {
		siteOverrides.by[overrideKey{Task(o.Task), o.Site}] = o
	}
	return nil
}

// ResetSiteOverrides removes every registered override. Tests call it.
func ResetSiteOverrides() {
	siteOverrides.mu.Lock()
	defer siteOverrides.mu.Unlock()
	clear(siteOverrides.by)
}

// SiteOverrides lists the registered overrides, for the surfaces that show them.
func SiteOverrides() []extension.AITaskOverride {
	siteOverrides.mu.RLock()
	defer siteOverrides.mu.RUnlock()
	out := make([]extension.AITaskOverride, 0, len(siteOverrides.by))
	for _, o := range siteOverrides.by {
		out = append(out, o)
	}
	slices.SortFunc(out, func(a, b extension.AITaskOverride) int {
		return cmp.Compare(a.Task+"/"+a.Site, b.Task+"/"+b.Site)
	})
	return out
}

// withSiteOverride returns req with the override for its task and site applied.
// A call to a site with none is unchanged. An override that cannot be applied
// leaves the core request and is logged, never failed. The unit's wording is an
// improvement the call can do without.
func withSiteOverride(req model.Request, task Task, log *slog.Logger) model.Request {
	if req.Site == "" {
		return req
	}
	siteOverrides.mu.RLock()
	o, ok := siteOverrides.by[overrideKey{task, req.Site}]
	siteOverrides.mu.RUnlock()
	if !ok {
		return req
	}
	out := req
	// A marker-shaped string in the unit's text must not pose as the call's fence.
	// The cache key reads the fence from the system text that is sent.
	o.System = promptfence.ReplaceNonces(o.System, "example")
	switch o.Mode {
	case extension.OverrideModePrepend:
		out.System = o.System + "\n\n" + req.System
	case extension.OverrideModeReplace:
		out.System = o.System + coreBoundary(req.System)
	default:
		out.System = req.System + "\n\n" + o.System
	}
	if o.System == "" {
		out.System = req.System
	}
	if o.AnswerSchema != "" {
		merged, err := MergeAnswerSchema(req.ResponseSchema, []byte(o.AnswerSchema))
		if err != nil {
			log.Warn("ai: site override not applied, core prompt used",
				"unit", o.Unit, "task", task, "site", req.Site, "error", err)
			return req
		}
		out.ResponseSchema = merged
	}
	log.Info("ai: site override in force",
		"unit", o.Unit, "task", task, "site", req.Site, "hash", o.ContentHash(), "reason", o.Reason)
	return out
}

// coreBoundary is the core prompt's data-boundary sentence and what follows it.
// A replace keeps it, so the call still names its fence and cache keys still
// find the nonce to canonicalize.
func coreBoundary(system string) string {
	if start, ok := promptfence.RuleStart(system); ok {
		return "\n\n" + system[start:]
	}
	return ""
}

// SiteOverrideInfo is what a call row records of the override in force. It names
// the declaring unit, the text by hash, and the reason the unit gave.
type SiteOverrideInfo struct {
	Unit, Hash, Reason string
}

func (i *SiteOverrideInfo) unit() string {
	if i == nil {
		return ""
	}
	return i.Unit
}

func (i *SiteOverrideInfo) hash() string {
	if i == nil {
		return ""
	}
	return i.Hash
}

func (i *SiteOverrideInfo) reason() string {
	if i == nil {
		return ""
	}
	return i.Reason
}

// SiteOverrideFor is the record of the override registered for a site, nil when
// the site has none.
func SiteOverrideFor(task Task, site string) *SiteOverrideInfo {
	siteOverrides.mu.RLock()
	defer siteOverrides.mu.RUnlock()
	o, ok := siteOverrides.by[overrideKey{task, site}]
	if !ok {
		return nil
	}
	return &SiteOverrideInfo{Unit: string(o.Unit), Hash: o.ContentHash(), Reason: o.Reason}
}

// SiteOverrideHash names the override in force for a site, or "" when none is.
// A memo of an answer the site gave must include it, so a changed override asks again.
func SiteOverrideHash(task Task, site string) string {
	siteOverrides.mu.RLock()
	defer siteOverrides.mu.RUnlock()
	if o, ok := siteOverrides.by[overrideKey{task, site}]; ok {
		return o.ContentHash()
	}
	return ""
}
