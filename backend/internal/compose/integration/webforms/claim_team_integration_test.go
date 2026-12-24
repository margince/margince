// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package webforms

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	webformsapi "github.com/margince/margince/backend/internal/contracts/webforms"
	"github.com/margince/margince/backend/internal/modules/notices"
	kevents "github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const claimantPassword = "Claims-first-2026!"

// claimFixture is a form whose leads a team of two reps claims. The admin who
// set it up is on no team.
type claimFixture struct {
	admin      *apptest.AppEnv
	team       string
	form       createdForm
	mia, tom   *apptest.AppEnv
	miaID, tID string
}

func setupClaimTeam(t *testing.T) claimFixture {
	t.Helper()
	e := setupFormsApp(t)
	e.DescribeCompany(t)
	f := claimFixture{admin: e}
	var team identityapi.Team
	if status := e.Call(t, "POST", "/v1/teams", integration.AnyMap{"name": "Sales"}, nil, &team); status != http.StatusCreated {
		t.Fatalf("create team: %d", status)
	}
	f.team = team.Id.String()
	f.mia, f.miaID = f.join(t, "mia@claims.example", "Mia")
	f.tom, f.tID = f.join(t, "tom@claims.example", "Tom")
	f.form = createForm(t, e, integration.AnyMap{"name": "Contact us", "sender": "browser", "allowed_origins": []string{siteOrigin}, "claim_team_id": f.team})
	return f
}

// join adds a rep to the claiming team, signed in.
func (f claimFixture) join(t *testing.T, email, name string) (*apptest.AppEnv, string) {
	t.Helper()
	return f.joinAs(t, email, name, "rep")
}

func (f claimFixture) joinAs(t *testing.T, email, name, role string) (*apptest.AppEnv, string) {
	t.Helper()
	var user identityapi.User
	if status := f.admin.Call(t, "POST", "/v1/users", integration.AnyMap{"email": email, "display_name": name, "role": role}, nil, &user); status != http.StatusCreated {
		t.Fatalf("invite %s: %d", name, status)
	}
	apptest.SetPasswordByLink(t, f.admin, user.Id.String(), claimantPassword)
	if status := f.admin.Call(t, "PUT", "/v1/teams/"+f.team+"/members/"+user.Id.String(), nil, nil, nil); status >= http.StatusBadRequest {
		t.Fatalf("add %s to the team: %d", name, status)
	}
	return f.admin.AsSecondSeat(t, email, claimantPassword), user.Id.String()
}

func (f claimFixture) post(t *testing.T, email, message string) {
	t.Helper()
	f.postAs(t, "Vera Visitor", email, message)
}

func (f claimFixture) postAs(t *testing.T, name, email, message string) {
	t.Helper()
	answer := browserPost(t, f.admin, f.form.FormKey, url.Values{"email": {email}, "full_name": {name}, "message": {message}, "_mrg_id": {ids.NewV7().String()}}, siteOrigin)
	if answer.Status != http.StatusAccepted {
		t.Fatalf("post: %d %s", answer.Status, answer.Body)
	}
}

func (f claimFixture) lead(t *testing.T, email string) (id string, version int64, owner *string) {
	t.Helper()
	if err := f.admin.Owner.QueryRow(t.Context(), `SELECT id::text, version, owner_id::text FROM lead WHERE email = $1`, email).Scan(&id, &version, &owner); err != nil {
		t.Fatal(err)
	}
	return id, version, owner
}

func claim(t *testing.T, seat *apptest.AppEnv, lead string, version int64) int {
	t.Helper()
	return seat.Call(t, "POST", "/v1/records/lead/"+lead+"/claim", nil, map[string]string{"If-Match": strconv.FormatInt(version, 10)}, nil)
}

// told lists who still has a website lead notice standing, in name order.
func (f claimFixture) told(t *testing.T) []string {
	t.Helper()
	rows, err := f.admin.Owner.Query(t.Context(), `SELECT u.display_name FROM notice n JOIN app_user u ON u.id = n.recipient_user_id
		WHERE n.kind = 'website_lead' AND n.retracted_at IS NULL ORDER BY u.display_name, n.id`)
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return names
}

