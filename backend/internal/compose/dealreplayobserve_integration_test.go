// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// What a night did is read back by SQL and named with the words of the
// reference file. Nothing here reads the expected answer.

import (
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type replayState struct {
	Status, CloseDate, Amount, Probability, Stage string
	Decision, Findings, Unplaced                  string
	Questions                                     int
	Tasks                                         []string
}

func (r *replayRun) observe(deal ids.UUID) replayState {
	r.t.Helper()
	read := func(query string) string { return r.e.WsScalar(r.t, query, deal) }
	column := func(expr string) string {
		return read(`SELECT coalesce(` + expr + `, '') FROM deal WHERE id = $1`)
	}
	state := replayState{
		Status:      column(`status`),
		CloseDate:   column(`expected_close_date::text`),
		Amount:      column(`amount_minor::text || ' ' || currency`),
		Probability: column(`win_probability_override::text`),
		Stage:       column(`stage_id::text`),
		Decision: read(`SELECT coalesce(string_agg(observed ->> 'reason', ',' ORDER BY 1), '') FROM assurance_exception
			WHERE subject_id = $1 AND type = 'deal_undecided' AND status = 'open'`),
		Findings: read(`SELECT coalesce(string_agg(type, ',' ORDER BY type), '') FROM assurance_exception
			WHERE subject_id = $1 AND type <> 'deal_undecided' AND status = 'open'`),
		Unplaced: read(`SELECT coalesce(string_agg(a ->> 'kind', ',' ORDER BY a ->> 'kind'), '')
			FROM assurance_deal_receipt rc, jsonb_array_elements(rc.verdict_actions -> 'actions') a
			WHERE rc.deal_id = $1 AND jsonb_array_length(coalesce(a -> 'unplaced', '[]')) > 0`),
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
// stage with it, so a change of status stands alone.
func replayChanged(before, after replayState) []string {
	if before.Status != after.Status {
		return []string{"status"}
	}
	changed := []string{}
	if before.CloseDate != after.CloseDate {
		changed = append(changed, "close_date")
	}
	if before.Amount != after.Amount {
		changed = append(changed, "amount")
	}
	if before.Stage != after.Stage {
		changed = append(changed, "stage", "win_probability")
	} else if before.Probability != after.Probability {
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

// repeatedPenalties counts messages that lowered or moved the chance twice.
func (r *replayRun) repeatedPenalties() int {
	r.t.Helper()
	return r.e.WsCount(r.t, `SELECT count(*) FROM (
		SELECT quoted FROM deal_correction c JOIN audit_log a ON a.id = c.audit_log_id,
		  jsonb_array_elements_text(a.evidence -> 'quoted_activity_ids') quoted
		WHERE c.deal_id = $1 AND c.correction = 'deal_probability' AND c.reversed_at IS NULL
		GROUP BY quoted HAVING count(*) > 1) repeated`, r.deal)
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
