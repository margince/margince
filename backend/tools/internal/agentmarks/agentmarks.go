// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package agentmarks reads the two markers a request body member carries for
// agents. The skill and the action catalog both narrow a body through Narrow.
// So both offer an agent one shape, the shape the agent gate enforces.
package agentmarks

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"

	"github.com/margince/margince/backend/tools/internal/oasschema"
)

const (
	// HumanOnly flags a body member a human alone may set. The store refuses
	// any other principal; the agent is not offered the member at all.
	HumanOnly = "x-human-only"
	// AgentValues lists the values of an enum body member an agent may send.
	// The agent is offered those alone, and the agent gate refuses any other.
	AgentValues = "x-agent-values"
)

// combinators are the keys Narrow reads as one plain schema, in the order the
// action catalog's walk reads them.
var combinators = []string{"allOf", "oneOf", "anyOf"}

// Marks are what a body's markers tell the agent gate. HumanOnly names the
// members a human alone sets, sorted; AgentValues the values an agent may send.
type Marks struct {
	HumanOnly   []string
	AgentValues map[string][]string
}

// Narrow is body as an agent may send it, and the marks the agent gate enforces.
// A body with no marker comes back as given. A marked one comes back as one flat
// object: human-only members gone, each agent-valued enum cut to its values.
// Neither body nor schemas, components.schemas, are changed.
//
// A marker the gate cannot hold is an error. The gate reads top-level members,
// and a marked enum must hold the values it names.
func Narrow(body oasschema.Node, schemas oasschema.Object) (oasschema.Node, Marks, error) {
	r := resolver{schemas: schemas}
	if !r.carries(body, map[string]bool{}) {
		return body, Marks{}, nil
	}
	top, isMap := body.(oasschema.Object)
	if !isMap {
		return nil, Marks{}, errors.New("a marked request body is not an object schema")
	}
	flat, err := r.flat(top, map[string]bool{})
	if err != nil {
		return nil, Marks{}, err
	}
	marks, err := r.narrowMembers(flat)
	if err != nil {
		return nil, Marks{}, err
	}
	for key, value := range flat {
		if key != "properties" && r.carries(value, map[string]bool{}) {
			return nil, Marks{}, fmt.Errorf("%s and %s are read on a top-level body member only", HumanOnly, AgentValues)
		}
	}
	return flat, marks, nil
}

// narrowMembers applies each top-level member's marker to flat in place and
// names what it applied.
func (r resolver) narrowMembers(flat oasschema.Object) (Marks, error) {
	marks := Marks{AgentValues: map[string][]string{}}
	props, _ := flat.Object("properties")
	required, _ := flat.List("required")
	kept := make(oasschema.Object, len(props))
	for name, member := range props {
		fields, isMap := member.(oasschema.Object)
		if !isMap {
			kept[name] = member
			continue
		}
		resolved, err := r.flat(fields, map[string]bool{})
		if err != nil {
			return Marks{}, err
		}
		switch {
		case resolved[HumanOnly] != nil:
			if resolved[HumanOnly] != oasschema.Flag(true) {
				return Marks{}, fmt.Errorf("body member %s: %s is true or absent", name, HumanOnly)
			}
			if required.HasText(name) {
				return Marks{}, fmt.Errorf("body member %s is human-only and required, so no agent call could be complete", name)
			}
			marks.HumanOnly = append(marks.HumanOnly, name)
			continue
		case resolved[AgentValues] != nil:
			allowed, err := agentValues(name, resolved)
			if err != nil {
				return Marks{}, err
			}
			delete(resolved, AgentValues)
			resolved["enum"] = oasschema.Texts(allowed)
			marks.AgentValues[name] = allowed
			member = resolved
		}
		if r.carries(resolved, map[string]bool{}) {
			return Marks{}, fmt.Errorf("body member %s: %s and %s are read on a top-level body member only", name, HumanOnly, AgentValues)
		}
		kept[name] = member
	}
	if props != nil {
		flat["properties"] = kept
	}
	sort.Strings(marks.HumanOnly)
	return marks, nil
}

// agentValues reads one member's marker against its own enum.
func agentValues(name string, fields oasschema.Object) ([]string, error) {
	listed, isList := fields.List(AgentValues)
	enum, _ := fields.List("enum")
	if !isList || len(listed) == 0 || len(enum) == 0 {
		return nil, fmt.Errorf("body member %s: %s lists values of the member's enum", name, AgentValues)
	}
	allowed := make([]string, 0, len(listed))
	for _, value := range listed {
		word, isWord := value.(oasschema.Text)
		if !isWord || !enum.HasText(string(word)) {
			return nil, fmt.Errorf("body member %s: %s names %v, which its enum %v does not hold", name, AgentValues, value, enum)
		}
		allowed = append(allowed, string(word))
	}
	return allowed, nil
}

// resolver reads $refs against components.schemas.
type resolver struct{ schemas oasschema.Object }

func (r resolver) target(ref string) (oasschema.Object, error) {
	target, known := r.schemas.Component(ref)
	if !known {
		return nil, fmt.Errorf("body names schema %s, which components.schemas does not declare", ref)
	}
	return target, nil
}

// flat is a fresh copy of node's top with its $ref and combinators resolved. A
// key beside a $ref wins over the target's: it is the member's own word. allOf
// merges its members; oneOf and anyOf keep the first that is not null.
func (r resolver) flat(node oasschema.Object, open map[string]bool) (oasschema.Object, error) {
	if ref, isRef := node.Text("$ref"); isRef {
		if open[ref] {
			return nil, fmt.Errorf("schema %s names itself at its own top", ref)
		}
		target, err := r.target(ref)
		if err != nil {
			return nil, err
		}
		open[ref] = true
		defer delete(open, ref)
		out, err := r.flat(target, open)
		if err != nil {
			return nil, err
		}
		for key, value := range node {
			if key != "$ref" {
				out[key] = value
			}
		}
		return out, nil
	}
	for _, key := range combinators {
		if members, isList := node.List(key); isList {
			return r.merged(node, key, members, open)
		}
	}
	return maps.Clone(node), nil
}

// merged reads one combinator as a plain schema. A member it leaves out must
// carry no marker, since no agent would ever be held to it.
func (r resolver) merged(node oasschema.Object, key string, members oasschema.List, open map[string]bool) (oasschema.Object, error) {
	out := maps.Clone(node)
	delete(out, key)
	taken := false
	for _, member := range members {
		fields, isMap := member.(oasschema.Object)
		if !isMap || fields["type"] == oasschema.Text("null") {
			continue
		}
		if taken && key != "allOf" {
			if r.carries(fields, map[string]bool{}) {
				return nil, fmt.Errorf("a marker sits in a %s member past the first, which an agent is never offered", key)
			}
			continue
		}
		resolved, err := r.flat(fields, open)
		if err != nil {
			return nil, err
		}
		out.Unite(resolved)
		taken = true
	}
	return r.flat(out, open)
}

// carries reports a marker anywhere under node, following each $ref once.
func (r resolver) carries(node oasschema.Node, seen map[string]bool) bool {
	switch v := node.(type) {
	case oasschema.Object:
		if v[HumanOnly] != nil || v[AgentValues] != nil {
			return true
		}
		if ref, isRef := v.Text("$ref"); isRef && !seen[ref] {
			seen[ref] = true
			if target, err := r.target(ref); err == nil && r.carries(target, seen) {
				return true
			}
		}
		for _, member := range v {
			if r.carries(member, seen) {
				return true
			}
		}
	case oasschema.List:
		return slices.ContainsFunc(v, func(member oasschema.Node) bool { return r.carries(member, seen) })
	}
	return false
}
