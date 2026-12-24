// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/winprobability"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// Input binds a visible snapshot to the authority needed to read it again.
type Input struct {
	Dependencies map[string][]string `json:"-"`
	// Titles are already in Summary. Keep the originals outside Fact so
	// the fallback never changes the evidence digests of deals and leads.
	TaskTitles            map[string]string `json:"-"`
	QuietDeals            map[string]string `json:"quiet_deals,omitempty"`
	Policy                string            `json:"-"`
	Subjects              *model.Subjects
	Language              string
	Check                 func(context.Context) error `json:"-"`
	Reader, Day, Revision string
	Facts                 []Fact
	// Members names the other workspace members, so advice cannot hand a task
	// to somebody its record does not name.
	Members []string `json:"-"`
	// MembersPartial says the roster was cut at its cap, so the check skips it.
	MembersPartial    bool `json:"-"`
	Partial           bool
	Prior             *Result
	verifiedLeadReads bool
}

// Fact keeps each obligation separate even when several share a deal.
type Fact struct {
	HistoryOnly    bool     `json:"history_only,omitempty"`
	WorkVersion    string   `json:"work_version,omitempty"`
	ID             string   `json:"id"`
	Kind           string   `json:"kind"`
	Record         string   `json:"record,omitempty"`
	Summary        string   `json:"summary"`
	BuyerEvidence  []string `json:"buyer_evidence,omitempty"`
	Owner          string   `json:"owner,omitempty"`
	ReaderRole     string   `json:"reader_role,omitempty"`
	Recipient      string   `json:"recipient,omitempty"`
	SourceActivity string   `json:"source_activity,omitempty"`
	Thread         string   `json:"thread,omitempty"`
	Due            string   `json:"due,omitempty"`
	Obligation     bool     `json:"obligation,omitempty"`
	WaitingUntil   string   `json:"waiting_until,omitempty"`
	// AsksNothing marks a mail the classifier judged to ask the reader for
	// nothing. A mail not judged yet is not marked.
	AsksNothing bool `json:"asks_nothing,omitempty"`
	// Entries is the fact's history, newest first: a deal's or lead's touches,
	// or the text of a mail.
	Entries []Entry `json:"entries,omitempty"`
}

// Entry is one message, call, meeting, note or task of a deal or lead. Head
// states what it is from recorded fields only, so it holds in every language.
type Entry struct {
	Record string `json:"record"`
	Head   string `json:"head"`
	Text   string `json:"text,omitempty"`
	// Keep marks what others wrote and the notes. A full day shortens the new ones last.
	Keep bool `json:"keep,omitempty"`
	// Open marks a mail that may still ask the reader for something, and a
	// meeting just held. The request stands in their text, so they get the most room.
	Open bool `json:"open,omitempty"`
}

// Names reports whether the fact or its history is about a record.
func (f Fact) Names(record string) bool {
	return record != "" && (f.Record == record || strings.Contains(f.Summary, record) ||
		slices.ContainsFunc(f.Entries, func(e Entry) bool { return e.Record == record }))
}

// Decision links advice to a source without granting authority to act.
type Decision struct {
	Engagement  string `json:"lead_engagement,omitempty"`
	Happened    string `json:"what_happened,omitempty"`
	NextStep    string `json:"next_step,omitempty"`
	Evidence    string `json:"evidence,omitempty"`
	ID          string `json:"id"`
	Action      string `json:"action"`
	Why         string `json:"why"`
	Review      string `json:"review"`
	LeadIntent  string `json:"lead_intent,omitempty"`
	SuggestDeal bool   `json:"suggest_deal,omitempty"`
}

// MaxReadProofs leaves room for one inherited read and one new record.
const MaxReadProofs = 2

func (r Result) replayable() bool {
	if r.UsedTools != (len(r.Reads) != 0) || len(r.Reads) > MaxReadProofs {
		return false
	}
	for _, read := range r.Reads {
		if read.Ref == "" || read.Kind == "" || len(read.Digest) != 2*sha256.Size {
			return false
		}
		if _, err := hex.DecodeString(read.Digest); err != nil {
			return false
		}
	}
	return true
}

// ReadProof binds an offered alias to the resolved request and response without retaining the record.
type ReadProof struct {
	Ref, Kind, Digest string
}

// Result records gaps explicitly so incomplete coverage cannot look like a quiet day.
type Result struct {
	Inherited             bool                             `json:"inherited,omitempty"`
	DealEvidence          map[string]string                `json:"deal_evidence,omitempty"`
	WorkVersions          map[string]string                `json:"work_versions,omitempty"`
	ActivitySources       map[string]bool                  `json:"activity_sources"`
	LeadSources           bool                             `json:"lead_sources,omitempty"`
	LeadEvidence          map[string]string                `json:"lead_evidence,omitempty"`
	WinChance             map[string]winprobability.Chance `json:"win_chance,omitempty"`
	WinProbability        map[string]int                   `json:"win_probability,omitempty"`
	UsedTools             bool
	Reads                 []ReadProof `json:"reads,omitempty"`
	Reader, Day, Revision string
	At, Next              time.Time
	First                 string
	Decisions             []Decision
	Unassessed            []string
	Partial               bool
	Labels                Labels `json:"labels"`
}

