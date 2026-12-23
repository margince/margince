// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestCardDomainRepairWaitsForAnEarlierClaim(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	card := VCardEntry{FullName: "Taylor Brook", Company: "Cobalt Ridge", Emails: []VCardChannel{{Value: "t@cobaltridge.test", Kind: channelKindOther}}}
	contact, err := e.store.CreateContact(ctx, contactFromVCard(card))
	if err != nil || contact.Employer == nil {
		t.Fatalf("creating card contact: %v", err)
	}
	id := ids.From[ids.CompanyKind](ids.UUID(contact.Employer.CompanyId))
	pool := e.store.db.Pool()
	if _, err := pool.Exec(ctx, `DELETE FROM company_domain WHERE company_id=@id`, pgx.NamedArgs{"id": id}); err != nil {
		t.Fatal(err)
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var repairErr error
	var changed bool
	err = e.store.db.Tx(ctx, func(writer pgx.Tx) error {
		if err := insertCompanyDomains(ctx, writer, id, "manual", by, []CompanyDomainInput{{Domain: "chosen.test", IsPrimary: true}}); err != nil {
			return err
		}
		go func() {
			defer close(done)
			repairErr = e.store.db.Tx(ctx, func(tx pgx.Tx) error {
				var err error
				changed, err = e.store.repairCardDomain(ctx, tx, id)
				return err
			})
		}()
		testdb.AwaitQueuedBehind(t, writer, int32(writer.Conn().PgConn().PID()), 1, done, "business card repair")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	<-done
	live := liveDomainsOf(ctx, t, e, id)
	if repairErr != nil || changed || len(live) != 1 || !live["chosen.test"] {
		t.Fatalf("repair changed=%t, live domains %v, error %v", changed, live, repairErr)
	}
}
