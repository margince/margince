// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package recordfixture

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const meetingKind = "meeting"

// Engagements holds a shared contact and two projects with distinct correspondence.
type Engagements struct {
	Contact, Company ids.UUID
	ERP, Other       ids.ProjectID
	ERPKey, OtherKey string
	// The bystander only appears in the second project's mail.
	Bystander, Attendee      ids.UUID
	OnERP, OnOther, Unfiled  string
	ERPTask, OtherTask       string
	ERPMeeting, OtherMeeting string
	OtherAt                  time.Time
}

// SeedTwoEngagements files mail through the real writers to exercise the scope checks.
func SeedTwoEngagements(t *testing.T, e *Env, now time.Time) Engagements {
	t.Helper()
	admin := e.Admin()
	company := e.SeedCompany(t, "Acme", &e.Rep1)
	contact := e.SeedContact(t, "Dana Buyer", &e.Rep1)
	// The attendee has an employer. The other contact reaches the project only through the seat.
	attendee := e.SeedContact(t, "Ilse Teilnehmer", &e.Rep1)
	attendeeID, companyID := ids.From[ids.ContactKind](attendee), ids.From[ids.CompanyKind](company)
	if _, err := e.Contacts.CreateRelationship(admin, contacts.CreateRelationshipInput{
		Kind: "employment", ContactID: &attendeeID, CompanyID: &companyID,
	}); err != nil {
		t.Fatalf("employing the Attendee: %v", err)
	}

	newProject := func(name string) (ids.ProjectID, string) {
		p, err := e.Projects.CreateProject(admin, projects.CreateProjectInput{
			Name: name, CompanyID: ids.From[ids.CompanyKind](company), Source: "manual",
		})
		if err != nil {
			t.Fatalf("create project %q: %v", name, err)
		}
		if p.Key == nil {
			t.Fatalf("the server minted no key for %q", name)
		}
		return ids.From[ids.ProjectKind](ids.UUID(p.Id)), *p.Key
	}
	erp, erpKey := newProject("ERP rollout")
	migration, migrationKey := newProject("Datacentre migration")
	bystander := e.SeedContact(t, "Rack Vendor", &e.Rep1)

	// Use the same writer for scoped and unfiled activities.
	log := func(in activities.LogActivityInput, subject string, within *ids.ProjectID, occurredAt time.Time, others ...ids.UUID) string {
		in.Subject, in.OccurredAt = &subject, &occurredAt
		in.Links = []activities.ActivityLinkInput{
			{EntityType: objContact, EntityID: contact},
		}
		if in.Kind == meetingKind || in.Kind == "call" {
			in.Links = append(in.Links, activities.ActivityLinkInput{EntityType: objContact, EntityID: attendee})
		} else {
			in.Links = append(in.Links, activities.ActivityLinkInput{EntityType: "company", EntityID: company})
		}
		for _, other := range others {
			in.Links = append(in.Links, activities.ActivityLinkInput{EntityType: objContact, EntityID: other})
		}
		logged, _, err := e.Activities.LogActivity(admin, in)
		if err != nil {
			t.Fatalf("log %q: %v", subject, err)
		}
		if within != nil {
			id := ids.From[ids.ActivityKind](ids.UUID(logged.Id))
			if _, err := e.Activities.RelinkActivity(admin, id, activities.RelinkActivityInput{
				EntityType: "project", EntityID: within.UUID,
			}); err != nil {
				t.Fatalf("file %q under its project: %v", subject, err)
			}
		}
		return ids.UUID(logged.Id).String()
	}

	mail := func(subject string, within *ids.ProjectID, occurredAt time.Time, others ...ids.UUID) string {
		return log(activities.LogActivityInput{Kind: "email", Direction: new("inbound"), SenderContactID: &contact}, subject, within, occurredAt, others...)
	}
	task := func(subject string, within *ids.ProjectID) string {
		return log(activities.LogActivityInput{Kind: "task"}, subject, within, now.AddDate(0, 0, -1))
	}
	meeting := func(subject string, within *ids.ProjectID, startsAt time.Time) string {
		return log(activities.LogActivityInput{Kind: meetingKind, MeetingStatus: new("booked")}, subject, within, startsAt)
	}
	otherAt := now.AddDate(0, 0, -1)
	return Engagements{
		Contact: contact, Company: company, ERP: erp, Other: migration, Bystander: bystander, OtherAt: otherAt,
		ERPKey: erpKey, OtherKey: migrationKey,
		Attendee:  attendee,
		OnERP:     mail("ERP cutover plan", &erp, now.AddDate(0, 0, -3)),
		OnOther:   mail("Rack decommissioning", &migration, otherAt, bystander),
		Unfiled:   mail("Invoice question", nil, now.AddDate(0, 0, -2)),
		ERPTask:   task("Send ERP cutover checklist", &erp),
		OtherTask: task("Book the rack haulier", &migration),
		// The nearer meeting belongs to the other project, so a leaked row changes the answer.
		ERPMeeting:   meeting("ERP go-live rehearsal", &erp, now.AddDate(0, 0, 5)),
		OtherMeeting: meeting("Rack move walkthrough", &migration, now.AddDate(0, 0, 2)),
	}
}
