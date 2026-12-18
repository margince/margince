// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package homereview checks personal priorities against the records a reader can see.
package homereview

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/promptref"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const (
	dealKind      = "deal"
	leadKind      = "lead"
	sentKind      = "sent"
	actNow        = "act"
	checkFirst    = "check"
	waitAction    = "wait"
	unknownAction = "unknown"
	skipAction    = "skip"
)

// Review holds the temporary aliases for one private assessment.
type Review struct {
	dealScope    string
	dealEvidence map[string]string
	hasLeads     bool
	reused       []Decision
	leadEvidence map[string]string
	input        Input
	now          time.Time
	facts        map[string]Fact
	ids          *dayLabels
	records      *dayLabels
	threads      *dayLabels
	Evidence     string
	Reads        []ReadProof
}

// Prepare rejects ambiguous sources before sending anything to a model.
func Prepare(in Input, now time.Time) (*Review, error) {
	if in.Reader == "" || in.Revision == "" || in.Day != now.Format(time.DateOnly) {
		return nil, errors.New("the review needs a current reader, local day and evidence revision")
	}
	if in.Subjects != nil {
		copyOf := *in.Subjects
		copyOf.Activities = slices.Clone(copyOf.Activities)
		copyOf.Deals = slices.Clone(copyOf.Deals)
		copyOf.Contacts = slices.Clone(copyOf.Contacts)
		copyOf.Leads = slices.Clone(copyOf.Leads)
		copyOf.Companies = slices.Clone(copyOf.Companies)
		in.Subjects = &copyOf
	}
	kept := in.keptLabels()
	r := &Review{
		input: in, now: now, facts: make(map[string]Fact),
		ids: keepLabels("f", kept.Facts), records: keepLabels("r", kept.Records), threads: keepLabels("t", kept.Threads),
	}
	rows, err := r.selectFacts(in, now)
	if err != nil {
		return nil, err
	}
	rows = r.fit(rows)
	if r.input.Partial && len(r.dealEvidence) > 0 && len(r.reused) > 0 {
		in.QuietDeals = nil
		return Prepare(in, now)
	}
	for i := range rows {
		r.hasLeads = r.hasLeads || rows[i].Kind == leadKind
		if _, ok := r.dealEvidence[rows[i].ID]; ok {
			full := r.facts[rows[i].ID]
			if full.Summary != rows[i].Summary || len(full.Entries) != len(rows[i].Entries) {
				delete(r.dealEvidence, rows[i].ID)
			}
			for j, e := range rows[i].Entries {
				if j >= len(full.Entries) || e.Text != full.Entries[j].Text {
					delete(r.dealEvidence, rows[i].ID)
					break
				}
			}
		}
		rows[i].ID = r.ids.For(rows[i].ID)
		if rows[i].Thread != "" {
			rows[i].Thread = r.threads.For(rows[i].Thread)
		}
	}
	body, err := json.Marshal(struct {
		Clock      string
		Facts      []Fact
		PriorOrder []string
		Partial    bool
	}{now.Format(time.RFC3339), rows, r.previous(), r.input.Partial})
	if err != nil {
		return nil, err
	}
	r.records.mintIn(string(body))
	r.Evidence = r.redact(string(body))
	return r, nil
}

func (r *Review) selectFacts(in Input, now time.Time) ([]Fact, error) {
	rows := make([]Fact, 0, len(in.Facts))
	prior := in.leadAdvice(now)
	briefs := r.priorBriefs()
	var shared map[string]bool
	if r.dealEvidence != nil {
		shared = sharedSources(in.Facts)
	}
	r.input.Facts = make([]Fact, 0, len(in.Facts))
	leadSlots := 24
	for _, f := range in.Facts {
		if _, ok := r.facts[f.ID]; ok || f.ID == "" {
			return nil, errors.New("each source needs its own identifier")
		}
		if f.WaitingUntil != "" {
			if _, err := time.Parse(time.DateOnly, f.WaitingUntil); err != nil {
				return nil, errors.New("invalid pause date")
			}
		}
		if f.Due != "" {
			if _, err := time.Parse(time.RFC3339, f.Due); err != nil {
				if _, dateErr := time.Parse(time.DateOnly, f.Due); dateErr != nil {
					return nil, errors.New("invalid obligation deadline")
				}
			}
		}
		r.facts[f.ID] = f
		if f.Kind == dealKind && r.reuseDeal(f, briefs, shared) || f.Kind == leadKind && r.reuseLead(f, prior) {
			r.input.Facts = append(r.input.Facts, f)
			continue
		}
		if f.Kind == leadKind {
			// Keep real obligations and dated leads visible even during a large
			// import, as fit does.
			if !f.Obligation && f.Due == "" {
				if leadSlots == 0 {
					r.input.Partial = true
					delete(r.leadEvidence, f.ID)
					continue
				}
				leadSlots--
			}
		}
		r.input.Facts = append(r.input.Facts, f)
		rows = append(rows, f)
	}
	return rows, nil
}