// Labels are the short names one day's reviews give a reader's facts, records
// and threads. A later review that day gives each the same name, so its
// transcript reads against the one before.
type Labels struct {
	Facts   map[string]string `json:"facts,omitempty"`
	Records map[string]string `json:"records,omitempty"`
	Threads map[string]string `json:"threads,omitempty"`
}

// SourcesKnown excludes reviews whose quoted lead tasks cannot be traced
// during targeted erasure.
func (out Result) SourcesKnown() bool {
	return out.LeadSources || len(out.LeadEvidence) == 0 && !slices.ContainsFunc(out.Decisions, func(d Decision) bool {
		return strings.HasPrefix(d.ID, "lead:")
	})
}

// Replay the original tool calls before new ones that may use their aliases.
func (r *Review) bindSources(out *Result) {
	out.Inherited = len(r.reused) > 0
	out.ActivitySources = r.activitySources()
	out.LeadSources = r.leadEvidence != nil
	out.Reads, out.UsedTools = r.Reads, len(r.Reads) > 0
	p := r.input.Prior
	if len(r.reused) == 0 || p == nil || (!p.UsedTools && len(p.Reads) == 0) {
		return
	}
	out.UsedTools = true
	out.Reads = slices.Clone(p.Reads)
	for _, read := range r.Reads {
		if !slices.Contains(out.Reads, read) {
			out.Reads = append(out.Reads, read)
		}
	}
}

// A reused sentence can still depend on a message outside today's timeline.
// Unknown provenance must stay unknown until all prose is newly generated.
func (r *Review) activitySources() map[string]bool {
	// Profile fields opened with a company or contact omit their source IDs.
	// Reused lead advice must inherit the same uncertainty.
	if r.input.Subjects == nil || untrackedProfile(r.Reads) {
		return nil
	}
	sources := make(map[string]bool)
	if len(r.reused) > 0 {
		if r.input.Prior == nil || r.input.Prior.ActivitySources == nil ||
			r.input.Prior.UsedTools && (len(r.input.Prior.Reads) == 0 || untrackedProfile(r.input.Prior.Reads)) {
			return nil
		}
		maps.Copy(sources, r.input.Prior.ActivitySources)
	}
	for _, id := range r.input.Subjects.Activities {
		sources[id.String()] = true
	}
	// Tool responses may introduce linked records beyond the requested subject.
	for id := range r.records.shown {
		sources[id] = true
	}
	return sources
}

func untrackedProfile(reads []ReadProof) bool {
	for _, read := range reads {
		if read.Kind == "company" || read.Kind == "contact" {
			return true
		}
	}
	return false
}

// DatedCheck preserves a priority without repeating text drawn from other records.
func (d Decision) DatedCheck(reason string) (Decision, bool) {
	if !d.priority() {
		return Decision{}, false
	}
	return Decision{ID: d.ID, Action: checkFirst, Why: reason}, true
}

func (d Decision) priority() bool { return d.Action == actNow || d.Action == checkFirst }

func (d Decision) hasAdvice() bool { return d.Action != skipAction && d.Action != unknownAction }

func (d Decision) missingDealBrief(f Fact, day string) bool {
	return f.Kind == dealKind && !f.Obligation && f.WaitingUntil <= day &&
		(!d.hasAdvice() || d.Action == routineAction && strings.TrimSpace(d.Why) == "")
}

type actionKey struct{ verb, headline, record string }

func (d Decision) keyFor(record string) actionKey {
	title, _, _ := strings.Cut(d.Why, "\n")
	return actionKey{d.Action, fold(title), record}
}

func (r *Review) linkedActions(rows []Decision) (map[actionKey]int, map[actionKey]int) {
	tasks, mails := map[actionKey]int{}, map[actionKey]int{}
	for i, d := range rows {
		fact := r.facts[d.ID]
		if !d.priority() || fact.WaitingUntil > r.input.Day || d.Review != "" || fact.Record == "" {
			continue
		}
		key := d.keyFor(fact.Record)
		switch {
		case fact.Kind == taskKind && fact.Owner == "me":
			if _, exists := tasks[key]; exists {
				tasks[key] = -1
				continue
			}
			tasks[key] = i
		case fact.Kind == sentKind || strings.HasPrefix(d.ID, "mail:") || fact.Kind == "email":
			mails[key] = i
		}
	}
	return tasks, mails
}

