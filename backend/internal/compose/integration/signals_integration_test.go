// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The warm-room signal spine under real Postgres (B-E08.1–.4, features/07
// §9, data-model §12.5). The invariants proven here are the ones the epic
// encodes rather than promises: a signal's row scope follows its subject
// record (existence-hiding across owners); the resolver attributes at
// COMPANY level, links a contact only under a recorded consent grant, never
// creates a contact row, and drops what it cannot attribute; the warm/cold
// join answers with evidence over our own contact graph; the intro path is
// a proposal that mutates nothing; and every mutation writes the audit +
// outbox pair in one transaction.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// signalStrengthAdapter bridges contacts's §4 strength to the signals seam,
// exactly as compose.signalStrength does in production — the module never
// imports its sibling.
type signalStrengthAdapter struct{ contacts *contacts.Store }

func (a signalStrengthAdapter) ContactStrength(ctx context.Context, id ids.ContactID, now time.Time) (signals.RelationshipStrength, error) {
	rs, err := a.contacts.ContactStrength(ctx, id, now)
	if err != nil {
		return signals.RelationshipStrength{}, err
	}
	return signals.RelationshipStrength{Strength: rs.Strength, Bucket: rs.Bucket}, nil
}

func signalStore(e *SearchEnv) *signals.Store {
	return signals.NewStore(e.DB(), signalStrengthAdapter{contacts: contacts.NewStore(e.DB())})
}

// signalActor is a full-scope human over the entities the warm room reads
// and writes; scope selects own/team/all row visibility.
//
// `relationship` is in the list because the warm/cold verdict IS the edge: it
// answers "does anyone we know work there", which is a fact about the pair.
// Without the grant Warmth refuses rather than reporting cold — refusing is the
// honest answer, since a cold verdict reached by not being allowed to look for
// warmth would be a false one.
func signalActor(e *SearchEnv, user ids.UUID, scope principal.RowScope, teams []ids.UUID) context.Context {
	grants := map[string]principal.ObjectGrant{}
	for _, o := range []string{"signal", "contact", "company", "deal", "lead", "relationship"} {
		grants[o] = principal.ObjectGrant{Read: true, Create: true, Update: true, Delete: true}
	}
	ctx := context.Background()
	// The HTTP layer mints one correlation id per request; the store's Emit
	// needs it in scope to link the audit row and outbox envelope into one
	// trace, so a direct store call in a test must bind it too.
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user,
		TeamIDs:     teams,
		Permissions: principal.Permissions{Objects: grants, RowScope: scope},
	})
}

func (e *SearchEnv) adminSignals() context.Context {
	return signalActor(e, ids.NewV7(), principal.RowScopeAll, nil)
}

