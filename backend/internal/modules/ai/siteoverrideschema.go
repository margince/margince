// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

// The answer-schema half of a site override. A unit states a patch that names
// only what it adds, and the router merges it into the schema core built for
// the call. The merge refuses anything a parser could notice: a changed type, a
// widened enum, a dropped or newly required existing field.

import (
	"embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// node is one decoded JSON object, value any decoded JSON value.
type (
	node  = map[string]any
	value = any
)

//go:embed siteschemas/*.json
var coreSiteSchemas embed.FS

// CoreAnswerSchema is the stable shape of the answer core asks of an
// overridable site, for the build to check a unit's patch against. A gate holds
// each file equal to the schema the site builds. Per-call enums are left open.
func CoreAnswerSchema(task Task, site string) (json.RawMessage, bool) {
	raw, err := coreSiteSchemas.ReadFile("siteschemas/" + string(task) + "." + site + ".json")
	return raw, err == nil
}

// MergeAnswerSchema merges patch into core and returns the schema to send. It
// keeps every key core has, so the result stays compatible by construction.
func MergeAnswerSchema(core, patch json.RawMessage) (json.RawMessage, error) {
	var c, p node
	if err := json.Unmarshal(core, &c); err != nil {
		return nil, fmt.Errorf("the core answer schema is not an object: %w", err)
	}
	if err := json.Unmarshal(patch, &p); err != nil {
		return nil, fmt.Errorf("answer_schema is not a JSON object: %w", err)
	}
	if err := mergeSchemaNode(c, p, "$"); err != nil {
		return nil, err
	}
	return json.Marshal(c)
}

// mergeSchemaNode folds patch into core in place. Keys go in sorted order, so a
// refusal reads the same every time; required goes last, after the properties it names.
func mergeSchemaNode(core, patch node, at string) error {
	before, _ := core["properties"].(node)
	existing := make(map[string]bool, len(before))
	for name := range before {
		existing[name] = true
	}
	keys := slices.Sorted(maps.Keys(patch))
	if i := slices.Index(keys, kwRequired); i >= 0 {
		keys = append(slices.Delete(keys, i, i+1), kwRequired)
	}
	for _, key := range keys {
		val := patch[key]
		var err error
		switch key {
		case "description":
			core[key] = val
		case "type", "additionalProperties":
			if !jsonEqual(core[key], val) {
				return fmt.Errorf("%s: %s may not change from %v", at, key, core[key])
			}
		case kwEnum:
			err = narrowEnum(core, val, at)
		case "properties":
			err = mergeProperties(core, val, at)
		case "items":
			err = mergeItems(core, val, at)
		case kwRequired:
			err = addRequired(core, patch, existing, val, at)
		default:
			return fmt.Errorf("%s: %s may not be set; an override adds fields, it does not tighten core's", at, key)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func narrowEnum(core node, val value, at string) error {
	have, ok := core[kwEnum].([]value)
	if !ok {
		return fmt.Errorf("%s: core sets no enum here, so an override cannot add one", at)
	}
	want, ok := val.([]value)
	if !ok {
		return fmt.Errorf("%s: enum must be a list", at)
	}
	for _, v := range want {
		if !slices.ContainsFunc(have, func(h value) bool { return jsonEqual(h, v) }) {
			return fmt.Errorf("%s: enum value %v is not one core accepts; an override cannot widen an enum", at, v)
		}
	}
	core[kwEnum] = want
	return nil
}

func mergeProperties(core node, val value, at string) error {
	have, ok := core["properties"].(node)
	if !ok {
		return fmt.Errorf("%s: core has no properties here to add to", at)
	}
	props, ok := val.(node)
	if !ok {
		return fmt.Errorf("%s: properties must be an object", at)
	}
	for name, def := range props {
		sub, isNode := def.(node)
		if !isNode {
			return fmt.Errorf("%s.%s: a property must be a schema object", at, name)
		}
		if existing, found := have[name].(node); found {
			if err := mergeSchemaNode(existing, sub, at+"."+name); err != nil {
				return err
			}
			continue
		}
		_, typed := sub["type"].(string)
		_, either := sub["anyOf"].([]value)
		if !typed && !either {
			return fmt.Errorf("%s.%s: an added property must name its type or list anyOf", at, name)
		}
		have[name] = def
	}
	return nil
}

func mergeItems(core node, val value, at string) error {
	have, ok := core["items"].(node)
	sub, isNode := val.(node)
	if !ok {
		return fmt.Errorf("%s: core has no array items here", at)
	}
	if !isNode {
		return fmt.Errorf("%s: items must be a schema object", at)
	}
	return mergeSchemaNode(have, sub, at+"[]")
}

// addRequired lets a patch require only the fields it adds at this node. A
// strict provider needs every property listed, so an added field is listed and
// its author spells "may be absent" as a value or null.
func addRequired(core, patch node, existing map[string]bool, val value, at string) error {
	added, _ := patch["properties"].(node)
	names, ok := val.([]value)
	if !ok {
		return fmt.Errorf("%s: required must be a list", at)
	}
	required, _ := core[kwRequired].([]value)
	for _, n := range names {
		name, _ := n.(string)
		if _, ok := added[name]; !ok || existing[name] {
			return fmt.Errorf("%s: required may name only a field the override adds, not %q", at, name)
		}
		required = append(required, name)
	}
	core[kwRequired] = required
	return nil
}

func jsonEqual(a, b value) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
