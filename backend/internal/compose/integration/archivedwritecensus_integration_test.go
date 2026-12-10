// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The writes that name an archivable record, read from crm.yaml. A path
// parameter names the record whose archive's path it ends. Any other id in a
// path or a request body states x-names-record. A new id with no statement
// fails here until it has one.

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// namesRecordMark is a request id's statement of the record it names. It is
// the archive operation of that record's kind, or a list of them when a field
// beside the id picks the kind. False is a kind that has no archive.
const namesRecordMark = "x-names-record"

// idLooking matches the request names that carry a record id.
var idLooking = regexp.MustCompile(`^id$|_ids?$|[a-z]Ids?$`)

// recordPlace is one place in a write's request that names an archivable
// record.
type recordPlace struct {
	op, method, path string
	// in is "path" or "body"; at is the parameter, or the body field's path
	// with [] for an array item.
	in, at string
	// door is the archive operation of the record the place names.
	door string
}

func (p recordPlace) String() string { return p.op + " " + p.in + " " + p.at + " → " + p.door }

// censusWrite is one write the census reads.
type censusWrite struct {
	op, method, path string
	operation        *openapi3.Operation
	params           openapi3.Parameters
}

// writesOf lists every POST, PUT, PATCH and DELETE in the contract.
func writesOf(doc *openapi3.T) []censusWrite {
	var writes []censusWrite
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
				continue
			}
			writes = append(writes, censusWrite{
				op: op.OperationID, method: method, path: path, operation: op,
				params: slices.Concat(item.Parameters, op.Parameters),
			})
		}
	}
	slices.SortFunc(writes, func(a, b censusWrite) int { return strings.Compare(a.op, b.op) })
	return writes
}

// archivedWriteCensus reads every place a write names an archivable record,
// and every request id that states nothing.
func archivedWriteCensus(t *testing.T) (places []recordPlace, unstated []string) {
	t.Helper()
	doc := loadContract(t)
	doors := archiveDoorsOf(t)
	byRecord := map[string]string{}
	for op, door := range doors {
		byRecord[door.record] = op
	}
	for _, w := range writesOf(doc) {
		_, isArchive := doors[w.op]
		reader := placeReader{write: w, doors: doors}
		for _, p := range w.params {
			if p.Value != nil && p.Value.In == openapi3.ParameterInPath && !isArchive {
				reader.pathParam(p, byRecord)
			}
		}
		if w.operation.RequestBody != nil && w.operation.RequestBody.Value != nil {
			for _, media := range w.operation.RequestBody.Value.Content {
				if media.Schema != nil {
					reader.body(media.Schema, "", w.op+" request body", map[*openapi3.Schema]bool{})
				}
			}
		}
		own := editedRecord(w, byRecord, doors)
		places = append(places, slices.DeleteFunc(reader.places, func(p recordPlace) bool {
			return p.in == "path" && (p.door == own || w.path == doors[p.door].record+"/restore")
		})...)
		unstated = append(unstated, reader.unstated...)
	}
	slices.SortFunc(places, func(a, b recordPlace) int { return strings.Compare(a.String(), b.String()) })
	return places, unstated
}

// editedRecord is the archive of the record w edits at that record's own
// path, or "". TestEveryArchivedRecordAnswersTheSameWay holds that edit and
// the path of each archive. A restore at the record's own …/restore is the
// way back from the archive.
func editedRecord(w censusWrite, byRecord map[string]string, doors map[string]archiveDoor) string {
	if door, ok := byRecord[w.path]; ok && doors[door].editMethod == w.method {
		return door
	}
	return ""
}

// placeReader collects the places of one write.
type placeReader struct {
	write    censusWrite
	doors    map[string]archiveDoor
	places   []recordPlace
	unstated []string
}

func (r *placeReader) add(in, at string, doors []string) {
	for _, door := range doors {
		r.places = append(r.places, recordPlace{op: r.write.op, method: r.write.method, path: r.write.path, in: in, at: at, door: door})
	}
}

