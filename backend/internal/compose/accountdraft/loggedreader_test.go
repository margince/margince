// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package accountdraft

import (
	"context"
	"errors"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/draftcore"
	"github.com/margince/margince/backend/internal/compose/draftvoice"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type askedLogged struct {
	on  draftcore.LoggedOn
	err error
}

func (a *askedLogged) NewestLoggedTouch(_ context.Context, on draftcore.LoggedOn, _ time.Time) ([]commonapi.Activity, error) {
	a.on = on
	return nil, a.err
}

// The account draft asks for its recipient's newest logged touch, not the
// company's: a note about a colleague is not having met them. A failed read stops it.
func TestAnAccountDraftReadsTheNewestLoggedTouchOfItsRecipient(t *testing.T) {
	company := ids.From[ids.CompanyKind](ids.NewV7())
	human := principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalHuman, ID: "human:u-1"})
	contact := ids.NewV7()
	view := viewWithActivities(t, activityWith(t, "Angebot", "Wir melden uns wegen der offenen Punkte."))
	view.Contacts = &struct {
		Data []companiesapi.Company360Contact `json:"data"`
		Page commonapi.PageInfo               `json:"page"`
	}{Data: []companiesapi.Company360Contact{{ContactId: openapi_types.UUID(contact), FullName: "Priya Raman"}}}
	reader := &askedLogged{}
	svc := NewService(fixedAccount{view: view}, nil).WithLoggedTouches(reader)

	if _, _, err := svc.Draft(human, company, Request{ContactID: contact.String()}); err != nil {
		t.Fatalf("drafting: %v", err)
	}
	if reader.on.RecordType != "contact" || reader.on.ID != contact {
		t.Errorf("the draft asked about %+v, want the recipient", reader.on)
	}
	reader.err = errors.New("down")
	if _, _, err := svc.Draft(human, company, Request{ContactID: contact.String()}); err == nil {
		t.Error("a failed logged-touch read still produced a draft")
	}
}

// The team rules are workspace policy: when the setting cannot be read the draft
// is refused, not written without them.
func TestAnAccountDraftIsRefusedWhenTheTeamRulesCannotBeRead(t *testing.T) {
	company := ids.From[ids.CompanyKind](ids.NewV7())
	human := principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalHuman, ID: "human:u-1"})
	contact := ids.NewV7()
	view := viewWithActivities(t, activityWith(t, "Angebot", "Wir melden uns wegen der offenen Punkte."))
	view.Contacts = &struct {
		Data []companiesapi.Company360Contact `json:"data"`
		Page commonapi.PageInfo               `json:"page"`
	}{Data: []companiesapi.Company360Contact{{ContactId: openapi_types.UUID(contact), FullName: "Priya Raman"}}}
	svc := NewService(fixedAccount{view: view}, nil).WithVoice(ai.NewVoiceStore(nil), nil)

	if _, _, err := svc.Draft(human, company, Request{ContactID: contact.String()}); !errors.Is(err, draftvoice.ErrRulesUnavailable) {
		t.Fatalf("an unreadable team rules setting must refuse the draft, got %v", err)
	}
}
