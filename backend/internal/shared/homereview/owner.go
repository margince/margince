// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"crypto/sha256"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

var handoffWords = struct{ Check, Refusal, Thread, Task, TaskSubject, ThreadSubject, FollowUp, Unreviewed langcopy.Phrase }{Unreviewed: langcopy.Phrase{
	En: "This item could not be reviewed. Check the latest activity before acting.",
	De: "Dieser Eintrag konnte nicht geprüft werden. Prüfe zuerst die letzten Aktivitäten.",
	Vi: "Mục này chưa được đánh giá. Hãy xem hoạt động mới nhất trước khi hành động.",
}, Task: langcopy.Phrase{
	En: "the linked task", De: "der verknüpften Aufgabe", Vi: "công việc liên kết",
}, TaskSubject: langcopy.Phrase{
	En: "The linked task", De: "Die verknüpfte Aufgabe", Vi: "Công việc liên kết",
}, ThreadSubject: langcopy.Phrase{
	En: "This email thread", De: "Dieser E-Mail-Verlauf", Vi: "Chuỗi email này",
}, Thread: langcopy.Phrase{
	En: "this email thread", De: "diesem E-Mail-Verlauf", Vi: "chuỗi email này",
}, Check: langcopy.Phrase{
	En: "Check the task assignment before asking a colleague to take over.",
	De: "Prüfe die Zuständigkeit für die Aufgabe, bevor du sie weitergibst.",
	Vi: "Kiểm tra người phụ trách công việc trước khi nhờ đồng nghiệp tiếp nhận.",
}, FollowUp: langcopy.Phrase{
	En: "Check the thread before following up.",
	De: "Prüfe vor dem Nachfassen den Nachrichtenverlauf.",
	Vi: "Kiểm tra cuộc trao đổi trước khi liên hệ lại.",
}, Refusal: langcopy.Phrase{
	En: "Check the latest message for a refusal or a request to stop contact. Look for any question still open.",
	De: "Prüfe die letzte Nachricht auf eine Absage oder einen Kontaktstopp. Ist noch eine Frage offen?",
	Vi: "Kiểm tra tin nhắn mới nhất xem khách có từ chối hay yêu cầu ngừng liên hệ không. Còn câu hỏi nào chưa được trả lời không?",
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

type roster struct {
	full  map[string]bool
	first map[string]int
}

func (in Input) roster() roster {
	var names roster
	if in.MembersPartial {
		return names
	}
	names = roster{map[string]bool{}, map[string]int{}}
	add := func(name string) {
		full, first := foldedName(name)
		if full == "" || names.full[full] {
			return
		}
		names.full[full] = true
		if first != "" {
			names.first[first]++
		}
	}
	for _, member := range in.Members {
		add(member)
	}
	for _, fact := range in.Facts {
		if name, ok := strings.CutPrefix(fact.Owner, "colleague "); ok {
			add(name)
		}
	}
	return names
}

func fold(name string) string { return strings.ToLower(strings.Join(strings.Fields(name), " ")) }

// foldedName is a colleague's name without its titles, and the first name in
// it. A surname alone gives no first name. One of a single word keeps its
// title, because "winter" by itself may be the season. The titles go before
// the fold, because "C." is an initial and "c." part of a degree.
func foldedName(name string) (full, first string) {
	_, first, last := draftfloor.SplitName(name)
	switch {
	case first != "":
		return fold(first + " " + last), fold(first)
	case strings.Contains(last, " "):
		return fold(last), ""
	case last != "":
		return fold(name), ""
	default:
		return "", ""
	}
}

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

var nameWord = regexp.MustCompile(`[\pL\p{Nd}]+`)

func (names roster) otherMemberNamed(why string, f Fact) bool {
	if f.Kind != taskKind || len(names.full) == 0 {
		return false
	}
	holder, _ := foldedName(strings.TrimPrefix(f.Owner, "colleague "))
	grounded := evidenceText(f)
	lower := strings.ToLower(why)
	for name := range names.full {
		if name != holder && !ambiguousFirstNames[name] && containsWord(lower, name) && !containsWord(grounded, name) {
			return true
		}
	}
	return names.otherFirstName(why, holder, grounded)
}

func (names roster) otherFirstName(why, holder, grounded string) bool {
	// A first name alone needs a unique match and a capital inside a sentence.
	for _, span := range nameWord.FindAllStringIndex(why, -1) {
		word := why[span[0]:span[1]]
		first := strings.ToLower(word)
		if names.first[first] != 1 || names.full[first] || ambiguousFirstNames[first] ||
			strings.HasPrefix(holder, first+" ") || utf8.RuneCountInString(word) < shortestFirstName {
			continue
		}
		initial, _ := utf8.DecodeRuneInString(word)
		before, _ := utf8.DecodeLastRuneInString(strings.TrimRight(why[:span[0]], " \t\"'“‘(["))
		if unicode.IsUpper(initial) && before != utf8.RuneError && !strings.ContainsRune(".!?\n:", before) && !containsWord(grounded, first) {
			return true
		}
	}
	return false
}

func evidenceText(f Fact) string {
	var b strings.Builder
	b.WriteString(f.Summary)
	for _, entry := range f.Entries {
		b.WriteString("\n" + entry.Head + "\n" + entry.Text)
	}
	return strings.ToLower(b.String())
}

func containsWord(text, word string) bool {
	for start := 0; ; {
		at := strings.Index(text[start:], word)
		if at < 0 {
			return false
		}
		at += start
		start = at + 1
		left, _ := utf8.DecodeLastRuneInString(text[:at])
		right, _ := utf8.DecodeRuneInString(text[at+len(word):])
		if !unicode.IsLetter(left) && !unicode.IsDigit(left) && !unicode.IsLetter(right) && !unicode.IsDigit(right) {
			return true
		}
	}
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
	// The recorded title retains the task's place, but gives no independent
	// reason to open a private deal check instead of that same task.
	if err == nil && recorded && d.Action == checkFirst && f.Owner == "me" && f.Obligation && f.WaitingUntil <= r.input.Day && f.SourceActivity != "" {
		d.PriorityOnly = true
	}
	if err != nil {
		d.Why = langcopy.For(r.input.Language).Say(handoffWords.Check)
	}
	return d
}

// Resolve only a single verified link in a supporting note. All other
// references go through the ordinary identifier check.
func (r *Review) supportingNote(d Decision, f Fact) string {
	why := d.dealBrief(f)
	if f.Obligation || (d.Action != routineAction && d.Action != skipAction) {
		return why
	}
	ref, ok := r.ids.refs.NamedIn(why)
	if !ok || strings.Count(why, ref) != 1 {
		return why
	}
	id, ok := r.ids.ID(ref)
	if !ok || id == f.ID {
		return why
	}
	linked := r.facts[id]
	var subject, object langcopy.Phrase
	switch {
	case f.Kind == dealKind && linked.Kind == taskKind && f.Record != "" && linked.Record == f.Record:
		subject, object = handoffWords.TaskSubject, handoffWords.Task
	case f.Thread != "" && linked.Thread == f.Thread:
		subject, object = handoffWords.ThreadSubject, handoffWords.Thread
	default:
		return why
	}
	words := langcopy.For(r.input.Language)
	before, after, _ := strings.Cut(why, ref)
	if before == "" {
		return words.Say(subject) + after
	}
	if words.Lang() == textlang.German && !strings.HasSuffix(before, " in ") && !strings.HasSuffix(before, " aus ") && !strings.HasSuffix(before, " mit ") {
		return why
	}
	return before + words.Say(object) + after
}

// The card already names the owner. Keep the explanation after that clause.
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
