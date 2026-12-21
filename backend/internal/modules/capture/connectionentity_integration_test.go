// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type mailboxScopeEnv struct {
	ctx               context.Context
	tx                pgx.Tx
	seat, first, next ids.UUID
}

func withMailboxScope(t *testing.T, check func(mailboxScopeEnv)) {
	t.Helper()
	ctx, pool := meetingTenureEnv(t)
	f := mailboxScopeEnv{seat: ids.NewV7(), first: ids.NewV7(), next: ids.NewV7()}
	by := "human:" + f.seat.String()
	ctx = principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: by, UserID: f.seat,
		Permissions: principal.Permissions{RoleKeys: []string{"admin"}, RowScope: principal.RowScopeAll},
	})
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO app_user (id,email,display_name)
 VALUES (@user,@email,'Mailbox owner')`, pgx.StrictNamedArgs{
			"user": f.seat, "email": "mailbox-" + f.seat.String() + "@example.test",
		}); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO legal_entity (id,display_name,legal_name,country,captured_by)
 VALUES (@first,@first_name,'Original Ltd','at',@by),(@next,@next_name,'Next Ltd','at',@by)`, pgx.StrictNamedArgs{
			"first": f.first, "first_name": "Original " + f.first.String(),
			"next": f.next, "next_name": "Next " + f.next.String(), "by": by,
		}); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO legal_entity_member (user_id,legal_entity_id,assigned_by)
 VALUES (@user,@entity,@by)`, pgx.StrictNamedArgs{"user": f.seat, "entity": f.first, "by": by}); err != nil {
			return err
		}
		f.ctx, f.tx = ctx, tx
		check(f)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func entityMailbox(t *testing.T, f mailboxScopeEnv, label string) ids.UUID {
	t.Helper()
	id, _, err := upsertConnection(f.ctx, f.tx, connectionUpsert{
		userID: f.seat, provider: "gmail",
		ref: keyvault.Ref("fixture-credential"), accountLabel: &label,
	}, ids.Nil)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func moveMailboxOwner(t *testing.T, f mailboxScopeEnv) {
	t.Helper()
	if _, err := f.tx.Exec(f.ctx, `UPDATE legal_entity_member SET legal_entity_id=@entity
 WHERE user_id=@user`, pgx.StrictNamedArgs{"entity": f.next, "user": f.seat}); err != nil {
		t.Fatal(err)
	}
}

func expectMailboxEntity(t *testing.T, f mailboxScopeEnv, id, want ids.UUID) {
	t.Helper()
	var got *ids.UUID
	if err := f.tx.QueryRow(f.ctx, `SELECT legal_entity_id FROM capture_connection WHERE id=@id`,
		pgx.StrictNamedArgs{"id": id}).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want.IsZero() {
		if got != nil {
			t.Fatalf("legacy mailbox scope = %v, want unknown", got)
		}
	} else if got == nil || *got != want {
		t.Fatalf("mailbox entity = %v, want %s", got, want)
	}
}

func TestAMailboxKeepsItsCompanyWhenAnotherAccountIsAdded(t *testing.T) {
	t.Parallel()
	withMailboxScope(t, func(f mailboxScopeEnv) {
		id := entityMailbox(t, f, "first@example.test")
		expectMailboxEntity(t, f, id, f.first)
		moveMailboxOwner(t, f)
		if same := entityMailbox(t, f, "first@example.test"); same != id {
			t.Fatal("reauth created another connection")
		}
		expectMailboxEntity(t, f, id, f.first)
		second := entityMailbox(t, f, "second@example.test")
		expectMailboxEntity(t, f, id, f.first)
		expectMailboxEntity(t, f, second, f.next)
		if _, err := f.tx.Exec(f.ctx, `UPDATE capture_connection SET legal_entity_id=NULL WHERE id=@id`,
			pgx.StrictNamedArgs{"id": second}); err != nil {
			t.Fatal(err)
		}
		entityMailbox(t, f, "second@example.test")
		expectMailboxEntity(t, f, second, f.next)
	})
}

// scopedReceipt records one receipt delivered by the mailbox connection names.
func scopedReceipt(t *testing.T, f mailboxScopeEnv, connection, activity ids.UUID, message string) {
	t.Helper()
	when := time.Date(2020, time.March, 2, 9, 0, 0, 0, time.UTC)
	if err := recordImportTx(withMailboxConnection(f.ctx, connection, 0), f.tx, ids.From[ids.ActivityKind](activity), f.seat, "gmail",
		birthDecision{}, when, when, nil, message); err != nil {
		t.Fatal(err)
	}
}

func expectReceiptEntity(t *testing.T, f mailboxScopeEnv, activity, want ids.UUID, deliveries int) {
	t.Helper()
	expectReceiptCompany(t, f, activity, &want, deliveries)
}

func expectReceiptCompany(t *testing.T, f mailboxScopeEnv, activity ids.UUID, want *ids.UUID, deliveries int) {
	t.Helper()
	var got *ids.UUID
	var count int
	if err := f.tx.QueryRow(f.ctx, `SELECT legal_entity_id,cardinality(delivered_by)
 FROM capture_import WHERE activity_id=@activity AND user_id=@user`,
		pgx.StrictNamedArgs{"activity": activity, "user": f.seat}).Scan(&got, &count); err != nil {
		t.Fatal(err)
	}
	if (got == nil) != (want == nil) || (got != nil && *got != *want) || count != deliveries {
		t.Fatalf("receipt entity = %v, deliveries = %d; want %v, %d", got, count, want, deliveries)
	}
}

func mailboxThread(t *testing.T, f mailboxScopeEnv) ids.UUID {
	t.Helper()
	contact := seedThread(f.ctx, t, f.tx, seatThread{
		kind: "email", audience: "participants", seatEmail: "mailbox-" + f.seat.String() + "@example.test",
	})
	var activity ids.UUID
	if err := f.tx.QueryRow(f.ctx, `SELECT activity_id FROM activity_participant WHERE contact_id=@contact`,
		pgx.StrictNamedArgs{"contact": contact}).Scan(&activity); err != nil {
		t.Fatal(err)
	}
	return activity
}

func TestBackfilledMailKeepsTheMailboxCompanyAfterItsOwnerMoves(t *testing.T) {
	t.Parallel()
	withMailboxScope(t, func(f mailboxScopeEnv) {
		connection := entityMailbox(t, f, "first@example.test")
		if _, err := f.tx.Exec(f.ctx, `UPDATE capture_connection SET legal_entity_id=@entity WHERE id=@id`,
			pgx.StrictNamedArgs{"entity": f.first, "id": connection}); err != nil {
			t.Fatal(err)
		}
		moveMailboxOwner(t, f)
		first := mailboxThread(t, f)
		scopedReceipt(t, f, connection, first, "first-receipt")
		expectReceiptEntity(t, f, first, f.first, 1)
		second := entityMailbox(t, f, "second@example.test")
		scopedReceipt(t, f, second, first, "replayed-receipt")
		expectReceiptCompany(t, f, first, nil, 2)
		next := mailboxThread(t, f)
		scopedReceipt(t, f, second, next, "second-receipt")
		expectReceiptEntity(t, f, next, f.next, 1)
	})
}

func TestAMessageDeliveredByMailboxesOfOneCompanyStaysScoped(t *testing.T) {
	t.Parallel()
	withMailboxScope(t, func(f mailboxScopeEnv) {
		connection := entityMailbox(t, f, "first@example.test")
		second := entityMailbox(t, f, "second@example.test")
		activity := mailboxThread(t, f)
		scopedReceipt(t, f, connection, activity, "first-receipt")
		scopedReceipt(t, f, second, activity, "second-receipt")
		expectReceiptEntity(t, f, activity, f.first, 2)
	})
}

func TestQueueOnlyNewMailboxReceipts(t *testing.T) {
	t.Parallel()
	withMailboxScope(t, func(f mailboxScopeEnv) {
		connection := entityMailbox(t, f, "reader@example.test")
		old, fresh := mailboxThread(t, f), mailboxThread(t, f)
		scopedReceipt(t, f, connection, old, "old")
		reg, err := config.NewRegistry([]config.Any{QueueMail, RequireMailRevision})
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := config.Load(reg, config.Sources{Environ: []string{QueueMail.Env() + "=true", RequireMailRevision.Env() + "=true"}})
		if err != nil {
			t.Fatal(err)
		}
		f.ctx = config.WithBound(f.ctx, cfg)
		scopedReceipt(t, f, connection, old, "old")
		scopedReceipt(t, f, connection, fresh, "new")
		leases, err := PendingOwnerMail(f.ctx, f.tx)
		if err != nil || len(leases) != 1 || leases[0].Activity != fresh || leases[0].Reader != f.seat {
			t.Fatalf("expected only the new delivery: %d %v", len(leases), err)
		}
	})
}

func TestMailQueueBacklogAndReplacement(t *testing.T) {
	t.Parallel()
	withMailboxScope(t, func(f mailboxScopeEnv) {
		connection := entityMailbox(t, f, "reader@example.test")
		var first, last ids.UUID
		for i := range 135 {
			id := mailboxThread(t, f)
			scopedReceipt(t, f, connection, id, fmt.Sprint(i))
			if i == 0 {
				first = id
			}
			last = id
		}
		exec := func(query string, args pgx.StrictNamedArgs) {
			t.Helper()
			if _, err := f.tx.Exec(f.ctx, query, args); err != nil {
				t.Fatal(err)
			}
		}
		exec(`UPDATE capture_import SET mail_due_at=CASE activity_id WHEN @first THEN now()-interval '2 hours'
 WHEN @last THEN now() ELSE now()-interval '1 hour' END,
 provider_received_at=CASE WHEN activity_id=@last THEN imported_at ELSE imported_at-interval '2 years' END
 WHERE user_id=@seat`, pgx.StrictNamedArgs{"seat": f.seat, "first": first, "last": last})
		leases, err := PendingOwnerMail(f.ctx, f.tx)
		if err != nil || len(leases) != 32 || leases[0].Activity != first || leases[1].Activity != last {
			t.Fatalf("backlog lost its turn: %d %v", len(leases), err)
		}
		l := leases[0]
		if err := l.Claim(f.ctx, f.tx); err != nil {
			t.Fatal(err)
		}
		if err := leases[0].Claim(f.ctx, f.tx); !errors.Is(err, apperrors.ErrConflict) {
			t.Fatalf("duplicate claim: %v", err)
		}
		const digest = "same"
		if ok, err := l.ReserveReview(f.ctx, f.tx, digest); err != nil || !ok {
			t.Fatalf("reservation: %t %v", ok, err)
		}
		replacement := l
		replacement.Until = l.Until.Add(time.Minute)
		exec(`UPDATE capture_import SET mail_due_at=@replacement WHERE activity_id=@id`, pgx.StrictNamedArgs{"id": first, "replacement": replacement.Until})
		if ok, err := replacement.ReserveReview(f.ctx, f.tx, digest); err != nil || ok {
			t.Fatalf("duplicate reservation: %t %v", ok, err)
		}
		if err := l.ReleaseReview(f.ctx, f.tx, digest); err != nil {
			t.Fatal(err)
		}
		if err := replacement.Checkpoint(f.ctx, f.tx, FinishMail); !errors.Is(err, apperrors.ErrConflict) {
			t.Fatalf("expected checkpoint conflict, got %v", err)
		}
		exec(`UPDATE activity SET archived_at=now() WHERE id<>@last AND id<>@first AND kind='email'`, pgx.StrictNamedArgs{"first": first, "last": last})
		// An archive predating the trigger can still be due.
		var archived ids.UUID
		if err := f.tx.QueryRow(f.ctx, `UPDATE capture_import SET mail_due_at=now(),mail_waiting=false
 WHERE id=(SELECT id FROM capture_import WHERE user_id=@seat AND mail_waiting LIMIT 1) RETURNING activity_id`, pgx.StrictNamedArgs{"seat": f.seat}).Scan(&archived); err != nil {
			t.Fatal(err)
		}
		leases, err = PendingOwnerMail(f.ctx, f.tx)
		if err != nil || len(leases) != 2 {
			t.Fatalf("pending after release: %d %v", len(leases), err)
		}
		for _, next := range leases {
			if err := next.Claim(f.ctx, f.tx); err != nil {
				t.Fatal(err)
			}
			if ok, err := next.ReserveReview(f.ctx, f.tx, digest); err != nil || !ok {
				t.Fatalf("unused reservation lost: %t %v", ok, err)
			}
		}
		var parked bool
		if err := f.tx.QueryRow(f.ctx, `SELECT mail_waiting AND mail_due_at IS NULL FROM capture_import WHERE activity_id=@id`, pgx.StrictNamedArgs{"id": archived}).Scan(&parked); err != nil || !parked {
			t.Fatalf("archive still due: %t %v", parked, err)
		}
		exec(`UPDATE activity SET archived_at=NULL WHERE id=@id`, pgx.StrictNamedArgs{"id": archived})
		if restored, err := PendingOwnerMail(f.ctx, f.tx); err != nil || len(restored) != 1 || restored[0].Activity != archived {
			t.Fatalf("lost restoration: %d %v", len(restored), err)
		}
	})
}