// nameTeam sets who claims the form's leads and answers the form's new version.
func (f claimFixture) nameTeam(t *testing.T, team *string) int64 {
	t.Helper()
	var saved webformsapi.WebForm
	headers := map[string]string{"If-Match": strconv.FormatInt(f.form.Version, 10)}
	if status := f.admin.Call(t, "PATCH", "/v1/web-forms/"+f.form.ID, integration.AnyMap{"claim_team_id": team}, headers, &saved); status != http.StatusOK {
		t.Fatalf("name the claiming team: %d", status)
	}
	return int64(saved.Version)
}

// deliver hands the engine the newest event of a kind about one record.
func (f claimFixture) deliver(t *testing.T, kind, record string) {
	t.Helper()
	f.handle(t, f.event(t, kind, record))
}

// event is the newest event of one kind about a record.
func (f claimFixture) event(t *testing.T, kind, record string) kevents.Envelope {
	t.Helper()
	var raw json.RawMessage
	if err := f.admin.Owner.QueryRow(t.Context(), `SELECT envelope FROM event_outbox WHERE envelope->>'type' = $1 AND envelope->'entity'->>'id' = $2 ORDER BY id DESC LIMIT 1`, kind, record).Scan(&raw); err != nil {
		t.Fatalf("reading %s: %v", kind, err)
	}
	var event kevents.Envelope
	if err := json.Unmarshal(raw, &event); err != nil {
		t.Fatal(err)
	}
	return event
}

func (f claimFixture) handle(t *testing.T, event kevents.Envelope) {
	t.Helper()
	if err := compose.NewWorkflowEngine(f.admin.DB()).HandleEvent(t.Context(), event); err != nil {
		t.Fatal(err)
	}
}

func TestATeamFormTellsEveryMemberAndTheFirstClaimWins(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	f.post(t, "vera@visitor.example", "Please call me")

	lead, version, owner := f.lead(t, "vera@visitor.example")
	if owner != nil {
		t.Fatalf("the lead arrived owned by %s", *owner)
	}
	if told := f.told(t); !slices.Equal(told, []string{"Mia", "Tom"}) {
		t.Fatalf("told %v, want both team members and nobody else", told)
	}

	if status := claim(t, f.tom, lead, version); status != http.StatusOK {
		t.Fatalf("first claim: %d", status)
	}
	if status := claim(t, f.mia, lead, version); status != http.StatusForbidden && status != http.StatusConflict {
		t.Fatalf("second claim: %d, want a refusal", status)
	}
	if _, _, owner := f.lead(t, "vera@visitor.example"); owner == nil || *owner != f.tID {
		t.Fatalf("owner after both claims = %v, want Tom", owner)
	}

	f.deliver(t, "lead.updated", lead)
	f.wantLines(t, "Mia read: Tom has this lead now: Vera Visitor", "Tom read: New lead: Vera Visitor via Contact us")
}

func TestAReturningVisitorReachesWhoeverClaimedTheLead(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	f.post(t, "again@visitor.example", "First question")
	lead, version, _ := f.lead(t, "again@visitor.example")
	if status := claim(t, f.mia, lead, version); status != http.StatusOK {
		t.Fatalf("claim: %d", status)
	}
	f.deliver(t, "lead.updated", lead)

	f.post(t, "again@visitor.example", "Second question")
	want := []string{"Mia read: New lead: Vera Visitor via Contact us", "Mia unread: New lead: Vera Visitor via Contact us", "Tom read: Mia has this lead now: Vera Visitor"}
	f.wantLines(t, want...)
	f.deliver(t, "lead.updated", lead)
	f.wantLines(t, want...)
}

func TestLeadRoutingLeavesATeamsLeadForTheTeam(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	enableWebsiteLeadRouting(t, f.admin, apptest.SessionUserID(t, f.admin))
	f.post(t, "routed@visitor.example", "Hello")
	lead, _, _ := f.lead(t, "routed@visitor.example")
	f.deliver(t, "lead.created", lead)
	if _, _, owner := f.lead(t, "routed@visitor.example"); owner != nil {
		t.Fatalf("routing gave the team's lead to %s", *owner)
	}
}

