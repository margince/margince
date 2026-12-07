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
	prose := withoutMarkdownStructure(withoutCode(markdown))
	judge(asWrittenIn{t, prose, markdown}, member, textlang.English, name, prose, prose)
}

// codeStandIn takes a code span's place, so the words around it stay apart.
const codeStandIn = "code"

// withoutCode puts codeStandIn in place of each fenced block, then of each code
// span within one paragraph. As in CommonMark, a fence that never closes runs to the end.
func withoutCode(markdown string) string {
	var out, paragraph []string
	endParagraph := func() {
		if len(paragraph) > 0 {
			out, paragraph = append(out, withoutCodeSpans(strings.Join(paragraph, "\n"))), nil
		}
	}
	fence := ""
	for _, line := range strings.Split(markdown, "\n") {
		switch {
		case fence != "":
			if closesFence(line, fence) {
				fence = ""
			}
		case opensFence(line) != "":
			endParagraph()
			fence, out = opensFence(line), append(out, codeStandIn)
		case blank(line):
			endParagraph()
			out = append(out, line)
		default:
			paragraph = append(paragraph, line)
		}
	}
	endParagraph()
	return strings.Join(out, "\n")
}

// blank reports text of spaces and tabs only, CommonMark's blank: other Unicode
// space, such as a no-break space, is text and keeps a paragraph whole.
func blank(text string) bool {
	return strings.Trim(text, " \t\r") == ""
}

// opensFence is the run of three or more backticks or tildes that opens a fenced
// block on line. A backtick fence's info string holds no backtick.
func opensFence(line string) string {
	mark := strings.TrimLeft(line, " ")
	if len(line)-len(mark) > 3 || mark == "" || (mark[0] != '`' && mark[0] != '~') {
		return ""
	}
	run := mark[:len(mark)-len(strings.TrimLeft(mark, mark[:1]))]
	if len(run) < 3 || (run[0] == '`' && strings.Contains(mark[len(run):], "`")) {
		return ""
	}
	return run
}

// closesFence reports whether line closes the block fence opened: a run of the
// same mark at least as long, with only whitespace after it.
func closesFence(line, fence string) bool {
	mark := strings.TrimLeft(line, " ")
	run := mark[:len(mark)-len(strings.TrimLeft(mark, fence[:1]))]
	return len(line)-len(mark) <= 3 && len(run) >= len(fence) && blank(mark[len(run):])
}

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
		case listMarked(item) != item:
			lines[i] = line[:len(line)-len(item)] + " " + listMarked(item)
		case strings.Contains(item, "|") && strings.Contains(item, "-") && strings.Trim(item, "|-: \t") == "":
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}

// listMarked is item without its list markers, nested ones too: -, * or +, or a
// number of up to nine digits with . or ), each followed by a space.
func listMarked(item string) string {
	for {
		digits := len(item) - len(strings.TrimLeft(item, "0123456789"))
		switch {
		case len(item) >= 2 && strings.ContainsRune("-*+", rune(item[0])) && item[1] == ' ':
			item = strings.TrimLeft(item[2:], " ")
		case digits > 0 && digits <= 9 && len(item) > digits+1 && strings.ContainsRune(".)", rune(item[digits])) &&
			item[digits+1] == ' ':
			item = strings.TrimLeft(item[digits+2:], " ")
		default:
			return item
		}
	}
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
	r.Helper()
	for i, arg := range args {
		if said, ok := arg.(string); ok && said == r.prose {
			args[i] = r.markdown
		}
	}
	r.reporter.Errorf(format, args...)
}
