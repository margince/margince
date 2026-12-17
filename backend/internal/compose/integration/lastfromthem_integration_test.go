// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/integration/viewfixture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// An inbound chat message with no sender on record is no word from them. The
// contact page and the account of the contact's employer read one rule for it.
// Neither names that message as the last time they heard from them or as the
// last contact. Each still names the mail the contact did write.
func TestAMessageNobodyCanBeShownToHaveWrittenMovesNeitherClock(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	owner := OwnerConn(t)
	minh := e.SeedContact(t, "Minh Nguyen", &e.Rep1)
	account := e.SeedCompany(t, "Saigon Freight", &e.Rep1)
	contactID, companyID := ContactIDOf(minh), companyIDOf(account)
	if _, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{
		Kind: "employment", ContactID: &contactID, CompanyID: &companyID,
	}); err != nil {
		t.Fatalf("employing the contact at the account: %v", err)
	}
	wrote := SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by)
		VALUES ($1, 'email', 'their request', '2026-06-01T09:00:00Z', 'inbound', 'manual', 'human:x')`)
	LinkActivity(t, owner, wrote, "contact", minh)
	LinkActivitySender(t, owner, wrote, minh)
	unsigned := SeedIDRow(t, owner, `INSERT INTO activity (id, kind, body, occurred_at, direction, source, captured_by, channel_provider)
		VALUES ($1, 'message', 'a chat line with no sender row', '2026-06-20T09:00:00Z', 'inbound', 'import', 'connector:zalo-oa', 'zalo_oa')`)
	LinkActivity(t, owner, unsigned, "contact", minh)

	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, viewfixture.TeamGrants)
	var contactTouch contact360.LastTouch
	var accountTouch company360.LastTouch
	if err := database.WithTx(reader, e.Pool, func(tx pgx.Tx) error {
		contactTouches, err := contact360.LastTouchFor(reader, tx, []ids.ContactID{contactID}, contact360.AssembleOptions{})
		if err != nil {
			return err
		}
		accountTouches, err := company360.LastTouchFor(reader, tx, []ids.CompanyID{companyID}, viewfixture.FixedNow, company360.AssembleOptions{})
		contactTouch, accountTouch = contactTouches[contactID], accountTouches[companyID]
		return err
	}); err != nil {
		t.Fatalf("reading the two clocks: %v", err)
	}

	want := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	same := func(at *time.Time) bool { return at != nil && at.Equal(want) }
	if !same(contactTouch.InboundAt) || !same(accountTouch.InboundAt) {
		t.Errorf("last from them: contact %v, account %v, want both the mail at %v", contactTouch.InboundAt, accountTouch.InboundAt, want)
	}
	if !same(contactTouch.ContactAt) || accountTouch.Contact == nil || !accountTouch.Contact.At.Equal(want) {
		t.Errorf("last contact: contact %v, account %+v, want both the mail at %v", contactTouch.ContactAt, accountTouch.Contact, want)
	}
}
