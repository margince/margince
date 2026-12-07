// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package langcopytest

import (
	"strconv"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// styleCase is one sentence and the rule it must break, or "" for none.
type styleCase struct {
	text, breaks string
}

// rulesReported answers the rule ids a check reported, in report order.
func rulesReported(check func(reporter)) []string {
	s := run(check)
	var ids []string
	for _, e := range s.errors {
		for _, rule := range styleRules {
			if strings.Contains(e, "("+rule.id+",") {
				ids = append(ids, rule.id)
			}
		}
	}
	if s.fatal != "" {
		ids = append(ids, "fatal: "+s.fatal)
	}
	return ids
}

func assertStyle(t *testing.T, cases []styleCase, check func(r reporter, text string)) {
	t.Helper()
	for _, c := range cases {
		got := rulesReported(func(r reporter) { check(r, c.text) })
		switch {
		case c.breaks == "" && len(got) != 0:
			t.Errorf("%q passes every rule, and was reported for %v", c.text, got)
		case c.breaks != "" && (len(got) != 1 || got[0] != c.breaks):
			t.Errorf("%q breaks %s alone, and was reported for %v", c.text, c.breaks, got)
		}
	}
}

func TestEnglishTextHoldsTheMechanicalRules(t *testing.T) {
	t.Parallel()
	assertStyle(t, []styleCase{
		{"Changes were saved — retry later", ruleEnDash},
		{"Changes were saved -- retry later", ruleEnDash},
		{"Changes were saved - retry later", ruleEnDash},
		{"Changes were saved. Retry later.", ""},
		{"Saved \u2012 retry later", ruleEnDash},
		{"Saved \u2015 retry later", ruleEnDash},
		{"Saved \u2e3a retry later", ruleEnDash},
		{"Saved \u2e3b retry later", ruleEnDash},
		{"Saved \ufe58 retry later", ruleEnDash},
		{"Saved \ufe63 retry later", ruleEnDash},
		{"Saved \uff0d retry later", ruleEnDash},
		{"Net is won \u2212 lost", ""},
		{"A read\u2010only and a non\u2011breaking field", ""},
		{"A read-only field", ""},
		{"Changes can't be saved", ruleEnContraction},
		{"Changes can’t be saved", ruleEnContraction},
		{"Changes cannot be saved", ""},
		{"We could not save the changes", ruleEnWe},
		{"Sent to our team", ruleEnWe},
		{"English (US)", ""},
		{"I saved the changes", ruleEnI},
		{"Assign to me", ""},
		{"Pick a colour", ruleEnSpelling},
		{"Meeting cancelled", ruleEnSpelling},
		{"Pick a color", ""},
		{"Optimise the forecast", ruleEnSpelling},
		{"An optimisable plan", ruleEnSpelling},
		{"An optimistic forecast", ""},
		{"Some optimism", ""},
		{"Sales & marketing", ruleEnAmpersand},
		{"Open “R&D” in the other product", ""},
		{"Moved %[1]s to {us}", ""},
	}, func(r reporter, text string) { EnglishText(r, "Field", text) })
}

func TestEnglishMarkdownReadsACodeSpanAsWireText(t *testing.T) {
	t.Parallel()
	assertStyle(t, []styleCase{
		{"Moves the run to `cancelled`", ""},
		{"Moves the run to cancelled", ruleEnSpelling},
		{"Repeat it: `kind=email&kind=message`", ""},
		{"Set `--config-file` first", ""},
		{"One of `us` or `eu`; we pick", ruleEnWe},
		{"Set ``a ` b`` — then retry", ruleEnDash},
		{"The `status — an open span is text", ruleEnDash},
		{"```\nwe -- cancelled\n```", ""},
		{"~~~sh\nwe -- cancelled\n~~~", ""},
		{"Run it:\n~~~~\n--force\n", ""},
		{"~~~\nx\n~~~\nThen we retry", ruleEnWe},
		{"```\n~~~\n```\nThen we retry", ruleEnWe},
		{"~~~\n```\n~~~\nThen we retry", ruleEnWe},
		{"~~~~\nx\n~~~\nwe -- cancelled", ""},
		{"```\nx\n``` then\nwe -- cancelled", ""},
		{"` is a literal marker.\n\nThen we retry `", ruleEnWe},
		{"Set `--config\n-file` first", ""},
		{"Set `--config\n\u00a0\n-file` first", ""},
		{"~~~\nx\n~~~\u00a0\nwe -- cancelled", ""},
		{"Steps:\n1. Open it.\n2) Save it.", ""},
		{"1. - One\n   2. - Two\n  - Three", ""},
		{"1. the site redirects - then stops", ruleEnDash},
		{"- `name_twin`: the same name.\n  * Nested item\n+ Last item", ""},
		{"Two cases:\n- one\n- two", ""},
		{"The site redirects - then stops", ruleEnDash},
		{"- the site redirects - then stops", ruleEnDash},
		{"-- not a list item", ruleEnDash},
		{"Intro\n---\nMore", ""},
		{"Intro\n  * * *\nMore", ""},
		{"Intro\n- - -\nMore", ""},
		{"Intro\n--\nMore", ruleEnDash},
		{"Intro --- more", ruleEnDash},
		{"| Lane | Means |\n|---|:---:|\n| due | Today |", ""},
		{"| Lane | Means |\n|---|:---:|\n| due -- now | Today |", ruleEnDash},
		{"| Lane | Means |\n| --- | --- |\n| due — now | Today |", ruleEnDash},
	}, func(r reporter, text string) { EnglishMarkdown(r, "Field", text) })
	const markdown = "Moves `pending` on — then stops"
	if s := run(func(r reporter) { EnglishMarkdown(r, "Field", markdown) }); !reports(s.errors, strconv.Quote(markdown)) {
		t.Errorf("a finding does not quote the Markdown as written: %v", s.errors)
	}
}

func TestEachRegisterHoldsItsOwnEnglishVoice(t *testing.T) {
	t.Parallel()
	controller := Controller("the data controller writes to a data subject")
	agent := Agent("an agent speaks in a chat bubble")
	own := OwnVoice("the member sends this as themselves")
	verbatim := Verbatim("a sample cell the reader copies as it stands")
	for _, c := range []struct {
		register Register
		cases    []styleCase
	}{
		{controller, []styleCase{{"We hold your details", ""}, {"I hold your details", ruleEnI}}},
		{agent, []styleCase{{"I read the website", ""}, {"We read the website", ruleEnWe}}},
		{own, []styleCase{{"I'll send what we owe", ""}, {"Thanks — speak soon", ruleEnDash}}},
		{verbatim, []styleCase{{"Acme GmbH & Co. KG — we", ""}}},
	} {
		assertStyle(t, c.cases, func(r reporter, text string) { c.register.EnglishText(r, "Field", text) })
	}
}

func TestCensusHoldsEveryPhraseToTheStylePages(t *testing.T) {
	t.Parallel()
	type table struct{ Saved langcopy.Phrase }
	bad := table{Saved: langcopy.Phrase{En: "We saved it", De: "Gespeichert", Vi: "Chúng tôi đã lưu"}}
	got := rulesReported(func(r reporter) { Census(r, bad) })
	if strings.Join(got, " ") != ruleEnWe+" "+ruleViChungToi {
		t.Errorf("a phrase speaking as we in English and Vietnamese was reported for %v", got)
	}
	got = rulesReported(func(r reporter) { Census(r, bad, Controller("the data controller writes this")) })
	if len(got) != 0 {
		t.Errorf("the controller's we was reported for %v", got)
	}
}

func TestCensusNamesOneRegisterAndWhy(t *testing.T) {
	t.Parallel()
	type table struct{ Saved langcopy.Phrase }
	good := table{Saved: langcopy.Phrase{En: "Saved", De: "Gespeichert", Vi: "Đã lưu"}}
	for name, registers := range map[string][]Register{
		"no reason": {Outsider("  ")},
		"two":       {Outsider("a buyer reads it"), Agent("an agent says it")},
		"zero":      {{}},
	} {
		if s := run(func(r reporter) { Census(r, good, registers...) }); s.fatal == "" {
			t.Errorf("%s: a census with registers %v was not refused", name, registers)
		}
	}
}

func TestARegisterTextCheckNamesWhy(t *testing.T) {
	t.Parallel()
	checks := map[string]func(Register, reporter){
		"English":    func(register Register, r reporter) { register.EnglishText(r, "Field", "We hold your details") },
		"Vietnamese": func(register Register, r reporter) { register.VietnameseText(r, "Field", "Chúng tôi lưu") },
	}
	for lang, check := range checks {
		for name, register := range map[string]Register{"no reason": Controller(" "), "zero": {}} {
			if s := run(func(r reporter) { check(register, r) }); s.fatal == "" {
				t.Errorf("%s %s: a register with no reason was not refused", lang, name)
			}
		}
	}
	for lang, check := range map[string]func(reporter){
		"English":    func(r reporter) { EnglishText(r, "Field", "Saved") },
		"Vietnamese": func(r reporter) { VietnameseText(r, "Field", "Đã lưu") },
	} {
		if s := run(check); s.fatal != "" || len(s.errors) != 0 {
			t.Errorf("%s member copy, which names no reason, was refused: %v %s", lang, s.errors, s.fatal)
		}
	}
}

func TestEveryRegisterNamesRulesThatExist(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, rule := range styleRules {
		if seen[rule.id] {
			t.Errorf("%s names two rules", rule.id)
		}
		seen[rule.id] = true
	}
	for _, register := range []Register{member, Agent("x"), Outsider("x"), Controller("x"), OwnVoice("x"), Verbatim("x")} {
		for _, id := range append(append([]string{}, register.drops...), register.keeps...) {
			if !seen[id] {
				t.Errorf("the %s register names %s, which is no rule", register.name, id)
			}
		}
	}
}

func TestCensusByLanguageHoldsTheStylePages(t *testing.T) {
	t.Parallel()
	type summary struct{ sentence string }
	table := map[textlang.Lang]summary{
		textlang.English: {"We wrote last"}, textlang.German: {"Zuletzt geschrieben"}, textlang.Vietnamese: {"Chúng tôi đã viết"},
	}
	got := rulesReported(func(r reporter) { CensusByLanguage(r, table, map[string][]string{"sentence": nil}) })
	if strings.Join(got, " ") != ruleEnWe+" "+ruleViChungToi {
		t.Errorf("a legacy table speaking as we in English and Vietnamese was reported for %v", got)
	}
}
