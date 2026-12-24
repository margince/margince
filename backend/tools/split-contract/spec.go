// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// operation is what the split needs of one operation in the contract: the tag
// that owns it and the component schemas it names.
type operation struct {
	tag     string
	schemas []string
}

// route keys an operation the way the generated chi router registers it.
type route struct {
	method string
	path   string
}

// contract is what the split reads from the spec: each operation, and the
// schemas marked x-shared-model, which go to common whichever tag uses them.
type contract struct {
	ops    map[route]operation
	shared []string
}

// sharedModel marks a schema that platform code uses. Platform code may import
// only common, so a change to one tag recompiles only that tag's importers.
const sharedModel = "x-shared-model"

var httpMethods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

func readContract(spec []byte) (contract, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(spec, &doc); err != nil {
		return contract{}, fmt.Errorf("reading the contract: %w", err)
	}
	if len(doc.Content) != 1 {
		return contract{}, errors.New("the contract is not one YAML document")
	}
	root := doc.Content[0]
	ops, err := readOperations(root)
	if err != nil {
		return contract{}, err
	}
	return contract{ops: ops, shared: sharedSchemas(valueOf(valueOf(root, "components"), "schemas"))}, nil
}

// sharedSchemas lists the schemas marked x-shared-model, in spec order.
func sharedSchemas(schemas *yaml.Node) []string {
	var names []string
	for i := 0; schemas != nil && i+1 < len(schemas.Content); i += 2 {
		if mark := valueOf(schemas.Content[i+1], sharedModel); mark != nil && mark.Value == "true" {
			names = append(names, schemas.Content[i].Value)
		}
	}
	return names
}

func readOperations(root *yaml.Node) (map[route]operation, error) {
	refs := componentRefs{components: valueOf(root, "components")}
	ops := map[route]operation{}
	paths := valueOf(root, "paths")
	for i := 0; paths != nil && i+1 < len(paths.Content); i += 2 {
		path, item := paths.Content[i].Value, paths.Content[i+1]
		shared := refs.schemas(valueOf(item, "parameters"), nil, map[string]bool{})
		for _, method := range httpMethods {
			body := valueOf(item, method)
			if body == nil {
				continue
			}
			tags := valueOf(body, "tags")
			if tags == nil || tags.Kind != yaml.SequenceNode || len(tags.Content) == 0 || tags.Content[0].Value == "" {
				return nil, fmt.Errorf("%s %s has no tag, and the split places an operation by its first tag", method, path)
			}
			ops[route{method: strings.ToUpper(method), path: path}] = operation{
				tag:     tags.Content[0].Value,
				schemas: refs.schemas(body, append([]string(nil), shared...), map[string]bool{}),
			}
		}
	}
	if len(ops) == 0 {
		return nil, errors.New("the contract has no operation, and an empty split agrees with every check")
	}
	return ops, nil
}

// valueOf answers the value under key in a mapping node, or nil.
func valueOf(mapping *yaml.Node, key string) *yaml.Node {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}

// componentRefs follows a reference to a shared response or parameter into the
// component, because the schemas it names belong to every operation using it.
type componentRefs struct {
	components *yaml.Node
}

// schemas appends the name of every component schema node reaches.
func (c componentRefs) schemas(node *yaml.Node, names []string, followed map[string]bool) []string {
	if node == nil {
		return names
	}
	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			if key.Value == "$ref" && value.Kind == yaml.ScalarNode {
				names = c.follow(value.Value, names, followed)
				continue
			}
			names = c.schemas(value, names, followed)
		}
	case yaml.SequenceNode:
		for _, child := range node.Content {
			names = c.schemas(child, names, followed)
		}
	case yaml.AliasNode:
		names = c.schemas(node.Alias, names, followed)
	}
	return names
}

func (c componentRefs) follow(ref string, names []string, followed map[string]bool) []string {
	kind, name, ok := strings.Cut(strings.TrimPrefix(ref, "#/components/"), "/")
	if !ok || followed[ref] {
		return names
	}
	followed[ref] = true
	if kind == "schemas" {
		return append(names, name)
	}
	return c.schemas(valueOf(valueOf(c.components, kind), name), names, followed)
}
