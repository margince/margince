// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The request a census write sends, built from its contract. It holds the
// required fields of its body and the archived record at the census place.
// Every other id that names a record holds a live one from the fixtures.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"mime/multipart"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// censusRequest is one write, ready to send.
type censusRequest struct {
	method, path string
	headers      map[string]string
	//craft:ignore naked-any a request body is whatever JSON shape the contract declares
	body      any
	multipart bool
	// versionOf is the record path whose version If-Match carries, or "".
	versionOf string
	// subject is the record a fix put in place of the census record, whose
	// traces and reads the census then checks, or "".
	subject string
}

// requestBuilder builds the requests of one census place.
type requestBuilder struct {
	t     *testing.T
	e     *apptest.AppEnv
	doors map[string]archiveDoor
	place recordPlace
	// archived is the id of the archived record the place names, and kind the
	// type token a sibling field states it with.
	archived, kind string
	me, colleague  string
}

// kindToken is how a request names the kind of door's record beside its id:
// the singular of the record path's first segment.
func kindToken(door archiveDoor) string {
	segment, _, _ := strings.Cut(strings.TrimPrefix(door.record, "/"), "/")
	switch {
	case strings.HasSuffix(segment, "ies"):
		return strings.TrimSuffix(segment, "ies") + "y"
	case strings.HasSuffix(segment, "s"):
		return strings.TrimSuffix(segment, "s")
	}
	return segment
}

// liveRecord makes one live record of door's kind and answers its id.
func (b *requestBuilder) liveRecord(door string) string {
	fixture, ok := archiveFixtures[door]
	if !ok {
		b.t.Fatalf("the request needs a live record of %s, which has no fixture", door)
	}
	return fixture(b.t, b.e).record
}

// pathOf fills the write's path. params are the ones a fixture made; the
// census place's own parameter is the archived record.
func (b *requestBuilder) pathOf(w censusWrite, params map[string]string) string {
	path := w.path
	for _, p := range w.params {
		if p.Value == nil || p.Value.In != openapi3.ParameterInPath {
			continue
		}
		name := p.Value.Name
		value, ok := params[name]
		switch {
		case b.place.in == "path" && b.place.at == name && params[name] == "":
			value, ok = b.archived, true
		case !ok && kindParam(p.Value):
			value, ok = b.kind, true
		case !ok:
			value, ok = b.sampledParam(p.Value)
		}
		if !ok {
			b.t.Fatalf("no value for the path parameter %s of %s", name, w.op)
		}
		path = strings.ReplaceAll(path, "{"+name+"}", value)
	}
	return "/v1" + path
}

// kindParam is whether a path parameter states the kind of the record beside it.
func kindParam(p *openapi3.Parameter) bool {
	lower := strings.ToLower(p.Name)
	return strings.HasSuffix(lower, "type") || strings.HasSuffix(lower, "kind")
}

func (b *requestBuilder) sampledParam(p *openapi3.Parameter) (string, bool) {
	if p.Schema == nil || p.Schema.Value == nil {
		return "", false
	}
	value := sampleScalar(p.Schema.Value)
	if hint, ok := sampleHints[p.Name]; ok {
		value = hint
	}
	switch v := value.(type) {
	case string:
		return v, true
	case int64:
		return strconv.FormatInt(v, 10), true
	}
	return "", false
}

// bodyOf builds the write's body, or nil for a write that takes none.
//
//craft:ignore naked-any a request body is whatever JSON shape the contract declares
func (b *requestBuilder) bodyOf(w censusWrite) (any, bool) {
	if w.operation.RequestBody == nil || w.operation.RequestBody.Value == nil {
		return nil, false
	}
	content := w.operation.RequestBody.Value.Content
	for _, mediaType := range []string{"application/json", "multipart/form-data"} {
		if media := content.Get(mediaType); media != nil && media.Schema != nil {
			at := ""
			if b.place.in == "body" {
				at = b.place.at
			}
			return b.value(media.Schema, at, ""), mediaType == "multipart/form-data"
		}
	}
	b.t.Fatalf("%s takes no JSON or multipart body", w.op)
	return nil, false
}

