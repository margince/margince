// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/margince/margince/backend/tools/internal/oasschema"
)

// readViewVerb is the tool every read with no verb of its own is served by.
const readViewVerb = "read_view"

// queryParameter is one parameter of an operation, decoded for its name, where
// it sits and the JSON type its schema gives it.
type queryParameter struct {
	Ref      string `yaml:"$ref"`
	Name     string `yaml:"name"`
	In       string `yaml:"in"`
	Required bool   `yaml:"required"`
	Style    string `yaml:"style"`
	Explode  *bool  `yaml:"explode"`
	Schema   struct {
		Ref    string        `yaml:"$ref"`
		Type   any           `yaml:"type"`
		Enum   []string      `yaml:"enum"`
		Format string        `yaml:"format"`
		Items  *parameterSet `yaml:"items"`
	} `yaml:"schema"`
}

// parameterSet is the schema of one member of an array parameter.
type parameterSet struct {
	Ref    string   `yaml:"$ref"`
	Enum   []string `yaml:"enum"`
	Format string   `yaml:"format"`
}

// viewQuery is one query parameter of a view's route: its JSON type, whether
// the route requires it, and the words or format its schema admits.
type viewQuery struct {
	name, jsonType string
	required       bool
	enum           []string
	format         string
}

// routeShape is what a route-backed verb passes on to its route. It holds the
// query parameters, whether the route takes If-Match and a JSON body, and the
// summary that describes the verb.
type routeShape struct {
	queries        []viewQuery
	ifMatch        bool
	idempotencyKey bool
	body           bool
	summary        string
	// uploadField is the form field of a route that takes one file as multipart.
	uploadField string
	// bodySchema is the route's JSON body schema, $refs resolved;
	// answerSchema is its first 2xx answer's.
	bodySchema   string
	answerSchema string
	// humanOnly names the body members only a human sets; agentValues the values
	// an agent may send in a member.
	humanOnly   []string
	agentValues map[string][]string
}

// readViewQueries names the query parameters of each route read_view serves,
// keyed as agentPolicies is, so the tool can pass on what the route takes.
func readViewQueries(paths map[string]map[string]yaml.Node, shared map[string]queryParameter,
	schemas map[string]schemaNode, policies []policy,
) (map[string][]viewQuery, error) {
	shapes, err := routeShapes(paths, shared, schemas, nil, policies, func(p policy) bool { return p.Tool == readViewVerb })
	out := map[string][]viewQuery{}
	for route, shape := range shapes {
		out[route] = shape.queries
	}
	return out, err
}

// deprecatedSummaryPrefix opens the summary of a route-backed verb whose operation is deprecated.
const deprecatedSummaryPrefix = "Deprecated: "

// routeShapes reads the shape of every route a selected policy names.
func routeShapes(paths map[string]map[string]yaml.Node, shared map[string]queryParameter,
	schemas map[string]schemaNode, rawSchemas oasschema.Object, policies []policy, selected func(policy) bool,
) (map[string]routeShape, error) {
	out := map[string]routeShape{}
	for _, p := range policies {
		if !selected(p) {
			continue
		}
		method, route, _ := strings.Cut(p.Route, " ")
		path := strings.TrimPrefix(route, "/v1")
		var op struct {
			Summary     string           `yaml:"summary"`
			Deprecated  bool             `yaml:"deprecated"`
			Parameters  []queryParameter `yaml:"parameters"`
			RequestBody yaml.Node        `yaml:"requestBody"`
			Responses   yaml.Node        `yaml:"responses"`
		}
		node := paths[path][strings.ToLower(method)]
		if err := node.Decode(&op); err != nil {
			return nil, fmt.Errorf("%s: %w", p.Route, err)
		}
		// Parameters declared on the path item hold for every operation on it.
		var onPath []queryParameter
		if item, declared := paths[path]["parameters"]; declared {
			if err := item.Decode(&onPath); err != nil {
				return nil, fmt.Errorf("%s: path parameters: %w", p.Route, err)
			}
		}
		op.Parameters = append(onPath, op.Parameters...)
		shape := routeShape{queries: []viewQuery{}, body: op.RequestBody.Kind != 0, summary: strings.TrimSpace(op.Summary)}
		// An in-process tool call never sees the route's deprecation header, so the summary carries it.
		if op.Deprecated {
			shape.summary = deprecatedSummaryPrefix + shape.summary
		}
		if rawSchemas != nil {
			body, marks, err := bodySchema(&op.RequestBody, rawSchemas)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", p.Route, err)
			}
			shape.bodySchema, shape.humanOnly, shape.agentValues = body, marks.HumanOnly, marks.AgentValues
			answer, err := answerSchema(op.Responses, rawSchemas)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", p.Route, err)
			}
			shape.answerSchema = answer
			field, err := uploadField(&op.RequestBody)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", p.Route, err)
			}
			shape.uploadField = field
		}
		for _, param := range op.Parameters {
			if param.Ref != "" {
				resolved, ok := shared[strings.TrimPrefix(param.Ref, "#/components/parameters/")]
				if !ok {
					return nil, fmt.Errorf("%s names parameter %s, which components.parameters does not declare", p.Route, param.Ref)
				}
				param = resolved
			}
			if param.In == "header" && param.Name == "If-Match" {
				shape.ifMatch = true
			}
			if param.In == "header" && param.Name == "Idempotency-Key" && param.Required {
				shape.idempotencyKey = true
			}
			if param.In == "header" && param.Required && param.Name != "If-Match" && param.Name != "Idempotency-Key" {
				return nil, fmt.Errorf("%s requires header %s, which the in-process door cannot send", p.Route, param.Name)
			}
			if param.In != "query" {
				continue
			}
			query, err := queryOf(param, schemas)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", p.Route, err)
			}
			shape.queries = append(shape.queries, query)
		}
		sort.Slice(shape.queries, func(i, j int) bool { return shape.queries[i].name < shape.queries[j].name })
		out[p.Route] = shape
	}
	return out, nil
}

