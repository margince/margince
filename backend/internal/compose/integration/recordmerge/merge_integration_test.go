// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package recordmerge

// The features/01 §1.3 two-record merge acceptance criteria, against the
// real migrated Postgres: non-lossy relink with zero orphaned references,
// primary-slot demotion, fill-only survivorship, the restrictive consent
// rule, company hierarchy reparenting + the 1:1 partner extension, and the
// self / already-merged / dead-target error paths.

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/recordmerge"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestMergeContact_relinkSurvivorshipAndReferentialIntegrity(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	admin := e.Admin()

	firstAda := "Ada"
	source, err := e.Contacts.CreateContact(admin, contacts.CreateContactInput{
		FullName: "Ada Source", FirstName: &firstAda, Source: "manual",
		Emails: []contacts.ContactEmailInput{{Email: "ada.work@x.test", EmailType: "work", IsPrimary: true}},
	})
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	target, err := e.Contacts.CreateContact(admin, contacts.CreateContactInput{
		FullName: "Ada Target", Source: "manual",
		Emails: []contacts.ContactEmailInput{{Email: "ada.other@x.test", EmailType: "work", IsPrimary: true}},
	})
	if err != nil {
		t.Fatalf("create target: %v", err)
	}
	src, tgt := ids.From[ids.ContactKind](ids.UUID(source.Id)), ids.From[ids.ContactKind](ids.UUID(target.Id))

	survivor, err := e.Contacts.MergeContact(admin, src, tgt, nil)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if ids.From[ids.ContactKind](ids.UUID(survivor.Id)) != tgt {
		t.Fatalf("survivor = %s, want the target %s", survivor.Id, tgt)
	}

	// Referential integrity: nothing LIVE still points at the merged-away
	// source (the source row itself keeps merged_into_id, that is the
	// redirect and expected).
	if n := e.WsCount(t, `SELECT count(*) FROM contact_email WHERE contact_id = $1`, src); n != 0 {
		t.Errorf("%d emails still point at the merged-away source", n)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM contact_email WHERE contact_id = $1`, tgt); n != 2 {
		t.Errorf("survivor has %d emails, want both relinked", n)
	}
	// Primary demotion: one primary email survives on B.
	if n := e.WsCount(t, `SELECT count(*) FROM contact_email WHERE contact_id = $1 AND is_primary AND archived_at IS NULL`, tgt); n != 1 {
		t.Errorf("survivor has %d primary emails, want exactly 1 (A's must demote)", n)
	}

	// Fill-only survivorship: B had no first_name, so it takes A's.
	after, err := e.Contacts.GetContact(admin, tgt, storekit.LiveOnly)
	if err != nil {
		t.Fatalf("read survivor: %v", err)
	}
	if after.FirstName == nil || *after.FirstName != "Ada" {
		t.Errorf("survivor first_name = %v, want the filled 'Ada'", after.FirstName)
	}

	// The source is archived with a one-hop redirect and no longer live.
	if _, err := e.Contacts.GetContact(admin, src, storekit.LiveOnly); err == nil {
		t.Error("merged-away source still reads as live")
	}
	archived, err := e.Contacts.GetContact(admin, src, storekit.IncludeArchived)
	if err != nil {
		t.Fatalf("read archived source: %v", err)
	}
	if archived.MergedIntoId == nil || ids.From[ids.ContactKind](ids.UUID(*archived.MergedIntoId)) != tgt {
		t.Errorf("source merged_into_id = %v, want the target %s", archived.MergedIntoId, tgt)
	}
}

// The primary slot is per contact. A source primary of another type than the
// target's does not become a second primary. A target with none takes the
// source's.
func TestMergeContact_keepsOnePrimaryAcrossTypes(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	admin := e.Admin()

	create := func(name string, emails ...contacts.ContactEmailInput) ids.UUID {
		t.Helper()
		c, err := e.Contacts.CreateContact(admin, contacts.CreateContactInput{FullName: name, Source: "manual", Emails: emails})
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		return ids.UUID(c.Id)
	}
	source := create("Primary Source",
		contacts.ContactEmailInput{Email: "src.work@x.test", EmailType: "work", IsPrimary: true})
	target := create("Primary Target",
		contacts.ContactEmailInput{Email: "tgt.home@x.test", EmailType: "personal", IsPrimary: true})
	bare := create("Primary Bare", contacts.ContactEmailInput{Email: "bare.home@x.test", EmailType: "personal"})
	if _, err := e.Contacts.UpdateContact(admin, ids.From[ids.ContactKind](bare), contacts.UpdateContactInput{
		Emails: []contacts.ContactEmailInput{},
	}); err != nil {
		t.Fatalf("emptying the bare contact: %v", err)
	}

	if _, err := e.Contacts.MergeContact(admin, ids.From[ids.ContactKind](source), ids.From[ids.ContactKind](target), nil); err != nil {
		t.Fatalf("merge into a target with a primary of another type: %v", err)
	}
	if got := e.WsScalar(t, `SELECT string_agg(email, ',') FROM contact_email WHERE contact_id = $1 AND is_primary AND archived_at IS NULL`, target); got != "tgt.home@x.test" {
		t.Errorf("survivor primaries = %q, want only the target's own", got)
	}

	source2 := create("Primary Source Two",
		contacts.ContactEmailInput{Email: "src2.work@x.test", EmailType: "work", IsPrimary: true})
	if _, err := e.Contacts.MergeContact(admin, ids.From[ids.ContactKind](source2), ids.From[ids.ContactKind](bare), nil); err != nil {
		t.Fatalf("merge into a target with no address: %v", err)
	}
	if got := e.WsScalar(t, `SELECT string_agg(email, ',') FROM contact_email WHERE contact_id = $1 AND is_primary AND archived_at IS NULL`, bare); got != "src2.work@x.test" {
		t.Errorf("survivor primaries = %q, want the source's", got)
	}
}

func TestMergeContact_consentMergesRestrictively(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	admin := e.Admin()

	source := e.SeedContact(t, "Consent Source", nil)
	target := e.SeedContact(t, "Consent Target", nil)

	// One shared purpose; the source WITHDREW, the target GRANTED. The
	// restrictive rule says a merge may only ever REDUCE what the workspace
	// may do: A's withdrawal propagates to B, so the survivor ends up
	// withdrawn — never the other way round.
	purpose := ids.NewV7()
	e.WsExec(t, `INSERT INTO consent_purpose (id, key, label) VALUES ($1, 'marketing', 'Marketing')`, purpose)
	e.WsExec(t, `INSERT INTO contact_consent (contact_id, purpose_id, state) VALUES ($1, $2, 'withdrawn')`, source, purpose)
	e.WsExec(t, `INSERT INTO contact_consent (contact_id, purpose_id, state) VALUES ($1, $2, 'granted')`, target, purpose)

	if _, err := e.Contacts.MergeContact(admin, ids.From[ids.ContactKind](source), ids.From[ids.ContactKind](target), nil); err != nil {
		t.Fatalf("merge: %v", err)
	}

	var state string
	ctx := context.Background()
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT state FROM contact_consent WHERE contact_id = $1 AND purpose_id = $2`, target, purpose).Scan(&state)
	}); err != nil {
		t.Fatalf("read survivor consent: %v", err)
	}
	if state != "withdrawn" {
		t.Errorf("survivor consent = %q, want withdrawn (a merge only ever tightens)", state)
	}
	// The source's consent row folded in, none left behind.
	if n := e.WsCount(t, `SELECT count(*) FROM contact_consent WHERE contact_id = $1`, source); n != 0 {
		t.Errorf("%d consent rows still point at the merged-away source", n)
	}
}