// value samples a schema. at is the rest of the census field's path below
// this schema, "" when the census place is not inside it. name is the
// property the schema sits under.
//
//craft:ignore naked-any a sampled value mirrors whatever JSON shape the schema declares
func (b *requestBuilder) value(ref *openapi3.SchemaRef, at, name string) any {
	s := ref.Value
	if branches := slices.Concat(s.OneOf, s.AnyOf); len(branches) > 0 && len(s.Properties) == 0 {
		return b.value(b.branchFor(branches, at), at, name)
	}
	if s.Type.Is(openapi3.TypeArray) || (len(s.AllOf) == 0 && s.Items != nil) {
		if s.Items == nil {
			return []any{}
		}
		if rest, ok := strings.CutPrefix(at, "[]."); ok || at == "[]" {
			return []any{b.value(s.Items, rest, name)}
		}
		items := make([]any, 0, s.MinItems)
		for range s.MinItems {
			items = append(items, b.value(s.Items, "", name))
		}
		return items
	}
	if len(s.Properties) > 0 || len(s.AllOf) > 0 || s.Type.Is(openapi3.TypeObject) {
		return b.object(s, at)
	}
	return b.scalar(ref, name)
}

// branchFor picks the oneOf branch that holds the census field, or the first.
func (b *requestBuilder) branchFor(branches openapi3.SchemaRefs, at string) *openapi3.SchemaRef {
	head, _, _ := strings.Cut(strings.TrimPrefix(at, "[]."), ".")
	for _, branch := range branches {
		if _, ok := propertiesOf(branch.Value)[head]; ok && head != "" {
			return branch
		}
	}
	return branches[0]
}

// propertiesOf merges a schema's own properties with its allOf parts'.
func propertiesOf(s *openapi3.Schema) openapi3.Schemas {
	props := openapi3.Schemas{}
	for _, part := range s.AllOf {
		maps.Copy(props, propertiesOf(part.Value))
	}
	maps.Copy(props, s.Properties)
	return props
}

func requiredOf(s *openapi3.Schema) []string {
	required := slices.Clone(s.Required)
	for _, part := range s.AllOf {
		required = append(required, requiredOf(part.Value)...)
	}
	return required
}

// object samples the required properties, the one on the census field's
// path, and the kind field beside the census id.
//
//craft:ignore naked-any a sampled object mirrors whatever JSON shape the schema declares
func (b *requestBuilder) object(s *openapi3.Schema, at string) map[string]any {
	props := propertiesOf(s)
	head, rest, _ := strings.Cut(at, ".")
	head, arrayRest, inArray := strings.Cut(head, "[]")
	if inArray {
		rest = strings.TrimSuffix("[]"+arrayRest+"."+rest, ".")
	}
	out := map[string]any{}
	for _, name := range slices.Concat(requiredOf(s), []string{head}) {
		field, ok := props[name]
		if !ok || name == "" {
			continue
		}
		fieldAt := ""
		if name == head {
			fieldAt = rest
		}
		if name == head && rest == "" {
			out[name] = b.censusValue(field)
			continue
		}
		out[name] = b.value(field, fieldAt, name)
	}
	b.stateKinds(props, out, head != "")
	return out
}

// censusValue is the archived id, or a list of it for an array of ids.
//
//craft:ignore naked-any the id goes where the schema puts it, alone or in a list
func (b *requestBuilder) censusValue(field *openapi3.SchemaRef) any {
	if field.Value.Type.Is(openapi3.TypeArray) {
		return []any{b.archived}
	}
	return b.archived
}

// stateKinds sets a kind field beside a polymorphic id. Beside the census
// field it states the archived record's kind; beside another id it states the
// first kind that id may name.
//
//craft:ignore naked-any a sampled object mirrors whatever JSON shape the schema declares
func (b *requestBuilder) stateKinds(props openapi3.Schemas, out map[string]any, holdsCensus bool) {
	for name, field := range props {
		if !strings.HasSuffix(name, "type") && !strings.HasSuffix(name, "kind") {
			continue
		}
		enum := field.Value.Enum
		if holdsCensus && slices.Contains(enum, any(b.kind)) {
			out[name] = b.kind
			continue
		}
		idName := strings.TrimSuffix(strings.TrimSuffix(name, "type"), "kind") + "id"
		if _, idSet := out[idName]; idSet && out[name] == nil && len(enum) > 0 {
			out[name] = b.kindOfSampledID(props[idName], enum)
		}
	}
}

// kindOfSampledID is the kind token of the first door an id names that its
// kind field accepts. The live record the sampled id holds is of that kind.
//
//craft:ignore naked-any an enum value is whatever scalar the contract lists
func (b *requestBuilder) kindOfSampledID(id *openapi3.SchemaRef, enum []any) any {
	doors, _ := statedDoors(id)
	for _, door := range doors {
		if token := kindToken(b.doors[door]); slices.Contains(enum, any(token)) {
			return token
		}
	}
	return enum[0]
}

