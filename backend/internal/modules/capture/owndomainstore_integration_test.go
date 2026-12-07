// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture_test

// The administrator's own-domain surface (CAP-WIRE-2a). What this set contains
// decides whether correspondence is stored, so its writes are proven against
// the real schema and the RBAC gate rather than a mock's bookkeeping.

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// adminOwnDomainContext binds an administrator who may change capture settings.
func adminOwnDomainContext(ctx context.Context, ws ids.UUID) context.Context {
	ctx = principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman,
		ID:   "human:" + ids.NewV7().String(),
		Permissions: principal.Permissions{
			RoleKeys: []string{"admin"},
			Objects: map[string]principal.ObjectGrant{
				"capture_settings": {Read: true, Update: true},
				"contact":          {Read: true},
			},
			RowScope: principal.RowScopeAll,
		},
	})
	return principal.WithCorrelationID(ctx, ids.NewV7())
}

// Returns the bound handle rather than the pool: the workspace it creates
// is the one every store in these tests runs as (ADR-0091 §9 step 3).
func ownDomainWorkspace(t *testing.T) (context.Context, *database.DB) {
	t.Helper()
	owner, pool := setupCaptureDB(t)
	ctx := context.Background()
	ws := ids.NewV7()
	if _, err := owner.Exec(ctx,
		`INSERT INTO installation_state (key, value) VALUES ('installation_company', jsonb_build_object('id', $1::uuid)) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, ws); err != nil {
		t.Fatalf("seeding workspace: %v", err)
	}
	return adminOwnDomainContext(ctx, ws), database.BindTo(pool, ids.From[ids.WorkspaceKind](ws))
}

func TestReaderAddressesBatchesTheLiveSeatRead(t *testing.T) {
	t.Parallel()
	ctx, db := ownDomainWorkspace(t)
	user := ids.NewV7()
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO app_user (id, email, display_name, status)
			VALUES ($1, 'reader <reader@example.test>', 'Reader', 'active')`, user)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	ctx = principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user})
	ctx, meter := database.WithStatementMeter(ctx)
	var addresses []string
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		addresses, err = capture.NewOwnDomainStore(db).ReaderAddressesTx(ctx, tx, user)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(addresses, "reader@example.test") {
		t.Errorf("reader addresses = %v, want the live seat's login", addresses)
	}
	if got := meter.Cost().Exchanges; got != 3 {
		t.Errorf("reader address read used %d pgx calls, want BEGIN, one batch, COMMIT", got)
	}
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		_, err := capture.NewOwnDomainStore(db).ReaderAddressesTx(ctx, tx, ids.NewV7())
		return err
	}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("another seat's addresses returned %v, want permission denied", err)
	}
	missing := ids.NewV7()
	ctx = principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalHuman, UserID: missing})
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		addresses, err = capture.NewOwnDomainStore(db).ReaderAddressesTx(ctx, tx, missing)
		return err
	}); err != nil || len(addresses) != 0 {
		t.Errorf("missing seat returned addresses %v, error %v", addresses, err)
	}
}

// An administrator adding a domain IS the human vouching for it, so it takes
// effect without a second confirmation — and it is what makes the drop fire.
func TestAnAdministratorsDomainIsVerifiedAndSuppressesMail(t *testing.T) {
	t.Parallel()
	ctx, db := ownDomainWorkspace(t)
	store := capture.NewOwnDomainStore(db)

	added, err := store.Add(ctx, "Acme.COM")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if added.Domain != "acme.com" {
		t.Errorf("stored domain = %q, want it folded to acme.com", added.Domain)
	}
	if !added.Verified || added.Source != "admin" {
		t.Errorf("stored source=%q verified=%v, want admin/true", added.Source, added.Verified)
	}

	// The consequence, not just the row: mail among that domain's addresses
	// stops being stored.
	// The sink runs as the connector, never as the human who configured it.
	company, err := db.Workspace(ctx)
	if err != nil {
		t.Fatalf("the installation has no workspace: %v", err)
	}
	ws := company.UUID
	sink := capture.NewSink(db)
	if _, err := sink.Upsert(mailSinkContext(context.Background(), ws),
		mailRecord("admin-dom-1", "boss@acme.com",
			"boss@acme.com", "rep@acme.com")); !isSkip(err) {
		t.Fatalf("after an admin registers acme.com the mail must be dropped: %v", err)
	}
}