// The same record may carry two promises. Only collapse the same action
// title on linked records, never two tasks or a check and its buyer reply.
func (r *Review) consolidate(out *Result) {
	rows, first := out.Decisions, out.First
	tasks, mails := r.linkedActions(rows)
	for i, d := range rows {
		fact := r.facts[d.ID]
		if !d.priority() || fact.Kind != dealKind || fact.Obligation || d.Review != "" {
			continue
		}
		task, hasTask := tasks[d.keyFor(fact.Record)]
		hasTask = hasTask && task >= 0 && d.matchesTask(rows[task], r.facts[rows[task].ID])
		mail, hasMail := mails[d.keyFor(d.Evidence)]
		if !hasTask && !hasMail {
			continue
		}
		best := mail
		if hasTask {
			best = task
		}
		if hasMail && hasTask {
			out.deferCopy(mail, best)
		}
		out.deferCopy(i, best)
	}
	// A replacement inherits the first slot even if the model put its copy above it.
	out.restoreFirst(first)
}

func (d Decision) matchesTask(task Decision, f Fact) bool {
	return task.Why == d.Why || d.Evidence != "" && (d.Evidence == f.SourceActivity || f.ID == "activity:"+d.Evidence)
}

func (out *Result) restoreFirst(first string) {
	rows := out.Decisions
	if first == out.First {
		return
	}

	at := slices.IndexFunc(rows, func(d Decision) bool { return d.ID == out.First })
	old := slices.IndexFunc(rows, func(d Decision) bool { return d.ID == first })
	rows[old], rows[at] = rows[at], rows[old]
}

func (out *Result) deferCopy(at, best int) {
	d := &out.Decisions[at]
	if d.ID == out.First {
		out.First = out.Decisions[best].ID
	}
	d.Action = routineAction
	if _, body, _ := strings.Cut(d.Why, "\n"); strings.TrimSpace(body) != "" {
		d.Why = strings.TrimSpace(body)
	}
}

// asksNothing is a mail the reader owes nothing: our own sent mail, or one the
// classifier judged to ask for nothing. An unjudged mail may still ask.
func (f Fact) asksNothing() bool {
	return !f.Obligation && (f.Kind == sentKind || f.AsksNothing)
}

func (f Fact) dueDuringPause(loc *time.Location) bool {
	due := f.Due
	if at, err := time.Parse(time.RFC3339, due); err == nil {
		due = at.In(loc).Format(time.DateOnly)
	}
	return f.Obligation && due != "" && due < f.WaitingUntil
}

// Unchanged also checks records that were opened outside the initial portfolio.
func (in Input) Unchanged(now time.Time, verify func([]ReadProof) bool) bool {
	return in.Prior != nil && !in.Prior.Partial && !in.Partial && in.Prior.Next.After(now) && in.CanDisplay(now, verify)
}

// CanDisplay checks the evidence and access for dated advice. Its deadline
// determines when to replace it, not whether the reader may see it.
func (in Input) CanDisplay(now time.Time, verify func([]ReadProof) bool) bool {
	p := in.Prior
	if p == nil || !p.SourcesKnown() || p.Reader != in.Reader || p.Day != in.Day || p.Revision != in.Revision || p.At.After(now) {
		return false
	}
	return p.replayable() && (!p.UsedTools || (verify != nil && verify(p.Reads)))
}

// CanPublish tolerates one missing deal brief, and any mail that asks for
// nothing, alongside useful work.
// Advice can draw on the whole portfolio, so never splice in stale prose.
func (in Input) CanPublish(result Result) bool {
	if !result.replayable() || result.Reader != in.Reader || result.Revision != in.Revision || result.Day != in.Day {
		return false
	}
	// A missing source cannot prove a quiet day or displace a prior plan.
	if (in.Partial || result.Partial) && (len(result.Decisions) == 0 ||
		in.hasOpenPriority(result.At.Location()) && !slices.ContainsFunc(result.Decisions, Decision.priority)) {
		return false
	}
	if len(result.Decisions) == 0 {
		return len(in.Facts) == 0 && len(result.Unassessed) == 0
	}
	left := in.leftOut(result)
	if len(left) == 0 {
		return true
	}
	return len(left) == 1 && slices.ContainsFunc(in.Facts, func(f Fact) bool {
		return f.ID == left[0] && f.Kind == dealKind && !f.Obligation
	})
}

// leftOut names the unassessed work. A mail that asks the reader for nothing is
// not in it, because a reviewer often covers that mail in its deal's brief.
func (in Input) leftOut(result Result) []string {
	return slices.DeleteFunc(slices.Clone(result.Unassessed), func(id string) bool {
		return slices.ContainsFunc(in.Facts, func(f Fact) bool { return f.ID == id && f.asksNothing() })
	})
}

// LeftOut names the work this review's result gives no decision for.
func (r *Review) LeftOut(result Result) []string { return r.input.leftOut(result) }

func (in Input) hasOpenPriority(loc *time.Location) bool {
	if in.Prior == nil {
		return false
	}
	active := make(map[string]bool, len(in.Facts))
	for _, f := range in.Facts {
		active[f.ID] = f.WaitingUntil <= in.Day || f.dueDuringPause(loc)
	}
	return slices.ContainsFunc(in.Prior.Decisions, func(d Decision) bool {
		return d.priority() && active[d.ID]
	})
}
