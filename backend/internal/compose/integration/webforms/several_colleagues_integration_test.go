// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package webforms

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/compose/webformlead"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	webformsapi "github.com/margince/margince/backend/internal/contracts/webforms"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// setupColleagues is setupClaimTeam with Mia and Tom named on the form itself.
// Neither is on a team.
func setupColleagues(t *testing.T) claimFixture {
	t.Helper()
	f := setupClaimTeam(t)
	for _, member := range []string{f.miaID, f.tID} {
		if status := f.admin.Call(t, "DELETE", "/v1/teams/"+f.team+"/members/"+member, nil, nil, nil); status >= http.StatusBadRequest {
			t.Fatalf("leave the team: %d", status)
		}
	}
	f.change(t, integration.AnyMap{"claim_team_id": nil, "claimant_ids": []string{f.miaID, f.tID}}, http.StatusOK)
	return f
}

// change patches the form and keeps its new version. It answers what was saved
// or the refusal.
func (f *claimFixture) change(t *testing.T, patch integration.AnyMap, want int) (webformsapi.WebForm, refusedField) {
	t.Helper()
	path, headers := "/v1/web-forms/"+f.form.ID, map[string]string{"If-Match": strconv.FormatInt(f.form.Version, 10)}
	var saved webformsapi.WebForm
	var refused struct {
		Details struct {
			Errors []struct {
				Field, Code string
				Params      struct{ Name string }
			}
		}
	}
	if want != http.StatusOK {
		if status := f.admin.Call(t, "PATCH", path, patch, headers, &refused); status != want {
			t.Fatalf("change the form by %v: %d, want %d", patch, status, want)
		}
		if len(refused.Details.Errors) != 1 {
			t.Fatalf("change the form by %v: refused on %+v, want one field", patch, refused.Details.Errors)
		}
		fault := refused.Details.Errors[0]
		return saved, refusedField{fault.Field, fault.Code, fault.Params.Name}
	}
	if status := f.admin.Call(t, "PATCH", path, patch, headers, &saved); status != http.StatusOK {
		t.Fatalf("change the form by %v: %d", patch, status)
	}
	f.form.Version = saved.Version
	return saved, refusedField{}
}

type refusedField struct{ field, code, name string }

func (f claimFixture) read(t *testing.T) webformsapi.WebForm {
	t.Helper()
	var form webformsapi.WebForm
	if status := f.admin.Call(t, "GET", "/v1/web-forms/"+f.form.ID, nil, nil, &form); status != http.StatusOK {
		t.Fatalf("read the form: %d", status)
	}
	return form
}

func (f claimFixture) role(t *testing.T, user, role string) {
	t.Helper()
	if status := f.admin.Call(t, "PATCH", "/v1/users/"+user+"/role", integration.AnyMap{"role": role}, nil, nil); status >= http.StatusBadRequest {
		t.Fatalf("make the colleague %s: %d", role, status)
	}
}

func (f claimFixture) deactivate(t *testing.T, user string) {
	t.Helper()
	if _, err := f.admin.Owner.Exec(t.Context(), `UPDATE app_user SET status = 'deactivated' WHERE id = $1`, user); err != nil {
		t.Fatal(err)
	}
}

// invite adds Nora, who has not signed in yet.
func (f claimFixture) invite(t *testing.T, role string) string {
	t.Helper()
	var invited identityapi.User
	if status := f.admin.Call(t, "POST", "/v1/users", integration.AnyMap{"email": "new@claims.example", "display_name": "Nora", "role": role}, nil, &invited); status != http.StatusCreated {
		t.Fatalf("invite Nora: %d", status)
	}
	return invited.Id.String()
}

func named(list *[]openapi_types.UUID) []string {
	if list == nil {
		return nil
	}
	out := make([]string, 0, len(*list))
	for _, id := range *list {
		out = append(out, id.String())
	}
	return out
}

