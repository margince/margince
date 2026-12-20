// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"crypto/sha256"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

var handoffWords = struct{ Check langcopy.Phrase }{Check: langcopy.Phrase{
	En: "Check the task assignment before asking a colleague to take over.",
	De: "Prüfe die Zuständigkeit für die Aufgabe, bevor du sie weitergibst.",
	Vi: "Kiểm tra người phụ trách công việc trước khi nhờ đồng nghiệp tiếp nhận.",
}}

const shortestFirstName = 3

// ambiguousFirstNames are first names that are also everyday words. A reason
// that writes one of them is not taken as naming that colleague.
var ambiguousFirstNames = map[string]bool{
	"will": true, "may": true, "mark": true, "hope": true, "bill": true, "grace": true, "rose": true, "april": true,
	"june": true, "august": true, "dawn": true, "faith": true, "joy": true, "summer": true, "ray": true, "rob": true,
	"don": true, "jean": true, "pat": true, "sue": true, "art": true, "gene": true, "max": true, "mai": true,
	"hoa": true, "lan": true, "van": true, "an": true, "anh": true,
}

// names is the roster the input carries plus every colleague a fact names as
// its holder, folded and without duplicates.
func (r *Review) names() []string {
	known := make([]string, 0, len(r.input.Members))
	add := func(name string) {
		if name = fold(name); name != "" && !slices.Contains(known, name) {
			known = append(known, name)
		}
	}
	for _, member := range r.input.Members {
		add(member)
	}
	for _, fact := range r.input.Facts {
		if name, ok := strings.CutPrefix(fact.Owner, "colleague "); ok {
			add(name)
		}
	}
	return known
}

func fold(name string) string { return strings.ToLower(strings.Join(strings.Fields(name), " ")) }

// RosterDigest identifies the complete roster a review was checked against, so
// a renamed colleague makes the next review run again.
func (in Input) RosterDigest() string {
	names := make([]string, 0, len(in.Members))
	for _, member := range in.Members {
		names = append(names, fold(member))
	}
	slices.Sort(names)
	return fmt.Sprintf("%x/%t", sha256.Sum256([]byte(strings.Join(names, "\n"))), in.MembersPartial)
}

// otherMemberNamed reports a task reason that names a colleague who does not
// hold the task and whom the task's own evidence does not mention. The task's
// assignee is the record's answer to who owes it, so advice that hands it to
// somebody else contradicts the record. A roster cut short at its cap is not
// checked: a partial list would pass names it never saw.
func (r *Review) otherMemberNamed(why string, f Fact) bool {
	if f.Kind != taskKind || r.input.MembersPartial {
		return false
	}
	holder := fold(strings.TrimPrefix(f.Owner, "colleague "))
	grounded := evidenceText(f)
	roster := r.names()
	lowered := strings.ToLower(why)
	for _, name := range roster {
		if name == holder || ambiguousFirstNames[name] || containsWord(grounded, name) {
			continue
		}
		if containsWord(lowered, name) || r.firstNameWritten(why, name, roster, grounded) {
			return true
		}
	}
	return false
}

// evidenceText is everything the task's admitted evidence says, lowercased.
func evidenceText(f Fact) string {
	var b strings.Builder
	b.WriteString(f.Summary)
	for _, entry := range f.Entries {
		b.WriteString("\n" + entry.Head + "\n" + entry.Text)
	}
	return strings.ToLower(b.String())
}

// firstNameWritten reports a capitalised first name inside a sentence, for a
// colleague who alone has it and whose name is no everyday word.
func (r *Review) firstNameWritten(why, name string, roster []string, grounded string) bool {
	first, _, hasSurname := strings.Cut(name, " ")
	if !hasSurname || utf8.RuneCountInString(first) < shortestFirstName || ambiguousFirstNames[first] || containsWord(grounded, first) {
		return false
	}
	lowered := strings.ToLower(why)
	if rosterSharing(roster, first) != 1 || len(lowered) != len(why) {
		return false
	}
	for from := 0; from < len(lowered); {
		at := strings.Index(lowered[from:], first)
		if at < 0 {
			return false
		}
		start, end := from+at, from+at+len(first)
		from = end
		if letterBefore(lowered[:start]) || letterAfter(lowered[end:]) {
			continue
		}
		if initial, _ := utf8.DecodeRuneInString(why[start:]); unicode.IsUpper(initial) && !startsSentence(why[:start]) {
			return true
		}
	}
	return false
}

// rosterSharing counts the roster names that begin with the first name.
func rosterSharing(roster []string, first string) int {
	sharing := 0
	for _, other := range roster {
		if other == first || strings.HasPrefix(other, first+" ") {
			sharing++
		}
	}
	return sharing
}

// startsSentence reports that nothing but a sentence end or an opening
// quote or bracket precedes the word.
func startsSentence(before string) bool {
	before = strings.TrimRight(before, " \t")
	before = strings.TrimRight(before, "\"'“‘([")
	return before == "" || strings.HasSuffix(before, ".") || strings.HasSuffix(before, "!") ||
		strings.HasSuffix(before, "?") || strings.HasSuffix(before, "\n") || strings.HasSuffix(before, ":")
}

func containsWord(text, word string) bool {
	for from := 0; from < len(text); {
		at := strings.Index(text[from:], word)
		if at < 0 {
			return false
		}
		start, end := from+at, from+at+len(word)
		if !letterBefore(text[:start]) && !letterAfter(text[end:]) {
			return true
		}
		from = end
	}
	return false
}

func letterBefore(s string) bool {
	r, size := utf8.DecodeLastRuneInString(s)
	return size > 0 && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

func letterAfter(s string) bool {
	r, size := utf8.DecodeRuneInString(s)
	return size > 0 && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

// A disputed handoff cannot postpone an obligation. Keep a recorded pause,
// and bring a due task back for a check without inventing a new owner.
func (r *Review) recordedTask(d Decision, f Fact) Decision {
	if f.WaitingUntil <= r.input.Day {
		d.Review = ""
		if d.Action == routineAction && f.Obligation && r.dueReached(f) {
			d.Action = checkFirst
		}
	}
	title, recorded := r.input.TaskTitles[f.ID]
	if !recorded {
		title = f.Summary
	}
	d.Why = textcut.RunesMarked(strings.Join(strings.Fields(title), " "), longestReason, "…")
	err := r.validateDecision(d, f)
	slog.Info("Home replaced an unverified task handoff", "used_title", err == nil)
	if err != nil {
		d.Why = langcopy.For(r.input.Language).Say(handoffWords.Check)
	}
	return d
}

// Home already names the deal owner. Only drop a complete ownership clause
// that matches the record and leaves a separate explanation.
func (d Decision) dealBrief(f Fact) string {
	owner, colleague := strings.CutPrefix(f.Owner, "colleague ")
	if !colleague || owner == "" || f.Kind != dealKind || d.Action != routineAction {
		return d.Why
	}
	label, body, ok := strings.Cut(d.Why, "; ")
	body = strings.TrimSpace(body)
	if !ok || body == "" {
		return d.Why
	}
	switch label {
	case "Owned by " + owner, owner + " owns this deal", owner + " holds this deal":
		first, size := utf8.DecodeRuneInString(body)
		return string(unicode.ToUpper(first)) + body[size:]
	}
	return d.Why
}
