// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package accountviews

// The project scope on the two record pages. Each page reads its timeline
// and its last-touch dates through its own SQL, so the timeline list being
// scoped proves nothing about either; and the last-touch date is the number a
// reader trusts most, so it is asserted on its own rather than inferred from
// the rows beneath it.
//
// The fixture makes the OTHER engagement's mail the newest exchange on the
// account. An unscoped read therefore reports that date as the last inbound
// touch, and a scoped read that still does has leaked the other project
// through the one section the rows do not show.

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/viewfixture"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// timelineIDs collects which activities a page's timeline section shows.
func timelineIDs(rows []commonapi.Activity) map[string]bool {
	out := map[string]bool{}
	for _, a := range rows {
		out[a.Id.String()] = true
	}
	return out
}

// assertScopedTimeline is the one reading both pages must give: the scoped
// project's mail and the unfiled mail stay, the other engagement's goes, and
// the last inbound touch is no longer the other engagement's date.
func assertScopedTimeline(t *testing.T, f recordfixture.Engagements, seen map[string]bool, lastInbound *time.Time) {
	t.Helper()
	if seen[f.OnOther] {
		t.Error("the other engagement's mail survived a scoped page — the scope filtered nothing")
	}
	if !seen[f.OnERP] {
		t.Error("the scoped project's own mail is missing from the page")
	}
	if !seen[f.Unfiled] {
		t.Error("mail filed under NO project was dropped; the rule keeps it")
	}
	if lastInbound == nil {
		t.Fatal("the scoped page reports no inbound touch at all, though two in-scope mails are inbound")
	}
	if lastInbound.Equal(f.OtherAt) {
		t.Errorf("last_inbound_at = %s, the other engagement's mail — the last-touch read ignores the scope", f.OtherAt)
	}
}

// assertScopedNeighbours covers the sections beside the timeline that read
// activities through their own SQL: the open tasks, the next meeting and the
// since-last-visit count. Each assertion is the one that fails when that
// section's copy of the scope is missing.
//
// inScope is how many of the fixture's rows the scope keeps: the ERP mail, the
// unfiled mail, the ERP task and the ERP meeting. The caller has no visit
// baseline, so the count runs over the whole history.
func assertScopedNeighbours(t *testing.T, f recordfixture.Engagements, tasks map[string]bool, nextMeeting *string, newActivities int) {
	t.Helper()
	if tasks[f.OtherTask] {
		t.Error("the other engagement's open task survived a scoped page — next_steps ignores the scope")
	}
	if !tasks[f.ERPTask] {
		t.Error("the scoped project's own open task is missing from next_steps")
	}
	switch {
	case nextMeeting == nil:
		t.Error("the scoped page names no next meeting, though the scoped project has one booked")
	case *nextMeeting == f.OtherMeeting:
		t.Error("the scoped page's next meeting is the other engagement's — next_meeting ignores the scope")
	case *nextMeeting != f.ERPMeeting:
		t.Errorf("next_meeting = %s, want the scoped project's %s", *nextMeeting, f.ERPMeeting)
	}
	const inScope = 4
	if newActivities != inScope {
		t.Errorf("since_last_visit.new_activities = %d, want %d — the count reads rows the scope drops", newActivities, inScope)
	}
}

func activityIDOf(id openapi_types.UUID) *string { s := id.String(); return &s }

func TestContact360ScopedToOneProjectDropsTheOtherEngagement(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := recordfixture.SeedTwoEngagements(t, &e.Env, viewfixture.FixedNow)
	svc := viewfixture.Contact(&e.Env)
	contactID := integration.ContactIDOf(f.Contact)

	scoped, err := svc.AssembleScoped(e.Admin(), contactID, contact360.AssembleOptions{ProjectID: &f.ERP})
	if err != nil {
		t.Fatalf("assemble scoped: %v", err)
	}
	if scoped.Activities == nil {
		t.Fatal("the activities section was withheld, so the scope cannot be judged")
	}
	assertScopedTimeline(t, f, timelineIDs(scoped.Activities.Data), scoped.LastInboundAt)
	if scoped.NextSteps == nil || scoped.SinceLastVisit == nil {
		t.Fatal("next_steps or since_last_visit was withheld, so the scope cannot be judged")
	}
	var nextMeeting *string
	if scoped.NextMeeting != nil {
		nextMeeting = activityIDOf(scoped.NextMeeting.ActivityId)
	}
	assertScopedNeighbours(t, f, timelineIDs(scoped.NextSteps.Data), nextMeeting, scoped.SinceLastVisit.NewActivities)

	// Unscoped, the same page still shows the other engagement and dates its
	// last touch from it — so the narrowing above is the scope's doing.
	wide, err := svc.Assemble(e.Admin(), contactID)
	if err != nil {
		t.Fatalf("assemble unscoped: %v", err)
	}
	if !timelineIDs(wide.Activities.Data)[f.OnOther] {
		t.Error("an unscoped page lost the other engagement, so the scoped one proves nothing")
	}
	if wide.NextMeeting == nil || wide.NextMeeting.ActivityId.String() != f.OtherMeeting {
		t.Error("an unscoped page does not name the other engagement's sooner meeting, so the scoped one proves nothing")
	}
	if wide.LastInboundAt == nil || !wide.LastInboundAt.Equal(f.OtherAt) {
		t.Errorf("unscoped last_inbound_at = %v, want the other engagement's %s", wide.LastInboundAt, f.OtherAt)
	}
}

