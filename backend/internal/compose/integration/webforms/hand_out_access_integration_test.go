// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package webforms

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/notices"
	kevents "github.com/margince/margince/backend/internal/shared/kernel/events"
)

// give hands Vera's lead from seat to owner, and keeps the event undelivered.
func (f claimFixture) give(t *testing.T, seat *apptest.AppEnv, owner string) kevents.Envelope {
	t.Helper()
	lead, version, _ := f.lead(t, "vera@visitor.example")
	if status := assign(t, seat, lead, version, owner); status != http.StatusOK {
		t.Fatalf("give the lead to %q: %d", owner, status)
	}
	return f.event(t, "lead.updated", lead)
}

// bell is a seat's own notification centre, as the bell reads it.
func bell(t *testing.T, seat *apptest.AppEnv) []crmcontracts.NotificationItem {
	t.Helper()
	return bellOf(t, seat, notices.KindWebsiteLead)
}

func bellOf(t *testing.T, seat *apptest.AppEnv, kind string) []crmcontracts.NotificationItem {
	t.Helper()
	var page crmcontracts.NotificationPage
	if status := seat.Call(t, "GET", "/v1/notices", nil, nil, &page); status != http.StatusOK {
		t.Fatalf("reading the bell: %d", status)
	}
	var leads []crmcontracts.NotificationItem
	for _, item := range page.Items {
		if item.Kind == kind {
			leads = append(leads, item)
		}
	}
	return leads
}

func one(t *testing.T, seat *apptest.AppEnv) crmcontracts.NotificationItem {
	t.Helper()
	lines := bell(t, seat)
	if len(lines) != 1 {
		t.Fatalf("%d website lead lines in the bell, want one: %+v", len(lines), lines)
	}
	return lines[0]
}

func assignable(item crmcontracts.NotificationItem) bool {
	return item.Assignable != nil && *item.Assignable
}

// Events may arrive late, twice and in any order. The lines always name who
// really has the lead and who really gave it.
func TestEveryOrderOfEventsEndsInTheSameLines(t *testing.T) {
	t.Parallel()
	for name, order := range map[string][]int{
		"as they happened": {0, 1, 2}, "backwards": {2, 1, 0}, "the last one twice": {2, 0, 1, 2}, "only the first": {0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setupClaimTeam(t)
			rita, _ := f.rita(t)
			f.post(t, "vera@visitor.example", "Please call me")
			events := []kevents.Envelope{f.give(t, f.mia, f.tID), f.give(t, f.admin, nobody), f.give(t, rita, f.tID)}
			mailed := f.mails(t)
			for _, at := range order {
				f.handle(t, events[at])
				f.wantLines(t, "Mia read: Tom has this lead now: Vera Visitor", "Tom unread: Rita assigned you a lead: Vera Visitor")
			}
			if got := f.mails(t) - mailed; got != 1 {
				t.Fatalf("%d mails for the assignment that stands, want one", got)
			}
		})
	}
}

// Mia hands the lead to Rita while Tom keeps it, both from the same page state.
func TestOneLeadHandedOutTwiceAtOnceEndsWithOneOwner(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	_, rita := f.rita(t)
	f.post(t, "vera@visitor.example", "Please call me")
	lead, version, _ := f.lead(t, "vera@visitor.example")
	start, answered := make(chan struct{}), make(chan [2]int)
	go func() { <-start; answered <- [2]int{0, assign(t, f.mia, lead, version, rita)} }()
	go func() { <-start; answered <- [2]int{1, claim(t, f.tom, lead, version)} }()
	close(start)
	var statuses [2]int
	for range statuses {
		answer := <-answered
		statuses[answer[0]] = answer[1]
	}

	want, lines := rita, []string{"Mia read: Rita has this lead now: Vera Visitor", "Rita unread: Mia assigned you a lead: Vera Visitor", "Tom read: Rita has this lead now: Vera Visitor"}
	if statuses[1] == http.StatusOK {
		want, lines = f.tID, []string{"Mia read: Tom has this lead now: Vera Visitor", "Tom read: New lead: Vera Visitor via Contact us"}
	}
	if (statuses[0] == http.StatusOK) == (statuses[1] == http.StatusOK) {
		t.Fatalf("both at once answered %v, want one to win", statuses)
	}
	if _, _, owner := f.lead(t, "vera@visitor.example"); owner == nil || *owner != want {
		t.Fatalf("owner = %v, want the one whose press was accepted", owner)
	}
	f.deliver(t, "lead.updated", lead)
	f.wantLines(t, lines...)
}

