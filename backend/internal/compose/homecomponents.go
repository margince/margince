// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/pkg/extension"
)

const (
	timeField        = "time"
	homeOwnerScope   = "owner"
	homeJobBinding   = "job"
	homeCompanyScope = "company"
	homeTasks        = "tasks"
	resumeCheckpoint = "checkpoint"
	omitInput        = "omit"
)

type (
	homeDirectory map[string]homeEntry
	homeEntry     struct {
		unit       extension.Name
		model      extension.HomeComponent
		spec       extension.HomeDefinition
		activation extension.HomeActivation
		outcomes   []extension.HomeOutcome
		fields     []extension.HomeSetting
	}
)

type homeHandler struct {
	owner   extension.Name
	binding extension.HomeBinding
}

func buildHomeDirectory(units []extension.Extension, verbs []extension.Verb, jobs []composedJob, subs []ComposedSubscription) (homeDirectory, error) {
	handlers := map[homeHandler]bool{}
	for _, j := range jobs {
		handlers[homeHandler{j.decl.Unit, extension.HomeBinding{Kind: homeJobBinding, Name: j.decl.Job}}] = j.handle != nil
	}
	for _, sub := range subs {
		handlers[homeHandler{sub.Unit, extension.HomeBinding{Kind: "subscription", Name: sub.Sub.Name}}] = sub.Sub.Handle != nil
	}
	objects := extensionObjects(verbs)
	directory := homeDirectory{}
	for _, unit := range units {
		for _, model := range unit.HomeComponents {
			if nilHomeModel(model) {
				return nil, fmt.Errorf("compose: missing Home component in %s", unit.Name)
			}
			spec := model.Definition()
			id := string(unit.Name) + "." + string(spec.Name)
			if _, duplicate := directory[id]; duplicate || spec.Name.Validate() != nil || spec.Version < 1 || spec.Object == "" || !objects[unit.Name][spec.Object] {
				return nil, fmt.Errorf("compose: duplicate or invalid Home identity, version or access for %q", id)
			}
			spec.Inputs = slices.Clone(spec.Inputs)
			spec.Outputs = slices.Clone(spec.Outputs)
			spec.Capabilities = slices.Clone(spec.Capabilities)
			entry := homeEntry{unit: unit.Name, model: model, spec: spec}
			key := homeHandler{unit.Name, spec.Binding}
			if err := entry.validate(id, unit, handlers[key]); err != nil {
				return nil, fmt.Errorf("compose: Home %s: %w", id, err)
			}
			delete(handlers, key)
			directory[id] = entry
		}
	}
	if err := directory.checkInputs(); err != nil {
		return nil, err
	}
	return directory, nil
}

func nilHomeModel(model extension.HomeComponent) bool {
	v := reflect.ValueOf(model)
	switch v.Kind() {
	case reflect.Invalid:
		return true
	case reflect.Pointer, reflect.Map, reflect.Func, reflect.Slice, reflect.Chan:
		return v.IsNil()
	default:
		return false
	}
}

func (e *homeEntry) validate(id string, unit extension.Extension, admitted bool) error {
	spec := e.spec
	switch spec.Scope {
	case "personal", "connection", homeOwnerScope, homeCompanyScope:
	default:
		return fmt.Errorf("unknown scope %q", spec.Scope)
	}
	_, content := e.model.(extension.ContentProvider)
	_, tasks := e.model.(extension.WorklistTasks)
	_, review := e.model.(extension.HomeReviewer)
	configurable, settings := e.model.(extension.HomeSettings)
	commands, actions := e.model.(extension.HomeActions)
	cached, cache := e.model.(extension.HomeCache)
	if cache && cached.CacheLifetime() <= 0 {
		return errors.New("the Home cache needs a positive lifetime")
	}
	if settings {
		e.fields = cloneFields(configurable.SettingsSchema())
		if err := e.validateSettings(id); err != nil {
			return err
		}
	}
	tools, hasTools := e.model.(extension.HomeTools)
	processor, processes := e.model.(extension.HomeProcessor)
	if !content && !processes {
		return errors.New("expected content or a processor")
	}
	if processes != admitted || (!processes && spec.Binding != (extension.HomeBinding{})) {
		return errors.New("processor needs its own admitted handler")
	}
	actual := map[string]bool{"content": content, homeTasks: tasks, "review": review, "settings": settings, "actions": actions, "cache": cache, "tools": hasTools}
	if processes {
		actual[spec.Binding.Kind] = true
		e.activation = processor.Activation()
		e.outcomes = slices.Clone(processor.Diagnostics())
	}
	if err := e.checkCapabilities(actual); err != nil {
		return err
	}
	if err := checkHomeTools(unit, commands, tools); err != nil {
		return err
	}
	return e.checkPolicy(processes)
}