// Adding a domain a mailbox already contributed confirms it rather than failing
// — that is the whole point of the candidate row.
func TestAddingACandidateDomainConfirmsIt(t *testing.T) {
	t.Parallel()
	ctx, db := ownDomainWorkspace(t)
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO workspace_email_domain (domain, source, verified)
			VALUES ('acme.com', 'mailbox', false)`)
		return err
	}); err != nil {
		t.Fatalf("seeding the candidate: %v", err)
	}
	store := capture.NewOwnDomainStore(db)

	added, err := store.Add(ctx, "acme.com")
	if err != nil {
		t.Fatalf("Add over a candidate: %v", err)
	}
	if !added.Verified || added.Source != "admin" {
		t.Errorf("source=%q verified=%v, want the candidate confirmed", added.Source, added.Verified)
	}
	list, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list.Domains) != 1 {
		t.Errorf("%d rows, want the one domain confirmed rather than duplicated", len(list.Domains))
	}
}

// Removing a domain stops the drop from the next message on.
func TestRemovingADomainLetsItsMailBeCapturedAgain(t *testing.T) {
	t.Parallel()
	ctx, db := ownDomainWorkspace(t)
	store := capture.NewOwnDomainStore(db)
	if _, err := store.Add(ctx, "acme.com"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := store.Remove(ctx, "acme.com"); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	company, err := db.Workspace(ctx)
	if err != nil {
		t.Fatalf("the installation has no workspace: %v", err)
	}
	ws := company.UUID
	sink := capture.NewSink(db)
	if _, err := sink.Upsert(mailSinkContext(context.Background(), ws),
		mailRecord("removed-dom-1", "boss@acme.com",
			"boss@acme.com", "rep@acme.com")); err != nil {
		t.Fatalf("once the domain is removed the mail must be kept: %v", err)
	}
	// Removing one that was never there is not an error: the caller asked for a
	// state, and that state already holds.
	if err := store.Remove(ctx, "never-registered.example"); err != nil {
		t.Errorf("removing an unregistered domain: %v", err)
	}
}

// The list reports what the company itself claims separately from the registry:
// those domains are in force but are changed on the company page, so offering
// them as removable rows would promise an action this surface cannot perform.
func TestTheListSeparatesTheCompanysOwnClaimFromTheRegistry(t *testing.T) {
	t.Parallel()
	ctx, db := ownDomainWorkspace(t)
	seedAnchorDomain(ctx, t, db, "ourcompany.example")
	store := capture.NewOwnDomainStore(db)
	if _, err := store.Add(ctx, "acme.com"); err != nil {
		t.Fatalf("Add: %v", err)
	}

	list, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list.Domains) != 1 || list.Domains[0].Domain != "acme.com" {
		t.Errorf("registry = %+v, want only the registered domain", list.Domains)
	}
	if len(list.AnchorDomains) != 1 || list.AnchorDomains[0] != "ourcompany.example" {
		t.Errorf("company claim = %v, want ourcompany.example reported apart from the registry", list.AnchorDomains)
	}
}

// The screen says a listed candidate does not stop capture, so the list leaves
// out every candidate whose mail capture already drops. A verified row stays
// even when the company profile covers it, because this list is the only place
// to remove it. The check is the drop itself: a listed candidate's mail is kept,
// and the mail of a verified row or a hidden candidate is skipped.
func TestTheListShowsOnlyCandidatesCaptureStillKeeps(t *testing.T) {
	t.Parallel()
	ctx, db := ownDomainWorkspace(t)
	seedAnchorDomain(ctx, t, db, "ourcompany.example")
	store := capture.NewOwnDomainStore(db)
	if _, err := store.Add(ctx, "acme.com"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	hidden := []string{"ourcompany.example", "mail.acme.com"}
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO workspace_email_domain (domain, source, verified) VALUES
			  ('ourcompany.example', 'mailbox', false),
			  ('eu.ourcompany.example', 'admin', true),
			  ('mail.acme.com', 'mailbox', false),
			  ('seen.example', 'mailbox', false)`)
		return err
	}); err != nil {
		t.Fatalf("seeding the registry: %v", err)
	}

	list, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	var listed []string
	for _, d := range list.Domains {
		listed = append(listed, d.Domain)
	}
	want := []string{"acme.com", "eu.ourcompany.example", "seen.example"}
	if !slices.Equal(listed, want) {
		t.Fatalf("registry = %v, want %v", listed, want)
	}

	company, err := db.Workspace(ctx)
	if err != nil {
		t.Fatalf("the installation has no workspace: %v", err)
	}
	ws := company.UUID
	sink := capture.NewSink(db)
	upsert := func(domain string) error {
		_, err := sink.Upsert(mailSinkContext(context.Background(), ws),
			mailRecord("listed-"+domain, "boss@"+domain, "boss@"+domain, "rep@"+domain))
		return err
	}
	for _, row := range list.Domains {
		err := upsert(row.Domain)
		if row.Verified && !isSkip(err) {
			t.Errorf("%s is listed as confirmed, so capture must drop its mail, but Upsert = %v", row.Domain, err)
		}
		if !row.Verified && err != nil {
			t.Errorf("%s is listed as a candidate that does not stop capture, but Upsert = %v", row.Domain, err)
		}
	}
	for _, domain := range hidden {
		if err := upsert(domain); !isSkip(err) {
			t.Errorf("%s is left out because capture drops its mail, but Upsert = %v", domain, err)
		}
	}
}

