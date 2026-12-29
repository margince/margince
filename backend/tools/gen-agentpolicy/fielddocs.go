// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"strings"

	"github.com/margince/margince/backend/tools/internal/oasschema"
)

// refWalk is one schema's $ref resolution: the schemas it reads, the refs open on
// the current path, and whether each body field keeps its description.
type refWalk struct {
	schemas   oasschema.Object
	open      map[string]bool
	fieldDocs bool
}

// resolveProperties resolves a `properties` map, whose keys are field names and
// so are never prose: a field may be called description.
func (w *refWalk) resolveProperties(named oasschema.Object, depth int) (oasschema.Object, error) {
	out := make(oasschema.Object, len(named))
	for field, member := range named {
		resolved, err := w.resolve(member, depth)
		if err != nil {
			return nil, err
		}
		if doc := w.fieldDoc(member); doc != "" {
			if fields, isMap := resolved.(oasschema.Object); isMap {
				fields["description"] = oasschema.Text(doc)
			}
		}
		out[field] = resolved
	}
	return out, nil
}

// fieldDoc is a body field's description: its own, or else the one of the
// schema its $ref names. Empty outside a body, where the words stay out.
func (w *refWalk) fieldDoc(member oasschema.Node) string {
	fields, isMap := member.(oasschema.Object)
	if !w.fieldDocs || !isMap {
		return ""
	}
	if doc, ok := fields.Text("description"); ok {
		return oneLine(doc)
	}
	ref, _ := fields.Text("$ref")
	target, _ := w.schemas.Component(ref)
	doc, _ := target.Text("description")
	return oneLine(doc)
}

// oneLine is a contract description as a body field carries it.
func oneLine(doc string) string {
	return strings.Join(strings.Fields(doc), " ")
}
