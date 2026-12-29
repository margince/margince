// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"maps"
	"slices"
	"testing"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

type homeExpectations struct {
	deals, leads []string
	tasks        map[string]time.Time
}

func (want homeExpectations) matchesTasks(queue []briefapi.WorklistItem) bool {
	pending := maps.Clone(want.tasks)
	for _, item := range queue {
		if item.Source != briefapi.WorklistItemSourceTask {
			continue
		}
		due, expected := pending[item.Id]
		if !expected || item.DueAt == nil || !item.DueAt.Equal(due) || item.Overdue == nil || !*item.Overdue {
			return false
		}
		delete(pending, item.Id)
	}
	return len(pending) == 0
}

func (want homeExpectations) matchesHome(home briefapi.HomeDeals) bool {
	s := home.Sections
	for _, part := range []briefapi.HomeSectionState{s.Deals, s.Leads, s.Meetings, s.OtherWork, home.System.State} {
		if part.State != briefapi.HomeSectionStateStateLoaded {
			return false
		}
	}
	if home.Deals == nil || home.Leads.Rows == nil || home.Counts.OpenDeals != len(want.deals) || len(home.Meetings) != 0 {
		return false
	}
	if len(want.deals) == 0 && (len(home.OtherWork) > 0 || home.Counts.WorkThrough != 0 || home.Leads.Folded != nil || home.Leads.Waiting != nil) {
		return false
	}
	var deals, leads []string
	for _, row := range home.Deals {
		deals = append(deals, row.Id.String())
	}
	for _, row := range home.Leads.Rows {
		leads = append(leads, row.Id.String())
	}
	slices.Sort(deals)
	slices.Sort(leads)
	return slices.Equal(deals, slices.Sorted(slices.Values(want.deals))) && slices.Equal(leads, slices.Sorted(slices.Values(want.leads)))
}

func TestHomeReplayRejectsAnOmittedOrRepeatedObligation(t *testing.T) {
	t.Parallel()
	want := homeExpectations{tasks: make(map[string]time.Time)}
	var tasks []briefapi.WorklistItem
	for i, id := range []string{"address", "presentation", "quote"} {
		due := time.Date(2026, 1, i+1, 9, 0, 0, 0, time.UTC)
		want.tasks[id] = due
		tasks = append(tasks, briefapi.WorklistItem{Id: id, Source: briefapi.WorklistItemSourceTask, DueAt: &due, Overdue: new(true)})
	}
	if !want.matchesTasks(tasks) {
		t.Fatal("all expected tasks must pass")
	}
	for i := range tasks {
		if want.matchesTasks(slices.Delete(slices.Clone(tasks), i, i+1)) || want.matchesTasks(append(slices.Clone(tasks), tasks[i])) {
			t.Fatalf("task %s must appear exactly once", tasks[i].Id)
		}
	}
	tasks[0].DueAt = tasks[1].DueAt
	if want.matchesTasks(tasks) {
		t.Fatal("the wrong due date passed")
	}
}

func TestHomeReplayDistinguishesAnEmptyDayFromMissingSources(t *testing.T) {
	t.Parallel()
	loaded := briefapi.HomeSectionState{State: briefapi.HomeSectionStateStateLoaded}
	home := briefapi.HomeDeals{
		Deals: []commonapi.HomeDealRow{},
		Leads: briefapi.HomeLeads{Rows: []briefapi.HomeLeadRow{}},
		Sections: briefapi.HomeDealsSections{
			Deals: loaded, Leads: loaded, Meetings: loaded, OtherWork: loaded,
		},
		System: briefapi.HomeSystemIssues{State: loaded},
	}
	empty := homeExpectations{}
	if !empty.matchesHome(home) {
		t.Fatal("a complete empty day must pass")
	}
	for _, section := range []*briefapi.HomeSectionState{
		&home.Sections.Deals, &home.Sections.Leads, &home.Sections.Meetings, &home.Sections.OtherWork, &home.System.State,
	} {
		*section = briefapi.HomeSectionState{}
		if empty.matchesHome(home) {
			t.Fatal("an absent source passed as empty")
		}
		*section = loaded
	}
	busy := homeExpectations{deals: []string{"missing"}}
	if busy.matchesHome(home) {
		t.Fatal("an empty shell passed for a busy day")
	}
}