// scalar samples one leaf. An id that names an archivable record holds a live
// one; an id of a member holds the caller.
//
//craft:ignore naked-any a sampled leaf is whatever scalar the schema declares
func (b *requestBuilder) scalar(ref *openapi3.SchemaRef, name string) any {
	if doors, stated := statedDoors(ref); stated && len(doors) > 0 {
		return b.liveRecord(doors[0])
	}
	if idLooking.MatchString(name) && namesAMember(name) {
		return b.me
	}
	if hint, ok := sampleHints[name]; ok {
		return hint
	}
	return sampleScalar(ref.Value)
}

// sampleHints are values for fields whose contract states a type and not the
// value a valid request holds.
//
//craft:ignore naked-any a hint is whatever scalar its field takes
var sampleHints = map[string]any{
	"currency": "EUR",
	"language": "de",
	"url":      "https://example.test/census",
	"end":      "2026-03-02T11:00:00Z",
	"timezone": "Europe/Berlin",
}

// namesAMember is whether an id field names a workspace member.
func namesAMember(name string) bool {
	for _, member := range []string{"user", "owner", "assignee", "steward", "host", "introducer", "recipient", "coordinator"} {
		if strings.Contains(name, member) {
			return true
		}
	}
	return false
}

// statedDoors reads x-names-record of one schema, beside its $ref or on it.
// TestEveryRequestIdStatesTheRecordItNames holds each mark well formed.
func statedDoors(ref *openapi3.SchemaRef) ([]string, bool) {
	doors, stated, _ := readMark(ref.Extensions, ref.Value.Extensions)
	return doors, stated
}

// sampleScalar is one value a scalar schema accepts.
//
//craft:ignore naked-any a sampled leaf is whatever scalar the schema declares
func sampleScalar(s *openapi3.Schema) any {
	switch {
	case slices.Contains(s.Enum, any("workspace")):
		// A workspace scope names no owner or team, so it needs no id beside it.
		return "workspace"
	case len(s.Enum) > 0:
		for _, v := range s.Enum {
			if v != nil {
				return v
			}
		}
	case s.Default != nil:
		return s.Default
	case s.Example != nil:
		return s.Example
	}
	switch {
	case s.Type.Is(openapi3.TypeInteger), s.Type.Is(openapi3.TypeNumber):
		if s.Min != nil {
			return int64(*s.Min)
		}
		return int64(1)
	case s.Type.Is(openapi3.TypeBoolean):
		return false
	case s.Type.Is(openapi3.TypeObject):
		return map[string]any{}
	}
	return sampleString(s)
}

func sampleString(s *openapi3.Schema) string {
	switch s.Format {
	case "uuid":
		return ids.NewV7().String()
	case "date":
		return "2026-03-02"
	case "date-time":
		return "2026-03-02T10:00:00Z"
	case "email":
		return "census@example.test"
	case "uri", "url":
		return "https://example.test/census"
	}
	text := "Census sample " + ids.NewV7().String()[24:]
	if s.MaxLength != nil && uint64(len(text)) > *s.MaxLength {
		text = text[:*s.MaxLength]
	}
	for uint64(len(text)) < s.MinLength {
		text += " sample"
	}
	return text
}

// send makes the call as e and answers its status and problem.
func (r censusRequest) send(t *testing.T, e *apptest.AppEnv) (int, censusProblem) {
	t.Helper()
	var answer wireAnswer
	if r.multipart {
		if r.method != http.MethodPost {
			t.Fatalf("a multipart %s is not a census request this test can send", r.method)
		}
		form, contentType := multipartOf(t, r.body)
		status, raw := apptest.PostUpload(t, e, r.path, r.headers, form, contentType)
		answer = wireAnswer{status: status, body: []byte(raw)}
	} else {
		answer = callKeepingBody(t, e, r.method, r.path, r.body, r.headers)
	}
	return answer.status, answer.problem()
}

// problem decodes a refusal. A success may answer a file or no body, which
// holds no problem.
func (a wireAnswer) problem() censusProblem {
	var problem censusProblem
	if err := json.Unmarshal(a.body, &problem); err != nil {
		return censusProblem{}
	}
	return problem
}

// multipartOf writes a sampled body as form fields, with a small PDF as the file.
//
//craft:ignore naked-any a sampled body is whatever shape the contract declares
func multipartOf(t *testing.T, body any) (*bytes.Buffer, string) {
	t.Helper()
	fields, ok := body.(map[string]any)
	if !ok {
		t.Fatalf("a multipart body is a map of form fields, not %T", body)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for name, value := range fields {
		if name == "file" {
			continue
		}
		if err := mw.WriteField(name, fmt.Sprint(value)); err != nil {
			t.Fatal(err)
		}
	}
	part, err := mw.CreateFormFile("file", "census.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("%PDF-1.4 census")); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, mw.FormDataContentType()
}
