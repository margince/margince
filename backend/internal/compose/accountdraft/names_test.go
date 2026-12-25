// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package accountdraft

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// draftTo drafts to one contact of an account whose correspondence reads formal German.
func draftTo(t *testing.T, lane Completer, contact companiesapi.Company360Contact) string {
	t.Helper()
	human := principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalHuman, ID: "human:u-1"})
	id := ids.NewV7()
	contact.ContactId = openapi_types.UUID(id)
	view := viewWithActivities(t, activityWith(t, "Angebot", "Wir melden uns wegen der offenen Punkte."))
	view.Contacts = &struct {
		Data []companiesapi.Company360Contact `json:"data"`
		Page commonapi.PageInfo               `json:"page"`
	}{Data: []companiesapi.Company360Contact{contact}}
	draft, _, err := NewService(fixedAccount{view: view}, lane).
		Draft(human, ids.From[ids.CompanyKind](ids.NewV7()), Request{ContactID: id.String()})
	if err != nil {
		t.Fatalf("drafting: %v", err)
	}
	return draft.Body
}

func TestAFormalDraftKeepsTheTitleAndAFamiliarOneDropsIt(t *testing.T) {
	t.Parallel()
	const formal, familiar = companiesapi.Company360ContactGreetingRegisterFormal, companiesapi.Company360ContactGreetingRegisterFamiliar
	mr := commonapi.SalutationMr
	for _, tc := range []struct {
		name       string
		register   companiesapi.Company360ContactGreetingRegister
		salutation *commonapi.Salutation
		want       string
	}{
		{"Dr. Anne Weiss", "", nil, "Guten Tag Dr. Anne Weiss,"},
		{"Dr. Anne Weiss", formal, nil, "Guten Tag Dr. Anne Weiss,"},
		{"Dr. Anne Weiss", "", &mr, "Sehr geehrter Herr Weiss,"},
		{"Dr. Anne Weiss", formal, &mr, "Sehr geehrter Herr Weiss,"},
		{"Dr. Anne Weiss", familiar, nil, "Hallo Anne,"},
		{"Dr. Weiss", "", nil, "Guten Tag Dr. Weiss,"},
		{"Dr. Weiss", formal, nil, "Guten Tag Dr. Weiss,"},
		{"Dr. Weiss", "", &mr, "Sehr geehrter Herr Weiss,"},
		{"Dr. Weiss", formal, &mr, "Sehr geehrter Herr Weiss,"},
		{"Dr. Weiss", familiar, nil, "Guten Tag,"},
		{"Dr. van Dijk", formal, nil, "Guten Tag Dr. van Dijk,"},
		{"Dr. van Dijk", formal, &mr, "Sehr geehrter Herr van Dijk,"},
		{"Dr. van Dijk", familiar, nil, "Guten Tag,"},
		{"van Dijk", formal, nil, "Guten Tag van Dijk,"},
		{"van Dijk", familiar, nil, "Guten Tag,"},
		{"Dr.", "", nil, "Guten Tag,"},
		{"Dr.", formal, &mr, "Guten Tag,"},
		{"Dr.", familiar, nil, "Guten Tag,"},
		{"Anne Weiss", "", nil, "Guten Tag Anne Weiss,"},
	} {
		contact := companiesapi.Company360Contact{FullName: tc.name, Salutation: tc.salutation}
		if tc.register != "" {
			contact.GreetingRegister = &tc.register
		}
		if got, _, _ := strings.Cut(draftTo(t, nil, contact), "\n"); got != tc.want {
			t.Errorf("%q, register %q, mr %t: opens %q, want %q", tc.name, tc.register, tc.salutation != nil, got, tc.want)
		}
	}
}

func TestAModelGreetingThatCarriesTheRecipientsTitleIsServedAsWritten(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, greeting string }{
		{"Dr. Weiss", "Guten Tag Dr. Weiss,"},
		{"Dr. Anne Weiss", "Guten Tag Dr. Anne Weiss,"},
		{"Mag. Eva Huber", "Guten Tag Mag. Huber,"},
		{"Mag. Eva Huber", "Guten Tag Mag. Eva Huber,"},
		{"PGS.TS. Eva Huber", "Guten Tag PGS.TS. Huber,"},
	} {
		body := tc.greeting + "\n\nwie besprochen melde ich mich zu den offenen Punkten."
		answer, err := json.Marshal(map[string]string{"subject": "Offene Punkte", "body": body})
		if err != nil {
			t.Fatal(err)
		}
		if got := draftTo(t, &reAskingLane{answer: string(answer)}, companiesapi.Company360Contact{FullName: tc.name}); got != body {
			t.Errorf("%q: served %q, want the model's own %q", tc.name, got, body)
		}
	}
}
