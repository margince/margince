// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

// Decision and route readiness: whether each per-site record still describes
// what this build asks. It is the per-scenario judgement a completion record
// gets (scenarioStanding). It reads each kind's own stamps, because a site's
// forms move separately.

// DecisionRow is one decision record and what it is still right about.
type DecisionRow struct {
	// Site is "task/variant", as every tree here spells a site.
	Site     string
	Record   Record
	Standing Standing
}

// Status is the row's state in readiness's words. A decision record always
// carries per-scenario stamps, so it is never judged by its task stamp alone.
func (r DecisionRow) Status() string { return siteRecordStatus(r.Standing) }

// siteRecordStatus is a per-site record's state: such a record always carries
// per-scenario stamps, so it is judged by them alone.
func siteRecordStatus(s Standing) string {
	switch {
	case s.Stale:
		return StatusStale
	case s.Pending > 0:
		return StatusPartial
	default:
		return StatusCurrent
	}
}

// DecisionReadiness judges every decision record against the decision stamps
// this build computes (CurrentDecisionStamps), keyed "task/variant". Completion
// records are Readiness's and are skipped here.
func DecisionReadiness(decisionStamps map[string]map[string]string, records []Record) []DecisionRow {
	var rows []DecisionRow
	for _, rec := range records {
		if rec.Kind == KindDecision {
			rows = append(rows, DecisionRow(siteRecordStanding(rec, decisionStamps)))
		}
	}
	return rows
}

// RouteRow is one route record and what it is still right about.
type RouteRow struct {
	// Site is "task/variant", as every tree here spells a site.
	Site     string
	Record   Record
	Standing Standing
}

// Status is the row's state in readiness's words.
func (r RouteRow) Status() string { return siteRecordStatus(r.Standing) }

// RouteReadiness judges every route record against the route stamps this
// build computes (CurrentRouteStamps), keyed "task/variant".
func RouteReadiness(routeStamps map[string]map[string]string, records []Record) []RouteRow {
	var rows []RouteRow
	for _, rec := range records {
		if rec.Kind == KindRoute {
			rows = append(rows, siteRecordStanding(rec, routeStamps))
		}
	}
	return rows
}

// siteRecordStanding is a per-site record judged against its site's stamps.
func siteRecordStanding(rec Record, stamps map[string]map[string]string) RouteRow {
	site := rec.Task + "/" + rec.Site
	current := stamps[site]
	return RouteRow{Site: site, Record: rec, Standing: scenarioStanding(rec, rec.Site, current, FoldScenarioStamps(current))}
}
