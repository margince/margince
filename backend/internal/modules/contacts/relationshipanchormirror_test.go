// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"os"
	"regexp"
	"strings"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const frontendEdgeAnchors = "../../../../frontend/src/lib/relationshipkinds.ts"

var tsEdgeAnchor = regexp.MustCompile(`["']?\b([a-z_]+)\b["']?:\s*"([a-z]+)"`)

// The Add form offers an edge by the record it hangs on, and the write is gated
// on that same record. A kind the two place apart is a button the server
// refuses, or a verb nobody is offered.
func TestTheFrontendHangsEachEdgeOnTheRecordTheServerGates(t *testing.T) {
	t.Parallel()
	// The test cache does not see a file outside this module by itself.
	if err := gatekit.DeclareInputs(os.Getenv, frontendEdgeAnchors); err != nil {
		t.Fatal(err)
	}
	source, err := gatekit.ReadText(frontendEdgeAnchors)
	if err != nil {
		t.Fatal(err)
	}
	_, declared, found := strings.Cut(source, "export const EDGE_ANCHOR")
	_, declared, opened := strings.Cut(declared, "= {")
	table, _, closed := strings.Cut(declared, "};")
	if !found || !opened || !closed {
		t.Fatalf("%s no longer declares EDGE_ANCHOR as an object literal", frontendEdgeAnchors)
	}
	entries := tsEdgeAnchor.FindAllStringSubmatch(gatekit.TSWithoutComments(table), -1)
	if len(entries) == 0 {
		t.Fatal("no kind parsed out of EDGE_ANCHOR, so this test compares nothing")
	}
	for _, entry := range entries {
		kind, got := entry[1], entry[2]
		// The TypeScript compiler holds that every kind is listed; an anchor for
		// a kind the contract does not know would answer the switch's default.
		if !commonapi.RelationshipKind(kind).Valid() {
			t.Errorf("EDGE_ANCHOR names %q, which is no relationship kind", kind)
			continue
		}
		if want, _ := relationshipAnchor(kind); got != want {
			t.Errorf("EDGE_ANCHOR hangs %s on the %s, and the server gates it on the %s", kind, got, want)
		}
	}
}
