// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package langcopytest

import (
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// EnglishText fails an English sentence of member copy that breaks a rule of
// docs/reference/ui-copy-style.md. Census applies it to every phrase; this is
// the call for a table that is not made of phrases.
func EnglishText(t reporter, name, english string) {
	t.Helper()
	judge(t, member, textlang.English, name, english, english)
}

// EnglishText is the English check in this register, which must name its reason.
func (r Register) EnglishText(t reporter, name, english string) {
	t.Helper()
	judge(t, named(t, []Register{r}), textlang.English, name, english, english)
}

// EnglishMarkdown is EnglishText for Markdown. A code span holds wire text such
// as an enum value or a flag. A list marker, a rule or a table row of dashes is no dash.
func EnglishMarkdown(t reporter, name, markdown string) {
	t.Helper()
	prose := withoutMarkdownStructure(withoutCodeSpans(markdown))
	judge(asWrittenIn{t, prose, markdown}, member, textlang.English, name, prose, prose)
}

// codeStandIn takes a code span's place, so the words around it stay apart.
const codeStandIn = "code"

// withoutCodeSpans follows CommonMark: a backtick run that never closes is text,
// so its dashes are read.
func withoutCodeSpans(markdown string) string {
	var out strings.Builder
	rest := markdown
	for {
		open := strings.IndexByte(rest, '`')
		if open < 0 {
			return out.String() + rest
		}
		run := len(rest[open:]) - len(strings.TrimLeft(rest[open:], "`"))
		closing := closingRun(rest[open+run:], run)
		if closing < 0 {
			out.WriteString(rest[:open+run])
			rest = rest[open+run:]
			continue
		}
		out.WriteString(rest[:open] + codeStandIn)
		rest = rest[open+run+closing+run:]
	}
}

func closingRun(text string, n int) int {
	for at := 0; at < len(text); {
		start := strings.IndexByte(text[at:], '`')
		if start < 0 {
			return -1
		}
		start += at
		run := len(text[start:]) - len(strings.TrimLeft(text[start:], "`"))
		if run == n {
			return start
		}
		at = start + run
	}
	return -1
}

// withoutMarkdownStructure blanks the marks that only shape a line. The dash rule
// would read them as a hyphen or a --.
func withoutMarkdownStructure(markdown string) string {
	lines := strings.Split(markdown, "\n")
	for i, line := range lines {
		item := strings.TrimLeft(line, " \t")
		switch {
		case thematicBreak(item):
			lines[i] = ""
		case len(item) >= 2 && strings.ContainsRune("-*+", rune(item[0])) && item[1] == ' ':
			lines[i] = line[:len(line)-len(item)] + " " + item[1:]
		case strings.Contains(item, "|") && strings.Contains(item, "-") && strings.Trim(item, "|-: \t") == "":
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}

// thematicBreak is a line of three or more of one of -, * or _, spaces between.
func thematicBreak(line string) bool {
	marks := strings.Join(strings.Fields(line), "")
	return len(marks) >= 3 && strings.ContainsRune("-*_", rune(marks[0])) &&
		strings.Trim(marks, marks[:1]) == ""
}

// asWrittenIn quotes the Markdown a finding was read from in place of its prose.
type asWrittenIn struct {
	reporter
	prose, markdown string
}

func (r asWrittenIn) Errorf(format string, args ...any) {
	r.reporter.Helper()
	for i, arg := range args {
		if said, ok := arg.(string); ok && said == r.prose {
			args[i] = r.markdown
		}
	}
	r.reporter.Errorf(format, args...)
}