func (e homeEntry) checkCapabilities(actual map[string]bool) error {
	for _, name := range e.spec.Capabilities {
		if !actual[name] {
			return fmt.Errorf("unknown, missing or repeated capability %q", name)
		}
		delete(actual, name)
	}
	for name, on := range actual {
		if on {
			return fmt.Errorf("undeclared capability %q", name)
		}
	}
	return nil
}

func checkHomeTools(unit extension.Extension, commands extension.HomeActions, tools extension.HomeTools) error {
	var names []string
	if commands != nil {
		names = append(names, commands.ActionTools()...)
	}
	if tools != nil {
		names = append(names, tools.ToolNames()...)
	}
	if commands != nil || tools != nil {
		if len(names) == 0 {
			return errors.New("empty Home tool list")
		}
		for _, name := range names {
			if !slices.ContainsFunc(unit.Tools, func(tool extension.Tool) bool { return tool.Name == name && tool.Handle != nil }) {
				return fmt.Errorf("unknown tool %q", name)
			}
		}
	}
	return nil
}

func (e homeEntry) checkPolicy(processes bool) error {
	ports := map[extension.Name]bool{}
	for _, port := range e.spec.Outputs {
		if ports[port.Name] || port.Name.Validate() != nil || port.Unit.Validate() != nil || port.Version < 1 {
			return fmt.Errorf("invalid or duplicate output %q", port.Name)
		}
		ports[port.Name] = true
	}
	if !processes {
		return nil
	}
	return e.checkOutcomes(ports)
}

func (e homeEntry) checkOutcomes(ports map[extension.Name]bool) error {
	a := e.activation
	if a.Control.Validate() != nil || a.Default != "on" || (a.Resume != resumeCheckpoint && a.Resume != "latest") {
		return errors.New("invalid control, default or resume policy")
	}
	if len(e.outcomes) == 0 {
		return errors.New("missing diagnostics")
	}
	codes := map[extension.Name]bool{}
	for _, outcome := range e.outcomes {
		if codes[outcome.Code] || outcome.Code.Validate() != nil || !ports[outcome.Port] {
			return fmt.Errorf("invalid diagnostic %q on port %q", outcome.Code, outcome.Port)
		}
		codes[outcome.Code] = true
	}
	return nil
}