func contactCount(t *testing.T, owner *pgx.Conn) int {
	t.Helper()
	var n int
	if err := owner.QueryRow(context.Background(),
		`SELECT count(*) FROM contact`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// seedCompanyWithDomain plants a company (owned by rep1) and a
// registered domain the resolver's domain index can match.
func (e *SearchEnv) seedCompanyWithDomain(t *testing.T, name, domain string) ids.UUID {
	t.Helper()
	companyID := e.SeedID(t,
		`INSERT INTO company (id, display_name, owner_id, source, captured_by)
		 VALUES ($1, $2, $3, 'manual', 'human:x')`, name, e.Rep1)
	if _, err := e.Owner.Exec(context.Background(),
		`INSERT INTO company_domain (id, company_id, domain, source, captured_by)
		 VALUES ($1, $2, $3, 'manual', 'human:x')`, ids.NewV7(), companyID, domain); err != nil {
		t.Fatal(err)
	}
	return companyID
}

// seedEmployedContact plants a contact (owned by rep1) with a work email
// and a current employment edge at the company — the shape the prior-interaction
// match and the warm/cold join both read.
func (e *SearchEnv) seedEmployedContact(t *testing.T, companyID ids.UUID, name, email string) ids.UUID {
	t.Helper()
	contactID := e.SeedID(t,
		`INSERT INTO contact (id, full_name, owner_id, source, captured_by)
		 VALUES ($1, $2, $3, 'manual', 'human:x')`, name, e.Rep1)
	if _, err := e.Owner.Exec(context.Background(),
		`INSERT INTO contact_email (id, contact_id, email, is_primary, source, captured_by)
		 VALUES ($1, $2, $3, true, 'manual', 'human:x')`, ids.NewV7(), contactID, email); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Owner.Exec(context.Background(),
		`INSERT INTO relationship (id, kind, contact_id, company_id, source, captured_by)
		 VALUES ($1, 'employment', $2, $3, 'manual', 'human:x')`,
		ids.NewV7(), contactID, companyID); err != nil {
		t.Fatal(err)
	}
	return contactID
}

// grantConsent records a granted consent for the contact, so the resolver's
// consent gate opens for the contact link.
func (e *SearchEnv) grantConsent(t *testing.T, contactID ids.UUID) {
	t.Helper()
	purposeID := ids.NewV7()
	if _, err := e.Owner.Exec(context.Background(),
		`INSERT INTO consent_purpose (id, key, label) VALUES ($1, 'outreach', 'Outreach')`,
		purposeID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Owner.Exec(context.Background(),
		`INSERT INTO contact_consent (id, contact_id, purpose_id, state, source)
		 VALUES ($1, $2, $3, 'granted', 'manual')`, ids.NewV7(), contactID, purposeID); err != nil {
		t.Fatal(err)
	}
}

func createRaw(t *testing.T, store *signals.Store, ctx context.Context, rawRef string) ids.SignalID {
	t.Helper()
	sig, err := store.CreateSignal(ctx, signals.CreateSignalInput{
		Kind: "buying_intent", SourceChannel: "inbound", RawRef: &rawRef,
		Summary: "inbound interest", Source: "api",
	})
	if err != nil {
		t.Fatalf("create raw signal: %v", err)
	}
	return ids.From[ids.SignalKind](ids.UUID(sig.Id))
}

// A signal's visibility follows the record it is ABOUT: a signal on a
// contact another rep captured privately does not exist for a colleague (404,
// existence-hiding), while the captor sees it. A contact who is merely owned
// is readable by every seat with the grant, so capture privacy is what keeps
// the subject — and the signal — out of the colleague's row scope.
func TestSignalRowScopeFollowsSubjectEntity(t *testing.T) {
	t.Parallel()
	e := SetupSearch(t)
	store := signalStore(e)

	foreignContact := e.SeedID(t,
		`INSERT INTO contact (id, full_name, owner_id, source, captured_by)
		 VALUES ($1, 'Foreign Contact', $2, 'manual', 'human:x')`, e.Rep3)
	contactType := "contact"
	pid := ids.UUID(foreignContact)
	sig, err := store.CreateSignal(e.adminSignals(), signals.CreateSignalInput{
		Kind: "risk", EntityType: &contactType, EntityID: &pid,
		Summary: "subject-bound signal", Source: "manual",
	})
	if err != nil {
		t.Fatalf("admin create: %v", err)
	}
	// Made private once the signal exists: the admin who created it is not
	// the captor and could not bind a signal to a private subject.
	if _, err := e.Owner.Exec(context.Background(),
		`UPDATE contact SET visibility = 'owner' WHERE id = $1`, foreignContact); err != nil {
		t.Fatalf("capturing the subject privately: %v", err)
	}

	rep := signalActor(e, e.Rep1, principal.RowScopeTeam, []ids.UUID{e.Team1})
	if _, err := store.GetSignal(rep, ids.From[ids.SignalKind](ids.UUID(sig.Id)), 0); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("colleague's read of a private-subject signal = %v, want ErrNotFound (existence-hiding)", err)
	}
	captor := signalActor(e, e.Rep3, principal.RowScopeTeam, []ids.UUID{e.Team2})
	if _, err := store.GetSignal(captor, ids.From[ids.SignalKind](ids.UUID(sig.Id)), 0); err != nil {
		t.Fatalf("captor read of the same signal = %v, want it visible", err)
	}
}

// The resolver may attribute only to a company the caller can see:
// a rep resolving a signal whose only domain match is a company a colleague
// captured privately gets an unattributable drop, not a stamped
// resolved_company_id that would leak the private company's id/existence.
func TestResolverDoesNotAttributeToAnInvisibleCompany(t *testing.T) {
	t.Parallel()
	e := SetupSearch(t)
	store := signalStore(e)

	// A company (with a matching domain) captured privately by rep3 — outside
	// every other seat's row scope.
	foreignCompany := e.SeedID(t,
		`INSERT INTO company (id, display_name, owner_id, visibility, source, captured_by)
		 VALUES ($1, 'Foreign Co', $2, 'owner', 'manual', 'human:x')`, e.Rep3)
	if _, err := e.Owner.Exec(context.Background(),
		`INSERT INTO company_domain (id, company_id, domain, source, captured_by)
		 VALUES ($1, $2, 'foreign.example', 'manual', 'human:x')`, ids.NewV7(), ids.UUID(foreignCompany)); err != nil {
		t.Fatal(err)
	}

	// The raw signal carries no subject entity, so a team-scoped rep can
	// see and resolve it — the gate must bite on the ATTRIBUTION, not the read.
	admin := e.adminSignals()
	sigID := createRaw(t, store, admin, "inbound:hi@foreign.example")

	rep := signalActor(e, e.Rep1, principal.RowScopeTeam, []ids.UUID{e.Team1})
	resolved, err := store.Resolve(rep, sigID)
	if err != nil {
		t.Fatalf("resolve by team-scoped rep: %v", err)
	}
	if string(resolved.ResolutionState) != "dropped" {
		t.Fatalf("resolution_state = %q, want dropped (the only match is invisible)", resolved.ResolutionState)
	}
	if resolved.ResolvedCompanyId != nil {
		t.Fatalf("resolved_company_id = %v, want nil — an invisible company must never be stamped", resolved.ResolvedCompanyId)
	}

	// The captor, who CAN see the company, resolves the same class of signal to it.
	captor := signalActor(e, e.Rep3, principal.RowScopeTeam, []ids.UUID{e.Team2})
	captorSig := createRaw(t, store, admin, "inbound:hi@foreign.example")
	captorResolved, err := store.Resolve(captor, captorSig)
	if err != nil {
		t.Fatalf("captor resolve: %v", err)
	}
	if captorResolved.ResolvedCompanyId == nil || ids.UUID(*captorResolved.ResolvedCompanyId) != ids.UUID(foreignCompany) {
		t.Fatalf("captor resolved_company_id = %v, want %v", captorResolved.ResolvedCompanyId, ids.UUID(foreignCompany))
	}
}

// Domain match with no known contact: the signal resolves to the
// company and stays company-level — no contact link, and no contact
// row is invented.
func TestResolverAttributesToCompanyWithoutCreatingAContact(t *testing.T) {
	t.Parallel()
	e := SetupSearch(t)
	store := signalStore(e)
	companyID := e.seedCompanyWithDomain(t, "Acme", "acme.example")

	before := contactCount(t, e.Owner)
	admin := e.adminSignals()
	sigID := createRaw(t, store, admin, "inbound:hello@acme.example")

	resolved, err := store.Resolve(admin, sigID)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if string(resolved.ResolutionState) != "resolved" {
		t.Fatalf("resolution_state = %q, want resolved", resolved.ResolutionState)
	}
	if resolved.ResolvedCompanyId == nil || ids.UUID(*resolved.ResolvedCompanyId) != companyID {
		t.Fatalf("resolved_company_id = %v, want %v", resolved.ResolvedCompanyId, companyID)
	}
	if resolved.ResolvedContactId != nil {
		t.Fatalf("resolved_contact_id = %v, want nil (no consented contact)", resolved.ResolvedContactId)
	}
	if after := contactCount(t, e.Owner); after != before {
		t.Fatalf("contact count %d → %d — the resolver must NEVER create a contact", before, after)
	}
}

// A contact link is set only where the match holds AND a consent grant is
// on record; a matching contact WITHOUT consent stays company-level.
func TestResolverContactLinkIsConsentGated(t *testing.T) {
	t.Parallel()
	e := SetupSearch(t)
	store := signalStore(e)
	admin := e.adminSignals()

	// Consented contact → linked.
	companyA := e.seedCompanyWithDomain(t, "Consenting Co", "consent.example")
	contact := e.seedEmployedContact(t, companyA, "Sam Consent", "sam@consent.example")
	e.grantConsent(t, contact)
	withConsent := createRaw(t, store, admin, "inbound:sam@consent.example")
	got, err := store.Resolve(admin, withConsent)
	if err != nil {
		t.Fatalf("resolve consented: %v", err)
	}
	if got.ResolvedContactId == nil || ids.UUID(*got.ResolvedContactId) != contact {
		t.Fatalf("resolved_contact_id = %v, want %v (consent on record)", got.ResolvedContactId, contact)
	}

	// Matching contact, no consent → company only.
	companyB := e.seedCompanyWithDomain(t, "Silent Co", "silent.example")
	e.seedEmployedContact(t, companyB, "Pat Silent", "pat@silent.example")
	noConsent := createRaw(t, store, admin, "inbound:pat@silent.example")
	got, err = store.Resolve(admin, noConsent)
	if err != nil {
		t.Fatalf("resolve unconsented: %v", err)
	}
	if got.ResolvedCompanyId == nil || ids.UUID(*got.ResolvedCompanyId) != companyB {
		t.Fatalf("resolved_company_id = %v, want %v", got.ResolvedCompanyId, companyB)
	}
	if got.ResolvedContactId != nil {
		t.Fatalf("resolved_contact_id = %v, want nil (no consent grant)", got.ResolvedContactId)
	}
}

// An unattributable raw_ref is dropped with the reason on record — never
// kept as a contact-level dossier, never linked to anyone.
func TestResolverDropsTheUnattributable(t *testing.T) {
	t.Parallel()
	e := SetupSearch(t)
	store := signalStore(e)
	admin := e.adminSignals()

	before := contactCount(t, e.Owner)
	sigID := createRaw(t, store, admin, "inbound:nobody@nowhere.invalid")
	got, err := store.Resolve(admin, sigID)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if string(got.ResolutionState) != "dropped" {
		t.Fatalf("resolution_state = %q, want dropped", got.ResolutionState)
	}
	if got.ResolvedCompanyId != nil || got.ResolvedContactId != nil {
		t.Fatalf("dropped signal carries company=%v contact=%v, want both nil", got.ResolvedCompanyId, got.ResolvedContactId)
	}
	if after := contactCount(t, e.Owner); after != before {
		t.Fatalf("contact count changed on a dropped signal (%d → %d)", before, after)
	}
}

// The installation's own company is never a signal subject, on any of the
// resolver's match arms. The prior-interaction arm is the one that has to be
// asked directly: our own staff are employed at the anchor, so a colleague
// writing from an address on no registered domain matches it and nothing else
// (ADR-0082/A127).
func TestResolverNeverAttributesToTheOwnCompany(t *testing.T) {
	t.Parallel()
	e := SetupSearch(t)
	store := signalStore(e)
	admin := e.adminSignals()

	anchor := e.SeedID(t,
		`INSERT INTO company (id, display_name, owner_id, is_anchor, source, captured_by)
		 VALUES ($1, $2, $3, true, 'manual', 'human:x')`, "Our Own Company", e.Rep1)
	colleague := e.seedEmployedContact(t, anchor, "Robin Colleague", "robin@private.invalid")
	e.grantConsent(t, colleague)

	// Each arm gets its own raw_ref, chosen so only that arm can match: an
	// address on no registered domain reaches the prior-interaction arm alone,
	// and a bare company name reaches the exact-name arm alone.
	for _, tc := range []struct {
		arm    string
		rawRef string
	}{
		{"prior_interaction", "inbound:robin@private.invalid"},
		{"name", "inbound:Our Own Company"},
	} {
		got, err := store.Resolve(admin, createRaw(t, store, admin, tc.rawRef))
		if err != nil {
			t.Fatalf("resolve via the %s arm: %v", tc.arm, err)
		}
		if string(got.ResolutionState) != "dropped" {
			t.Errorf("%s arm: resolution_state = %q, want dropped — the own company is not an account to hold signals about", tc.arm, got.ResolutionState)
		}
		if got.ResolvedCompanyId != nil {
			t.Errorf("%s arm: resolved_company_id = %v, want nil — the signal resolved to the installation's own company", tc.arm, got.ResolvedCompanyId)
		}
		if got.ResolvedContactId != nil {
			t.Errorf("%s arm: resolved_contact_id = %v, want nil — an unattributed signal links nobody", tc.arm, got.ResolvedContactId)
		}
	}
}

// The warm/cold branch classifies by our own contact graph: a company where
// we hold a live contact is warm (routes to the warm room) and answers
// with the contact evidence; a company with no contact is cold.
func TestWarmthClassifiesByOwnContactGraph(t *testing.T) {
	t.Parallel()
	e := SetupSearch(t)
	store := signalStore(e)
	admin := e.adminSignals()

	warmCompany := e.seedCompanyWithDomain(t, "Warm Co", "warm.example")
	contact := e.seedEmployedContact(t, warmCompany, "Wanda Warm", "wanda@warm.example")
	warmSig := createRaw(t, store, admin, "warm.example")
	if _, err := store.Resolve(admin, warmSig); err != nil {
		t.Fatalf("resolve warm: %v", err)
	}
	warmth, err := store.Warmth(admin, warmSig, time.Now().UTC())
	if err != nil {
		t.Fatalf("warmth: %v", err)
	}
	if !warmth.Warm || string(warmth.Routing) != "warm_room" {
		t.Fatalf("warm=%v routing=%q, want warm/warm_room", warmth.Warm, warmth.Routing)
	}
	if len(warmth.ContactIds) != 1 || ids.UUID(warmth.ContactIds[0]) != contact {
		t.Fatalf("contact evidence = %v, want [%v]", warmth.ContactIds, contact)
	}

	// Seed for its side effect only: the company must exist so cold.example
	// resolves to it, but the test asserts on the resolution, not the company.
	e.seedCompanyWithDomain(t, "Cold Co", "cold.example")
	coldSig := createRaw(t, store, admin, "cold.example")
	if _, err := store.Resolve(admin, coldSig); err != nil {
		t.Fatalf("resolve cold: %v", err)
	}
	cold, err := store.Warmth(admin, coldSig, time.Now().UTC())
	if err != nil {
		t.Fatalf("cold warmth: %v", err)
	}
	if cold.Warm || string(cold.Routing) != "cold_queue" {
		t.Fatalf("warm=%v routing=%q, want cold/cold_queue", cold.Warm, cold.Routing)
	}
}

// The intro path is a proposal: it names the route-in contact and drafts a
// message carrying the AI provenance notice, and it mutates nothing (the
// signal's version does not move).
func TestIntroPathProposesWithoutMutating(t *testing.T) {
	t.Parallel()
	e := SetupSearch(t)
	store := signalStore(e)
	admin := e.adminSignals()

	company := e.seedCompanyWithDomain(t, "Intro Co", "intro.example")
	contact := e.seedEmployedContact(t, company, "Ivy Intro", "ivy@intro.example")
	sigID := createRaw(t, store, admin, "intro.example")
	if _, err := store.Resolve(admin, sigID); err != nil {
		t.Fatalf("resolve: %v", err)
	}

	var versionBefore int64
	if err := e.Owner.QueryRow(context.Background(),
		`SELECT version FROM signal WHERE id = $1`, sigID).Scan(&versionBefore); err != nil {
		t.Fatal(err)
	}

	path, err := store.IntroPath(admin, sigID, time.Now().UTC())
	if err != nil {
		t.Fatalf("intro path: %v", err)
	}
	if ids.UUID(path.ContactId) != contact {
		t.Fatalf("intro contact = %v, want %v", path.ContactId, contact)
	}
	// This surface is the one that renders the notice INTO the body, so the body
	// must end with the very sentence the response reports beside it. Compared
	// against the response's own field rather than a spelling typed here: the
	// draft's language is resolved from the signal, and a copy of the sentence
	// in this file would be the copy the one-spelling gate cannot see.
	if !strings.HasSuffix(strings.TrimSpace(path.NextMove.DraftBody), path.NextMove.AiDisclosure) {
		t.Fatalf("draft body does not end with the provenance notice %q: %q",
			path.NextMove.AiDisclosure, path.NextMove.DraftBody)
	}

	var versionAfter int64
	if err := e.Owner.QueryRow(context.Background(),
		`SELECT version FROM signal WHERE id = $1`, sigID).Scan(&versionAfter); err != nil {
		t.Fatal(err)
	}
	if versionAfter != versionBefore {
		t.Fatalf("signal version moved %d → %d — intro path must mutate nothing", versionBefore, versionAfter)
	}
}

// Every mutation commits the audit + outbox pair in one transaction: a
// create emits signal.detected, a resolve emits signal.resolved, each with
// its audit row.
func TestSignalMutationsWriteTheAuditOutboxPair(t *testing.T) {
	t.Parallel()
	e := SetupSearch(t)
	store := signalStore(e)
	admin := e.adminSignals()
	e.seedCompanyWithDomain(t, "Audit Co", "audit.example")

	sigID := createRaw(t, store, admin, "audit.example")
	assertAuditAndOutbox(t, e, sigID, "create", "signal.detected")

	if _, err := store.Resolve(admin, sigID); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	assertAuditAndOutbox(t, e, sigID, "resolve", "signal.resolved")
}

func assertAuditAndOutbox(t *testing.T, e *SearchEnv, sigID ids.SignalID, action, eventType string) {
	t.Helper()
	var audits int
	if err := e.Owner.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_log WHERE entity_type = 'signal' AND entity_id = $1 AND action = $2`,
		sigID, action).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 1 {
		t.Fatalf("audit rows for %s = %d, want 1", action, audits)
	}
	var events int
	if err := e.Owner.QueryRow(context.Background(),
		`SELECT count(*) FROM event_outbox WHERE envelope->>'type' = $1 AND envelope->'entity'->>'id' = $2::text`,
		eventType, sigID).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if events != 1 {
		t.Fatalf("outbox rows for %s = %d, want 1", eventType, events)
	}
}