func TestMergeCompany_hierarchyReparenting(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	admin := e.Admin()

	source, err := e.Contacts.CreateCompany(admin, contacts.CreateCompanyInput{DisplayName: "Acme Source", Source: "manual"})
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	target, err := e.Contacts.CreateCompany(admin, contacts.CreateCompanyInput{DisplayName: "Acme Target", Source: "manual"})
	if err != nil {
		t.Fatalf("create target: %v", err)
	}
	srcID, tgtID := ids.From[ids.CompanyKind](ids.UUID(source.Id)), ids.From[ids.CompanyKind](ids.UUID(target.Id))
	// A child sits under the source.
	child, err := e.Contacts.CreateCompany(admin, contacts.CreateCompanyInput{
		DisplayName: "Acme Child", ParentCompanyID: &srcID, Source: "manual",
	})
	if err != nil {
		t.Fatalf("create child: %v", err)
	}

	if _, err := e.Contacts.MergeCompany(admin, srcID, tgtID, nil); err != nil {
		t.Fatalf("merge: %v", err)
	}

	// The child is re-homed under the survivor.
	got, err := e.Contacts.GetCompany(admin, ids.From[ids.CompanyKind](ids.UUID(child.Id)), storekit.LiveOnly)
	if err != nil {
		t.Fatalf("read child: %v", err)
	}
	if got.ParentCompanyId == nil || ids.From[ids.CompanyKind](ids.UUID(*got.ParentCompanyId)) != tgtID {
		t.Errorf("child parent = %v, want the survivor %s", got.ParentCompanyId, tgtID)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM company WHERE parent_company_id = $1`, srcID); n != 0 {
		t.Errorf("%d companies still parented on the merged-away source", n)
	}
}

func TestMergeCompany_partnerExtensionMovesIntoVacancy(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	admin := e.Admin()

	source, err := e.Contacts.CreateCompany(admin, contacts.CreateCompanyInput{DisplayName: "Partner Source", Source: "manual"})
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	target, err := e.Contacts.CreateCompany(admin, contacts.CreateCompanyInput{DisplayName: "Plain Target", Source: "manual"})
	if err != nil {
		t.Fatalf("create target: %v", err)
	}
	srcID, tgtID := ids.From[ids.CompanyKind](ids.UUID(source.Id)), ids.From[ids.CompanyKind](ids.UUID(target.Id))
	// The source carries the partner program; the target has none.
	e.WsExec(t, `INSERT INTO partner (company_id, relationship_stage, captured_by) VALUES ($1, 'research', 'human:test')`, srcID)
	e.WsExec(t, `INSERT INTO company_relationship_type (company_id, relationship_type, source, captured_by)
		VALUES ($1, 'partner', 'manual', 'human:test')`, srcID)

	if _, err := e.Contacts.MergeCompany(admin, srcID, tgtID, nil); err != nil {
		t.Fatalf("merge: %v", err)
	}

	// The 1:1 extension moved into the vacancy, and the survivor carries the
	// partner relationship type — the invariant ADR-0079 moved off
	// classification and now enforces in both directions.
	if n := e.WsCount(t, `SELECT count(*) FROM partner WHERE company_id = $1`, tgtID); n != 1 {
		t.Errorf("survivor has %d partner rows, want the moved 1", n)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM partner WHERE company_id = $1`, srcID); n != 0 {
		t.Errorf("%d partner rows still point at the merged-away source", n)
	}
	got, err := e.Contacts.GetCompany(admin, tgtID, storekit.LiveOnly)
	if err != nil {
		t.Fatalf("read survivor: %v", err)
	}
	types := []string{}
	if got.RelationshipTypes != nil {
		for _, relType := range *got.RelationshipTypes {
			types = append(types, string(relType))
		}
	}
	if !slices.Contains(types, "partner") {
		t.Errorf("survivor carries %v, want partner among them", types)
	}
}