// keptLabels are the names this reader's earlier review gave today. Numbering
// starts again each day, so a label stays short.
func (in Input) keptLabels() Labels {
	if p := in.Prior; p != nil && p.Reader == in.Reader && p.Day == in.Day {
		return p.Labels
	}
	return Labels{}
}

// Retain ordering only. Prior prose can describe sources the reader lost.
func (r *Review) previous() []string {
	p := r.input.Prior
	if p == nil || p.Reader != r.input.Reader || p.Day != r.input.Day || p.Partial {
		return nil
	}
	var order []string
	for _, d := range p.Decisions {
		if ref, ok := r.ids.RefOf(d.ID); ok {
			order = append(order, ref)
		}
	}
	return order
}

func (r *Review) redact(text string) string {
	if r.records == nil {
		return text
	}
	return promptref.Rewrite(text, r.records.refs)
}

// Record resolves only labels issued during this review.
func (r *Review) Record(ref string) (string, bool) {
	if r.records == nil {
		return "", false
	}
	return r.records.ID(ref)
}

// Unchanged also checks records that were opened outside the initial portfolio.
func (in Input) Unchanged(now time.Time, verify func([]ReadProof) bool) bool {
	p := in.Prior
	if p == nil || p.Partial || in.Partial || p.Reader != in.Reader || p.Day != in.Day || p.Revision != in.Revision || p.At.After(now) || !p.Next.After(now) {
		return false
	}
	if !p.UsedTools {
		return len(p.Reads) == 0
	}
	return len(p.Reads) > 0 && verify != nil && verify(p.Reads)
}

