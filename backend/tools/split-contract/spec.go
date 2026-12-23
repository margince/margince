// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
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

var httpMethods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

func readOperations(spec []byte) (map[route]operation, error) {
	var doc struct {
		Paths      map[string]map[string]any `yaml:"paths"`
		Components map[string]map[string]any `yaml:"components"`
	}
	if err := yaml.Unmarshal(spec, &doc); err != nil {
		return nil, fmt.Errorf("reading the contract: %w", err)
	}
	refs := componentRefs{components: doc.Components}
	ops := map[route]operation{}
	for path, item := range doc.Paths {
		shared := refs.schemas(item["parameters"], nil, map[string]bool{})
		for _, method := range httpMethods {
			body, ok := item[method].(map[string]any)
			if !ok {
				continue
			}
			tags, ok := body["tags"].([]any)
			if !ok || len(tags) == 0 {
				return nil, fmt.Errorf("%s %s has no tag, and the split places an operation by its first tag", method, path)
			}
			tag, ok := tags[0].(string)
			if !ok || tag == "" {
				return nil, fmt.Errorf("%s %s names a tag that is not a word", method, path)
			}
			ops[route{method: strings.ToUpper(method), path: path}] = operation{
				tag:     tag,
				schemas: refs.schemas(body, append([]string(nil), shared...), map[string]bool{}),
			}
		}
	}
	if len(ops) == 0 {
		return nil, fmt.Errorf("the contract has no operation, and an empty split agrees with every check")
	}
	return ops, nil
}

// componentRefs follows a reference to a shared response or parameter into the
// component, because the schemas it names belong to every operation using it.
type componentRefs struct {
	components map[string]map[string]any
}

// schemas appends the name of every component schema node reaches.
func (c componentRefs) schemas(node any, names []string, followed map[string]bool) []string {
	switch value := node.(type) {
	case map[string]any:
		if ref, ok := value["$ref"].(string); ok {
			names = c.follow(ref, names, followed)
		}
		for _, child := range value {
			names = c.schemas(child, names, followed)
		}
	case []any:
		for _, child := range value {
			names = c.schemas(child, names, followed)
		}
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
	return c.schemas(c.components[kind][name], names, followed)
}
