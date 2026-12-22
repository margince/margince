// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package recordaccess

// The provenance filter that makes AI-created records findable
// (ADR-0075/A121 §3a): captured_by_kind=agent IS the review list, the filter
// never becomes the only view, and it composes with row scope rather than
// widening it.

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// seatContactCapturedBy plants one contact with an explicit creator, which is the
// only thing this filter reads.
func seatContactCapturedBy(t *testing.T, e *recordfixture.Env, fullName, capturedBy string) {
	t.Helper()
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `
			INSERT INTO contact (id, owner_id, full_name, source, captured_by)
			VALUES ($1, $2, $3, 'test', $4)`, ids.NewV7(), e.Rep1, fullName, capturedBy)
		return err
	}); err != nil {
		t.Fatalf("seeding %s: %v", fullName, err)
	}
}

func TestCapturedByKindSelectsWhoCreatedTheRecord(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	ctx := e.As(e.Rep1, nil, testworkspace.AdminPerms)
	store := contacts.NewStore(e.DB())

	// One of each creator the write paths stamp, plus one whose prefix is in no
	// enum value at all — the case that decides whether a filter can quietly
	// become the only view.
	seatContactCapturedBy(t, e, "Agent Made", "agent:capture_counterparty_verdict")
	seatContactCapturedBy(t, e, "Human Made", "human:"+e.Rep1.String())
	seatContactCapturedBy(t, e, "Connector Made", "connector:gmail")
	seatContactCapturedBy(t, e, "System Made", "system:migration-0105")
	seatContactCapturedBy(t, e, "Unclassified", "legacy-import")

	names := func(kind *string) []string {
		t.Helper()
		got, _, err := store.ListContacts(ctx, contacts.ListContactsInput{CapturedByKind: kind})
		if err != nil {
			t.Fatalf("ListContacts: %v", err)
		}
		out := make([]string, 0, len(got))
		for _, p := range got {
			out = append(out, p.FullName)
		}
		return out
	}
	only := func(list []string, want string) bool { return len(list) == 1 && list[0] == want }

	agent := "agent"
	if got := names(&agent); !only(got, "Agent Made") {
		t.Fatalf("captured_by_kind=agent returned %v, want exactly the AI-created record", got)
	}
	for kind, want := range map[string]string{
		"human":     "Human Made",
		"connector": "Connector Made",
		"system":    "System Made",
	} {
		if got := names(&kind); !only(got, want) {
			t.Errorf("captured_by_kind=%s returned %v, want exactly %q", kind, got, want)
		}
	}

	// The unfiltered list is the complete one. A row whose prefix matches no
	// enum value is reachable there and only there — a filter that dropped it
	// from BOTH views would hide records nobody could then find.
	if got := names(nil); len(got) != 5 {
		t.Fatalf("the unfiltered list returned %d rows, want all 5 including the unclassified one: %v", len(got), got)
	}
}

// Authorization outranks the parameter check. A caller who may not read this
// object must get the authorization answer whatever they typed — if a bad enum
// value answered first, the endpoint would tell an unauthorized caller which
// values it accepts, and confirm the object exists while doing it.
func TestCapturedByKindIsRefusedOnlyAfterAuthorization(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	store := contacts.NewStore(e.DB())

	// A rep may read contacts but NOT companies, so the company list is
	// the natural unauthorized caller here.
	bogus := "not-a-kind"
	_, _, err := store.ListCompanies(e.As(e.Rep1, nil, testworkspace.RepPerms),
		contacts.ListCompaniesInput{CapturedByKind: &bogus})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("ListCompanies err = %v, want the permission denial — the enum check must not answer before authorization", err)
	}

	// With the read granted, the same value is refused on its own merits.
	_, _, err = store.ListCompanies(e.As(e.Rep1, nil, testworkspace.AdminPerms),
		contacts.ListCompaniesInput{CapturedByKind: &bogus})
	if err == nil {
		t.Fatal("an unknown provenance kind was accepted once the caller could read")
	}
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("ListCompanies err = %v, want the validation refusal for an authorized caller", err)
	}
}

func TestCapturedByKindNarrowsRowScopeAndNeverWidensIt(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	store := contacts.NewStore(e.DB())

	// An AI-created contact capture-private to Rep3, who sits in the other team.
	// Ownership alone hides no contact from another seat; visibility='owner' is
	// the state that still keeps the row out of Rep1's read scope.
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `
			INSERT INTO contact (id, owner_id, full_name, source, captured_by, visibility)
			VALUES ($1, $2, 'Other Team AI Record', 'test', 'agent:capture_counterparty_verdict', 'owner')`, ids.NewV7(), e.Rep3)
		return err
	}); err != nil {
		t.Fatalf("seeding: %v", err)
	}

	// Rep1 asks for the review list on his own scope. The filter selects WHICH
	// rows of what he may already see; it is not a way to see more.
	agent := "agent"
	got, _, err := store.ListContacts(e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.RepPerms),
		contacts.ListContactsInput{CapturedByKind: &agent})
	if err != nil {
		t.Fatalf("ListContacts: %v", err)
	}
	for _, p := range got {
		if p.FullName == "Other Team AI Record" {
			t.Fatal("the provenance filter returned a record outside the caller's row scope — a filter must narrow, never widen")
		}
	}
}