func TestEveryColleagueNamedOnAFormHandsOutItsLeads(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	rita, ritaID := f.rita(t)
	enableWebsiteLeadRouting(t, f.admin, apptest.SessionUserID(t, f.admin))
	f.post(t, "vera@visitor.example", "Please call me")

	lead, version, owner := f.lead(t, "vera@visitor.example")
	f.deliver(t, "lead.created", lead)
	if _, _, routed := f.lead(t, "vera@visitor.example"); owner != nil || routed != nil {
		t.Fatalf("the lead arrived owned by %v and was routed to %v, want nobody", owner, routed)
	}
	f.wantLines(t, "Mia unread: New lead: Vera Visitor via Contact us", "Tom unread: New lead: Vera Visitor via Contact us")
	f.wantListed(t, "while nobody has it", lead, map[*apptest.AppEnv]bool{f.mia: true, f.tom: true, rita: false})

	if status := assign(t, f.mia, lead, version, ritaID); status != http.StatusOK {
		t.Fatalf("assign to a colleague: %d", status)
	}
	if status := claim(t, f.tom, lead, version); status != http.StatusForbidden && status != http.StatusConflict {
		t.Fatalf("a claim after the hand-over: %d, want a refusal", status)
	}
	f.wantListed(t, "once Rita has it", lead, map[*apptest.AppEnv]bool{f.mia: false, f.tom: false, rita: true})
}

func TestAFormKeepsItsColleaguesInTheOrderNamed(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	saved, _ := f.change(t, integration.AnyMap{"claimant_ids": []string{f.tID, f.miaID, f.tID}}, http.StatusOK)
	if got := named(saved.ClaimantIds); !slices.Equal(got, []string{f.tID, f.miaID}) {
		t.Fatalf("saved %v, want Tom before Mia and each once", got)
	}
	var made webformsapi.WebFormCreated
	if status := f.admin.Call(t, "POST", "/v1/web-forms", integration.AnyMap{"name": "Demo", "sender": "browser", "allowed_origins": []string{siteOrigin}, "claimant_ids": []string{f.miaID, f.tID}}, nil, &made); status != http.StatusCreated {
		t.Fatalf("create a form for two colleagues: %d", status)
	}
	if got := named(made.ClaimantIds); !slices.Equal(got, []string{f.miaID, f.tID}) {
		t.Fatalf("created for %v, want Mia and Tom", got)
	}
}

func TestAFormNamesOneKindOfDestination(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	for name, patch := range map[string]integration.AnyMap{
		"an owner beside colleagues": {"owner_id": f.miaID},
		"a team beside colleagues":   {"claim_team_id": f.team},
		"one colleague alone":        {"claimant_ids": []string{f.miaID, f.miaID}},
	} {
		if _, refused := f.change(t, patch, http.StatusUnprocessableEntity); refused.field != "claimant_ids" && refused.field != "claim_team_id" {
			t.Errorf("%s: refused on %q", name, refused.field)
		}
	}
	saved, _ := f.change(t, integration.AnyMap{"claimant_ids": []string{}, "owner_id": f.miaID}, http.StatusOK)
	if len(named(saved.ClaimantIds)) != 0 || saved.OwnerId == nil {
		t.Fatalf("moved from colleagues to an owner: %+v", saved)
	}
}

func TestSavingRefusesAColleagueWhoMayNotEditLeads(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	_, reader := f.joinAs(t, "rita@claims.example", "Rita", "read_only")
	want := refusedField{field: "claimant_ids", code: "colleague_may_not_edit_leads", name: "Rita"}
	if _, refused := f.change(t, integration.AnyMap{"claimant_ids": []string{f.miaID, f.tID, reader}}, http.StatusUnprocessableEntity); refused != want {
		t.Fatalf("refused as %+v, want %+v", refused, want)
	}
	want.field = "owner_id"
	if _, refused := f.change(t, integration.AnyMap{"claimant_ids": []string{}, "owner_id": reader}, http.StatusUnprocessableEntity); refused != want {
		t.Fatalf("refused as %+v, want %+v", refused, want)
	}
}