func TestALateHandOverLeavesTheNextOwnersNoticeAlone(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	rita, ritaID := f.rita(t)
	f.post(t, "vera@visitor.example", "Please call me")
	late, current := f.give(t, f.mia, ritaID), f.give(t, rita, f.tID)
	f.handle(t, current)
	f.handle(t, late)
	f.wantLines(t, "Mia read: Tom has this lead now: Vera Visitor", "Tom unread: Rita assigned you a lead: Vera Visitor")
}

func TestALeadOnlyLookedAtKeepsItsAssignButton(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	rita, ritaID := f.rita(t)
	f.post(t, "vera@visitor.example", "Please call me")
	line := one(t, f.mia)
	if !assignable(line) || line.Body == nil || !strings.Contains(*line.Body, "Please call me") {
		t.Fatalf("a new lead reads %+v, want the visitor's message and the assign button", line)
	}
	if status := f.mia.Call(t, "POST", "/v1/notices/read-all", nil, nil, nil); status != http.StatusOK {
		t.Fatalf("mark all read: %d", status)
	}
	if line := one(t, f.mia); line.ReadAt == nil || !assignable(line) {
		t.Fatalf("a lead nobody has yet reads %+v once looked at, want the assign button to stay", line)
	}

	f.handle(t, f.give(t, f.mia, ritaID))
	if assignable(one(t, f.mia)) || assignable(one(t, f.tom)) || !assignable(one(t, rita)) {
		t.Fatal("only the colleague who was given the lead may hand it on")
	}
	if status := rita.Call(t, "POST", "/v1/notices/"+one(t, rita).Id.String()+"/read", nil, nil, nil); status != http.StatusNoContent {
		t.Fatalf("mark read: %d", status)
	}
	if assignable(one(t, rita)) {
		t.Fatal("a lead its owner has opened still asks to be assigned")
	}
}

func TestTheBellForgetsTheVisitorWithItsReadersAccess(t *testing.T) {
	t.Parallel()
	for name, object := range map[string]string{"lead": "lead", "post": "activity"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setupClaimTeam(t)
			f.post(t, "vera@visitor.example", "Please call me")
			if _, err := f.admin.Owner.Exec(t.Context(), `UPDATE role SET permissions = jsonb_set(permissions, ARRAY['objects', $1, 'read'], 'false') WHERE key = 'rep'`, object); err != nil {
				t.Fatal(err)
			}
			line := one(t, f.mia)
			if line.Subject != "A website lead you can no longer see" || line.Body != nil || line.Target != nil || assignable(line) {
				t.Fatalf("a reader who lost access still reads %+v", line)
			}
		})
	}
}

// ownScope moves a seat to a role that sees only its own records.
func (f claimFixture) ownScope(t *testing.T, seat string) {
	t.Helper()
	var role struct {
		Key string `json:"key"`
	}
	if status := f.admin.Call(t, "POST", "/v1/roles", integration.AnyMap{"copy_from": "rep", "name": "Own records"}, nil, &role); status != http.StatusCreated {
		t.Fatalf("copy the role: %d", status)
	}
	if status := f.admin.Call(t, "PATCH", "/v1/roles/"+role.Key, integration.AnyMap{"row_scope": "own"}, nil, nil); status != http.StatusOK {
		t.Fatalf("narrow the role: %d", status)
	}
	if _, err := f.admin.Owner.Exec(t.Context(), `UPDATE role_assignment SET role_id = (SELECT id FROM role WHERE key = $2) WHERE user_id = $1`, seat, role.Key); err != nil {
		t.Fatal(err)
	}
}