// CanPublish tolerates one missing deal brief, and any mail that asks for
// nothing, alongside useful work.
// Advice can draw on the whole portfolio, so never splice in stale prose.
func (in Input) CanPublish(result Result) bool {
	if result.Reader != in.Reader || result.Revision != in.Revision || result.Day != in.Day {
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

// asksNothing is a mail the reader owes nothing: our own sent mail, or one the
// classifier judged to ask for nothing. An unjudged mail may still ask.
func (f Fact) asksNothing() bool {
	return !f.Obligation && (f.Kind == sentKind || f.AsksNothing)
}

// LeftOut names the work this review's result gives no decision for.
func (r *Review) LeftOut(result Result) []string { return r.input.leftOut(result) }

// Empty keeps all sources outstanding when a run fails.
func (r *Review) Empty() Result {
	out := Result{Reader: r.input.Reader, Revision: r.input.Revision, Day: r.input.Day, At: r.now, Partial: true}
	out.Labels = Labels{Facts: r.ids.kept(), Records: r.records.kept(), Threads: r.threads.kept()}
	for _, f := range r.input.Facts {
		out.Unassessed = append(out.Unassessed, f.ID)
	}
	return out
}

// Accept reconciles model advice with the original commitments and pauses.
func (r *Review) Accept(raw json.RawMessage) (Result, error) {
	var answer struct {
		First     *string         `json:"first"`
		Decisions []modelDecision `json:"decisions"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if !json.Valid(raw) || dec.Decode(&answer) != nil || answer.First == nil || answer.Decisions == nil {
		return r.Empty(), errors.New("supply first and decisions in the Home format")
	}
	out := r.Empty()
	out.Unassessed = nil
	out.Partial = r.input.Partial
	next := r.now.AddDate(0, 0, 1)
	out.Next = time.Date(next.Year(), next.Month(), next.Day(), 0, 0, 0, 0, next.Location())
	seen, err := r.resolveDecisions(&out, *answer.First, answer.Decisions)
	if err != nil {
		return r.Empty(), err
	}
	out.DealScope, out.DealEvidence = r.dealScope, r.dealEvidence
	out.LeadEvidence = r.leadEvidence
	out.ActivitySources = r.activitySources()
	for _, d := range r.reused {
		seen[d.ID] = true
		out.Decisions = append(out.Decisions, d)
		if out.First == "" && d.priority() {
			out.First = d.ID
		}
	}
	for _, f := range r.input.Facts {
		if due, err := time.Parse(time.RFC3339, f.Due); err == nil && !deadline.Arrived(&due, r.now) && deadline.Passed(&due, out.Next) {
			out.Next = due
		}
		if !seen[f.ID] {
			out.Unassessed = append(out.Unassessed, f.ID)
			// A mail that asks for nothing leaves the review whole, so a
			// later trigger may still reuse it.
			out.Partial = out.Partial || !f.asksNothing()
			if f.Obligation {
				ref, _ := r.ids.RefOf(f.ID)
				return r.Empty(), fmt.Errorf("%s: keep every personal obligation in decisions", ref)
			}
		}
	}
	return out, nil
}

func (d Decision) priority() bool { return d.Action == actNow || d.Action == checkFirst }

func (d Decision) hasAdvice() bool { return d.Action != skipAction && d.Action != unknownAction }

func (d Decision) missingDealBrief(f Fact, day string) bool {
	return f.Kind == dealKind && !f.Obligation && f.WaitingUntil <= day &&
		(!d.hasAdvice() || d.Action == "routine" && strings.TrimSpace(d.Why) == "")
}

// longestReason is the most runes one reason keeps. The goal asks for 240.
// Refusing a reason a little over it would refuse the whole day, and a second
// full answer does not fit the output budget.
const longestReason = 400

func (r *Review) resolveDecisions(out *Result, first string, decisions []modelDecision) (map[string]bool, error) {
	seen := make(map[string]bool)
	for i, answer := range decisions {
		id, ok := r.ids.ID(answer.ID)
		if _, duplicate := seen[id]; !ok || duplicate {
			return nil, errors.New("use each visible fact label at most once")
		}
		f := r.facts[id]
		d := answer.grounded(f)
		// A record elsewhere in the portfolio cannot support this deal.
		record, known := r.Record(d.Evidence)
		d.Evidence = ""
		if known && f.Kind == dealKind && slices.ContainsFunc(f.Entries, func(entry Entry) bool { return entry.Record == record }) {
			d.Evidence = record
		}
		if d.missingDealBrief(f, r.input.Day) {
			// Reserve the label against duplicates but report the gap.
			seen[id] = false
			continue
		}
		d.Why = textcut.RunesMarked(d.Why, longestReason, "…")
		// A later task the reader waits on is calm work that stays in sight.
		if d.Action == waitAction && f.Obligation && f.WaitingUntil <= r.input.Day {
			d.Action = "routine"
		}
		if err := r.validateDecision(d, f); err != nil {
			return nil, fmt.Errorf("%s: %w", answer.ID, err)
		}
		if first == "" && d.Action == actNow {
			return nil, errors.New("place the urgent action first")
		}
		if i == 0 && d.ID == first && d.priority() {
			out.First = id
		}
		d.ID = id
		seen[id] = true
		out.Decisions = append(out.Decisions, d)
	}
	if first != "" && out.First == "" {
		return nil, errors.New("first must be empty or the leading act or check")
	}
	return seen, nil
}

func (r *Review) validateDecision(d Decision, f Fact) error {
	if (strings.TrimSpace(d.Why) == "" && d.Action != skipAction) || r.redact(d.Why) != d.Why {
		return errors.New("give a reason without identifiers")
	}
	if r.records != nil {
		if _, ok := r.records.refs.NamedIn(d.Why); ok {
			return errors.New("keep record labels out of the reason")
		}
	}
	if _, ok := r.ids.refs.NamedIn(d.Why); ok {
		return errors.New("keep source labels out of the reason")
	}
	if _, ok := r.threads.refs.NamedIn(d.Why); ok {
		return errors.New("keep thread labels out of the reason")
	}
	if d.Review != "" {
		if _, err := time.Parse(time.DateOnly, d.Review); err != nil || d.Review <= r.input.Day {
			return errors.New("give a future review date")
		}
	}
	if f.WaitingUntil > r.input.Day {
		return r.checkPause(d, f)
	}
	return checkAction(d, f)
}

func (r *Review) checkPause(d Decision, f Fact) error {
	due := f.Due
	if at, err := time.Parse(time.RFC3339, due); err == nil {
		due = at.In(r.now.Location()).Format(time.DateOnly)
	}
	if f.Obligation && due != "" && due < f.WaitingUntil {
		if d.Action == actNow || d.Action == checkFirst {
			return nil
		}
		return errors.New("flag the commitment due during the pause")
	}
	if d.Action != waitAction || d.Review != f.WaitingUntil {
		return errors.New("respect the recorded pause until its return date")
	}
	return nil
}

func checkAction(d Decision, f Fact) error {
	switch d.Action {
	case actNow, checkFirst, "routine":
		return nil
	case waitAction:
		if d.Review == "" {
			return errors.New("give the wait a future review date")
		}
	case skipAction, unknownAction:
		if f.Obligation {
			return errors.New("never suppress a personal obligation")
		}
	default:
		return errors.New("choose a supported review action")
	}
	return nil
}

// Check verifies the reader still has access before each turn.
func (r *Review) Check(ctx context.Context) error {
	if r.input.Check == nil {
		return errors.New("missing live access check")
	}
	return r.input.Check(ctx)
}

// Observation extends the alias set without sending raw identifiers.
func (r *Review) Observation(args, raw json.RawMessage) string {
	var request struct {
		ID   string
		Kind string `json:"record_type"`
	}
	if r.records != nil && json.Unmarshal(args, &request) == nil {
		if ref, ok := r.records.RefOf(request.ID); ok {
			digest := sha256.Sum256(fmt.Appendf(nil, "%s\x00%s", args, stableObservation(raw)))
			// A tool can reveal evidence outside a lead's bounded timeline.
			for id := range r.leadEvidence {
				if r.facts[id].Names(request.ID) {
					delete(r.leadEvidence, id)
				}
			}
			r.Reads = append(r.Reads, ReadProof{Ref: ref, Kind: request.Kind, Digest: fmt.Sprintf("%x", digest)})
		}
	}
	r.records.mintIn(string(raw))
	return r.redact(string(raw))
}

// Subjects includes the records opened in earlier turns for restriction checks.
func (r *Review) Subjects() *model.Subjects { return r.input.Subjects }

// Include declares a record before its contents can enter another turn.
func (r *Review) Include(kind, record string) error {
	// A linked project is a privacy subject, but not a record the model can open.
	if kind == "project" {
		return errors.New("cannot open projects in a Home review")
	}
	id, err := ids.Parse(record)
	if err != nil {
		return err
	}
	return r.input.IncludeSubject(kind, id)
}

// IncludeSubject applies the same privacy checks to task links and tool reads.
func (in *Input) IncludeSubject(kind string, id ids.UUID) error {
	if in.Subjects == nil {
		in.Subjects = &model.Subjects{}
	}
	s := in.Subjects
	switch kind {
	case "project":
		s.Projects = append(s.Projects, id)
	case dealKind:
		s.Deals = append(s.Deals, id)
	case leadKind:
		s.Leads = append(s.Leads, id)
	case "activity":
		s.Activities = append(s.Activities, id)
	case "company":
		s.Companies = append(s.Companies, id)
	case "contact":
		s.Contacts = append(s.Contacts, id)
	default:
		return errors.New("unsupported review record")
	}
	return nil
}

// Each lookup has its own trace and read time. Keep the authority flag and all record fields.
func stableObservation(raw json.RawMessage) string {
	var envelope map[string]json.RawMessage
	if json.Unmarshal(raw, &envelope) != nil || envelope["schema_version"] == nil || envelope["data"] == nil {
		return string(raw)
	}
	var freshness map[string]json.RawMessage
	if json.Unmarshal(envelope["freshness"], &freshness) != nil {
		return string(raw)
	}
	delete(envelope, "trace_id")
	delete(freshness, "last_synced_at")
	stable, err := json.Marshal(freshness)
	if err != nil {
		return string(raw)
	}
	envelope["freshness"] = stable
	body, err := json.Marshal(envelope)
	if err != nil {
		return string(raw)
	}
	return string(body)
}