func TestSavingRefusesAnInvitedColleagueAmongSeveral(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	want := refusedField{field: "claimant_ids", code: "colleague_not_active", name: "Nora"}
	if _, refused := f.change(t, integration.AnyMap{"claimant_ids": []string{f.miaID, f.invite(t, "rep")}}, http.StatusUnprocessableEntity); refused != want {
		t.Fatalf("refused as %+v, want %+v", refused, want)
	}
}

func TestSavingRefusesAnInvitedOwnerWhoMayNotEditLeads(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	want := refusedField{field: "owner_id", code: "colleague_may_not_edit_leads", name: "Nora"}
	if _, refused := f.change(t, integration.AnyMap{"claimant_ids": []string{}, "owner_id": f.invite(t, "read_only")}, http.StatusUnprocessableEntity); refused != want {
		t.Fatalf("refused as %+v, want %+v", refused, want)
	}
}

func TestAPausedFormCannotResumeWithARetiredColleague(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	f.change(t, integration.AnyMap{"state": "paused"}, http.StatusOK)
	if _, err := f.admin.Owner.Exec(t.Context(), `UPDATE app_user SET status = 'deactivated', removed_at = now() WHERE id = $1`, f.tID); err != nil {
		t.Fatal(err)
	}
	headers := map[string]string{"If-Match": strconv.FormatInt(f.form.Version, 10)}
	if status := f.admin.Call(t, "PATCH", "/v1/web-forms/"+f.form.ID, integration.AnyMap{"state": "active"}, headers, nil); status != http.StatusConflict {
		t.Fatalf("resume with a retired colleague: %d, want a conflict", status)
	}
	f.change(t, integration.AnyMap{"state": "active", "claimant_ids": []string{}, "owner_id": f.miaID}, http.StatusOK)
}

func TestAColleagueWhoLeftIsSkippedAndBlocksNoOtherChange(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	f.deactivate(t, f.tID)
	if got := named(f.read(t).IdleOwnerIds); !slices.Equal(got, []string{f.tID}) {
		t.Fatalf("idle colleagues %v, want Tom", got)
	}
	saved, _ := f.change(t, integration.AnyMap{"name": "Contact", "claimant_ids": []string{f.miaID, f.tID}}, http.StatusOK)
	if got := named(saved.IdleOwnerIds); !slices.Equal(got, []string{f.tID}) {
		t.Fatalf("the change answered idle colleagues %v, want Tom", got)
	}
	f.post(t, "vera@visitor.example", "Hello")
	if _, _, owner := f.lead(t, "vera@visitor.example"); owner != nil {
		t.Fatalf("the lead went to %s, want it to wait for Mia", *owner)
	}
	if told := f.told(t); !slices.Equal(told, []string{"Mia"}) {
		t.Fatalf("told %v, want only Mia", told)
	}
}

func TestAFormWithNobodyLeftHandsItsLeadsToRouting(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	enableWebsiteLeadRouting(t, f.admin, apptest.SessionUserID(t, f.admin))
	f.deactivate(t, f.tID)
	f.role(t, f.miaID, "read_only")
	f.post(t, "vera@visitor.example", "Hello")
	lead, _, _ := f.lead(t, "vera@visitor.example")
	f.deliver(t, "lead.created", lead)
	if _, _, owner := f.lead(t, "vera@visitor.example"); owner == nil {
		t.Fatal("routing left the lead with nobody")
	}
}