func TestAMergeTellsNobodyAboutAVisitorTheyNeverHeardOf(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	f.ownScope(t, f.miaID)
	private, vera := f.contact(t, "Paul Private", "paul@visitor.example", &f.tID), f.contact(t, "Vera Visitor", "vera@visitor.example", nil)
	f.post(t, "vera@visitor.example", "Please call me")
	f.postAs(t, "Paul Private", "paul@visitor.example", "For Tom only")
	if status := f.admin.Call(t, "POST", "/v1/contacts/"+vera+"/merge", integration.AnyMap{"target_id": private}, nil, nil); status != http.StatusOK {
		t.Fatalf("merge: %d", status)
	}
	f.deliver(t, "contact.merged", vera)
	f.wantLines(t,
		"Mia read: Tom has this lead now: Vera Visitor",
		"Tom unread: New lead: Paul Private via Contact us", "Tom unread: New lead: Vera Visitor via Contact us")
}

func TestAnOfferTakenBackBeforeAMergeReopensOnTheSurvivor(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	from, into := f.contact(t, "Vera Visitor", "vera@visitor.example", nil), f.contact(t, "Vera V", "vera.v@visitor.example", nil)
	f.post(t, "vera@visitor.example", "Please call me")
	f.handOn(t, f.mia, from, f.tID, http.StatusOK)
	f.deliver(t, "contact.updated", from)
	if status := f.admin.Call(t, "POST", "/v1/contacts/"+from+"/merge", integration.AnyMap{"target_id": into}, nil, nil); status != http.StatusOK {
		t.Fatalf("merge: %d", status)
	}
	f.deliver(t, "contact.merged", from)
	var elsewhere int
	if err := f.admin.Owner.QueryRow(t.Context(), `SELECT count(*) FROM notice WHERE kind = 'website_lead' AND retracted_at IS NULL AND target_id <> $1`, into).Scan(&elsewhere); err != nil {
		t.Fatal(err)
	}
	if elsewhere != 0 {
		t.Fatalf("%d offers open the contact that was merged away", elsewhere)
	}
	f.wantLines(t, "Mia unread: New lead: Vera Visitor via Contact us", "Tom unread: New lead: Vera Visitor via Contact us")
}

// Mia gave Tom Paul's contact. Vera's newer post came along with a merge, before
// the hand-over was told.
func TestAPostThatAMergeBroughtAlongWasNotHandedOver(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	paul, vera := f.contact(t, "Paul Private", "paul@visitor.example", nil), f.contact(t, "Vera Visitor", "vera@visitor.example", nil)
	f.postAs(t, "Paul Private", "paul@visitor.example", "Hello")
	f.post(t, "vera@visitor.example", "Please call me")
	f.handOn(t, f.mia, paul, f.tID, http.StatusOK)
	if status := f.admin.Call(t, "POST", "/v1/contacts/"+vera+"/merge", integration.AnyMap{"target_id": paul}, nil, nil); status != http.StatusOK {
		t.Fatalf("merge: %d", status)
	}
	f.deliver(t, "contact.updated", paul)
	f.wantLines(t,
		"Mia read: Tom has this lead now: Paul Private", "Mia read: Tom has this lead now: Vera Visitor",
		"Tom unread: New lead: Paul Private via Contact us", "Tom unread: New lead: Vera Visitor via Contact us")
}

// The notices follow the newest post, so Home and the Worklist do too.
func TestALeadIsHandedOutByTheFormOfItsNewestPost(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	f.post(t, "vera@visitor.example", "Please call me")
	lead, _, _ := f.lead(t, "vera@visitor.example")
	f.wantListed(t, "the team's post", lead, map[*apptest.AppEnv]bool{f.mia: true})
	f.form = createForm(t, f.admin, integration.AnyMap{"name": "Newsletter", "sender": "browser", "allowed_origins": []string{siteOrigin}})
	f.post(t, "vera@visitor.example", "And the newsletter")
	f.wantListed(t, "another form's newer post", lead, map[*apptest.AppEnv]bool{f.mia: false})
}

