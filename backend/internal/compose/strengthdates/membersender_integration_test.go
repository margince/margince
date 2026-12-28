// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package strengthdates_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/strengthdates"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestAMembersAddressDoesNotGiveAContactAnInboundDate(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	admin := e.Admin()
	at := clocktest.Now(t).AddDate(0, 0, -2)
	other := e.SeedContact(t, "Another address", &e.Rep2)
	contact := e.SeedContact(t, "Matching address", &e.Rep1)
	if other.String() > contact.String() {
		other, contact = contact, other
	}
	mail := ids.NewV7()
	if err := e.DB().Tx(admin, func(tx pgx.Tx) error {
		for _, query := range []string{
			`INSERT INTO contact_email (contact_id,email,source,captured_by) VALUES
			 (@contact,@alias,'manual','human:test'),(@other,'separate@example.test','manual','human:test')`,
			`INSERT INTO activity (id,kind,direction,subject,occurred_at,source_system,source_id,source,captured_by)
			 VALUES (@mail,'email','inbound','Meeting',@at,'gmail',@source,'gmail:seed','connector:gmail')`,
			`INSERT INTO activity_link (activity_id,entity_type,contact_id) VALUES (@mail,'contact',@contact),(@mail,'contact',@other)`,
			`INSERT INTO activity_participant (activity_id,role,user_id,address) VALUES (@mail,'from',@seat,@alias)`,
		} {
			if _, err := tx.Exec(admin, query, pgx.NamedArgs{"mail": mail, "seat": e.Rep1, "contact": contact, "other": other, "alias": "member@example.test", "at": at, "source": mail.String()}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	read := func(wantStale bool) string {
		t.Helper()
		var engaged, inbound *time.Time
		var revision string
		err := e.DB().Tx(admin, func(tx pgx.Tx) error {
			return tx.QueryRow(admin, `SELECT strength_last_engaged_at,strength_last_inbound_at,xmin::text
			 FROM contact WHERE id=@contact`, pgx.StrictNamedArgs{"contact": contact}).Scan(&engaged, &inbound, &revision)
		})
		if err != nil || (engaged != nil) != wantStale || (inbound != nil) != wantStale {
			t.Fatalf("contact dates engaged %v inbound %v, want stale %t, err %v", engaged, inbound, wantStale, err)
		}
		return revision
	}
	read(false)
	// Only a database upgraded with already stored dates can hold this state.
	if err := e.DB().Tx(admin, func(tx pgx.Tx) error {
		_, err := tx.Exec(admin, `UPDATE contact SET strength_last_engaged_at=@at,strength_last_inbound_at=@at
		 WHERE id=@contact`, pgx.StrictNamedArgs{"at": at, "contact": contact})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	read(true)
	task := strengthdates.MemberSendersTask()
	ctx := datatask.Acting(admin, task.ID)
	batch := task.Steps[0].Batch
	revert := errors.New("rollback after correcting the dates")
	err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		out, err := batch(ctx, tx, datatask.BatchIn{RunID: ids.NewV7(), Limit: 200})
		if err != nil {
			return err
		}
		if out.Changed != 1 {
			t.Errorf("selected %d contacts, want only the matching member", out.Changed)
		}
		return revert
	})
	if !errors.Is(err, revert) {
		t.Fatal(err)
	}
	read(true)
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		_, err := batch(ctx, tx, datatask.BatchIn{RunID: ids.NewV7(), Limit: 1, Cursor: []byte(`"bad"`)})
		return err
	}); err == nil {
		t.Fatal("accepted a malformed cursor")
	}
	task.Steps[0].Limit, task.Steps[0].MinLimit = 1, 1
	e.RunDataTask(principal.SystemActing(admin, "system:datatask-test"), t, task)
	revision := read(false)
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		_, err := batch(ctx, tx, datatask.BatchIn{RunID: ids.NewV7(), Limit: 200})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if read(false) != revision {
		t.Error("replaying the correction rewrote a current contact")
	}
}