// A form can get its team between a post and the routing run. Then nobody was
// told as the post landed.
func TestATeamNamedAfterThePostIsStillToldOfTheLead(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	enableWebsiteLeadRouting(t, f.admin, apptest.SessionUserID(t, f.admin))
	f.form.Version = f.nameTeam(t, nil)
	f.post(t, "early@visitor.example", "Hello")
	if told := f.told(t); len(told) != 0 {
		t.Fatalf("a form with no team told %v", told)
	}
	f.nameTeam(t, &f.team)
	lead, _, _ := f.lead(t, "early@visitor.example")
	f.deliver(t, "lead.created", lead)
	if told := f.told(t); !slices.Equal(told, []string{"Mia", "Tom"}) {
		t.Fatalf("told %v, want the whole team", told)
	}
}

func TestADisqualifiedLeadIsNoLongerOfferedToTheTeam(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	f.post(t, "junk@visitor.example", "Buy followers")
	lead, _, _ := f.lead(t, "junk@visitor.example")
	if status := f.admin.Call(t, "DELETE", "/v1/leads/"+lead, nil, nil, nil); status != http.StatusOK {
		t.Fatalf("disqualify: %d", status)
	}
	f.deliver(t, "lead.disqualified", lead)
	if told := f.told(t); len(told) != 0 {
		t.Fatalf("a closed lead is still offered to %v", told)
	}
}

func TestATeamNoticeFollowsEachMembersDeliveryChoice(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	seat := inquirySeatContext(t, f.admin, ids.MustParse(f.miaID))
	if _, err := notices.NewStore(f.admin.DB()).SaveNotificationPreference(seat, notices.ClassWebsiteLead, notices.DeliveryInApp); err != nil {
		t.Fatal(err)
	}
	f.post(t, "mail@visitor.example", "Hello")
	var mailed int
	if err := f.admin.Owner.QueryRow(t.Context(), `SELECT count(*) FROM river_job WHERE kind = 'notification_email'`).Scan(&mailed); err != nil {
		t.Fatal(err)
	}
	if told := f.told(t); len(told) != 2 || mailed != 1 {
		t.Fatalf("told %v with %d mails, want both told, and Tom mailed because Mia keeps hers in the app", told, mailed)
	}
}