// queryOf reads a query parameter as a verb passes it on, through a component
// $ref for its type and words.
func queryOf(param queryParameter, schemas map[string]schemaNode) (viewQuery, error) {
	jsonType, err := parameterType(param, schemas)
	if err != nil {
		return viewQuery{}, err
	}
	query := viewQuery{name: param.Name, jsonType: jsonType, required: param.Required, enum: param.Schema.Enum, format: param.Schema.Format}
	if component, ok := schemas[strings.TrimPrefix(param.Schema.Ref, "#/components/schemas/")]; ok && param.Schema.Ref != "" {
		query.enum, query.format = component.Enum, component.Format
	}
	if jsonType != "array" {
		return query, nil
	}
	// The door sends a list as one key per member: OpenAPI's form with explode,
	// the default for a query parameter.
	explode := param.Explode == nil || *param.Explode
	if (param.Style != "" && param.Style != "form") || !explode {
		return viewQuery{}, fmt.Errorf("parameter %s is a list the route reads as style %q explode %t, "+
			"and the door sends a list only as one key per member (style form, explode true)",
			param.Name, param.Style, explode)
	}
	if items := param.Schema.Items; items != nil {
		query.enum, query.format = items.Enum, items.Format
		if items.Ref != "" {
			component, ok := schemas[strings.TrimPrefix(items.Ref, "#/components/schemas/")]
			if !ok {
				return viewQuery{}, fmt.Errorf("parameter %s names item schema %s, which components.schemas does not declare", param.Name, items.Ref)
			}
			query.enum, query.format = component.Enum, component.Format
		}
	}
	return query, nil
}

// parameterType reads a parameter's JSON type, through a component $ref, with
// a nullable type list read as its one non-null member.
func parameterType(param queryParameter, schemas map[string]schemaNode) (string, error) {
	declared := param.Schema.Type
	if param.Schema.Ref != "" {
		component, ok := schemas[strings.TrimPrefix(param.Schema.Ref, "#/components/schemas/")]
		if !ok {
			return "", fmt.Errorf("parameter %s names schema %s, which components.schemas does not declare", param.Name, param.Schema.Ref)
		}
		declared = component.Type
	}
	switch t := declared.(type) {
	case string:
		return t, nil
	case []any:
		for _, member := range t {
			if name, ok := member.(string); ok && name != "null" {
				return name, nil
			}
		}
	case nil:
		return "string", nil
	}
	return "", fmt.Errorf("parameter %s declares type %v, which names no JSON type", param.Name, declared)
}

func renderViews(views map[string][]viewQuery) string {
	var b strings.Builder
	b.WriteString(`
// readViewQueries are the query parameters of each route read_view serves, so
// the tool passes on every one the route takes, typed as the route types it.
var readViewQueries = map[string][]viewQuery{
`)
	routes := make([]string, 0, len(views))
	for route := range views {
		routes = append(routes, route)
	}
	sort.Strings(routes)
	for _, route := range routes {
		fmt.Fprintf(&b, "\t%q: {", route)
		for i, q := range views[route] {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(q.literal())
		}
		b.WriteString("},\n")
	}
	b.WriteString("}\n")
	return b.String()
}

// literal is the query parameter as Go source, naming only what it declares.
func (q viewQuery) literal() string {
	fields := []string{fmt.Sprintf("Name: %q", q.name), fmt.Sprintf("Type: %q", q.jsonType)}
	if q.required {
		fields = append(fields, "Required: true")
	}
	if len(q.enum) > 0 {
		fields = append(fields, fmt.Sprintf("Enum: %#v", q.enum))
	}
	if q.format != "" {
		fields = append(fields, fmt.Sprintf("Format: %q", q.format))
	}
	return "{" + strings.Join(fields, ", ") + "}"
}

func renderRouteShapes(shapes map[string]routeShape) string {
	var b strings.Builder
	b.WriteString(`
// routeVerbShapes is what each route-backed verb passes on to its route: the
// query parameters typed as the route types them, If-Match, a JSON body, and
// the file field of an upload, and the summary that describes the verb.
var routeVerbShapes = map[string]routeVerbShape{
`)
	routes := make([]string, 0, len(shapes))
	for route := range shapes {
		routes = append(routes, route)
	}
	sort.Strings(routes)
	for _, route := range routes {
		shape := shapes[route]
		fmt.Fprintf(&b, "\t%q: {Summary: %q, IfMatch: %t, IdempotencyKey: %t, Body: %t, UploadField: %q, BodySchema: %q, AnswerSchema: %q, Query: []viewQuery{",
			route, shape.summary, shape.ifMatch, shape.idempotencyKey, shape.body && shape.uploadField == "", shape.uploadField, shape.bodySchema, shape.answerSchema)
		for i, q := range shape.queries {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(q.literal())
		}
		b.WriteString("}")
		if len(shape.humanOnly) > 0 {
			fmt.Fprintf(&b, ", HumanOnly: %#v", shape.humanOnly)
		}
		if len(shape.agentValues) > 0 {
			fmt.Fprintf(&b, ", AgentValues: %#v", shape.agentValues)
		}
		b.WriteString("},\n")
	}
	b.WriteString("}\n")
	return b.String()
}