// pathParam reads one path parameter. One that ends an archive's record path
// names that record. An {id} that ends no such path names a record of a kind
// with no archive.
func (r *placeReader) pathParam(p *openapi3.ParameterRef, byRecord map[string]string) {
	name := p.Value.Name
	prefix, _, _ := strings.Cut(r.write.path, "{"+name+"}")
	if door, ok := byRecord[prefix+"{"+name+"}"]; ok {
		r.add("path", name, []string{door})
		return
	}
	doors, stated := r.stated(p.Extensions, p.Value.Extensions, r.write.op+" path "+name)
	switch {
	case stated:
		r.add("path", name, doors)
	case name != "id" && idLooking.MatchString(name):
		r.unstated = append(r.unstated, r.write.op+" path parameter "+name)
	}
}

// body reads every field of a request body schema. home is where the field's
// schema is written, so a failure names the line to change.
func (r *placeReader) body(ref *openapi3.SchemaRef, at, home string, seen map[*openapi3.Schema]bool) {
	if ref == nil || ref.Value == nil || seen[ref.Value] {
		return
	}
	seen[ref.Value] = true
	defer delete(seen, ref.Value)
	if ref.Ref != "" {
		home = strings.TrimPrefix(ref.Ref, "#/components/schemas/")
	}
	s := ref.Value
	for _, sub := range slices.Concat(s.AllOf, s.OneOf, s.AnyOf) {
		r.body(sub, at, home, seen)
	}
	if s.Items != nil {
		r.body(s.Items, at+"[]", home+"[]", seen)
	}
	for name, field := range s.Properties {
		fieldAt := strings.TrimPrefix(at+"."+name, ".")
		fieldHome := home + "." + name
		doors, stated := r.stated(field.Extensions, field.Value.Extensions, fieldHome)
		switch {
		case stated:
			r.add("body", fieldAt, doors)
		case idLooking.MatchString(name):
			r.unstated = append(r.unstated, fieldHome+" (in "+r.write.op+")")
		}
		r.body(field, fieldAt, fieldHome, seen)
	}
}

// stated reads x-names-record of one request id, and reports a mark that
// names no archive where it is written.
//
//craft:ignore naked-any an x- extension is whatever YAML value the contract author wrote
func (r *placeReader) stated(beside, own map[string]any, where string) ([]string, bool) {
	doors, stated, malformed := readMark(beside, own)
	if malformed != "" {
		r.unstated = append(r.unstated, where+" "+malformed)
	}
	for _, door := range doors {
		if _, ok := r.doors[door]; !ok {
			r.unstated = append(r.unstated, where+" names "+door+", which crm.yaml does not declare as an archive")
		}
	}
	return doors, stated
}

// readMark reads x-names-record beside a $ref, or else on the schema itself.
// malformed says what is wrong with a mark that is neither false, an
// operationId nor a list of them.
//
//craft:ignore naked-any an x- extension is whatever YAML value the contract author wrote
func readMark(beside, own map[string]any) (doors []string, stated bool, malformed string) {
	mark, ok := beside[namesRecordMark]
	if !ok {
		mark, ok = own[namesRecordMark]
	}
	if !ok {
		return nil, false, ""
	}
	switch v := mark.(type) {
	case bool:
		if v {
			return nil, true, "states " + namesRecordMark + ": true, which names no archive"
		}
		return nil, true, ""
	case string:
		return []string{v}, true, ""
	case []any:
		if len(v) == 0 {
			return nil, true, "lists no operationId in " + namesRecordMark + "; state false for a kind with no archive"
		}
		for _, item := range v {
			door, isString := item.(string)
			if !isString {
				return nil, true, "lists a non-string in " + namesRecordMark
			}
			doors = append(doors, door)
		}
		return doors, true, ""
	}
	return nil, true, "states " + namesRecordMark + " as neither false, an operationId nor a list of them"
}

func TestEveryRequestIdStatesTheRecordItNames(t *testing.T) {
	t.Parallel()
	places, unstated := archivedWriteCensus(t)
	slices.Sort(unstated)
	for _, u := range slices.Compact(unstated) {
		t.Errorf("%s: state %s as the archive of the record it names, or false", u, namesRecordMark)
	}
	if len(places) == 0 {
		t.Fatal("the census found no write that names an archivable record")
	}
}
