// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ConfirmWaitingRequest marks a message as asking the reader for a reply.
func ConfirmWaitingRequest(t *testing.T, e *Env, id ids.UUID, at time.Time) {
	t.Helper()
	judge := principal.WithActor(e.Admin(), principal.Principal{Type: principal.PrincipalSystem, ID: "system:owed_verdict", Permissions: principal.Permissions{RowScope: principal.RowScopeAll}})
	if applied, err := e.Activities.SetOwedVerdict(judge, id, activities.OwedVerdictAsksUs, "test-rules", at); err != nil || !applied {
		t.Fatalf("confirming waiting request: applied=%t err=%v", applied, err)
	}
}

// SeedFollowUps writes a customer, a message the admin sent them and a
// meeting the admin held with them. Both are three days old and unanswered.
func SeedFollowUps(t *testing.T, e *Env, now time.Time) (sent, met ids.UUID) {
	t.Helper()
	company := e.SeedCompany(t, "Company A", nil)
	e.WsExec(t, `UPDATE company SET status = 'customer' WHERE id = $1`, company)
	contact := EmployedAt(t, e, company, "Contact A")
	links := []activities.ActivityLinkInput{{EntityType: objContact, EntityID: contact}}
	at := now.AddDate(0, 0, -3)
	mail, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: string(commonapi.ActivityKindEmail), Direction: new(connector.DirectionOutbound), Subject: new("The proposal"), Body: new("Here it is."),
		SystemText: &systemtext.Message{Subject: systemtext.Prose(systemtext.Quote, ""), Body: systemtext.Prose(systemtext.Quote, "")},
		Source:     provenance.RecordSourceManual, OccurredAt: &at, Links: links, ThreadKey: "thread-" + ids.NewV7().String(),
	})
	if err != nil {
		t.Fatalf("sending the proposal: %v", err)
	}
	meeting, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: activities.KindMeeting, Subject: new("Discovery workshop"), DurationSeconds: new(3600),
		SystemText: &systemtext.Message{Subject: systemtext.Prose(systemtext.Quote, "")},
		Source:     provenance.RecordSourceManual, OccurredAt: &at, Links: links,
	})
	if err != nil {
		t.Fatalf("logging the meeting: %v", err)
	}
	e.RecordHeld(t, ids.UUID(meeting.Id))
	return ids.UUID(mail.Id), ids.UUID(meeting.Id)
}
