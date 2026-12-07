// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H3

package gates

// Every refusal the consent engine can return has its own sentence in the
// composer. A code with no sentence falls back to a line that names no reason.

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

const composerFindings = "../frontend/src/features/mail/composesendanyway.tsx"

// tsFindingEntry reads one `code: "key"` pair, bare or quoted, and a key that
// wraps onto the next line.
var tsFindingEntry = regexp.MustCompile(`["']?\b([a-z][a-z0-9_]*)\b["']?:\s*"compose\.sendAnyway\.finding\.`)

func TestEveryRefusalCodeHasAComposerSentence(t *testing.T) {
	t.Parallel()
	source, err := gatekit.ReadFile(composerFindings)
	if err != nil {
		t.Fatalf("reading the composer's findings: %v", err)
	}
	const marker = "const FINDING_KEYS: Readonly<Record<string, MessageKey>> = {"
	start := indexAfter(string(source), marker)
	if start < 0 {
		t.Fatalf("%s no longer declares FINDING_KEYS as an object literal; this gate is reading a shape that is gone", composerFindings)
	}
	end := indexAfter(string(source)[start:], "};")
	if end < 0 {
		t.Fatalf("%s's FINDING_KEYS literal is unterminated", composerFindings)
	}
	table := gatekit.TSWithoutComments(string(source)[start : start+end])
	var inTS []string
	for _, m := range tsFindingEntry.FindAllStringSubmatch(table, -1) {
		inTS = append(inTS, m[1])
	}
	if len(inTS) == 0 {
		t.Fatal("no entries parsed out of FINDING_KEYS; a gate that reads nothing agrees with everything")
	}
	if entries := strings.Count(table, `"compose.sendAnyway.finding.`); entries != len(inTS) {
		t.Fatalf("FINDING_KEYS holds %d sentence keys and this gate read %d codes; an entry it cannot parse is one it silently agrees with", entries, len(inTS))
	}

	inGo := commsauthz.RefusalCodes()
	for _, code := range inGo {
		if !slices.Contains(inTS, code) {
			t.Errorf("refusal %q has no sentence in FINDING_KEYS (%s), so the composer shows a line that names no reason", code, composerFindings)
		}
	}
	for _, code := range inTS {
		if !slices.Contains(inGo, code) {
			t.Errorf("FINDING_KEYS names %q, which commsauthz.RefusalCodes() does not return; remove it or add the code to the engine", code)
		}
	}
}
