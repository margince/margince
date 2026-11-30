// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// fixtureSpec is a minimal components-only OpenAPI doc: one plain schema,
// one carrying the x-event-type / x-entity-type extensions the generator
// projects into EventType()/EntityType() methods plus an explicit x-version,
// and one carrying the event extensions but NO x-version (defaults to 1).
const fixtureSpec = `openapi: 3.1.0
info:
  title: gen-payloads fixture
  version: "1"
components:
  schemas:
    PlainThing:
      type: object
      properties:
        name:
          type: string
    PublicEventX:
      type: object
      x-event-type: x.happened
      x-entity-type: widget
      x-version: 2
      properties:
        id:
          type: string
    PublicEventY:
      type: object
      x-event-type: y.happened
      x-entity-type: widget2
      properties:
        id:
          type: string
`

// nilPayloadFixtureSpec is a standalone fixture (kept separate from
// fixtureSpec so its longer event-type name never perturbs gofmt's map-
// literal column alignment in the other tests' expected output): one
// event-tagged schema with zero properties, the shape that used to
// generate as oapi-codegen's default map[string]interface{} alias.
const nilPayloadFixtureSpec = `openapi: 3.1.0
info:
  title: gen-payloads nil-payload fixture
  version: "1"
components:
  schemas:
    PublicEventNil:
      type: object
      x-event-type: nil.happened
      x-entity-type: widget3
      additionalProperties: false
`

func TestGenerateSourceEmitsTypesAndEventMethods(t *testing.T) {
	src, err := generateSource([]byte(fixtureSpec), "testpkg", "PublicEventVersions", "")
	if err != nil {
		t.Fatalf("generateSource: %v", err)
	}

	want := []string{
		"package testpkg",
		"type PlainThing struct",
		"type PublicEventX struct",
		`func (PublicEventX) EventType() string { return "x.happened" }`,
		`func (PublicEventX) EntityType() string { return "widget" }`,
	}
	for _, w := range want {
		if !strings.Contains(src, w) {
			t.Errorf("generated source missing %q\n---\n%s", w, src)
		}
	}
}

// A schema without the event extensions gets no methods appended — only the
// struct. Guards against blanket method emission.
func TestGenerateSourceOmitsMethodsForPlainSchema(t *testing.T) {
	src, err := generateSource([]byte(fixtureSpec), "testpkg", "PublicEventVersions", "")
	if err != nil {
		t.Fatalf("generateSource: %v", err)
	}
	if strings.Contains(src, "func (PlainThing) EventType()") {
		t.Errorf("plain schema must not get an EventType method\n---\n%s", src)
	}
}

// TestGenerateSourceEmitsPublicEventVersions proves the generated
// PublicEventVersions map carries one entry per event-tagged schema: the
// explicit x-version for PublicEventX, and the default-to-1 for
// PublicEventY (which declares no x-version at all) — the single
// generated source of truth the coverage and version gates read.
func TestGenerateSourceEmitsPublicEventVersions(t *testing.T) {
	src, err := generateSource([]byte(fixtureSpec), "testpkg", "PublicEventVersions", "")
	if err != nil {
		t.Fatalf("generateSource: %v", err)
	}
	want := []string{
		"var PublicEventVersions = map[string]int{",
		`"x.happened": 2,`,
		`"y.happened": 1,`,
	}
	for _, w := range want {
		if !strings.Contains(src, w) {
			t.Errorf("generated source missing %q\n---\n%s", w, src)
		}
	}
	if strings.Contains(src, `"PlainThing"`) {
		t.Errorf("PublicEventVersions must not carry a plain (non-event) schema\n---\n%s", src)
	}
}

// TestGenerateSourceStructifiesEmptyEventPayload proves a nil-payload event
// schema (event-tagged, zero properties) generates as a real empty struct,
// never oapi-codegen's default map[string]interface{} alias for an empty
// object — a type alias to a builtin map cannot carry the EventType()/
// EntityType() methods this generator projects below it, so the map shape
// would fail to compile the moment those methods were appended.
func TestGenerateSourceStructifiesEmptyEventPayload(t *testing.T) {
	src, err := generateSource([]byte(nilPayloadFixtureSpec), "testpkg", "PublicEventVersions", "")
	if err != nil {
		t.Fatalf("generateSource: %v", err)
	}
	if !strings.Contains(src, "type PublicEventNil struct{}") {
		t.Errorf("generated source missing the structified empty type\n---\n%s", src)
	}
	if strings.Contains(src, "PublicEventNil = map[string]interface{}") {
		t.Errorf("generated source still aliases the nil-payload event to a map\n---\n%s", src)
	}
	for _, w := range []string{
		`func (PublicEventNil) EventType() string { return "nil.happened" }`,
		`func (PublicEventNil) EntityType() string { return "widget3" }`,
	} {
		if !strings.Contains(src, w) {
			t.Errorf("generated source missing %q\n---\n%s", w, src)
		}
	}
}

