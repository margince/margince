// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package homereview checks personal priorities against the records a reader can see.
package homereview

import (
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
	taskKind      = "task"
	sentKind      = "sent"
	actNow        = "act"
	checkFirst    = "check"
	routineAction = "routine"
	waitAction    = "wait"
	unknownAction = "unknown"
	skipAction    = "skip"
)

// Review holds the temporary aliases for one private assessment.
type Review struct {
	dependencies   map[string][]string
	fillingHistory bool
	leadOffset     int
	dealEvidence   map[string]string
	hasLeads       bool
	reused         []Decision
	inheritedReads []ReadProof
	leadEvidence   map[string]string
	input          Input
	now            time.Time
	facts          map[string]Fact
	ids            *dayLabels
	records        *dayLabels
	threads        *dayLabels
	Evidence       string
	Reads          []ReadProof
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
		input: in, now: now, facts: make(map[string]Fact, len(in.Facts)),
		ids: keepLabels("f", kept.Facts), records: keepLabels("r", kept.Records), threads: keepLabels("t", kept.Threads),
	}
	rows, err := r.selectFacts(in)
	if err != nil {
		return nil, err
	}
	rows, err = r.fit(rows)
	if err != nil {
		return nil, err
	}
	if r.input.Partial && len(r.dealEvidence) > 0 && len(r.reused) > 0 {
		if slices.ContainsFunc(r.reused, func(d Decision) bool { return r.dealEvidence[d.ID] != "" }) {
			in.QuietDeals = nil
			return Prepare(in, now)
		}
		r.dealEvidence = nil
	}
	shown := map[string]string{}
	for i := range rows {
		r.hasLeads = r.hasLeads || rows[i].Kind == leadKind
		full := r.facts[rows[i].ID]
		if full.Kind == leadKind && r.leadEvidence[full.ID] == "" {
			r.leadEvidence[full.ID] = timelineOnly + r.leadDigest(full)
		}
		for j, e := range rows[i].Entries {
			if e.Text == full.Entries[j].Text {
				shown[e.Record] = e.Text
			} else if original, ok := shown[e.Record]; !ok || e.Record == "" || original != full.Entries[j].Text {
				delete(r.dealEvidence, full.ID)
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
		LinkedWork map[string][]string
		Partial    bool
	}{now.Format(time.RFC3339), rows, r.previous(), linkedWork(rows), r.input.Partial})
	if err != nil {
		return nil, err
	}
	r.records.mintIn(string(body))
	r.Evidence = r.redact(string(body))
	return r, nil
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

// CanPublish tolerates one missing deal brief, and any mail that asks for
// nothing, alongside useful work.
// Advice can draw on the whole portfolio, so never splice in stale prose.
func (in Input) CanPublish(result Result) bool {
	if !result.replayable() || result.Reader != in.Reader || result.Revision != in.Revision || result.Day != in.Day {
		return false
	}
	// A missing source cannot prove a quiet day or displace a prior plan.
	if (in.Partial || result.Partial) && (len(result.Decisions) == 0 ||
		in.losesPriority(result)) {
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

func (r *Review) result() Result {
	out := Result{Reader: r.input.Reader, Revision: r.input.Revision, Day: r.input.Day, At: r.now, Partial: true}
	out.Labels = Labels{Facts: r.ids.kept(), Records: r.records.kept(), Threads: r.threads.kept()}
	return out
}

// Empty keeps all sources outstanding when a run fails.
func (r *Review) Empty() Result {
	out := r.result()
	for _, f := range r.input.Facts {
		out.Unassessed = append(out.Unassessed, f.ID)
	}
	return out
}

// Accept reconciles model advice with the original commitments and pauses.
func (r *Review) Accept(raw json.RawMessage) (Result, error) {
	answer, err := decodeAnswer(raw)
	if err != nil {
		return r.Empty(), err
	}
	return r.acceptDecoded(answer)
}

func (r *Review) acceptDecoded(answer homeAnswer) (Result, error) {
	out := r.result()
	out.Partial = r.input.Partial
	next := r.now.AddDate(0, 0, 1)
	out.Next = time.Date(next.Year(), next.Month(), next.Day(), 0, 0, 0, 0, next.Location())
	seen, err := r.resolveDecisions(&out, *answer.First, answer.Decisions)
	if err != nil {
		return r.Empty(), err
	}
	r.consolidate(&out, answer.Decisions)
	out.DealEvidence = r.dealEvidence
	out.LeadOffset = r.leadOffset
	out.LeadEvidence = r.leadEvidence
	r.bindSources(&out)
	for _, d := range r.reused {
		seen[d.ID] = true
		out.Decisions = append(out.Decisions, d)
		if out.First == "" && d.priority() {
			out.First = d.ID
		}
	}
	if r.fillingHistory {
		out.First = r.input.Prior.First
	}
	for _, f := range r.input.Facts {
		if f.WorkVersion != "" {
			if out.WorkVersions == nil {
				out.WorkVersions = map[string]string{}
			}
			out.WorkVersions[f.ID] = f.WorkVersion
		}
		if due, err := time.Parse(time.RFC3339, f.Due); err == nil && !deadline.Arrived(&due, r.now) && deadline.Passed(&due, out.Next) {
			out.Next = due
		}
		if !seen[f.ID] {
			out.Unassessed = append(out.Unassessed, f.ID)
			// Mail that asks for nothing still allows reuse of the review.
			out.Partial = out.Partial || !f.asksNothing()
			if f.Obligation {
				ref, _ := r.ids.RefOf(f.ID)
				return r.Empty(), fmt.Errorf("%s: keep every personal obligation in decisions", ref)
			}
		}
	}
	return out, nil
}

// Allow some leeway over the requested length. The budget covers one full answer.
const longestReason = 400

func (r *Review) resolveDecisions(out *Result, first string, decisions []modelDecision) (map[string]bool, error) {
	names := r.input.roster()
	out.Decisions = slices.Grow(out.Decisions, len(decisions)+len(r.reused))
	seen, leading := make(map[string]bool, len(decisions)+len(r.reused)), true
	for _, answer := range decisions {
		id, ok := r.ids.ID(answer.ID)
		if _, duplicate := seen[id]; !ok || duplicate {
			return nil, errors.New("use each visible fact label at most once")
		}
		f := r.facts[id]
		d, err := r.evaluate(answer, f, names)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", answer.ID, err)
		}
		if d.missingDealBrief(f, r.input.Day) {
			seen[id] = false
			continue
		}
		if first == "" && d.Action == actNow {
			return nil, errors.New("place the urgent action first")
		}
		// A valid pause can precede the ranked work but cannot be today's priority.
		if leading && d.Action != waitAction {
			leading = false
			if d.ID == first && d.priority() {
				out.First = id
			}
		}
		d.JudgedDay = r.input.Day
		d.ID, seen[id] = id, true
		out.Decisions = append(out.Decisions, d)
	}
	if first != "" && out.First == "" {
		return nil, errors.New("first must be empty or the leading act or check")
	}
	return seen, nil
}

func (r *Review) evaluate(answer modelDecision, f Fact, names roster) (Decision, error) {
	d := answer.grounded(&f, r.input.Language)
	// A record elsewhere in the portfolio cannot support this deal.
	d.Evidence = ""
	for ref := range strings.SplitSeq(answer.Evidence, ",") {
		if record, known := r.Record(strings.TrimSpace(ref)); known && f.cites(record) {
			d.Evidence = record
			break
		}
	}
	d.Why = r.supportingNote(d, f)
	if f.Kind != leadKind {
		d.Why = textcut.RunesMarked(d.Why, longestReason, "…")
	}
	// A reply may explain why a conditional reminder can wait. Only
	// task completion can remove the obligation.
	if f.WaitingUntil <= r.input.Day && r.keepRoutine(d, f) {
		d.Action = routineAction
	}
	if d.missingDealBrief(f, r.input.Day) {
		return d, nil
	}
	if err := r.validateDecision(d, f); err != nil {
		return d, err
	}
	if names.otherMemberNamed(d.Why, f) {
		d = r.recordedTask(d, f)
	}
	if f.Kind == leadKind {
		d.fitLeadReason(r.input.Language)
	}
	return d, nil
}

func (r *Review) keepRoutine(d Decision, f Fact) bool {
	// No action on a deal can still be a sourced brief worth showing.
	if f.Kind == dealKind && !f.Obligation && d.Action == skipAction {
		return d.Evidence != "" && d.Review == "" && strings.TrimSpace(d.Why) != ""
	}
	if d.Action == waitAction {
		return f.Obligation || (d.LeadIntent == "prospect" && d.Review == "")
	}
	if !f.Obligation || d.Action != skipAction || f.Kind != taskKind || f.Record == "" || f.Owner != "me" || d.Review != "" {
		return false
	}
	return slices.ContainsFunc(r.input.Facts, func(deal Fact) bool { return deal.Kind == dealKind && deal.Record == f.Record && len(deal.Entries) > 0 })
}

func (r *Review) validateDecision(d Decision, f Fact) error {
	// Check every supplied part before shortening. Clipping cannot launder an identifier.
	if f.Kind == leadKind {
		d.Why = d.LeadReason()
	}
	if strings.TrimSpace(d.Why) == "" && (d.Action != skipAction || f.HistoryOnly) {
		return violation{"missing_reason", "give a reason"}
	}
	if r.redact(d.Why) != d.Why {
		return violation{"identifier", "give a reason without identifiers"}
	}
	if r.records != nil {
		if _, ok := r.records.refs.NamedIn(d.Why); ok {
			return violation{"record_label", "keep record labels out of the reason"}
		}
	}
	if _, ok := r.ids.refs.NamedIn(d.Why); ok {
		return violation{"fact_label", "keep source labels out of the reason"}
	}
	if _, ok := r.threads.refs.NamedIn(d.Why); ok {
		return violation{"thread_label", "keep thread labels out of the reason"}
	}
	if d.Review != "" {
		if _, err := time.Parse(time.DateOnly, d.Review); err != nil || d.Review <= r.input.Day {
			return violation{"review_date", "give a future review date"}
		}
	}
	if f.WaitingUntil > r.input.Day {
		return r.checkPause(d, f)
	}
	return checkAction(d, f)
}

func (r *Review) dueReached(f Fact) bool {
	if due, err := time.Parse(time.RFC3339, f.Due); err == nil {
		return deadline.Arrived(&due, r.now)
	}
	return f.Due != "" && f.Due <= r.input.Day
}

func (r *Review) checkPause(d Decision, f Fact) error {
	if f.dueDuringPause(r.now.Location()) {
		if d.Action == actNow || d.Action == checkFirst {
			return nil
		}
		return violation{"due_during_pause", "flag the commitment due during the pause"}
	}
	if d.Action != waitAction || d.Review != f.WaitingUntil {
		return violation{"pause", "respect the recorded pause until its return date"}
	}
	return nil
}

func checkAction(d Decision, f Fact) error {
	switch d.Action {
	case actNow, checkFirst, routineAction:
		return nil
	case waitAction:
		if d.Review == "" {
			return violation{"wait_date", "give the wait a future review date"}
		}
	case skipAction, unknownAction:
		if f.Obligation {
			return violation{"obligation", "replace skip or unknown on every obligation with routine, act or check. For an opt-out with extra text use routine and unclear without suggesting outreach. Keep answered reminders routine"}
		}
	default:
		return violation{"action", "choose a supported review action"}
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

// RecordUnavailable prevents reuse of advice based on a missing observation.
// Retry transient errors on the next slot. The same size limit would still apply.
func (r *Review) RecordUnavailable(transient bool) {
	r.input.Partial = r.input.Partial || transient
	clear(r.leadEvidence)
	clear(r.dealEvidence)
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