func TestCompany360ScopedToOneProjectDropsTheOtherEngagement(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := recordfixture.SeedTwoEngagements(t, &e.Env, viewfixture.FixedNow)
	svc := company360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects, approvals.NewService(e.DB()),
		func() time.Time { return viewfixture.FixedNow })
	companyID := ids.From[ids.CompanyKind](f.Company)
	// The account's direction clocks roll up its employees' own, so the
	// contact who wrote the mail works there.
	contactID := integration.ContactIDOf(f.Contact)
	if _, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{
		Kind: "employment", ContactID: &contactID, CompanyID: &companyID,
	}); err != nil {
		t.Fatalf("employing the contact: %v", err)
	}

	scoped, err := svc.AssembleScoped(e.Admin(), companyID, company360.AssembleOptions{ProjectID: &f.ERP})
	if err != nil {
		t.Fatalf("assemble scoped: %v", err)
	}
	if scoped.Activities == nil {
		t.Fatal("the activities section was withheld, so the scope cannot be judged")
	}
	assertScopedTimeline(t, f, timelineIDs(scoped.Activities.Data), scoped.LastInboundAt)
	if scoped.NextSteps == nil || scoped.SinceLastVisit == nil {
		t.Fatal("next_steps or since_last_visit was withheld, so the scope cannot be judged")
	}
	tasks := map[string]bool{}
	for _, step := range scoped.NextSteps.Data {
		tasks[step.ActivityId.String()] = true
	}
	var nextMeeting *string
	if scoped.NextMeeting != nil {
		nextMeeting = activityIDOf(scoped.NextMeeting.ActivityId)
	}
	assertScopedNeighbours(t, f, tasks, nextMeeting, scoped.SinceLastVisit.NewActivities)

	wide, err := svc.Assemble(e.Admin(), companyID)
	if err != nil {
		t.Fatalf("assemble unscoped: %v", err)
	}
	if !timelineIDs(wide.Activities.Data)[f.OnOther] {
		t.Error("an unscoped page lost the other engagement, so the scoped one proves nothing")
	}
	if wide.NextMeeting == nil || wide.NextMeeting.ActivityId.String() != f.OtherMeeting {
		t.Error("an unscoped page does not name the other engagement's sooner meeting, so the scoped one proves nothing")
	}
	if wide.LastInboundAt == nil || !wide.LastInboundAt.Equal(f.OtherAt) {
		t.Errorf("unscoped last_inbound_at = %v, want the other engagement's %s", wide.LastInboundAt, f.OtherAt)
	}
}

// The scope is a read of the project. A caller with no project grant may not
// use it as an oracle for which activities are filed under one (403), and a
// project the caller cannot see — or that does not exist — answers the same
// existence-hiding 404 a direct read gives.
func TestAProjectScopeIsGatedLikeAReadOfTheProject(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := recordfixture.SeedTwoEngagements(t, &e.Env, viewfixture.FixedNow)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, viewfixture.WithoutGrant(viewfixture.TeamGrants, "project"))
	nobodyID := ids.From[ids.ProjectKind](ids.NewV7())
	contact := string(datasource.RecordContact)

	if _, _, err := e.Activities.ListActivities(rep, activities.ListActivitiesInput{
		EntityType: &contact, EntityID: &f.Contact, WithinProjectID: &f.ERP,
	}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("list scoped to a project without a project grant: err = %v, want permission denied", err)
	}
	if _, _, err := e.Activities.ListActivities(e.Admin(), activities.ListActivitiesInput{
		EntityType: &contact, EntityID: &f.Contact, WithinProjectID: &nobodyID,
	}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("list scoped to a project that does not exist: err = %v, want not found", err)
	}

	contactSvc := viewfixture.Contact(&e.Env)
	if _, err := contactSvc.AssembleScoped(rep, integration.ContactIDOf(f.Contact), contact360.AssembleOptions{ProjectID: &f.ERP}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("contact page scoped without a project grant: err = %v, want permission denied", err)
	}
	if _, err := contactSvc.AssembleScoped(e.Admin(), integration.ContactIDOf(f.Contact), contact360.AssembleOptions{ProjectID: &nobodyID}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("contact page scoped to a project that does not exist: err = %v, want not found", err)
	}

	companySvc := company360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects, approvals.NewService(e.DB()), func() time.Time { return viewfixture.FixedNow })
	if _, err := companySvc.AssembleScoped(rep, ids.From[ids.CompanyKind](f.Company), company360.AssembleOptions{ProjectID: &f.ERP}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("company page scoped without a project grant: err = %v, want permission denied", err)
	}
	if _, err := companySvc.AssembleScoped(e.Admin(), ids.From[ids.CompanyKind](f.Company), company360.AssembleOptions{ProjectID: &nobodyID}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("company page scoped to a project that does not exist: err = %v, want not found", err)
	}
}

