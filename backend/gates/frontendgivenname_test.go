// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H3

package gates

// The brief's greeting and a drafted message must name a colleague by the same
// word. Both read a Vietnamese name's given name off one list of family names
// and skip one list of titles. Each TypeScript list is a declared mirror of its
// Go one, and each comparison runs both ways: a name on one side only fails.

import (
	"regexp"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
)

const frontendGreetingName = "../frontend/src/format/greetingname.ts"

var tsName = regexp.MustCompile(`"([^"]+)"`)

func TestTheFrontendFamilyNameListMatchesTheGoOne(t *testing.T) {
	t.Parallel()
	assertMirroredSet(t, "VIETNAMESE_FAMILY_NAMES", draftfloor.VietnameseFamilyNames())
}

func TestTheFrontendHonorificListMatchesTheGoOne(t *testing.T) {
	t.Parallel()
	assertMirroredSet(t, "HONORIFICS", draftfloor.Honorifics())
}

func assertMirroredSet(t *testing.T, name string, inGo []string) {
	t.Helper()
	source, err := gatekit.ReadFile(frontendGreetingName)
	if err != nil {
		t.Fatalf("reading the frontend greeting name rule: %v", err)
	}
	declared := regexp.MustCompile(`(?s)` + name + `[^=]*=\s*new Set\(\[(.*?)\]\)`)
	list := declared.FindSubmatch(source)
	if list == nil {
		t.Fatalf("%s no longer declares %s as a Set literal; this gate reads a shape that is gone", frontendGreetingName, name)
	}
	var inTS []string
	for _, m := range tsName.FindAllSubmatch([]byte(gatekit.TSWithoutComments(string(list[1]))), -1) {
		inTS = append(inTS, string(m[1]))
	}
	if len(inTS) == 0 {
		t.Fatalf("no names parsed out of the frontend %s; a gate that reads nothing agrees with everything", name)
	}
	slices.Sort(inTS)
	slices.Sort(inGo)
	if !slices.Equal(inTS, inGo) {
		t.Errorf("the %s lists differ:\nfrontend %v\nbackend  %v", name, inTS, inGo)
	}
}
