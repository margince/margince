// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H3

package gates

// A refused business reply is one word in five places. The connector names it,
// the contract enum lists it, and the 422 sends it as a problem code. Each
// catalog words it, and the screen maps the code to those words. Each pair is
// compared both ways, so a word added or dropped on one side fails.

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const (
	businessReplyCopyStem = "compose.businessReply."
	businessReplyCodeStem = "business_reply_"
	businessReplyCopyMap  = "BUSINESS_REPLY_REFUSAL_COPY"
)

var (
	businessReplyCopyBlock = regexp.MustCompile(`(?s)const ` + businessReplyCopyMap + `\b[^=]*=\s*\{(.*?)\};`)
	// An entry the pattern cannot read fails the count below rather than
	// shrinking the census.
	businessReplyCopyEntry = regexp.MustCompile(`(?m)^\s*"?([a-z_]+)"?\s*:\s*"([^"]*)"`)
	tsObjectEntryLine      = regexp.MustCompile(`(?m)^\s*\S.*:`)
)

func TestEveryBusinessReplyRefusalIsOneWordFromServerToScreen(t *testing.T) {
	t.Parallel()
	var inGo []string
	for _, reason := range connector.BusinessReplyRefusals() {
		inGo = append(inGo, string(reason))
		refused := &connector.BusinessReplyRefusedError{Reason: reason}
		if _, code, _ := refused.FieldFault(); code != businessReplyCodeStem+string(reason) {
			t.Errorf("refusal %q is sent as code %q, want %q: the screen finds its copy by that code", reason, code, businessReplyCodeStem+string(reason))
		}
		if refused.Error() == "" {
			t.Errorf("refusal %q has no text for an API reader", reason)
		}
	}
	if len(inGo) == 0 {
		t.Fatal("connector.BusinessReplyRefusals lists nothing: a gate that reads nothing agrees with everything")
	}
	slices.Sort(inGo)
	const goOwner = "connector.BusinessReplyRefusals"
	sameRefusals(t, goOwner, inGo, "ActivityBusinessReply.refusal in api/crm.yaml", crmYAMLEnum(t, "ActivityBusinessReply", "refusal"))
	for _, catalog := range frontendCatalogs {
		var worded []string
		for key := range tsCatalogKeys(t, catalog) {
			if reason, ok := strings.CutPrefix(key, businessReplyCopyStem); ok {
				worded = append(worded, reason)
			}
		}
		sameRefusals(t, goOwner, inGo, "the "+businessReplyCopyStem+"* keys of frontend/src/i18n/"+catalog, worded)
	}
	sameRefusals(t, goOwner, inGo, businessReplyCopyMap+" in "+problemCopyOwner, businessReplyCopiedRefusals(t))
}

// businessReplyCopiedRefusals reads the refusals the problem-code map words,
// failing on an entry that names another refusal's copy.
func businessReplyCopiedRefusals(t *testing.T) []string {
	t.Helper()
	source, err := gatekit.ReadText(problemCopyOwner)
	if err != nil {
		t.Fatalf("reading %s: %v", problemCopyOwner, err)
	}
	block := businessReplyCopyBlock.FindStringSubmatch(gatekit.TSWithoutComments(source))
	if block == nil {
		t.Fatalf("%s no longer declares %s as an object literal; this gate reads a shape that is gone", problemCopyOwner, businessReplyCopyMap)
	}
	entries := businessReplyCopyEntry.FindAllStringSubmatch(block[1], -1)
	if lines := len(tsObjectEntryLine.FindAllString(block[1], -1)); lines != len(entries) || lines == 0 {
		t.Fatalf("%s: read %d of the %d entries of %s; write each as reason: \"key\" on its own line", problemCopyOwner, len(entries), lines, businessReplyCopyMap)
	}
	var copied []string
	for _, entry := range entries {
		if entry[2] != businessReplyCopyStem+entry[1] {
			t.Errorf("%s words refusal %q with %q, want %q", businessReplyCopyMap, entry[1], entry[2], businessReplyCopyStem+entry[1])
		}
		copied = append(copied, entry[1])
	}
	return copied
}

// sameRefusals fails for each refusal one owner lists and the other does not.
func sameRefusals(t *testing.T, owner string, want []string, other string, got []string) {
	t.Helper()
	for _, reason := range want {
		if !slices.Contains(got, reason) {
			t.Errorf("%s lists refusal %q and %s does not", owner, reason, other)
		}
	}
	for _, reason := range got {
		if !slices.Contains(want, reason) {
			t.Errorf("%s lists refusal %q and %s does not", other, reason, owner)
		}
	}
}
