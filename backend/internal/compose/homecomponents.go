// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/margince/margince/backend/pkg/extension"
)

const (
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
			if err := entry.validate(unit, handlers[key]); err != nil {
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

func (e *homeEntry) validate(unit extension.Extension, admitted bool) error {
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
		if err := validateSettings(configurable.SettingsSchema()); err != nil {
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

func validateSettings(fields []extension.HomeSetting) error {
	if len(fields) == 0 {
		return errors.New("missing Home settings")
	}
	seen := map[extension.Name]bool{}
	for _, field := range fields {
		if field.Name.Validate() != nil || seen[field.Name] || len(field.Choices) == 0 {
			return fmt.Errorf("invalid Home setting %q", field.Name)
		}
		seen[field.Name] = true
		options := map[string]bool{}
		for _, option := range field.Choices {
			if strings.TrimSpace(option) == "" || options[option] {
				return fmt.Errorf("invalid choice for %q", field.Name)
			}
			options[option] = true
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
