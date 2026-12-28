// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"strings"
	"testing"
)

const goodOverride = `overrides:
  - task: capture_classify
    site: deal_topic
    mode: append
    system: "Our deals are named by project code."
    reason: "Our deals carry a project code in the subject."
    answer_schema:
      properties:
        results:
          items:
            properties:
              why: {anyOf: [{type: string}, {type: "null"}]}
            required: [why]
`

func readOverrides(t *testing.T, files map[string]string) (int, error) {
	t.Helper()
	units := map[string]map[string]string{}
	for unit, body := range files {
		units[unit] = map[string]string{"ai-task-overrides.yaml": body}
	}
	root := fragmentRoot(t, units)
	scanned, err := scanExtensions(root)
	if err != nil {
		return 0, err
	}
	decls, err := extensionAITaskOverrides(scanned)
	return len(decls), err
}

func TestAITaskOverridesAreReadAndCheckedAtBuildTime(t *testing.T) {
	if n, err := readOverrides(t, map[string]string{"demo": goodOverride}); err != nil || n != 1 {
		t.Fatalf("n, err = %d, %v", n, err)
	}
	for name, tc := range map[string]struct {
		body string
		want string
	}{
		"an unknown site":        {strings.Replace(goodOverride, "deal_topic", "nope", 1), "has no site"},
		"a site not overridable": {strings.NewReplacer("capture_classify", "owed_verdict", "deal_topic", "owed").Replace(goodOverride), "not overridable"},
		"an unknown task":        {strings.Replace(goodOverride, "capture_classify", "nope", 1), "not a core AI task"},
		"a missing reason":       {strings.Replace(goodOverride, "Our deals carry a project code in the subject.", "short", 1), "reason must be"},
		"an unknown key":         {goodOverride + "    colour: red\n", "colour"},
		"a second document":      {"overrides: []\n---\n" + goodOverride, "more than one YAML document"},
		"a widened enum": {`overrides:
  - task: capture_classify
    site: deal_topic
    reason: "Our deals carry a project code in the subject."
    answer_schema:
      properties:
        results:
          items:
            properties:
              verdict: {enum: [about, maybe]}
`, "cannot widen"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := readOverrides(t, map[string]string{"demo": tc.body})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestTwoUnitsMayNotOverrideOneSite(t *testing.T) {
	_, err := readOverrides(t, map[string]string{"demo": goodOverride, "other": goodOverride})
	if err == nil || !strings.Contains(err.Error(), "already overrides") {
		t.Fatalf("err = %v, want a refusal naming the first unit", err)
	}
}

func TestTheManifestListsEachOverrideWithItsReason(t *testing.T) {
	root := fragmentRoot(t, map[string]map[string]string{"demo": {"ai-task-overrides.yaml": goodOverride}})
	scanned, err := scanExtensions(root)
	if err != nil {
		t.Fatal(err)
	}
	decls, err := extensionAITaskOverrides(scanned)
	if err != nil {
		t.Fatal(err)
	}
	got := declaredAIOverrides(decls, "demo").AITaskOverrides
	if len(got) != 1 || got[0].Task != "capture_classify" || got[0].Site != "deal_topic" || got[0].Mode != "append" || got[0].Reason == "" || len(got[0].Hash) != 64 {
		t.Fatalf("manifest entry = %+v", got)
	}
}

func TestTheWiringOfANonEmptyOverrideIsCanonicalGo(t *testing.T) {
	root := fragmentRoot(t, map[string]map[string]string{"demo": {"ai-task-overrides.yaml": goodOverride}})
	scanned, err := scanExtensions(root)
	if err != nil {
		t.Fatal(err)
	}
	decls, err := extensionAITaskOverrides(scanned)
	if err != nil || len(decls) != 1 {
		t.Fatalf("decls, err = %d, %v", len(decls), err)
	}
	if _, err := canonicalGoSource("extensions_gen.go", extensionsGen(nil, nil, nil, nil, decls)); err != nil {
		t.Fatal(err)
	}
}
