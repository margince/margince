// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package companyscan

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/promptlang"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type systemLane struct{ system []string }

func (l *systemLane) Complete(_ context.Context, req model.Request) (model.Response, error) {
	l.system = append(l.system, req.System)
	return model.Response{Text: `{}`}, nil
}

// A scan is the reader's own, so the worker writes it in the reader's saved
// language. The worker's principal carries no locale. The page the reader
// opens afterwards still finds the scan current.
func TestAScanIsWrittenInTheReadersSavedLanguage(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	if _, err := e.Pool.Exec(t.Context(), `UPDATE app_user SET locale = 'de' WHERE id = $1`, e.AdminUser); err != nil {
		t.Fatalf("saving the reader's language: %v", err)
	}
	companyUUID := e.SeedCompany(t, "Kranich Fördertechnik GmbH", &e.AdminUser)
	company := ids.From[ids.CompanyKind](companyUUID)
	contact := e.SeedContact(t, "Sky Scan", nil)
	contactID, primary := ids.From[ids.ContactKind](contact), true
	if _, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{
		Kind: "employment", ContactID: &contactID, CompanyID: &company, IsCurrentPrimary: &primary,
	}); err != nil {
		t.Fatalf("employing the contact: %v", err)
	}
	now := clocktest.Now(t)
	held := recordfixture.CalendarMeeting{Event: "evt-lang-held", At: now.AddDate(0, 0, -10), Links: []datasource.EntityRef{{Type: "contact", ID: contact}}}
	e.RecordHeld(t, held.Capture(t, e))
	clock := func() time.Time { return now }
	view := company360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects, approvals.NewService(e.DB()), clock)
	lane := &systemLane{}
	svc := NewService(e.Pool, view, view, lane, func(context.Context, pgx.Tx, Queued) error { return nil }, nil, clock, nil)

	actor, _ := principal.Actor(e.Admin())
	actor.Locale = "de"
	request := principal.WithActor(e.Admin(), actor)
	if _, err := svc.Ensure(request, company, false); err != nil {
		t.Fatal(err)
	}
	settleTheQueuedRead(t, e, svc, company)
	if len(lane.system) != 1 || !strings.Contains(lane.system[0], promptlang.Rule("de")) {
		t.Fatalf("the worker asked the model %q, want one request told to write in German", lane.system)
	}
	current, err := svc.Get(request, company)
	if err != nil || current.Stale != nil {
		t.Fatalf("the page after the worker's read = %+v, %v; want it current, not stale", current, err)
	}
}