func TestMerge_errorPaths(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	admin := e.Admin()

	a := e.SeedContact(t, "A", nil)
	b := e.SeedContact(t, "B", nil)
	c := e.SeedContact(t, "C", nil)

	// Self-merge.
	var selfErr *recordmerge.MergeSelfError
	if _, err := e.Contacts.MergeContact(admin, ids.From[ids.ContactKind](a), ids.From[ids.ContactKind](a), nil); !errors.As(err, &selfErr) {
		t.Fatalf("self-merge → %v, want recordmerge.MergeSelfError", err)
	}

	// First merge succeeds; a second merge OF the same source answers
	// AlreadyMerged with the redirect pointer.
	if _, err := e.Contacts.MergeContact(admin, ids.From[ids.ContactKind](a), ids.From[ids.ContactKind](b), nil); err != nil {
		t.Fatalf("first merge: %v", err)
	}
	var already *recordmerge.AlreadyMergedError
	if _, err := e.Contacts.MergeContact(admin, ids.From[ids.ContactKind](a), ids.From[ids.ContactKind](c), nil); !errors.As(err, &already) {
		t.Fatalf("re-merge of a merged-away source → %v, want recordmerge.AlreadyMergedError", err)
	} else if already.IntoID != b {
		t.Errorf("AlreadyMerged points at %s, want the first survivor %s", already.IntoID, b)
	}

	// Merging INTO a merged-away (archived) target is refused.
	var deadTarget *recordmerge.MergedTargetError
	if _, err := e.Contacts.MergeContact(admin, ids.From[ids.ContactKind](c), ids.From[ids.ContactKind](a), nil); !errors.As(err, &deadTarget) {
		t.Fatalf("merge into a dead target → %v, want recordmerge.MergedTargetError", err)
	}
}
