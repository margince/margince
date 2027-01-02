// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// What a night did is read back by SQL and named with the words of the
// reference file. Nothing here reads the expected answer.

import (
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type replayState struct {
	Status, CloseDate, Amount, Probability, Stage string
	Decision, Findings, Unplaced                  string
	Questions                                     int
	Tasks                                         []string
}

// ownerOf is the seeded owner. A finding or question for anyone else never
// reached them, so it is not read.
func (r *replayRun) ownerOf(deal ids.UUID) ids.UUID {
	if deal == r.bystander {
		return r.e.Rep2
	}
	return r.e.Rep1
}

func (r *replayRun) observe(deal ids.UUID) replayState {
	r.t.Helper()
	read := func(query string) string { return r.e.WsScalar(r.t, query, deal) }
	owned := func(query string) string { return r.e.WsScalar(r.t, query, deal, r.ownerOf(deal)) }
	column := func(expr string) string {
		return read(`SELECT coalesce(` + expr + `, '') FROM deal WHERE id = $1`)
	}
	state := replayState{
		Status:      column(`status`),
		CloseDate:   column(`expected_close_date::text`),
		Amount:      column(`amount_minor::text || ' ' || currency`),
		Probability: column(`win_probability_override::text`),
		Stage:       column(`stage_id::text`),
		Decision: owned(`SELECT coalesce(string_agg(observed ->> 'reason', ',' ORDER BY 1), '') FROM assurance_exception
			WHERE subject_id = $1 AND owner_id = $2 AND type = 'deal_undecided' AND status = 'open'`),
		Findings: owned(`SELECT coalesce(string_agg(type, ',' ORDER BY type), '') FROM assurance_exception
			WHERE subject_id = $1 AND owner_id = $2 AND type <> 'deal_undecided' AND status = 'open'`),
		Unplaced: owned(`SELECT coalesce(string_agg(a ->> 'kind', ',' ORDER BY a ->> 'kind'), '')
			FROM assurance_deal_receipt rc, jsonb_array_elements(rc.verdict_actions -> 'actions') a
			WHERE rc.deal_id = $1 AND rc.verdict_actions ->> 'for' = $2::text AND jsonb_array_length(coalesce(a -> 'unplaced', '[]')) > 0`),
		Questions: r.e.WsCount(r.t, `SELECT count(*) FROM deal_correction WHERE deal_id = $1 AND cardinality(fields) = 0`, deal),
	}
	tasks := read(`SELECT coalesce(string_agg(a.subject, E'\n' ORDER BY a.subject), '') FROM activity a
		WHERE a.kind = 'task' AND a.archived_at IS NULL AND NOT a.is_done AND a.id IN (
		  SELECT activity_id FROM activity_link WHERE deal_id = $1
		  UNION SELECT i.task_activity_id FROM assurance_task_item i
		    JOIN assurance_exception e ON e.id = i.exception_id WHERE e.subject_id = $1)`)
	if tasks != "" {
		state.Tasks = strings.Split(tasks, "\n")
	}
	return state
}

// replayChanged names the fields that moved. A close moves the chance and the
// stage with it, so those are not named beside a change of status.
func replayChanged(before, after replayState) []string {
	closed := before.Status != after.Status
	changed := []string{}
	if closed {
		changed = append(changed, "status")
	}
	if before.CloseDate != after.CloseDate {
		changed = append(changed, "close_date")
	}
	if before.Amount != after.Amount {
		changed = append(changed, "amount")
	}
	switch {
	case closed:
	case before.Stage != after.Stage:
		changed = append(changed, "stage", "win_probability")
	case before.Probability != after.Probability:
		changed = append(changed, "win_probability")
	}
	return changed
}

func newEntries(before, after string) bool {
	had := strings.Split(before, ",")
	return slices.ContainsFunc(strings.Split(after, ","), func(entry string) bool {
		return entry != "" && !slices.Contains(had, entry)
	})
}

// classify names what one night did, from the difference it made.
func classify(before, after replayState) string {
	decided := newEntries(before.Decision, after.Decision)
	switch {
	case before.Status != after.Status && after.Status == "lost":
		return "close"
	case decided && strings.Contains(after.Decision, "cold_outreach"):
		return "prospect"
	case decided && (strings.Contains(after.Decision, "expired_offer") || strings.Contains(after.Decision, "silent_close_off")):
		return "review_closure"
	case len(replayChanged(before, after)) > 0:
		return "correct"
	case decided || after.Questions > before.Questions ||
		newEntries(before.Findings, after.Findings) || newEntries(before.Unplaced, after.Unplaced):
		return "ask_owner"
	default:
		return "left_alone"
	}
}

// repeatedPenalties counts messages two win chance changes rest on, reversed
// ones included. Each change is read alone through EvidenceWeighed, in a
// transaction that is rolled back.
func (r *replayRun) repeatedPenalties() int {
	r.t.Helper()
	changes := r.e.WsScalar(r.t, `SELECT coalesce(string_agg(id::text, ','), '') FROM deal_correction
		WHERE deal_id = $1 AND correction = $2`, r.deal, deals.VerdictProbabilityCorrection)
	if changes == "" {
		return 0
	}
	seen := map[string]int{}
	for change := range strings.SplitSeq(changes, ",") {
		for source := range r.weighedBy(change) {
			seen[source]++
		}
	}
	repeated := 0
	for _, times := range seen {
		if times > 1 {
			repeated++
		}
	}
	return repeated
}

// trace logs what the product holds for both deals after a night, so a
// surprising row can be explained from the log alone.
func (r *replayRun) trace(label string) {
	r.t.Helper()
	for name, deal := range map[string]ids.UUID{"deal": r.deal, "other": r.bystander} {
		receipt := r.e.WsScalar(r.t, `SELECT coalesce(max(concat_ws(' ', 'assessed=' || verdict_assessed_at::time(0),
			'actions=' || (verdict_actions -> 'actions')::text, 'missed=' || (verdict_actions -> 'missed')::text)), '')
			FROM assurance_deal_receipt WHERE deal_id = $1`, deal)
		lost := r.e.WsScalar(r.t, `SELECT coalesce(lost_reason_code || ': ' || coalesce(lost_reason, ''), '') FROM deal WHERE id = $1`, deal)
		r.t.Logf("%s %s %+v lost=%q calls=%d/%d %s", label, name, r.observe(deal), lost, r.lane.calls, r.topics.calls, receipt)
	}
}