// handOn patches a contact's owner alone, at the version it has now.
func (f claimFixture) handOn(t *testing.T, seat *apptest.AppEnv, contact string, owner string, want int) {
	t.Helper()
	var version int64
	if err := f.admin.Owner.QueryRow(t.Context(), `SELECT version FROM contact WHERE id = $1`, contact).Scan(&version); err != nil {
		t.Fatal(err)
	}
	f.handOnAt(t, seat, contact, version, owner, want)
}

func (f claimFixture) handOnAt(t *testing.T, seat *apptest.AppEnv, contact string, version int64, owner string, want int) {
	t.Helper()
	if status := seat.Call(t, "PATCH", "/v1/contacts/"+contact, ownerPatch(owner), map[string]string{"If-Match": strconv.FormatInt(version, 10)}, nil); status != want {
		t.Fatalf("hand the contact to %q: %d, want %d", owner, status, want)
	}
}

func (f claimFixture) contactOwner(t *testing.T, contact string) *string {
	t.Helper()
	var owner *string
	if err := f.admin.Owner.QueryRow(t.Context(), `SELECT owner_id::text FROM contact WHERE id = $1`, contact).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	return owner
}

func TestARefusedHandOverLeavesTheContactWithTheTeam(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	contact := f.contact(t, "Vera Visitor", "vera@visitor.example", nil)
	f.post(t, "vera@visitor.example", "Please call me")
	_, reader := f.joinAs(t, "rob@claims.example", "Rob", "read_only")

	f.handOn(t, f.mia, contact, reader, http.StatusUnprocessableEntity)
	f.handOnAt(t, f.mia, contact, 1<<20, f.tID, http.StatusConflict)
	if owner := f.contactOwner(t, contact); owner != nil {
		t.Fatalf("a refused hand-over left the contact with %s", *owner)
	}
	f.handOn(t, f.mia, contact, f.tID, http.StatusOK)
	f.handOn(t, f.mia, contact, f.miaID, http.StatusForbidden)
	if owner := f.contactOwner(t, contact); owner == nil || *owner != f.tID {
		t.Fatalf("owner = %v, want the first hand-over to stand", owner)
	}
}

func TestAnUnownedContactTakesNothingButAnOwnerFromTheTeam(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	contact := f.contact(t, "Vera Visitor", "vera@visitor.example", nil)
	if status := f.mia.Call(t, "PATCH", "/v1/contacts/"+contact, integration.AnyMap{"owner_id": f.tID, "title": "CEO"}, nil, nil); status != http.StatusForbidden {
		t.Fatalf("an owner with another field: %d, want 403", status)
	}
}

func TestARecordNobodyOwnsGoesOnlyToWhoMayWorkIt(t *testing.T) {
	t.Parallel()
	for _, object := range []string{"lead", "contact"} {
		t.Run(object, func(t *testing.T) {
			t.Parallel()
			f := setupClaimTeam(t)
			_, blind := f.rita(t)
			f.ownScope(t, blind)
			if _, err := f.admin.Owner.Exec(t.Context(), `UPDATE role SET permissions = jsonb_set(permissions, ARRAY['objects', $1, 'read'], 'false')
				WHERE id = (SELECT role_id FROM role_assignment WHERE user_id = $2)`, object, blind); err != nil {
				t.Fatal(err)
			}
			if object == "contact" {
				contact := f.contact(t, "Vera Visitor", "vera@visitor.example", nil)
				f.handOn(t, f.mia, contact, blind, http.StatusUnprocessableEntity)
				return
			}
			f.post(t, "vera@visitor.example", "Please call me")
			lead, version, _ := f.lead(t, "vera@visitor.example")
			if status := assign(t, f.mia, lead, version, blind); status != http.StatusUnprocessableEntity {
				t.Fatalf("assign to a colleague who cannot see leads: %d, want 422", status)
			}
		})
	}
}
