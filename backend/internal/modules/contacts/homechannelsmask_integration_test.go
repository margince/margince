// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

// The country Home reads for a buyer's clock follows the field masks of the
// contact and of the employer company. Every other read of those fields does too.

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (e *dedupeEnv) scopedWithMasks(masks ...principal.FieldMask) context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects: map[string]principal.ObjectGrant{
				"contact":      {Read: true},
				"company":      {Read: true},
				"relationship": {Read: true},
			},
			RowScope:   principal.RowScopeTeam,
			FieldMasks: masks,
		},
	})
}

func (e *dedupeEnv) homeCountry(ctx context.Context, t *testing.T, contact ids.ContactID) string {
	t.Helper()
	var got map[ids.UUID]HomeContact
	if err := e.store.tx(ctx, func(tx pgx.Tx) (err error) {
		got, err = HomeContactsTx(ctx, tx, []ids.UUID{contact.UUID})
		return err
	}); err != nil {
		t.Fatalf("reading the Home contact: %v", err)
	}
	c, ok := got[contact.UUID]
	if !ok {
		t.Fatal("the reader cannot open the contact, so the mask cannot be tested")
	}
	return c.Country
}

func TestAMaskedCountryGivesTheHomeClockNoZone(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	contact, company := e.seedEmployedContact(ctx, t, "Nora Lindqvist", "nora@fjordtek.test", "Fjordtek AB", "fjordtek.test")
	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE company SET address_country = 'AT' WHERE id = $1`, company.UUID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE contact SET address_country = NULL WHERE id = $1`, contact.UUID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	mask := func(object string) principal.FieldMask {
		return principal.FieldMask{Object: object, Field: "address_country", Condition: principal.MaskAlways}
	}
	if got := e.homeCountry(e.scopedWithMasks(), t, contact); got != "AT" {
		t.Fatalf("an unmasked reader sees the employer's country %q, want AT", got)
	}
	if got := e.homeCountry(e.scopedWithMasks(mask("company")), t, contact); got != "" {
		t.Errorf("a reader masked from the company's country sees %q, want none", got)
	}
	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE contact SET address_country = 'VN' WHERE id = $1`, contact.UUID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := e.homeCountry(e.scopedWithMasks(), t, contact); got != "VN" {
		t.Fatalf("an unmasked reader sees %q, want the contact's own VN", got)
	}
	if got := e.homeCountry(e.scopedWithMasks(mask("contact")), t, contact); got != "AT" {
		t.Errorf("a reader masked from the contact's country sees %q, want the employer's AT", got)
	}
	if got := e.homeCountry(e.scopedWithMasks(mask("contact"), mask("company")), t, contact); got != "" {
		t.Errorf("a reader masked from both sees %q, want none", got)
	}
}
