// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Archiving a company or a contact removes its Shortlist memberships and logs each
// removal on the list, and leaves another record's membership in place.
func TestArchivingACompanyOrContactRemovesOnlyItsShortlistMemberships(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	contactID, companyID := e.seedEmployedContact(ctx, t,
		"Nora Lindqvist", "nora@fjordtek.test", "Fjordtek AB", "fjordtek.test")
	bystander := e.seedAcmeCompany(t)

	var companyList, contactList string
	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx,
			`INSERT INTO list (name, entity_type) VALUES ('Nordics', 'company') RETURNING id::text`).Scan(&companyList); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx,
			`INSERT INTO list (name, entity_type) VALUES ('Champions', 'contact') RETURNING id::text`).Scan(&contactList); err != nil {
			return err
		}
		for _, member := range []struct {
			list, kind string
			id         ids.UUID
		}{
			{companyList, "company", companyID.UUID},
			{companyList, "company", bystander.UUID},
			{contactList, "contact", contactID.UUID},
		} {
			if _, err := tx.Exec(ctx,
				`INSERT INTO list_member (list_id, entity_type, entity_id, added_by) VALUES ($1, $2, $3, 'human:test')`,
				member.list, member.kind, member.id); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("shortlisting the records: %v", err)
	}

	archiver := e.asArchiver()
	if _, err := e.store.ArchiveContact(archiver, contactID, nil); err != nil {
		t.Fatalf("archiving the contact: %v", err)
	}
	assertRecordWriteReadsBack(t, e.store, "contact", contactID.UUID, "contact.archived", "archive")
	if _, err := e.store.ArchiveCompany(archiver, companyID, nil); err != nil {
		t.Fatalf("archiving the company: %v", err)
	}
	assertRecordWriteReadsBack(t, e.store, "company", companyID.UUID, "company.archived", "archive")

	count := func(query string, args ...any) int {
		t.Helper()
		var n int
		if err := e.store.tx(ctx, func(tx pgx.Tx) error { return tx.QueryRow(ctx, query, args...).Scan(&n) }); err != nil {
			t.Fatalf("counting: %v", err)
		}
		return n
	}
	for _, record := range []struct {
		kind string
		id   ids.UUID
	}{{"company", companyID.UUID}, {"contact", contactID.UUID}} {
		if n := count(`SELECT count(*) FROM list_member WHERE entity_type = $1 AND entity_id = $2`, record.kind, record.id); n != 0 {
			t.Errorf("the archived %s is still on %d Shortlist(s)", record.kind, n)
		}
		if n := count(`SELECT count(*) FROM list_member_event
			WHERE entity_type = $1 AND entity_id = $2 AND action = 'removed' AND reason = 'record_archived'`,
			record.kind, record.id); n != 1 {
			t.Errorf("the list logged %d archive removals for the %s, want 1", n, record.kind)
		}
	}
	if n := count(`SELECT count(*) FROM list_member WHERE entity_type = 'company' AND entity_id = $1`, bystander.UUID); n != 1 {
		t.Errorf("another company's membership count is %d, want it untouched at 1", n)
	}
}

// assertRecordWriteReadsBack reads the newest eventType on the record and the
// audit row its trace names. The record's row in table must share their transaction.
func assertRecordWriteReadsBack(t *testing.T, store *Store, table string, id ids.UUID, eventType, action string) {
	t.Helper()
	ctx := context.Background()
	var rowXact, auditXact, eventXact, auditAction string
	if err := store.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT r.xmin::text, a.xmin::text, o.xmin::text, a.action
			  FROM `+pgx.Identifier{table}.Sanitize()+` r
			  JOIN audit_log a ON a.entity_type = $3 AND a.entity_id = r.id
			  JOIN event_outbox o ON o.envelope #>> '{trace,audit_log_id}' = a.id::text
			 WHERE r.id = $1 AND o.envelope->>'type' = $2 AND o.envelope #>> '{entity,id}' = r.id::text
			 ORDER BY o.seq DESC LIMIT 1`, id, eventType, table).Scan(&rowXact, &auditXact, &eventXact, &auditAction)
	}); err != nil {
		t.Fatalf("reading back the %s event on %s %s with its audit row: %v", eventType, table, id, err)
	}
	if auditAction != action {
		t.Errorf("the %s event names an audit row of %s, want %s", eventType, auditAction, action)
	}
	if auditXact != rowXact || eventXact != rowXact {
		t.Errorf("%s: the row, audit and event were written by transactions %s, %s and %s; they must be one",
			eventType, rowXact, auditXact, eventXact)
	}
}