func TestAFormNamesAnOwnerOrATeamThatCanAnswer(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	var created webformsapi.WebFormCreated
	if status := f.admin.Call(t, "POST", "/v1/web-forms", integration.AnyMap{"name": "Second form", "sender": "browser", "allowed_origins": []string{siteOrigin}, "claim_team_id": f.team}, nil, &created); status != http.StatusCreated || created.ClaimTeamId == nil {
		t.Fatalf("create a team form: %d with team %v", status, created.ClaimTeamId)
	}
	if status := f.admin.Call(t, "DELETE", "/v1/web-forms/"+created.Id.String(), nil, nil, nil); status >= http.StatusBadRequest {
		t.Fatalf("archive the second form: %d", status)
	}
	path, version := "/v1/web-forms/"+f.form.ID, map[string]string{"If-Match": strconv.FormatInt(f.form.Version, 10)}
	if status := f.admin.Call(t, "PATCH", path, integration.AnyMap{"owner_id": f.miaID}, version, nil); status != http.StatusUnprocessableEntity {
		t.Fatalf("owner beside a team: %d, want 422", status)
	}
	var empty identityapi.Team
	if status := f.admin.Call(t, "POST", "/v1/teams", integration.AnyMap{"name": "Nobody yet"}, nil, &empty); status != http.StatusCreated {
		t.Fatalf("create empty team: %d", status)
	}
	if status := f.admin.Call(t, "PATCH", path, integration.AnyMap{"claim_team_id": empty.Id}, version, nil); status != http.StatusUnprocessableEntity {
		t.Fatalf("team without members: %d, want 422", status)
	}
	if status := f.admin.Call(t, "PATCH", "/v1/teams/"+f.team, integration.AnyMap{"archived": true}, nil, nil); status != http.StatusConflict {
		t.Fatalf("archive a claiming team: %d, want 409", status)
	}
	var moved webformsapi.WebForm
	if status := f.admin.Call(t, "PATCH", path, integration.AnyMap{"claim_team_id": nil, "owner_id": f.miaID}, version, &moved); status != http.StatusOK || moved.ClaimTeamId != nil || moved.OwnerId == nil {
		t.Fatalf("move from the team to an owner: %d %+v", status, moved)
	}
	if status := f.admin.Call(t, "PATCH", "/v1/teams/"+f.team, integration.AnyMap{"archived": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("archive the freed team: %d", status)
	}
}

func TestAColleagueWhoMayNotClaimIsNotAskedTo(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	f.joinAs(t, "rita@claims.example", "Rita", "read_only")
	f.post(t, "reader@visitor.example", "Hello")
	if told := f.told(t); !slices.Equal(told, []string{"Mia", "Tom"}) {
		t.Fatalf("told %v, want only the members who can claim", told)
	}
}

func TestATeamNobodyIsLeftOnHandsItsLeadsToRouting(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	owner := apptest.SessionUserID(t, f.admin)
	enableWebsiteLeadRouting(t, f.admin, owner)
	for _, member := range []string{f.miaID, f.tID} {
		if status := f.admin.Call(t, "DELETE", "/v1/teams/"+f.team+"/members/"+member, nil, nil, nil); status >= http.StatusBadRequest {
			t.Fatalf("remove a member: %d", status)
		}
	}
	f.post(t, "nobody@visitor.example", "Hello")
	lead, _, _ := f.lead(t, "nobody@visitor.example")
	f.deliver(t, "lead.created", lead)
	if _, _, got := f.lead(t, "nobody@visitor.example"); got == nil {
		t.Fatal("the lead of an empty team was left with nobody")
	}
}

// contact is a contact with one address, and the owner given or none.
func (f claimFixture) contact(t *testing.T, name, email string, owner *string) string {
	t.Helper()
	var contact commonapi.Contact
	if status := f.admin.Call(t, "POST", "/v1/contacts", integration.AnyMap{"full_name": name, "source": "manual", "emails": []integration.AnyMap{{"email": email, "email_type": "work", "is_primary": true}}}, nil, &contact); status != http.StatusCreated {
		t.Fatalf("create contact: %d", status)
	}
	if _, err := f.admin.Owner.Exec(t.Context(), `UPDATE contact SET owner_id = $2 WHERE id = $1`, contact.Id, owner); err != nil {
		t.Fatal(err)
	}
	return contact.Id.String()
}

func TestAMergedContactIsStillOfferedToTheTeam(t *testing.T) {
	t.Parallel()
	f := setupClaimTeam(t)
	from, into := f.contact(t, "Vera Visitor", "merge@visitor.example", nil), f.contact(t, "Vera V", "vera.v@visitor.example", nil)
	f.post(t, "merge@visitor.example", "Hello again")
	if told := f.told(t); !slices.Equal(told, []string{"Mia", "Tom"}) {
		t.Fatalf("told %v about an unowned contact, want the team", told)
	}
	if status := f.admin.Call(t, "POST", "/v1/contacts/"+from+"/merge", integration.AnyMap{"target_id": into}, nil, nil); status != http.StatusOK {
		t.Fatalf("merge: %d", status)
	}
	f.deliver(t, "contact.merged", from)
	var offers int
	if err := f.admin.Owner.QueryRow(t.Context(), `SELECT count(*) FROM notice WHERE kind = 'website_lead' AND retracted_at IS NULL AND target_id = $1`, into).Scan(&offers); err != nil {
		t.Fatal(err)
	}
	if offers != 2 {
		t.Fatalf("%d offers name the surviving contact, want both", offers)
	}
}