// seedAnchorDomain gives the workspace an anchor company that claims domain.
func seedAnchorDomain(ctx context.Context, t *testing.T, db *database.DB, domain string) {
	t.Helper()
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		companyID := ids.NewV7()
		if _, err := tx.Exec(ctx, `
			INSERT INTO company (id, display_name, is_anchor, source, captured_by)
			VALUES ($1, 'Our Company', true, 'manual', 'human:test')`, companyID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO company_domain (company_id, domain, is_primary, source, captured_by)
			VALUES ($1, $2, true, 'manual', 'human:test')`, companyID, domain)
		return err
	}); err != nil {
		t.Fatalf("seeding the anchor company: %v", err)
	}
}

// A value that is not a bare domain is refused with what to do about it. The
// set decides whether mail is stored, so folding a mistyped value into
// something that silently matches nothing would be the worse failure.
func TestAValueThatIsNotADomainIsRefused(t *testing.T) {
	t.Parallel()
	ctx, db := ownDomainWorkspace(t)
	store := capture.NewOwnDomainStore(db)

	// The public suffixes are the dangerous half: they pass every shape check —
	// they have a dot and no stray characters — and each would make every
	// company beneath it internal, silently and unrecoverably.
	for _, bad := range []string{
		"", "   ", "rep@acme.com", "https://acme.com", "acme", "a b.com",
		"com", "co.uk", "com.br", "de",
	} {
		if _, err := store.Add(ctx, bad); err == nil {
			t.Errorf("Add(%q) was accepted, want a refusal naming the problem", bad)
		}
	}
	// A leading @ is a shape contacts type, not an error.
	if _, err := store.Add(ctx, "@acme.com"); err != nil {
		t.Errorf("Add(\"@acme.com\"): %v", err)
	}
}

// A rep may SEE which domains suppress mail — they are the ones who notice a
// thread missing — and may not change them. The read/update split is the actual
// control, so it is asserted against a rep-shaped grant rather than a principal
// holding nothing at all.
func TestARepReadsTheDomainsAndCannotChangeThem(t *testing.T) {
	t.Parallel()
	_, db := ownDomainWorkspace(t)
	rep := principal.WithActor(context.Background(),
		principal.Principal{
			Type: principal.PrincipalHuman,
			ID:   "human:" + ids.NewV7().String(),
			Permissions: principal.Permissions{
				RoleKeys: []string{"rep"},
				Objects: map[string]principal.ObjectGrant{
					"capture_settings": {Read: true},
				},
				RowScope: principal.RowScopeOwn,
			},
		})
	store := capture.NewOwnDomainStore(db)

	if _, err := store.List(rep); err != nil {
		t.Errorf("a rep must be able to read the set: %v", err)
	}
	if _, err := store.Add(rep, "acme.com"); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("Add as a rep: got %v, want permission denied", err)
	}
	if err := store.Remove(rep, "acme.com"); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("Remove as a rep: got %v, want permission denied", err)
	}
	// "@" normalizes to nothing. The grant is still what decides.
	if err := store.Remove(rep, "@"); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("Remove(\"@\") as a rep: got %v, want permission denied", err)
	}
}

// The registry is workspace CONFIGURATION, not a record, so its writes are
// audit-only: no outbox envelope, no public event. That makes audit_log the
// ONLY place a change is recorded, and an unaudited write here would leave a
// change to what mail the installation stores with nothing to read it back
// from. Both verbs are checked, because either one alters the set.
//
// Each verb is asserted on the SIDE it writes, not on "either side matches": a
// registration names the domain in `after` and leaves `before` unset,
// and a removal names it in `before` and leaves `after` unset. A predicate that
// accepted either would pass for a row that recorded the wrong direction.
func TestBothWritesLeaveAnAuditRowNamingTheDomain(t *testing.T) {
	t.Parallel()
	ctx, db := ownDomainWorkspace(t)
	store := capture.NewOwnDomainStore(db)

	if _, err := store.Add(ctx, "acme.com"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	// A first registration claims NO prior state, and says so the way every
	// other audit row does: SQL NULL. The seam decides that for every writer —
	// storekit.marshalOrNil answers nil bytes for an absent image whichever
	// kind of nil carries it — and this asserts the registry gets it.
	assertOwnDomainAudited(ctx, t, db, ownDomainAuditRow{
		action: "update", domain: "acme.com",
		images: "before IS NULL AND after->>'own_email_domain' = $3",
	})

	if err := store.Remove(ctx, "acme.com"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	assertOwnDomainAudited(ctx, t, db, ownDomainAuditRow{
		action: "archive", domain: "acme.com",
		images: "before->>'own_email_domain' = $3 AND after IS NULL",
	})

	// Audit-only means exactly that: an event would make workspace configuration
	// look like a record change to every subscriber.
	var events int
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT count(*) FROM event_outbox
			  WHERE envelope->>'entity_type' = 'capture_settings'`).Scan(&events)
	}); err != nil {
		t.Fatalf("counting outbox rows: %v", err)
	}
	if events != 0 {
		t.Errorf("own-domain writes emitted %d outbox rows, want 0 — this surface is audit-only", events)
	}
}

