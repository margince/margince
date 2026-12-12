// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind falsification H2

package gates

import (
	"strings"
	"testing"
)

//craft:ignore naked-any decoded resource JSON is narrowed before its wire fields are read
func (w *catalogCopyWalk) recordFieldsWire(where string, decoded any) {
	if !strings.HasSuffix(where, "margince://schema/record-fields") {
		return
	}
	document, ok := decoded.(map[string]any)
	if !ok {
		return
	}
	wire := map[string]bool{}
	for _, section := range []string{"create_record", "update_record"} {
		operation, ok := document[section].(map[string]any)
		if !ok {
			continue
		}
		for shape := range catalogValues(operation["fields"]) {
			wire[shape] = true
		}
		delete(operation, "fields")
	}
	for shape := range wire {
		w.wire = append(w.wire, catalogCopy{where, shape})
	}
}

func TestRecordFieldWireNotationKeepsItsEnumWhileNotesRemainCopy(t *testing.T) {
	t.Parallel()
	walk := &catalogCopyWalk{}
	walk.document(".documents.margince://schema/record-fields", `{"create_record":{"fields":{"activity":"{meeting_canceled_by?: \"them\"|\"us\"|\"other\"}"},"notes":["We write a note"]},"notation":"Read the keys"}`)
	if len(walk.copies) != 2 {
		t.Fatalf("prose census: %+v", walk.copies)
	}
	found := false
	for _, entry := range walk.copies {
		if entry.text == "We write a note" {
			found = true
		}
	}
	if !found {
		t.Fatal("the notes stopped being judged")
	}
}

func TestTheDocumentCensusIncludesItsWireShapes(t *testing.T) {
	t.Parallel()
	catalog, ok := readPublishedCatalog(t).(map[string]any)
	if !ok {
		t.Fatal("catalog is not an object")
	}
	walk := walkCatalogCopy(catalog)
	if len(walk.wire) == 0 {
		t.Fatal("no wire shapes read")
	}
	walk.wire = walk.wire[1:]
	if !strings.Contains(strings.Join(catalogShortParts(catalog, walk), "\n"), "documents") {
		t.Fatal("a skipped wire shape escaped the census")
	}
}