// The same gate on the wire: the handler maps the refusal to the status a
// client acts on rather than answering an unfiltered page.
func TestAProjectScopeOnTheActivityListAnswers403And404OnTheWire(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := recordfixture.SeedTwoEngagements(t, &e.Env, viewfixture.FixedNow)
	h := activities.NewHandlers(e.DB())
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, viewfixture.WithoutGrant(viewfixture.TeamGrants, "project"))
	list := func(ctx context.Context, projectID ids.UUID) int {
		t.Helper()
		wire := openapi_types.UUID(projectID)
		status, _ := call(ctx, http.MethodGet, "/v1/activities?project_id="+projectID.String(),
			func(w http.ResponseWriter, r *http.Request) {
				h.ListActivities(w, r, activitiesapi.ListActivitiesParams{ProjectId: &wire})
			})
		return status
	}
	if got := list(rep, f.ERP.UUID); got != http.StatusForbidden {
		t.Errorf("GET /activities?project_id= without a project grant = %d, want 403", got)
	}
	if got := list(e.Admin(), ids.NewV7()); got != http.StatusNotFound {
		t.Errorf("GET /activities?project_id=<nobody> = %d, want 404", got)
	}
	if got := list(e.Admin(), f.ERP.UUID); got != http.StatusOK {
		t.Errorf("GET /activities?project_id= with the grant = %d, want 200 — the gate refuses everyone", got)
	}
}

// The contact page's derived sections narrow with its timeline. Strength is the
// one that says out loud which activities it rests on, so it is the one a
// reader can catch disagreeing with the page: a score citing an activity the
// scope dropped is a number the reader cannot check.
func TestContact360ScopedToOneProjectScoresFromOneEngagement(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := recordfixture.SeedTwoEngagements(t, &e.Env, viewfixture.FixedNow)
	svc := viewfixture.Contact(&e.Env)
	contactID := integration.ContactIDOf(f.Contact)

	scoped, err := svc.AssembleScoped(e.Admin(), contactID, contact360.AssembleOptions{ProjectID: &f.ERP})
	if err != nil {
		t.Fatalf("assemble scoped: %v", err)
	}
	wide, err := svc.Assemble(e.Admin(), contactID)
	if err != nil {
		t.Fatalf("assemble unscoped: %v", err)
	}
	if scoped.Strength == nil || wide.Strength == nil {
		t.Fatal("the strength section was withheld from one of the two reads")
	}

	if !citedBy(wide.Strength, f.OnOther) {
		t.Fatalf("the unscoped score does not rest on the datacentre migration's mail (%s), so it "+
			"cannot show that the scoped score dropped it", f.OnOther)
	}
	if citedBy(scoped.Strength, f.OnOther) {
		t.Errorf("the score on a page scoped to the ERP rollout rests on the datacentre migration's "+
			"mail (%s), which is not on the page for the reader to check it against", f.OnOther)
	}
	if !citedBy(scoped.Strength, f.OnERP) {
		t.Errorf("the scoped score rests on nothing from its own engagement (%s) — a scope that "+
			"empties the read is dropping the section, not narrowing it", f.OnERP)
	}
}

// citedBy reports whether a score names the given activity among the ones it
// was folded from.
func citedBy(strength *commonapi.RelationshipStrength, activityID string) bool {
	if strength.ContributingActivityIds == nil {
		return false
	}
	for _, id := range *strength.ContributingActivityIds {
		if id.String() == activityID {
			return true
		}
	}
	return false
}
