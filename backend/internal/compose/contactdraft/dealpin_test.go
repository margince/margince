// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactdraft_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/contactdraft"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// seatedContact answers the 360 the pinned read gives: the commercial deal is
// the pinned one only where the contact holds a seat on it.
type seatedContact struct {
	contact commonapi.Contact
	seatOn  ids.DealID
	asked   *contact360.AssembleOptions
}

func (v seatedContact) AssembleScoped(_ context.Context, _ ids.ContactID, opts contact360.AssembleOptions) (contactsapi.Contact360, error) {
	*v.asked = opts
	view := contactsapi.Contact360{Contact: v.contact, Commercial: &contactsapi.Contact360Commercial{}}
	if opts.DealID != nil && *opts.DealID == v.seatOn {
		view.Commercial.Deal = &contactsapi.Contact360CommercialDeal{
			DealId: openapi_types.UUID(v.seatOn.UUID), Title: "Fleet renewal",
		}
	}
	return view, nil
}

func draftAboutDeal(t *testing.T, view seatedContact, dealID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(humanCaller(), http.MethodPost, "/contacts/x/draft-email",
		strings.NewReader(`{"intent":"Reminder about the documents","deal_id":"`+dealID+`"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	contactdraft.NewHandlers(contactdraft.NewService(view, nil)).
		DraftContactEmail(rec, req, openapi_types.UUID(ids.NewV7()))
	return rec
}

func TestADraftAboutADealIsGroundedOnThatDeal(t *testing.T) {
	t.Parallel()
	_, contact := contactAt("ana@customer.test")
	deal := ids.From[ids.DealKind](ids.NewV7())
	var asked contact360.AssembleOptions
	view := seatedContact{contact: contact, seatOn: deal, asked: &asked}
	rec := draftAboutDeal(t, view, deal.String())
	if rec.Code != http.StatusOK {
		t.Fatalf("drafting about the contact's own deal answered %d: %s", rec.Code, rec.Body.String())
	}
	if asked.DealID == nil || *asked.DealID != deal {
		t.Fatalf("the 360 was read pinned to %v, want the named deal %v", asked.DealID, deal)
	}
	_, grounded, err := contactdraft.NewService(view, nil).Draft(humanCaller(),
		ids.From[ids.ContactKind](ids.UUID(contact.Id)), contactdraft.Request{DealID: &deal})
	if err != nil {
		t.Fatalf("drafting through the service: %v", err)
	}
	want := datasource.EntityRef{Type: datasource.EntityDeal, ID: deal.UUID}
	if !slices.Contains(grounded, want) {
		t.Errorf("grounding = %v, want it to name the deal %v", grounded, deal)
	}
}

func TestADraftAboutADealTheContactIsNotOnIsNotFound(t *testing.T) {
	t.Parallel()
	_, contact := contactAt("ana@customer.test")
	var asked contact360.AssembleOptions
	view := seatedContact{contact: contact, seatOn: ids.From[ids.DealKind](ids.NewV7()), asked: &asked}
	rec := draftAboutDeal(t, view, ids.NewV7().String())
	if rec.Code != http.StatusNotFound {
		t.Errorf("a deal without this contact's seat answered %d %s, want 404", rec.Code, rec.Body.String())
	}
}

func TestADraftAboutTheNilDealIsAClientError(t *testing.T) {
	t.Parallel()
	_, contact := contactAt("ana@customer.test")
	var asked contact360.AssembleOptions
	view := seatedContact{contact: contact, seatOn: ids.From[ids.DealKind](ids.NewV7()), asked: &asked}
	rec := draftAboutDeal(t, view, "00000000-0000-0000-0000-000000000000")
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "deal_id") {
		t.Errorf("the nil id answered %d %s, want 422 naming deal_id", rec.Code, rec.Body.String())
	}
}
