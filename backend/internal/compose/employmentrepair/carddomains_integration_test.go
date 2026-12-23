// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package employmentrepair_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/employmentrepair"
	"github.com/margince/margince/backend/internal/compose/integration/contactenv"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func importDomainCard(t *testing.T, e *contactenv.Env, name, addresses string) ids.UUID {
	t.Helper()
	cards, err := contacts.ParseVCards(strings.NewReader("BEGIN:VCARD\nVERSION:3.0\nFN:Robin " + name + "\nORG:" + name + "\n" + addresses + "\nEND:VCARD\n"))
	if err != nil {
		t.Fatal(err)
	}
	results, err := e.Contacts.ImportVCards(e.Admin(), cards)
	if err != nil || len(results) != 1 || results[0].ContactID == nil {
		t.Fatalf("import %s: %+v, %v", name, results, err)
	}
	var company ids.UUID
	if err := e.Pool.QueryRow(e.Admin(), `SELECT company_id FROM relationship WHERE contact_id=@contact AND kind='employment'`, pgx.NamedArgs{"contact": results[0].ContactID}).Scan(&company); err != nil {
		t.Fatal(err)
	}
	return company
}

func TestCardDomainMatchesTheEmployerWithoutChangingTheEmailKind(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	company := importDomainCard(t, e, "Cobalt Vale", "EMAIL;TYPE=INTERNET:r@cobaltvale.test")
	if e.WsCount(t, `SELECT count(*) FROM company_domain WHERE company_id=$1 AND is_primary AND domain='cobaltvale.test' AND source='vcard_import'`, company) != 1 {
		t.Fatal("no primary domain for site research")
	}
	if e.WsCount(t, `SELECT count(*) FROM contact_email WHERE email='r@cobaltvale.test' AND email_type='other'`) != 1 {
		t.Fatal("import changed the card's email type")
	}
}

func TestCardDomainSkipsUncertainEvidence(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	for _, tc := range []struct{ name, addresses string }{
		{"Cedar Works", "EMAIL;TYPE=HOME:r@cedarworks.test"},
		{"Gmail", "EMAIL;TYPE=INTERNET:robin@gmail.com"},
		{"Amber Vale", "EMAIL;TYPE=INTERNET:r@ambervalley.test"},
		{"Flint Bay", "EMAIL;TYPE=INTERNET:r@flintbay.test\nEMAIL;TYPE=INTERNET:r@other.test"},
	} {
		company := importDomainCard(t, e, tc.name, tc.addresses)
		if e.WsCount(t, `SELECT count(*) FROM company_domain WHERE company_id=$1`, company) != 0 {
			t.Errorf("claimed a domain for %s", tc.name)
		}
	}
}

func TestCardDomainRepairPagesAndReplays(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	removed := importDomainCard(t, e, "Indigo Ridge", "EMAIL;TYPE=INTERNET:r@indigoridge.test")
	e.WsExec(t, `UPDATE company_domain SET archived_at=now() WHERE company_id=$1`, removed)
	importDomainCard(t, e, "Birch Field", "EMAIL;TYPE=INTERNET:r@unrelated.test")
	id := importDomainCard(t, e, "Quartz Park", "EMAIL;TYPE=INTERNET:r@quartzpark.test")
	e.WsExec(t, `DELETE FROM company_domain WHERE company_id=$1`, id)
	task := employmentrepair.CardDomains(e.Contacts)
	task.Steps[0].Limit = 1
	ctx := datatask.Acting(e.Admin(), task.ID)
	count, more, err := task.Steps[0].Estimate(ctx, e.Pool, 1)
	if err != nil || count != 1 || !more {
		t.Fatalf("estimate %d, %t: %v", count, more, err)
	}
	e.RunDataTask(ctx, t, task)
	if e.WsCount(t, `SELECT count(*) FROM company_domain WHERE company_id=$1 AND is_primary AND domain='quartzpark.test' AND source='vcard_import'`, id) != 1 {
		t.Fatal("missing repaired domain")
	}
	if e.WsCount(t, `SELECT count(*) FROM company_domain WHERE company_id=$1 AND archived_at IS NULL`, removed) != 0 {
		t.Fatal("restored a removed domain")
	}
	err = database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		out, err := task.Steps[0].Batch(ctx, tx, datatask.BatchIn{Limit: 10, RunID: ids.NewV7()})
		if err != nil {
			return err
		}
		if out.Changed != 0 {
			t.Errorf("replay changed %d records", out.Changed)
		}
		_, err = task.Steps[0].Batch(ctx, tx, datatask.BatchIn{Cursor: []byte(`"invalid"`), Limit: 1})
		return err
	})
	if err == nil {
		t.Fatal("invalid cursor accepted")
	}
}

func TestCardDomainRepairRollsBack(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	id := importDomainCard(t, e, "Granite Lake", "EMAIL;TYPE=INTERNET:r@granitelake.test")
	e.WsExec(t, `DELETE FROM company_domain WHERE company_id=$1`, id)
	task := employmentrepair.CardDomains(e.Contacts)
	batch := task.Steps[0].Batch
	task.Steps[0].Batch = func(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
		out, err := batch(ctx, tx, in)
		if err != nil || out.Changed != 1 {
			t.Fatalf("expected a repair before rollback: %+v %v", out, err)
		}
		return out, errors.New("interrupt before commit")
	}
	e.RunDataTask(datatask.Acting(e.Admin(), task.ID), t, task)
	if e.WsCount(t, `SELECT count(*) FROM company_domain WHERE company_id=$1`, id) != 0 {
		t.Fatal("domain escaped rollback")
	}
}

func TestCardDomainRespectsBlockedDomainsAndExistingOwners(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	if _, err := e.Contacts.SetDomainAdmission(e.Admin(), "sandstone.test", contacts.DomainSuppressed, "Keep this vendor out of automatic matching."); err != nil {
		t.Fatal(err)
	}
	blocked := importDomainCard(t, e, "Sandstone", "EMAIL;TYPE=INTERNET:s@sandstone.test")
	if e.WsCount(t, `SELECT count(*) FROM company_domain WHERE company_id=$1`, blocked) != 0 {
		t.Fatal("claimed a suppressed domain")
	}
	owner, err := e.Contacts.CreateCompany(e.Admin(), contacts.CreateCompanyInput{DisplayName: "River Bend GmbH", Source: "manual", Domains: []contacts.CompanyDomainInput{{Domain: "riverbend.test", IsPrimary: true}}})
	if err != nil {
		t.Fatal(err)
	}
	linked := importDomainCard(t, e, "River Bend", "EMAIL;TYPE=INTERNET:r@riverbend.test")
	if linked != ids.UUID(owner.Id) {
		t.Fatal("created a duplicate instead of linking the domain owner")
	}
}

func TestCardDomainCannotDisplaceANamedEmployer(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	named, err := e.Contacts.CreateCompany(e.Admin(), contacts.CreateCompanyInput{DisplayName: "Orchid Lane", Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.Contacts.CreateCompany(e.Admin(), contacts.CreateCompanyInput{DisplayName: "OL Holdings", Source: "manual", Domains: []contacts.CompanyDomainInput{{Domain: "orchidlane.test", IsPrimary: true}}}); err != nil {
		t.Fatal(err)
	}
	linked := importDomainCard(t, e, "Orchid Lane", "EMAIL;TYPE=INTERNET:r@orchidlane.test")
	if linked != ids.UUID(named.Id) || e.WsCount(t, `SELECT count(*) FROM company_domain WHERE company_id=$1`, linked) != 0 {
		t.Fatal("domain displaced the named employer or changed its domains")
	}
}
