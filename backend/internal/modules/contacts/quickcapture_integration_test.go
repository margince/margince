// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

// Quick capture writes three rows or none: the contact, the employer they were
// captured for, and the employment edge between them.
//
// The all-or-nothing half is the one worth a real database. A unit test can see
// that the code calls three writers; only Postgres can show that a refusal in
// the third leaves no contact behind, because what rolls it back is the
// transaction rather than anything in the Go.

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

func TestQuickCaptureWritesTheContactAndTheirEmployer(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()

	title := "VP Finance"
	companyName := "Acme Quick GmbH"
	profile := "https://linkedin.com/in/dana-quick"
	wantProfile := "https://www.linkedin.com/in/dana-quick"
	email := "dana@acme-quick.test"
	out, err := e.store.QuickCapture(ctx, QuickCaptureInput{
		FullName:    "Dana Quick",
		Title:       &title,
		CompanyName: &companyName,
		ProfileURL:  &profile,
		Email:       &email,
	})
	if err != nil {
		t.Fatalf("quick capture: %v", err)
	}

	if out.Contact.FullName != "Dana Quick" {
		t.Errorf("full name = %q, want %q", out.Contact.FullName, "Dana Quick")
	}
	if out.CompanyID == nil {
		t.Fatal("no employer attached, but a company name was given")
	}
	if !out.CompanyCreated {
		t.Error("company_created is false for a company this call created")
	}

	// The employment edge is the part two separate calls would lose.
	assertEmployedAt(
		ctx, t, e,
		ids.From[ids.ContactKind](ids.UUID(out.Contact.Id)),
		*out.CompanyID,
	)

	// The profile address is stored as stated, under the key every reader of a
	// contact's profile link already looks at.
	if got := statedProfileURL(out.Contact.Social); got != wantProfile {
		t.Errorf("stored profile url = %q, want %q", got, wantProfile)
	}
}

// The browser hides the scheme, so what somebody copies out of the address bar
// is `linkedin.com/in/jdoe`. Stored bare it is not an absolute URL, the
// frontend's own webUrl refuses it, and the row is permanently unlinkable —
// which defeats the profile-as-a-link work this path exists to feed.
func TestQuickCaptureStoresAProfileURLTheProductCanLink(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()

	bare := "linkedin.com/in/danabare"
	out, err := e.store.QuickCapture(ctx, QuickCaptureInput{
		FullName: "Dana Bare", ProfileURL: &bare,
	})
	if err != nil {
		t.Fatalf("quick capture: %v", err)
	}
	if got := statedProfileURL(out.Contact.Social); got != "https://www.linkedin.com/in/danabare" {
		t.Errorf("stored profile url = %q, want the absolute form", got)
	}

	// The slot is a LinkedIn profile, so a page off LinkedIn is refused under
	// the field the form sent.
	offHost := "http://example.com/team/sam"
	_, err = e.store.QuickCapture(ctx, QuickCaptureInput{FullName: "Sam Elsewhere", ProfileURL: &offHost})
	var parseErr *values.ParseError
	if !errors.As(err, &parseErr) || parseErr.Code != "linkedin_url_not_linkedin" || parseErr.Field != profileURLRequestField {
		t.Errorf("quick capture of %q answered %v, want linkedin_url_not_linkedin on %s", offHost, err, profileURLRequestField)
	}
}

func TestQuickCaptureAttachesAnExistingEmployer(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()

	incumbent, err := e.store.CreateCompany(ctx, CreateCompanyInput{
		DisplayName: "Existing Employer AG", Source: "manual",
	})
	if err != nil {
		t.Fatalf("seed company: %v", err)
	}
	companyID := ids.From[ids.CompanyKind](ids.UUID(incumbent.Id))

	// The name is deliberately WRONG and present: an id the caller picked from
	// the list answers the question the name was only guessing at, so a typo
	// beside it must not create a second company.
	wrongName := "Existng Employer"
	out, err := e.store.QuickCapture(ctx, QuickCaptureInput{
		FullName:    "Sam Second",
		Email:       new("sam-second@example.test"),
		CompanyID:   &companyID,
		CompanyName: &wrongName,
	})
	if err != nil {
		t.Fatalf("quick capture: %v", err)
	}
	if out.CompanyID == nil || out.CompanyID.UUID != ids.UUID(incumbent.Id) {
		t.Fatalf("attached company = %v, want the incumbent %v", out.CompanyID, incumbent.Id)
	}
	if out.CompanyCreated {
		t.Error("company_created is true for a company that already existed")
	}
	if got := countCompaniesNamed(ctx, t, e, wrongName); got != 0 {
		t.Errorf("the misspelled name created %d company(s), want 0", got)
	}
}

func TestQuickCaptureWithoutAnEmployerIsStillAContact(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()

	blank := "   "
	out, err := e.store.QuickCapture(ctx, QuickCaptureInput{
		FullName: "Lone Contact",
		Email:    new("lone-contact@example.test"),
		// Whitespace is a box the reader left alone, not a company called "".
		CompanyName: &blank,
	})
	if err != nil {
		t.Fatalf("quick capture: %v", err)
	}
	if out.CompanyID != nil {
		t.Errorf("attached an employer %v for a blank company name", out.CompanyID)
	}
	if out.Contact.FullName != "Lone Contact" {
		t.Errorf("full name = %q, want %q", out.Contact.FullName, "Lone Contact")
	}
}