// ownDomainAuditRow is one expected audit row: the verb, the domain it must
// name, and the SQL that pins which image carries it.
type ownDomainAuditRow struct {
	action string
	domain string
	images string
}

// assertOwnDomainAudited fails unless exactly one audit row records that verb
// against this workspace, written by this human, with the images the verb is
// supposed to leave.
func assertOwnDomainAudited(ctx context.Context, t *testing.T, db *database.DB, want ownDomainAuditRow) {
	t.Helper()
	actor, ok := principal.Actor(ctx)
	if !ok {
		t.Fatal("the test context carries no actor, so this would query for a zero id and pass or fail for the wrong reason")
	}
	var rows int
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT count(*) FROM audit_log
			 WHERE entity_type = 'capture_settings' AND action = $1 AND actor_id = $2
			   AND `+want.images, want.action, actor.ID, want.domain).Scan(&rows)
	}); err != nil {
		t.Fatalf("reading the audit log: %v", err)
	}
	if rows != 1 {
		t.Errorf("audit rows for %s %s = %d, want exactly 1 — audit_log is the only record this write leaves", want.action, want.domain, rows)
	}
}

// Which addresses are ours is read off the trusted domains — an
// administrator's and the company's own — and off nothing when none is
// registered. A mailbox-seeded candidate that nobody vouched for is not one.
func TestColleaguesAreTheTrustedDomainsAndNothingElse(t *testing.T) {
	t.Parallel()
	ctx, db := ownDomainWorkspace(t)
	store := capture.NewOwnDomainStore(db)

	own, err := store.Colleagues(ctx)
	if err != nil || own.Covers("peer@acme.com") {
		t.Fatalf("Colleagues before any registration covers peer@acme.com (%v): nobody is a colleague yet", err)
	}
	if _, err := db.Pool().Exec(ctx, `INSERT INTO workspace_email_domain (domain, source, verified)
		VALUES ('customer.io', 'mailbox', false)`); err != nil {
		t.Fatalf("seeding an unverified mailbox domain: %v", err)
	}
	if _, err := store.Add(ctx, "acme.com"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	own, err = store.Colleagues(ctx)
	if err != nil {
		t.Fatalf("Colleagues: %v", err)
	}
	for address, want := range map[string]bool{
		"peer@acme.com":      true,
		"Peer@Mail.ACME.com": true,
		"dana@client.io":     false,
		"rep@customer.io":    false,
	} {
		if got := own.Covers(address); got != want {
			t.Errorf("Covers(%q) = %v, want %v", address, got, want)
		}
	}
}
