// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package oasschema

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func read(t *testing.T, src string) Object {
	t.Helper()
	var object Object
	if err := yaml.Unmarshal([]byte(src), &object); err != nil {
		t.Fatal(err)
	}
	return object
}

const everyKind = `
shared: &shared { type: string, x-unknown: [kept, 1] }
alias: *shared
merged: { <<: *shared, title: '2026-01-02' }
numbers: [1, 1.0, 0.25, 9007199254740993, -9223372036854775808, 18446744073709551615]
flags: [true, false]
nothing: null
empty: { properties: {}, required: [] }
`

func TestASchemaIsWrittenBackAsAnUntypedReadingWritesIt(t *testing.T) {
	var untyped map[string]any
	if err := yaml.Unmarshal([]byte(everyKind), &untyped); err != nil {
		t.Fatal(err)
	}
	typed := read(t, everyKind)
	for format, marshal := range map[string]func(any) ([]byte, error){"JSON": json.Marshal, "YAML": yaml.Marshal} {
		want, err := marshal(untyped)
		if err != nil {
			t.Fatal(err)
		}
		got, err := marshal(typed)
		if err != nil || string(got) != string(want) {
			t.Errorf("%s = %s, %v; want %s", format, got, err, want)
		}
	}
}

func TestAKeyWrittenAsNullReadsAsAnAbsentOne(t *testing.T) {
	object := read(t, `{ enum: null }`)
	if _, listed := object.List("enum"); listed || object["enum"] != nil {
		t.Errorf("enum = %v, want no node", object["enum"])
	}
}

func TestADecodedDocumentThatDeclaresNoSchemaHasNoNode(t *testing.T) {
	var absent yaml.Node
	if node, err := Decode(&absent); err != nil || node != nil {
		t.Errorf("Decode = %v, %v; want no node", node, err)
	}
}

func TestAnAnchorThatContainsItselfIsRefused(t *testing.T) {
	const cycle = "&loop {type: object, properties: {child: *loop}}"
	var written yaml.Node
	if err := yaml.Unmarshal([]byte(cycle), &written); err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(&written); err == nil {
		t.Error("Decode accepted an anchor that contains itself")
	}
	var components map[string]Object
	if err := yaml.Unmarshal([]byte("Loop: "+cycle), &components); err == nil {
		t.Error("a decoded document accepted an anchor that contains itself")
	}
}

func TestAnUnquotedDateIsRefused(t *testing.T) {
	var object Object
	err := yaml.Unmarshal([]byte(`{ properties: { on: { default: 2026-01-02 } } }`), &object)
	if err == nil || !strings.Contains(err.Error(), "2026-01-02") {
		t.Errorf("err = %v, want the date named", err)
	}
}

func TestComponentReadsLocalSchemaRefsAlone(t *testing.T) {
	schemas := read(t, `{ Zone: { type: string } }`)
	if zone, known := schemas.Component("#/components/schemas/Zone"); !known || zone["type"] != Text("string") {
		t.Errorf("Zone = %v, %t; want its schema", zone, known)
	}
	for _, ref := range []string{"Zone", "#/components/schemas/Missing", "other.yaml#/components/schemas/Zone"} {
		if found, known := schemas.Component(ref); known {
			t.Errorf("%s = %v, want it unknown", ref, found)
		}
	}
}

func TestUniteLeavesTheListsItReadsUnchanged(t *testing.T) {
	const base = `{ type: object, required: [id], properties: { id: { type: string } } }`
	component := read(t, base)
	united := Object{"properties": component["properties"], "required": component["required"]}
	united.Unite(read(t, `{ title: Note, required: [note], properties: { note: { type: string } } }`))

	want := read(t, `{ title: Note, required: [id, note], properties: { id: { type: string }, note: { type: string } } }`)
	if !reflect.DeepEqual(united, want) {
		t.Errorf("united = %v, want %v", united, want)
	}
	if !reflect.DeepEqual(component, read(t, base)) {
		t.Errorf("the component became %v", component)
	}
}