// A seat that may create a contact but not a company gets NEITHER. The
// refusal has to roll the contact back, or the list keeps a contact the reader
// was told did not save.
func TestQuickCaptureLeavesNoContactWhenTheEmployerIsRefused(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	ctx = principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects: map[string]principal.ObjectGrant{
				"contact":      {Create: true, Read: true, Update: true},
				"relationship": {Create: true, Read: true},
				// company: absent. Creating the employer is refused.
			},
			RowScope: principal.RowScopeAll,
		},
	})

	companyName := "Refused Employer GmbH"
	if _, err := e.store.QuickCapture(ctx, QuickCaptureInput{
		FullName:    "Rolled Back",
		Email:       new("rolled-back@example.test"),
		CompanyName: &companyName,
	}); err == nil {
		t.Fatal("quick capture succeeded without the company grant")
	}

	if got := countContactsNamed(ctx, t, e, "Rolled Back"); got != 0 {
		t.Errorf("%d contact row(s) survived a refused capture, want 0", got)
	}
}

func assertEmployedAt(
	ctx context.Context,
	t *testing.T,
	e *dedupeEnv,
	contactID ids.ContactID,
	companyID ids.CompanyID,
) {
	t.Helper()
	var found int
	err := e.store.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT count(*) FROM relationship
			 WHERE kind = 'employment' AND contact_id = $1 AND company_id = $2
			   AND archived_at IS NULL`, contactID, companyID).Scan(&found)
	})
	if err != nil {
		t.Fatalf("reading the employment edge: %v", err)
	}
	if found != 1 {
		t.Errorf("employment edges = %d, want 1", found)
	}
}

func countCompaniesNamed(ctx context.Context, t *testing.T, e *dedupeEnv, name string) int {
	t.Helper()
	var found int
	err := e.store.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT count(*) FROM company WHERE display_name = $1`, name).Scan(&found)
	})
	if err != nil {
		t.Fatalf("counting companies: %v", err)
	}
	return found
}

func countContactsNamed(ctx context.Context, t *testing.T, e *dedupeEnv, name string) int {
	t.Helper()
	var found int
	err := e.store.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT count(*) FROM contact WHERE full_name = $1`, name).Scan(&found)
	})
	if err != nil {
		t.Fatalf("counting contacts: %v", err)
	}
	return found
}

func statedProfileURL(social *map[string]any) string {
	if social == nil {
		return ""
	}
	value, ok := (*social)[profileURLField].(string)
	if !ok {
		return ""
	}
	return value
}

func TestQuickCaptureRequiresAReachableContact(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	_, err := e.store.QuickCapture(e.as(), QuickCaptureInput{FullName: "Name Only"})
	if err == nil {
		t.Fatal("a name-only manual contact was created")
	}
	var detailed *httperr.DetailedError
	if !errors.As(err, &detailed) || len(detailed.Fields) != 1 || detailed.Fields[0].Code != "contact_channel_required" {
		t.Fatalf("expected the channel validation error, got %v", err)
	}
}

func TestAnAddressTypedByHandCountsAsCorrespondence(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()

	quick, err := e.store.QuickCapture(ctx, QuickCaptureInput{
		FullName: "Typed Quick", Email: new("typed-quick@example.test"),
	})
	if err != nil {
		t.Fatalf("quick capture: %v", err)
	}
	created, err := e.store.CreateContact(ctx, CreateContactInput{
		FullName: "Typed Full", Source: "manual",
		Emails: contactEmailInputs(&[]contactsapi.ContactEmailInput{{Email: "typed-full@example.test", IsPrimary: new(true)}}),
	})
	if err != nil {
		t.Fatalf("create contact: %v", err)
	}
	edited, err := e.store.CreateContact(ctx, CreateContactInput{FullName: "Typed Later", Source: "manual"})
	if err != nil {
		t.Fatalf("seed contact to edit: %v", err)
	}
	if _, err := e.store.UpdateContact(ctx, ids.From[ids.ContactKind](ids.UUID(edited.Id)), UpdateContactInput{
		Emails: contactEmailInputs(&[]contactsapi.ContactEmailInput{{Email: "typed-later@example.test", IsPrimary: new(true)}}),
	}); err != nil {
		t.Fatalf("add an address: %v", err)
	}

	for route, contactID := range map[string]ids.UUID{
		"quick capture":  ids.UUID(quick.Contact.Id),
		"create contact": ids.UUID(created.Id),
		"update contact": ids.UUID(edited.Id),
	} {
		var counts bool
		if err := e.store.tx(ctx, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx,
				`SELECT from_correspondence FROM contact_email WHERE contact_id = $1`, contactID).Scan(&counts)
		}); err != nil {
			t.Fatalf("%s: reading the stored address: %v", route, err)
		}
		if !counts {
			t.Errorf("%s: from_correspondence = false, want true", route)
		}
	}
}