func TestAnOwnerWhoMayNoLongerEditLeadsGetsNone(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	f.change(t, integration.AnyMap{"claimant_ids": []string{}, "owner_id": f.miaID}, http.StatusOK)
	f.post(t, "first@visitor.example", "Hello")
	if _, _, owner := f.lead(t, "first@visitor.example"); owner == nil || *owner != f.miaID {
		t.Fatalf("the lead went to %v, want Mia right away", owner)
	}
	f.role(t, f.miaID, "read_only")
	f.post(t, "second@visitor.example", "Hello")
	if _, _, owner := f.lead(t, "second@visitor.example"); owner != nil {
		t.Fatalf("the lead went to %s, who may not edit it", *owner)
	}
	if got := named(f.read(t).IdleOwnerIds); !slices.Equal(got, []string{f.miaID}) {
		t.Fatalf("idle colleagues %v, want Mia", got)
	}
}

func TestALeadThatArrivesWhileItsOwnersRoleChangesGoesToNobody(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	f.change(t, integration.AnyMap{"claimant_ids": []string{}, "owner_id": f.miaID}, http.StatusOK)
	change, err := f.admin.Owner.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = change.Rollback(context.WithoutCancel(t.Context())) }() //craft:ignore swallowed-errors the rollback after the commit has nothing left to undo
	if _, err := change.Exec(t.Context(), `SELECT pg_advisory_xact_lock(hashtext('margince:authz')::bigint)`); err != nil {
		t.Fatal(err)
	}
	if _, err := change.Exec(t.Context(), `UPDATE role_assignment SET role_id = (SELECT id FROM role WHERE key = 'read_only') WHERE user_id = $1`, f.miaID); err != nil {
		t.Fatal(err)
	}
	posted := make(chan postResult, 1)
	go func() {
		answer, err := sendBrowserForm(f.admin, f.form.FormKey, url.Values{"email": {"vera@visitor.example"}, "full_name": {"Vera Visitor"}, "message": {"Hello"}, "_mrg_id": {ids.NewV7().String()}}, siteOrigin)
		posted <- postResult{answer: answer, err: err}
	}()
	f.waitForRoles(t, posted)
	if err := change.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if post := <-posted; post.err != nil || post.answer.Status != http.StatusAccepted {
		t.Fatalf("post: %d %v", post.answer.Status, post.err)
	}
	if _, _, owner := f.lead(t, "vera@visitor.example"); owner != nil {
		t.Fatalf("the lead went to %s, whose role had just lost it", *owner)
	}
}