func TestEmptyEventAliasesAreParsedAsGo(t *testing.T) {
	t.Parallel()

	spec, err := openapi3.NewLoader().LoadFromData([]byte(nilPayloadFixtureSpec))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name         string
		declarations string
		wantError    bool
	}{
		{"interface alias", "type PublicEventNil = map[string]interface{}", false},
		{"any alias", "type PublicEventNil = map[string]any", false},
		{"spaced alias", "type PublicEventNil = map [ string ] interface { }", false},
		{"multiline alias", "type PublicEventNil = map[string]interface {\n}", false},
		{"non-string key", "type PublicEventNil = map[int]any", true},
		{"non-empty value", "type PublicEventNil = map[string]int", true},
		{"non-empty interface", "type PublicEventNil = map[string]interface { Value() string }", true},
		{"named map", "type PublicEventNil map[string]any", true},
		{"generic alias", "type PublicEventNil[T any] = map[string]any", true},
		{"missing declaration", "type Other = map[string]any", true},
		{"local declaration", "func other() { type PublicEventNil = map[string]any }", true},
		{"duplicate declarations", "type PublicEventNil = map[string]any\ntype PublicEventNil = map[string]any", true},
		{"malformed source", "type PublicEventNil = map[", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := "package testpkg\n" + tc.declarations + "\ntype Extra = map[string]any\n"
			got, err := structifyEmptyEventPayloads(body, spec)
			if tc.wantError {
				if err == nil {
					t.Fatal("an unexpected payload declaration was accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, "type PublicEventNil struct{}") {
				t.Errorf("the empty event has no defined struct: %s", got)
			}
			if !strings.Contains(got, "type Extra = map[string]any") {
				t.Errorf("an unrelated map alias changed: %s", got)
			}
		})
	}
}

// TestGenerateSourceRejectsFractionalVersion proves a non-integer x-version is
// rejected rather than silently truncated (1.5 -> 1), which would let a
// malformed contract pass the generated version gate.
func TestGenerateSourceRejectsFractionalVersion(t *testing.T) {
	const spec = `openapi: 3.1.0
info: { title: t, version: "1" }
components:
  schemas:
    PublicEventFrac:
      type: object
      x-event-type: frac.happened
      x-entity-type: widget
      x-version: 1.5
      properties:
        name: { type: string }
`
	if _, err := generateSource([]byte(spec), "testpkg", "PublicEventVersions", ""); err == nil {
		t.Fatal("a fractional x-version (1.5) must be rejected, not truncated to 1")
	}
}

// A second family compiles into the SAME Go package, so the versions map's
// name cannot be a constant: two files declaring PublicEventVersions would not
// compile. A family that no gate reads a version map for names none, and then
// none is emitted — the methods it does need are still there.
func TestAFamilyThatNamesNoVersionsMapEmitsNone(t *testing.T) {
	src, err := generateSource([]byte(fixtureSpec), "testpkg", "", "")
	if err != nil {
		t.Fatalf("generateSource: %v", err)
	}
	if strings.Contains(src, "map[string]int{") {
		t.Errorf("no versions map may be emitted when a family names none\n---\n%s", src)
	}
	if !strings.Contains(src, `func (PublicEventX) EventType() string { return "x.happened" }`) {
		t.Errorf("the event methods are still owed\n---\n%s", src)
	}
}

const sampleFixtureSpec = `openapi: 3.1.0
info:
  title: gen-payloads sample fixture
  version: "1"
components:
  schemas:
    PublicEventS:
      type: object
      x-event-type: s.happened
      x-entity-type: widget
      required: [deal_id]
      properties:
        deal_id: { type: string, format: uuid }
        to_status: { type: string, enum: [won, lost] }
        stage_name: { type: string }
        amount_minor: { type: integer, format: int64 }
        tags: { type: array, items: { type: string } }
        note: { type: [string, 'null'] }
`

func TestEveryEventSchemaGetsASampleBuiltFromItsProperties(t *testing.T) {
	src, err := generateSource([]byte(sampleFixtureSpec), "testpkg", "", "Samples")
	if err != nil {
		t.Fatal(err)
	}
	want := `"s.happened": "{\"amount_minor\":1,\"deal_id\":\"0190a7f2-0000-7000-8000-000000000010\",` +
		`\"note\":\"Sample note\",\"stage_name\":\"Sample stage name\",\"tags\":[\"Sample tags\"],\"to_status\":\"won\"}"`
	if !strings.Contains(src, "var Samples = map[string]string{") || !strings.Contains(src, want) {
		t.Fatalf("generated source lacks the expected sample:\n%s", src)
	}
}

func TestTwoSchemasForOneEventTypeAreRefused(t *testing.T) {
	spec := sampleFixtureSpec + `    PublicEventS2:
      type: object
      x-event-type: s.happened
      x-entity-type: widget
      properties:
        other: { type: string }
`
	if _, err := generateSource([]byte(spec), "testpkg", "", "Samples"); err == nil || !strings.Contains(err.Error(), "two schemas declare") {
		t.Fatal("a second schema for one event type must fail the generator, not overwrite its sample")
	}
}

// A currency sample is a code the API accepts, not prose. The contract declares
// these fields as plain strings, so only the name says what belongs in them.
func TestACurrencyFieldSamplesAnISOCode(t *testing.T) {
	stringSchema := &openapi3.Schema{Type: &openapi3.Types{openapi3.TypeString}}
	for _, name := range []string{"currency", "currency_at_change", "base_currency"} {
		if got := sampleValue(stringSchema, name, 0); got != "EUR" {
			t.Errorf("sampleValue(%q) = %v, want an ISO-4217 code", name, got)
		}
	}
	// Not every name holding the word is a currency field.
	if got := sampleValue(stringSchema, "currency_mismatch_reason", 0); got == "EUR" {
		t.Errorf("sampleValue(currency_mismatch_reason) = %v, want the generic sample", got)
	}
}
