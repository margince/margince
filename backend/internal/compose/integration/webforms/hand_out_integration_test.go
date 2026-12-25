// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package webforms

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	webformsapi "github.com/margince/margince/backend/internal/contracts/webforms"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// wantLines compares the standing website lead notices, as
// "reader read|unread: subject" in that order.
func (f claimFixture) wantLines(t *testing.T, want ...string) {
	t.Helper()
	rows, err := f.admin.Owner.Query(t.Context(), `SELECT u.display_name || CASE WHEN n.read_at IS NULL THEN ' unread: ' ELSE ' read: ' END || n.subject
		FROM notice n JOIN app_user u ON u.id = n.recipient_user_id
		WHERE n.kind = 'website_lead' AND n.retracted_at IS NULL`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("standing notices:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func (f claimFixture) mails(t *testing.T) int {
	t.Helper()
	var queued int
	if err := f.admin.Owner.QueryRow(t.Context(), `SELECT count(*) FROM river_job WHERE kind = 'notification_email'`).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	return queued
}

// rita adds a rep who is not on the form's team.
func (f claimFixture) rita(t *testing.T) (*apptest.AppEnv, string) {
	t.Helper()
	seat, id := f.join(t, "rita@claims.example", "Rita")
	if status := f.admin.Call(t, "DELETE", "/v1/teams/"+f.team+"/members/"+id, nil, nil, nil); status >= http.StatusBadRequest {
		t.Fatalf("take Rita off the team: %d", status)
	}
	return seat, id
}

// nobody is the owner a record has once it is given back.
const nobody = ""

// ownerPatch is a patch of the owner alone.
func ownerPatch(owner string) integration.AnyMap {
	if owner == nobody {
		return integration.AnyMap{"owner_id": nil}
	}
	return integration.AnyMap{"owner_id": owner}
}

func assign(t *testing.T, seat *apptest.AppEnv, lead string, version int64, owner string) int {
	t.Helper()
	return seat.Call(t, "PATCH", "/v1/leads/"+lead, ownerPatch(owner), map[string]string{"If-Match": strconv.FormatInt(version, 10)}, nil)
}

func TestAColleagueGivenALeadIsToldAndTheTeamSeesWhoHasIt(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	_, rita := f.rita(t)
	f.post(t, "vera@visitor.example", "Please call me")
	f.wantLines(t, "Mia unread: New lead: Vera Visitor via Contact us", "Tom unread: New lead: Vera Visitor via Contact us")
	lead, version, _ := f.lead(t, "vera@visitor.example")

	if status := assign(t, f.mia, lead, version, rita); status != http.StatusOK {
		t.Fatalf("assign to a colleague: %d", status)
	}
	if status := assign(t, f.tom, lead, version, f.tID); status != http.StatusConflict && status != http.StatusForbidden {
		t.Fatalf("the slower of two assignments: %d, want a refusal", status)
	}
	if _, _, owner := f.lead(t, "vera@visitor.example"); owner == nil || *owner != rita {
		t.Fatalf("owner = %v, want the first assignment to stand", owner)
	}

	mailed := f.mails(t)
	for range 2 {
		f.deliver(t, "lead.updated", lead)
		f.wantLines(t, "Mia read: Rita has this lead now: Vera Visitor", "Rita unread: Mia assigned you a lead: Vera Visitor", "Tom read: Rita has this lead now: Vera Visitor")
	}
	if got := f.mails(t); got != mailed+1 {
		t.Fatalf("%d mails queued for the assignment, want one for Rita", got-mailed)
	}
}

func TestATeamMemberGivenALeadIsToldItIsTheirs(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	f.post(t, "vera@visitor.example", "Please call me")
	lead, version, _ := f.lead(t, "vera@visitor.example")
	if status := assign(t, f.mia, lead, version, f.tID); status != http.StatusOK {
		t.Fatalf("assign to the other member: %d", status)
	}
	f.deliver(t, "lead.updated", lead)
	f.wantLines(t, "Mia read: Tom has this lead now: Vera Visitor", "Tom unread: Mia assigned you a lead: Vera Visitor")
}

func TestALeadGivenBackIsOfferedToTheTeamAgain(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	f.post(t, "vera@visitor.example", "Please call me")
	lead, version, _ := f.lead(t, "vera@visitor.example")
	if status := claim(t, f.tom, lead, version); status != http.StatusOK {
		t.Fatalf("take the lead: %d", status)
	}
	f.deliver(t, "lead.updated", lead)
	f.wantLines(t, "Mia read: Tom has this lead now: Vera Visitor", "Tom read: New lead: Vera Visitor via Contact us")
	_, version, _ = f.lead(t, "vera@visitor.example")
	if status := assign(t, f.admin, lead, version, nobody); status != http.StatusOK {
		t.Fatalf("give the lead back: %d", status)
	}
	f.deliver(t, "lead.updated", lead)
	f.wantLines(t, "Mia unread: New lead: Vera Visitor via Contact us", "Tom unread: New lead: Vera Visitor via Contact us")
}

// owned gives Vera's lead to owner through the API, and tells whoever was told.
func (f claimFixture) owned(t *testing.T, seat *apptest.AppEnv, owner string) string {
	t.Helper()
	lead, version, _ := f.lead(t, "vera@visitor.example")
	if status := assign(t, seat, lead, version, owner); status != http.StatusOK {
		t.Fatalf("give the lead to %q: %d", owner, status)
	}
	f.deliver(t, "lead.updated", lead)
	return lead
}

func TestAMemberGivenALeadTwiceIsToldTwice(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	f.post(t, "vera@visitor.example", "Please call me")
	f.owned(t, f.mia, f.tID)
	f.owned(t, f.admin, nobody)
	f.wantLines(t, "Mia unread: New lead: Vera Visitor via Contact us", "Tom unread: New lead: Vera Visitor via Contact us")
	f.owned(t, f.mia, f.tID)
	f.wantLines(t, "Mia read: Tom has this lead now: Vera Visitor", "Tom unread: Mia assigned you a lead: Vera Visitor")
}

func TestALeadGivenBackIsNotOfferedToWhoLeftTheTeam(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	_, rita := f.rita(t)
	f.post(t, "vera@visitor.example", "Please call me")
	f.owned(t, f.mia, rita)
	if status := f.admin.Call(t, "DELETE", "/v1/teams/"+f.team+"/members/"+f.tID, nil, nil, nil); status >= http.StatusBadRequest {
		t.Fatalf("take Tom off the team: %d", status)
	}
	f.owned(t, f.admin, nobody)
	f.wantLines(t, "Mia unread: New lead: Vera Visitor via Contact us")
}

func TestAClosedLeadAsksNobodyForAnythingAnyMore(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	_, rita := f.rita(t)
	f.post(t, "vera@visitor.example", "Please call me")
	lead := f.owned(t, f.mia, rita)
	if status := f.admin.Call(t, "DELETE", "/v1/leads/"+lead, nil, nil, nil); status != http.StatusOK {
		t.Fatalf("disqualify: %d", status)
	}
	f.deliver(t, "lead.disqualified", lead)
	f.wantLines(t)
}

// An update that a later one has overtaken names nobody as the giver.
func TestALateAssignmentCreditsNobodyWithTheNextOwner(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	_, rita := f.rita(t)
	f.post(t, "vera@visitor.example", "Please call me")
	lead, version, _ := f.lead(t, "vera@visitor.example")
	if status := assign(t, f.mia, lead, version, rita); status != http.StatusOK {
		t.Fatalf("assign to a colleague: %d", status)
	}
	late := f.event(t, "lead.updated", lead)
	for _, owner := range []string{nobody, f.tID} {
		_, version, _ = f.lead(t, "vera@visitor.example")
		seat := f.admin
		if owner != nobody {
			seat = f.tom
		}
		if status := assign(t, seat, lead, version, owner); status != http.StatusOK {
			t.Fatalf("give the lead to %q: %d", owner, status)
		}
	}
	f.handle(t, late)
	f.wantLines(t, "Mia read: Tom has this lead now: Vera Visitor", "Tom read: New lead: Vera Visitor via Contact us")
}

func TestAnAutomationsAssignmentNamesNobodyAsTheGiver(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	f.post(t, "vera@visitor.example", "Please call me")
	lead, _, _ := f.lead(t, "vera@visitor.example")
	tom := ids.From[ids.UserKind](ids.MustParse(f.tID))
	routing := principal.WithCorrelationID(principal.SystemActing(t.Context(), "system:lead-routing"), ids.NewV7())
	if _, err := contacts.NewStore(f.admin.DB()).UpdateLead(routing, ids.From[ids.LeadKind](ids.MustParse(lead)), contacts.UpdateLeadInput{OwnerID: &tom}); err != nil {
		t.Fatal(err)
	}
	f.deliver(t, "lead.updated", lead)
	f.wantLines(t, "Mia read: Tom has this lead now: Vera Visitor", "Tom unread: New lead: Vera Visitor via Contact us")
}

func TestAFormsHandlingPlanComesBeforeItsTeamOnHome(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	f.post(t, "vera@visitor.example", "Please call me")
	lead, _, _ := f.lead(t, "vera@visitor.example")
	if _, err := f.admin.Owner.Exec(t.Context(), `UPDATE web_form SET handling_automation_id = (SELECT id FROM automation LIMIT 1), handling_cutover_at = now() WHERE id = $1`, f.form.ID); err != nil {
		t.Fatal(err)
	}
	var home briefapi.HomeDeals
	if status := f.mia.Call(t, "GET", "/v1/home/deals", nil, nil, &home); status != http.StatusOK {
		t.Fatalf("home: %d", status)
	}
	for _, row := range home.Leads.Rows {
		if row.Id.String() == lead {
			t.Fatal("a planned form's lead is on a team member's Home")
		}
	}
}

func TestAMergeIntoAnOwnedContactIsNoAssignment(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	owned, duplicate := f.contact(t, "Vera Visitor", "vera@visitor.example", &f.tID), f.contact(t, "Vera Two", "vera.two@visitor.example", nil)
	f.post(t, "vera@visitor.example", "Please call me")
	f.post(t, "vera.two@visitor.example", "Please call me again")
	if status := f.admin.Call(t, "POST", "/v1/contacts/"+duplicate+"/merge", integration.AnyMap{"target_id": owned}, nil, nil); status != http.StatusOK {
		t.Fatalf("merge: %d", status)
	}
	f.deliver(t, "contact.merged", duplicate)
	f.wantLines(t,
		"Mia read: Tom has this lead now: Vera Visitor",
		"Tom unread: New lead: Vera Visitor via Contact us", "Tom unread: New lead: Vera Visitor via Contact us")
}

func TestOnlyAFreshPostIsNewsToItsNewOwner(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		age  string
		want []string
	}{
		"fresh": {"13 days", []string{"Mia read: Tom has this lead now: Vera Visitor", "Tom unread: Mia assigned you a lead: Vera Visitor"}},
		"old":   {"15 days", []string{"Mia read: Tom has this lead now: Vera Visitor"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setupClaimTeam(t)
			var saved webformsapi.WebForm
			change := integration.AnyMap{"claim_team_id": nil, "owner_id": f.miaID, "notify_owner": true}
			if status := f.admin.Call(t, "PATCH", "/v1/web-forms/"+f.form.ID, change, map[string]string{"If-Match": strconv.FormatInt(f.form.Version, 10)}, &saved); status != http.StatusOK {
				t.Fatalf("give the form one owner: %d", status)
			}
			f.post(t, "vera@visitor.example", "Please call me")
			lead, version, _ := f.lead(t, "vera@visitor.example")
			if _, err := f.admin.Owner.Exec(t.Context(), `UPDATE activity SET occurred_at = occurred_at - $1::interval WHERE source_system = 'web_form'`, test.age); err != nil {
				t.Fatal(err)
			}
			if status := assign(t, f.mia, lead, version, f.tID); status != http.StatusOK {
				t.Fatalf("hand the lead on: %d", status)
			}
			f.deliver(t, "lead.updated", lead)
			f.wantLines(t, test.want...)
		})
	}
}

func TestATeamsNewLeadIsOnEachMembersHomeAndWorklistUntilSomebodyHasIt(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	rita, ritaID := f.rita(t)
	f.post(t, "vera@visitor.example", "Please call me")
	lead, version, _ := f.lead(t, "vera@visitor.example")

	f.wantListed(t, "before", lead, map[*apptest.AppEnv]bool{f.mia: true, f.tom: true, rita: false})
	if status := assign(t, f.mia, lead, version, ritaID); status != http.StatusOK {
		t.Fatalf("assign to a colleague: %d", status)
	}
	f.wantListed(t, "after", lead, map[*apptest.AppEnv]bool{f.mia: false, f.tom: false, rita: true})
}

// wantListed compares which seats see the lead on Home and on their own Worklist.
func (f claimFixture) wantListed(t *testing.T, when, lead string, want map[*apptest.AppEnv]bool) {
	t.Helper()
	for seat, listed := range want {
		var home briefapi.HomeDeals
		if status := seat.Call(t, "GET", "/v1/home/deals", nil, nil, &home); status != http.StatusOK {
			t.Fatalf("%s: home: %d", when, status)
		}
		onHome := slices.ContainsFunc(home.Leads.Rows, func(row briefapi.HomeLeadRow) bool { return row.Id.String() == lead })
		var work briefapi.Worklist
		if status := seat.Call(t, "GET", "/v1/worklist?scope=mine&view=today&filter=website_inquiries", nil, nil, &work); status != http.StatusOK {
			t.Fatalf("%s: worklist: %d", when, status)
		}
		onWorklist := slices.ContainsFunc(work.Queue, func(row briefapi.WorklistItem) bool { return row.Id == lead })
		if onHome != listed || onWorklist != listed {
			t.Errorf("%s: home %v, worklist %v, want %v for %s", when, onHome, onWorklist, listed, apptest.SessionUserID(t, seat))
		}
	}
}