// waitForRoles returns once the post waits for the change of a role to end.
func (f claimFixture) waitForRoles(t *testing.T, posted <-chan postResult) {
	t.Helper()
	for {
		select {
		case post := <-posted:
			t.Fatalf("the post was answered while a role was changing: %d %v", post.answer.Status, post.err)
		case <-t.Context().Done():
			t.Fatal("the post never waited for the role")
		default:
		}
		var waiting bool
		if err := f.admin.Owner.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory' AND NOT granted
			AND database = (SELECT oid FROM pg_database WHERE datname = current_database()))`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
	}
}

func TestLeadsThatWaitStayWithTheOneColleagueAFormIsLeftTo(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	f.post(t, "vera@visitor.example", "Hello")
	lead, version, _ := f.lead(t, "vera@visitor.example")
	f.change(t, integration.AnyMap{"claimant_ids": []string{}, "owner_id": f.tID}, http.StatusOK)

	f.wantListed(t, "while it waits", lead, map[*apptest.AppEnv]bool{f.mia: false, f.tom: true})
	if status := claim(t, f.tom, lead, version); status != http.StatusOK {
		t.Fatalf("keep the lead that waited: %d", status)
	}
}

// The routing event can still be on its way when the form changes.
func TestALeadStillWaitsWhenItsFormWentToOneColleagueBeforeRouting(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	enableWebsiteLeadRouting(t, f.admin, apptest.SessionUserID(t, f.admin))
	f.post(t, "vera@visitor.example", "Hello")
	lead, _, _ := f.lead(t, "vera@visitor.example")
	f.change(t, integration.AnyMap{"claimant_ids": []string{}, "owner_id": f.tID}, http.StatusOK)
	f.deliver(t, "lead.created", lead)
	if _, _, owner := f.lead(t, "vera@visitor.example"); owner != nil {
		t.Fatalf("routing gave the lead to %s, want it to wait for Tom", *owner)
	}
	f.wantListed(t, "after routing", lead, map[*apptest.AppEnv]bool{f.mia: false, f.tom: true})
}

func TestAQueuedMailStaysBackFromAColleagueTheFormDropped(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	_, ritaID := f.rita(t)
	f.post(t, "vera@visitor.example", "Hello")
	lead, _, _ := f.lead(t, "vera@visitor.example")
	standsAs := func(ctx context.Context, recipient string) bool {
		attempt := notices.EmailAttempt{WebsiteClaim: true, Recipient: ids.From[ids.UserKind](mustParseForm(t, recipient)), Notice: notices.Notice{
			Kind: notices.KindWebsiteLead, Target: notices.Target{Type: "lead", ID: mustParseForm(t, lead)},
		}}
		stands, err := webformlead.NoticeStands(ctx, f.admin.DB(), attempt)
		if err != nil {
			t.Fatal(err)
		}
		return stands
	}
	stands := func(recipient string) bool {
		return standsAs(principal.SystemActing(t.Context(), "system:test-mail"), recipient)
	}
	if !stands(f.miaID) || !stands(f.tID) {
		t.Fatal("a mail to a colleague on the form stays back")
	}
	for update, want := range map[bool]bool{true: true, false: false} {
		mia := principal.Principal{Type: principal.PrincipalHuman, ID: "human:" + f.miaID, UserID: mustParseForm(t, f.miaID), SeatType: principal.SeatFull, Permissions: principal.Permissions{
			RowScope: principal.RowScopeAll, Objects: map[string]principal.ObjectGrant{"lead": {Read: true, Update: update}, "activity": {Read: true}},
		}}
		if got := standsAs(principal.WithActor(t.Context(), mia), f.miaID); got != want {
			t.Fatalf("Mia may edit leads: %v, and the mail leaves: %v", update, got)
		}
	}
	f.change(t, integration.AnyMap{"claimant_ids": []string{f.tID, ritaID}}, http.StatusOK)
	if stands(f.miaID) || !stands(f.tID) {
		t.Fatalf("mail to Mia leaves: %v, to Tom: %v, want only Tom's", stands(f.miaID), stands(f.tID))
	}
}

func TestAColleagueWhoMayNoLongerReadPostsIsOfferedNoLead(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	f.post(t, "vera@visitor.example", "Hello")
	lead, _, _ := f.lead(t, "vera@visitor.example")
	var role struct{ Key string }
	if status := f.admin.Call(t, "POST", "/v1/roles", integration.AnyMap{"copy_from": "rep", "name": "No posts"}, nil, &role); status != http.StatusCreated {
		t.Fatalf("copy the role: %d", status)
	}
	grant := integration.AnyMap{"create": false, "read": false, "update": false, "delete": false}
	if status := f.admin.Call(t, "PATCH", "/v1/roles/"+role.Key+"/objects/activity", grant, nil, nil); status != http.StatusOK {
		t.Fatalf("take the posts away: %d", status)
	}
	f.role(t, f.tID, role.Key)
	f.wantListed(t, "once Tom may not read posts", lead, map[*apptest.AppEnv]bool{f.mia: true, f.tom: false})
}

func TestALeadASingleOwnerGaveBackIsNotOfferedToThemAgain(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	f.change(t, integration.AnyMap{"claimant_ids": []string{}, "owner_id": f.tID}, http.StatusOK)
	f.post(t, "vera@visitor.example", "Hello")
	lead, version, owner := f.lead(t, "vera@visitor.example")
	if owner == nil || *owner != f.tID {
		t.Fatalf("the lead went to %v, want Tom", owner)
	}
	headers := map[string]string{"If-Match": strconv.FormatInt(version, 10)}
	if status := f.admin.Call(t, "PATCH", "/v1/leads/"+lead, integration.AnyMap{"owner_id": nil}, headers, nil); status != http.StatusOK {
		t.Fatalf("give the lead back: %d", status)
	}
	f.wantListed(t, "once given back", lead, map[*apptest.AppEnv]bool{f.mia: false, f.tom: false})
}

func TestAColleagueGivenAWaitingLeadIsToldAfterTheFormWentToOne(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	rita, ritaID := f.rita(t)
	f.post(t, "vera@visitor.example", "Hello")
	f.change(t, integration.AnyMap{"claimant_ids": []string{}, "owner_id": f.tID, "notify_owner": false}, http.StatusOK)
	f.handle(t, f.give(t, f.tom, ritaID))
	if subject := one(t, rita).Subject; !strings.Contains(subject, "Vera Visitor") {
		t.Fatalf("Rita reads %q, want Vera's lead", subject)
	}
}

func TestTheReminderGoesToEveryColleagueNamedAndOnceToABackupAmongThem(t *testing.T) {
	t.Parallel()
	f := setupReminder(t)
	f.change(t, integration.AnyMap{"claim_team_id": nil, "claimant_ids": []string{f.miaID, f.tID}}, http.StatusOK)
	arrived := fridayAfternoon(t)
	f.arrivedAt(t, "vera@visitor.example", arrived)
	if late := f.scan(t, time.Date(2026, 1, 12, 12, 31, 0, 0, arrived.Location())); late != 1 {
		t.Fatalf("%d leads late, want one", late)
	}
	const line = " unread: Vera Visitor is waiting for a first reply | The first reply was due on 2026-01-12. Nobody has this lead yet."
	f.wantReminders(t, "Mia"+line, "Tom"+line)
	f.wantMailTo(t, f.miaID, "Mia is on the form", true)
	f.change(t, integration.AnyMap{"claimant_ids": []string{f.tID, f.ritaID}}, http.StatusOK)
	f.wantMailTo(t, f.miaID, "the form dropped Mia", false)
	f.wantMailTo(t, f.tID, "Tom is still on it", true)
	f.change(t, integration.AnyMap{"claimant_ids": []string{f.miaID, f.ritaID}}, http.StatusOK)
	f.wantMailTo(t, f.tID, "the form dropped Tom, who is still the backup", true)
}

func TestTheReminderStillReachesTheOneColleagueAFormIsLeftTo(t *testing.T) {
	t.Parallel()
	f := setupReminder(t)
	arrived := fridayAfternoon(t)
	f.arrivedAt(t, "vera@visitor.example", arrived)
	f.change(t, integration.AnyMap{"claim_team_id": nil, "owner_id": f.miaID}, http.StatusOK)
	if late := f.scan(t, time.Date(2026, 1, 12, 12, 31, 0, 0, arrived.Location())); late != 1 {
		t.Fatalf("%d leads late, want one", late)
	}
	const line = " unread: Vera Visitor is waiting for a first reply | The first reply was due on 2026-01-12. Nobody has this lead yet"
	f.wantReminders(t, "Mia"+line+".", "Tom"+line+", and you are the backup.")
}

func TestAnInvitedOwnerIsNotReadAsUnableToTakeLeads(t *testing.T) {
	t.Parallel()
	f := setupColleagues(t)
	nora := f.invite(t, "rep")
	f.change(t, integration.AnyMap{"claimant_ids": []string{}, "owner_id": nora}, http.StatusOK)
	if got := named(f.read(t).IdleOwnerIds); len(got) != 0 {
		t.Fatalf("idle colleagues %v, want none", got)
	}
	f.post(t, "vera@visitor.example", "Hello")
	if _, _, owner := f.lead(t, "vera@visitor.example"); owner == nil || *owner != nora {
		t.Fatalf("the lead went to %v, want Nora", owner)
	}
}
