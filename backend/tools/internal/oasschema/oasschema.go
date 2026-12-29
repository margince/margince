// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package oasschema reads a contract's JSON schemas as typed nodes. The
// generators that resolve and rewrite a schema share it.
package oasschema

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const componentPrefix = "#/components/schemas/"

// Node is one value of a schema: Object, List, Text, Integer, Unsigned, Number or
// Flag. A YAML null is a nil Node, so a key written as null reads as an absent one.
type Node interface{ schemaNode() }

type (
	// Object keeps every key it was written with, known or not.
	Object  map[string]Node
	List    []Node
	Text    string
	Integer int64
	// Unsigned is an integer above the largest Integer.
	Unsigned uint64
	Number   float64
	Flag     bool
)

func (Object) schemaNode()   {}
func (List) schemaNode()     {}
func (Text) schemaNode()     {}
func (Integer) schemaNode()  {}
func (Unsigned) schemaNode() {}
func (Number) schemaNode()   {}
func (Flag) schemaNode()     {}

// Decode reads a YAML node, its aliases and merge keys resolved. A node that was
// never written is nil.
func Decode(node *yaml.Node) (Node, error) {
	if err := refuseCycle(node); err != nil {
		return nil, err
	}
	return decode(node)
}

// refuseCycle leaves it to yaml's own decoder to find an anchor that contains
// itself, which decode would follow without end.
func refuseCycle(node *yaml.Node) error {
	var untyped any
	return node.Decode(&untyped)
}

func decode(node *yaml.Node) (Node, error) {
	switch node.Kind {
	case 0:
		return nil, nil
	case yaml.DocumentNode:
		return decode(node.Content[0])
	case yaml.AliasNode:
		return decode(node.Alias)
	case yaml.MappingNode:
		return decodeObject(node)
	case yaml.SequenceNode:
		return decodeList(node)
	default:
		return decodeScalar(node)
	}
}

// UnmarshalYAML lets a decoded document hold its schemas as an Object.
func (o *Object) UnmarshalYAML(node *yaml.Node) error {
	if err := refuseCycle(node); err != nil {
		return err
	}
	object, err := decodeObject(node)
	if err != nil {
		return err
	}
	*o = object
	return nil
}

func decodeObject(node *yaml.Node) (Object, error) {
	var members map[string]yaml.Node
	if err := node.Decode(&members); err != nil {
		return nil, err
	}
	object := make(Object, len(members))
	for key, member := range members {
		value, err := decode(&member)
		if err != nil {
			return nil, err
		}
		object[key] = value
	}
	return object, nil
}

func decodeList(node *yaml.Node) (List, error) {
	list := make(List, len(node.Content))
	for i, member := range node.Content {
		value, err := decode(member)
		if err != nil {
			return nil, err
		}
		list[i] = value
	}
	return list, nil
}

func decodeScalar(node *yaml.Node) (Node, error) {
	var scalar any
	if err := node.Decode(&scalar); err != nil {
		return nil, err
	}
	switch v := scalar.(type) {
	case nil:
		return nil, nil
	case string:
		return Text(v), nil
	case int:
		return Integer(v), nil
	case int64:
		return Integer(v), nil
	case uint64:
		return Unsigned(v), nil
	case float64:
		return Number(v), nil
	case bool:
		return Flag(v), nil
	}
	return nil, fmt.Errorf("line %d: %q reads as a %T, which JSON does not have; quote it", node.Line, node.Value, scalar)
}

func (o Object) Object(key string) (Object, bool) {
	object, ok := o[key].(Object)
	return object, ok
}

func (o Object) List(key string) (List, bool) {
	list, ok := o[key].(List)
	return list, ok
}

func (o Object) Text(key string) (string, bool) {
	text, ok := o[key].(Text)
	return string(text), ok
}

// Component is the entry of o, a components.schemas mapping, that ref names.
func (o Object) Component(ref string) (Object, bool) {
	name, local := strings.CutPrefix(ref, componentPrefix)
	if !local {
		return nil, false
	}
	return o.Object(name)
}

// Unite adds a resolved schema's members to o. The two properties and required
// lists are united in fresh copies, because o may share its own with a component.
func (o Object) Unite(member Object) {
	for key, value := range member {
		switch key {
		case "properties":
			props := Object{}
			have, _ := o.Object(key)
			more, _ := member.Object(key)
			maps.Copy(props, have)
			maps.Copy(props, more)
			o[key] = props
		case "required":
			have, _ := o.List(key)
			more, _ := member.List(key)
			o[key] = append(slices.Clone(have), more...)
		default:
			o[key] = value
		}
	}
}

func Texts(words []string) List {
	list := make(List, len(words))
	for i, word := range words {
		list[i] = Text(word)
	}
	return list
}

func (l List) HasText(word string) bool {
	return slices.Contains(l, Node(Text(word)))
}
