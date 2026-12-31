// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package dealseats_test

import (
	"context"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// operator may hide and restore any mail.
func (w *world) operator() context.Context {
	change := principal.ObjectGrant{Read: true, Update: true}
	return principal.WithActor(principal.WithCorrelationID(context.Background(), ids.NewV7()), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + w.AdminUser.String(), UserID: w.AdminUser, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RoleKeys: []string{"admin"}, RowScope: principal.RowScopeAll,
			Objects: map[string]principal.ObjectGrant{"activity": change, "data_task": change},
		},
	})
}

// mail files an inbound mail on the deal, in a thread of its own, without
// telling the consumer.
func (w *world) mail(t *testing.T, thread, body string, with ...activities.ActivityLinkInput) ids.UUID {
	t.Helper()
	logged, _, err := w.Activities.LogActivity(w.Admin(), activities.LogActivityInput{
		Kind: string(commonapi.ActivityKindEmail), Subject: new("Audit"), Body: &body, Direction: new("inbound"), ThreadKey: thread,
		Links: append(with, activities.ActivityLinkInput{EntityType: "deal", EntityID: w.deal}),
	})
	if err != nil {
		t.Fatalf("filing the mail: %v", err)
	}
	return ids.UUID(logged.Id)
}

// A mail hidden as not relevant names nobody onto the deal, by its text or by
// who took part. A restored one names them again.
func TestAHiddenMailSeatsNobody(t *testing.T) {
	t.Parallel()
	for name, file := range map[string]func(*testing.T, *world) (ids.UUID, bool){
		"its text names them": func(t *testing.T, w *world) (ids.UUID, bool) {
			return w.mail(t, "audit", "Daniel Terwersche signs, Josh Ziethen runs the audit."), true
		},
		"a contact took part": func(t *testing.T, w *world) (ids.UUID, bool) {
			return w.mail(t, "audit", "See you there.", activities.ActivityLinkInput{EntityType: "contact", EntityID: w.daniel}), false
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, "")
			mail, namesColleague := file(t, w)
			if _, err := w.Activities.HideMailThread(w.operator(), "audit", ""); err != nil {
				t.Fatalf("hiding the mail: %v", err)
			}
			w.handle(t, "activity.captured", "activity", mail, eventsapi.PublicEventActivityCaptured{Kind: "email"})
			w.note(t, "Nothing new.")
			stakeholders, colleagues := w.seats(t)
			none(t, "stakeholders from a hidden mail", stakeholders)
			none(t, "colleagues from a hidden mail", colleagues)

			if _, err := w.Activities.RestoreMailThread(w.operator(), "audit"); err != nil {
				t.Fatalf("restoring the mail: %v", err)
			}
			w.note(t, "Still nothing new.")
			stakeholders, colleagues = w.seats(t)
			only(t, "stakeholders from the restored mail", stakeholders, w.daniel)
			if namesColleague {
				only(t, "colleagues from the restored mail", colleagues, w.colleague)
			}
		})
	}
}