func (d homeDirectory) checkInputs() error {
	visiting := map[string]bool{}
	var visit func(string) error
	visit = func(id string) error {
		if active, visited := visiting[id]; visited {
			if active {
				return fmt.Errorf("compose: Home dependency cycle at %s", id)
			}
			return nil
		}
		visiting[id] = true
		spec := d[id].spec
		seen := map[string]bool{}
		for _, input := range spec.Inputs {
			source, ok := d[input.From]
			key := input.From + "." + string(input.Port.Name)
			if err := d.checkInput(id, key, input, seen); err != nil {
				return err
			}
			if !ok && input.Optional {
				continue
			}
			if !ok || source.spec.Scope != spec.Scope || source.spec.Object != spec.Object || !slices.Contains(source.spec.Outputs, input.Port) {
				return fmt.Errorf("compose: Home %s has incompatible input %q", id, key)
			}
			if err := visit(input.From); err != nil {
				return err
			}
		}
		visiting[id] = false
		return nil
	}
	for id := range d {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}

func (d homeDirectory) checkInput(id, key string, input extension.HomeInput, seen map[string]bool) error {
	owner, name, qualified := strings.Cut(input.From, ".")
	if !qualified || extension.Name(owner) != d[id].unit || extension.Name(name).Validate() != nil || seen[key] || input.Port.Name.Validate() != nil || input.Port.Unit.Validate() != nil || input.Port.Version < 1 {
		return fmt.Errorf("compose: Home %s has invalid input %q", id, key)
	}
	seen[key] = true
	if input.Optional && input.Fallback != omitInput || !input.Optional && input.Fallback != "" {
		return fmt.Errorf("compose: Home %s needs a safe input policy for %q", id, key)
	}
	return nil
}

const (
	evidenceEffect  = "evidence"
	scheduleEffect  = "schedule"
	providerField   = "provider"
	promptField     = "prompt"
	budgetField     = "budget"
	personalScope   = "personal"
	homeFieldRead   = "read"
	homeFieldUpdate = "update"
	homeModelField  = "model"
	actionEffect    = "action"
	displayEffect   = "display"
	choiceField     = "choice"
	integerField    = "integer"
)

func cloneFields(fields []extension.HomeSetting) []extension.HomeSetting {
	out := slices.Clone(fields)
	for i := range out {
		out[i].Choices = slices.Clone(out[i].Choices)
	}
	return out
}

func (e homeEntry) validateSettings(owner string) error {
	if len(e.fields) == 0 || len(e.fields) > 32 {
		return errors.New("expected 1 to 32 Home settings")
	}
	seen := map[extension.Name]bool{}
	for _, f := range e.fields {
		if seen[f.Name] || f.Owner != owner || f.Scope != e.spec.Scope || !validHomeField(f) {
			return fmt.Errorf("invalid Home setting %q", f.Name)
		}
		seen[f.Name] = true
	}
	return nil
}

func validHomeField(f extension.HomeSetting) bool {
	if f.Name.Validate() != nil || f.Version < 1 || f.Unit.Validate() != nil || f.LabelKey.Validate() != nil || f.HelpKey.Validate() != nil || f.Read != homeFieldRead {
		return false
	}
	switch f.Name {
	case providerField, promptField, homeModelField, budgetField, "spending-cap", "api-key", "retention":
		return false
	}
	return validHomeEffect(f) && validFieldBounds(f)
}

func validHomeEffect(f extension.HomeSetting) bool {
	switch f.Effect {
	case displayEffect:
		return f.Write == homeFieldRead || f.Write == homeFieldUpdate
	case evidenceEffect, scheduleEffect, actionEffect:
		return f.Preview && f.Write == homeFieldUpdate
	default:
		return false
	}
}

func validFieldBounds(f extension.HomeSetting) bool {
	if f.Type == choiceField {
		if len(f.Choices) == 0 || len(f.Choices) > 64 {
			return false
		}
		for i, v := range f.Choices {
			if extension.Name(v).Validate() != nil || slices.Contains(f.Choices[:i], v) {
				return false
			}
		}
	} else if len(f.Choices) > 0 {
		return false
	}
	if f.Type != integerField && (f.Min != 0 || f.Max != 0) {
		return false
	}
	// An unset review time inherits the reader’s working hours.
	if f.Type == timeField && f.Default == "" && f.Owner+"."+string(f.Name) == sellerday.ReviewTimeKey {
		return f.Effect == scheduleEffect
	}
	return acceptsHomeValue(f, f.Default)
}

func acceptsHomeValue(f extension.HomeSetting, value string) bool {
	switch f.Type {
	case choiceField:
		return slices.Contains(f.Choices, value)
	case integerField:
		n, err := strconv.Atoi(value)
		return err == nil && strconv.Itoa(n) == value && f.Min <= n && n <= f.Max
	case timeField:
		t, err := time.Parse("15:04", value)
		return err == nil && t.Format("15:04") == value
	}
	return false
}