// seatConnectorCompany plants one company the Gmail CONNECTOR created — the
// only creator these cases need, because the whole point is that an AI wrote
// into a record it did not create.
func seatConnectorCompany(t *testing.T, e *recordfixture.Env, name, nameSource string) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `
			INSERT INTO company (id, owner_id, display_name, name_source, source, captured_by)
			VALUES ($1, $2, $3, $4, 'test', 'connector:gmail')`, id, e.Rep1, name, nameSource)
		return err
	}); err != nil {
		t.Fatalf("seeding %s: %v", name, err)
	}
	return id
}

// agentCtx is an agent identity on a system principal — the shape every AI task
// in this product runs under (the deep-read worker, the counterparty verdict).
// actor_type is 'system'; the identity that matters is actor_id.
func agentCtx(e *recordfixture.Env) context.Context {
	return principal.WithActor(e.As(e.Rep1, nil, testworkspace.AdminPerms), principal.Principal{
		Type: principal.PrincipalSystem, ID: "agent:deepread", UserID: e.Rep1, OnBehalfOf: e.Rep1,
	})
}

// The case a record-level provenance filter gets wrong, and the reason
// ai_written exists. Gmail capture mints the company, so captured_by says
// `connector:gmail` — and then the AI writes into it. Asking "who created it"
// answers `connector` and hides exactly the record somebody needs to check.
//
// Every write below goes through the real store, so the audit rows the
// predicate reads are the ones production would leave.
func TestAiWrittenFindsRecordsTheConnectorMadeAndTheAiFilled(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	adminCtx := e.As(e.Rep1, nil, testworkspace.AdminPerms)
	store := contacts.NewStore(e.DB())

	filled := seatConnectorCompany(t, e, "Acme Filled", "domain")
	industry := "Robotics"
	if _, err := store.UpdateCompany(agentCtx(e), ids.From[ids.CompanyKind](filled),
		contacts.UpdateCompanyInput{Industry: &industry}); err != nil {
		t.Fatalf("agent enrichment write: %v", err)
	}
	// Connector-made, connector-named, no AI ever near it.
	seatConnectorCompany(t, e, "Gamma Untouched", "domain")

	names := func(ai *bool) []string {
		t.Helper()
		got, _, err := store.ListCompanies(adminCtx, contacts.ListCompaniesInput{AiWritten: ai})
		if err != nil {
			t.Fatalf("ListCompanies: %v", err)
		}
		out := make([]string, 0, len(got))
		for _, o := range got {
			out = append(out, o.DisplayName)
		}
		return out
	}
	has := func(list []string, want string) bool {
		return slices.Contains(list, want)
	}

	yes, no := true, false
	if touched := names(&yes); !has(touched, "Acme Filled") || has(touched, "Gamma Untouched") {
		t.Fatalf("ai_written=true returned %v, want the connector-made company an AI wrote into and not the untouched one", touched)
	}
	// The complement is the complement.
	if untouched := names(&no); !has(untouched, "Gamma Untouched") || has(untouched, "Acme Filled") {
		t.Fatalf("ai_written=false returned %v, want exactly the records ai_written=true did not", untouched)
	}

	// And the record-level filter still answers its own, narrower question:
	// neither of these was CREATED by an AI.
	agent := "agent"
	if got, _, err := store.ListCompanies(adminCtx,
		contacts.ListCompaniesInput{CapturedByKind: &agent}); err != nil || len(got) != 0 {
		t.Fatalf("captured_by_kind=agent returned %d companies (err %v), want 0 — the connector created both", len(got), err)
	}
}

// An agent updates an ORDINARY column — no enrichment table, no rename.
//
// The write is driven through the real store under a real agent principal, so
// what the filter reads is the audit row production would leave. A test that
// seeds the row it then asserts on proves the query can read a table and
// nothing about whether the system writes one.
func TestAiWrittenCatchesAnAgentUpdatingAnOrdinaryColumn(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	store := contacts.NewStore(e.DB())
	company := seatConnectorCompany(t, e, "Delta Industries", "domain")

	industry := "Robotics"
	if _, err := store.UpdateCompany(agentCtx(e), ids.From[ids.CompanyKind](company),
		contacts.UpdateCompanyInput{Industry: &industry}); err != nil {
		t.Fatalf("agent update: %v", err)
	}

	yes := true
	got, _, err := store.ListCompanies(e.As(e.Rep1, nil, testworkspace.AdminPerms),
		contacts.ListCompaniesInput{AiWritten: &yes})
	if err != nil {
		t.Fatalf("ListCompanies: %v", err)
	}
	for _, o := range got {
		if o.DisplayName == "Delta Industries" {
			return
		}
	}
	t.Fatalf("ai_written=true returned %v, missing the company whose ordinary column an agent updated — a review list that only knows about enrichment tables is not a review list", got)
}
