// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H3

package gates

// The brief's greeting and a drafted message must name a colleague by the same
// word. So each TypeScript list of titles, surname particles and family names mirrors
// its Go one. This compares both directions: an entry on one side only fails.

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
)

const (
	frontendGreetingName = "../frontend/src/format/greetingname.ts"
	frontendNameTitle    = "../frontend/src/format/nametitle.ts"
)

var tsListEntry = regexp.MustCompile(`"([^"]+)"`)

func TestTheFrontendFamilyNameListMatchesTheGoOne(t *testing.T) {
	t.Parallel()
	requireFrontendSetMatches(t, frontendGreetingName, "VIETNAMESE_FAMILY_NAMES", draftfloor.VietnameseFamilyNames())
}

func TestTheFrontendNameTitleListsMatchTheGoOnes(t *testing.T) {
	t.Parallel()
	for constant, inGo := range map[string][]string{
		"NAME_TITLES":       draftfloor.NameTitles(),
		"LATER_TITLES":      draftfloor.LaterTitles(),
		"UNDOTTED_TITLES":   draftfloor.UndottedTitles(),
		"ADDRESS_FORMS":     draftfloor.AddressForms(),
		"DEGREE_PARTS":      draftfloor.DegreeParts(),
		"SURNAME_PARTICLES": draftfloor.SurnameParticles(),
	} {
		t.Run(constant, func(t *testing.T) {
			t.Parallel()
			requireFrontendSetMatches(t, frontendNameTitle, constant, inGo)
		})
	}
}

// requireFrontendSetMatches compares sorted lists, not sets, so a duplicate on
// one side fails too.
func requireFrontendSetMatches(t *testing.T, path, constant string, inGo []string) {
	t.Helper()
	inTS := frontendSetEntries(t, path, constant)
	slices.Sort(inTS)
	slices.Sort(inGo)
	if !slices.Equal(inTS, inGo) {
		t.Errorf("%s in %s differs from its Go list:\nfrontend %v\nbackend  %v", constant, path, inTS, inGo)
	}
}

// frontendSetEntries reads the string entries of an exported Set literal.
func frontendSetEntries(t *testing.T, path, constant string) []string {
	t.Helper()
	source, err := gatekit.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	declaration := regexp.MustCompile(`(?s)export const ` + constant + `\b[^=]*=\s*new Set\(\[(.*?)\]\)`)
	list := declaration.FindStringSubmatch(gatekit.TSWithoutComments(string(source)))
	if list == nil {
		t.Fatalf("%s no longer declares %s as an exported Set literal; this gate reads a shape that is gone", path, constant)
	}
	if rest := strings.Trim(tsListEntry.ReplaceAllString(list[1], ""), ", \n\t"); rest != "" {
		t.Fatalf("%s holds %q, which is no plain string entry, so this gate would read a short list", constant, rest)
	}
	var entries []string
	for _, m := range tsListEntry.FindAllStringSubmatch(list[1], -1) {
		entries = append(entries, m[1])
	}
	if len(entries) == 0 {
		t.Fatalf("no entries parsed out of %s; a gate that reads nothing agrees with everything", constant)
	}
	return entries
}
