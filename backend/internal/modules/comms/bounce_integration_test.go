// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package comms

// What RecordBounce leaves behind, against a real database: the mark on the
// row, the audit row and the outbox event in one transaction, the first
// report winning a replay, and the answers for mail this installation never
// sent or never finished sending.

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// asCapturingConnector is who really reports a bounce: the mail connector
// that read the delivery report out of the owner's mailbox.
func (e *storeEnv) asCapturingConnector(owner ids.UUID) context.Context {
	ctx := context.Background()
	ctx = principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalConnector, ID: "connector:gmail",
		UserID: owner, OnBehalfOf: owner,
	})
	return principal.WithCorrelationID(ctx, ids.NewV7())
}

// bounceFor is the report a real DSN for this suite's staged mail yields.
func bounceFor(messageID string, kind connector.BounceKind, reason string) connector.BounceReport {
	return connector.BounceReport{
		MessageID: messageID,
		Recipient: "buyer@example.com",
		Kind:      kind,
		Reason:    reason,
	}
}

// sentDelivery stages and sends one delivery the real writers' way, so the
// row RecordBounce marks is one production actually produces.
func (e *storeEnv) sentDelivery(t *testing.T, messageID string) ids.UUID {
	t.Helper()
	id := e.stage(t, e.baseInput(e.activity, messageID))
	if err := e.store.RecordSent(e.ctx, id, connector.SendReceipt{ProviderMessageID: "prov-" + messageID}); err != nil {
		t.Fatalf("recording the send: %v", err)
	}
	return id
}

func (e *storeEnv) bounceMark(t *testing.T, id ids.UUID) (kind, reason string, marked bool) {
	t.Helper()
	var k, r *string
	if err := e.owner.QueryRow(context.Background(),
		`SELECT bounce_kind, bounce_reason FROM comms_outbound WHERE id = $1`, id).Scan(&k, &r); err != nil {
		t.Fatalf("reading the bounce mark: %v", err)
	}
	if k == nil {
		return "", "", false
	}
	if r == nil {
		return *k, "", true
	}
	return *k, *r, true
}

func TestRecordBounceMarksTheSentRowWithAuditAndEvent(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	id := e.sentDelivery(t, "bounced@myco.test")

	marked, err := e.store.RecordBounce(e.asCapturingConnector(e.user.UUID), bounceFor("bounced@myco.test", connector.BounceHard, "550 5.1.1 user unknown"))
	if err != nil {
		t.Fatalf("RecordBounce: %v", err)
	}
	if !marked {
		t.Fatal("the sent row was not marked")
	}
	kind, reason, ok := e.bounceMark(t, id)
	if !ok || kind != "hard" || reason != "550 5.1.1 user unknown" {
		t.Errorf("mark = (%q, %q, %v), want (hard, 550 5.1.1 user unknown, true)", kind, reason, ok)
	}
	var audits, events int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_log WHERE action = 'update' AND entity_type = 'activity' AND entity_id = $1`,
		e.activity).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM event_outbox WHERE envelope->>'type' = 'comms.delivery_bounced' AND envelope->'entity'->>'id' = $1::text`,
		e.activity.String()).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if audits != 1 || events != 1 {
		t.Errorf("audit rows = %d, outbox events = %d, want 1 and 1 — the write shape is one transaction", audits, events)
	}
}

// The bus is at-least-once and two mail clients can hold the same mailbox, so
// the same report can arrive twice. The FIRST mark is the one kept — its
// timestamp says when the failure was learned — and a replay is a no-op that
// emits nothing new.
func TestRecordBounceKeepsTheFirstMarkOnReplay(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	e.sentDelivery(t, "twice@myco.test")
	ctx := e.asCapturingConnector(e.user.UUID)

	if marked, err := e.store.RecordBounce(ctx, bounceFor("twice@myco.test", connector.BounceHard, "550 first report")); err != nil || !marked {
		t.Fatalf("first report: marked=%v err=%v", marked, err)
	}
	marked, err := e.store.RecordBounce(ctx, bounceFor("twice@myco.test", connector.BounceSoft, "452 second report"))
	if err != nil {
		t.Fatalf("second report: %v", err)
	}
	if marked {
		t.Error("a replay re-marked the row")
	}
	var events int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM event_outbox WHERE envelope->>'type' = 'comms.delivery_bounced'`).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if events != 1 {
		t.Errorf("outbox events = %d, want 1 — a no-op replay emits nothing", events)
	}
}

// A report naming mail this installation never sent is a normal input
// answered with no mark and no error. A PENDING delivery is markable — the
// report proves the wire carried it and the receipt write can lose the race
// against it — but a report failing the owner or recipient match records
// nothing, which is what makes a forged report inert.
func TestRecordBounceRefusesWhatItCannotVerify(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	pending := e.stage(t, e.baseInput(e.activity, "raced@myco.test"))
	ctx := e.asCapturingConnector(e.user.UUID)

	if marked, err := e.store.RecordBounce(ctx, bounceFor("not-ours@elsewhere.test", connector.BounceHard, "x")); err != nil || marked {
		t.Errorf("unknown message: marked=%v err=%v, want false and nil", marked, err)
	}
	stranger := e.asCapturingConnector(ids.NewV7())
	if marked, err := e.store.RecordBounce(stranger, bounceFor("raced@myco.test", connector.BounceHard, "x")); err != nil || marked {
		t.Errorf("another mailbox's capture: marked=%v err=%v, want false and nil", marked, err)
	}
	wrongAddress := bounceFor("raced@myco.test", connector.BounceHard, "x")
	wrongAddress.Recipient = "nobody@customer.example"
	if marked, err := e.store.RecordBounce(ctx, wrongAddress); err != nil || marked {
		t.Errorf("an address the mail never went to: marked=%v err=%v, want false and nil", marked, err)
	}
	if _, _, ok := e.bounceMark(t, pending); ok {
		t.Fatal("a refused report left a mark")
	}
	if marked, err := e.store.RecordBounce(ctx, bounceFor("raced@myco.test", connector.BounceHard, "x")); err != nil || !marked {
		t.Errorf("the report that lost the receipt race: marked=%v err=%v, want the pending row marked", marked, err)
	}
}

// stoppedAddresses records what the store hands its bounce observer.
type stoppedAddresses struct{ facts []HardBounceFact }

var _ BounceObserver = (*stoppedAddresses)(nil)

func (s *stoppedAddresses) HardBounceTx(_ context.Context, _ pgx.Tx, fact HardBounceFact) error {
	s.facts = append(s.facts, fact)
	return nil
}

// A report names the mail by its Message-ID, so the provider's own id may be
// empty. Only the first recipient's report finds a mark left to set.
func TestAReportOnAMailWhoseReceiptWasLostMarksItAndStopsEachDeadAddress(t *testing.T) {
	t.Parallel()
	for name, providerID := range map[string]string{"with the provider's id": "prov-lost", "with an empty id": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := setupStore(t)
			stopped := &stoppedAddresses{}
			e.store.bounce = stopped
			delivery := e.stage(t, e.baseInput(e.activity, "lost@myco.test"))
			if err := e.store.ParkTransmitted(e.ctx, delivery, receiptUnrecordedReason, providerID); err != nil {
				t.Fatalf("ParkTransmitted: %v", err)
			}
			ctx := e.asCapturingConnector(e.user.UUID)
			for _, tc := range []struct {
				address string
				marks   bool
			}{{"buyer@example.com", true}, {"cc@example.com", false}} {
				report := bounceFor("lost@myco.test", connector.BounceHard, "550 5.1.1 user unknown")
				report.Recipient, report.AuthorProven = tc.address, true
				if marked, err := e.store.RecordBounce(ctx, report); err != nil || marked != tc.marks {
					t.Errorf("the report on %s: marked=%v err=%v, want marked=%v", tc.address, marked, err, tc.marks)
				}
			}
			if kind, reason, ok := e.bounceMark(t, delivery); !ok || kind != "hard" || reason != "550 5.1.1 user unknown" {
				t.Errorf("mark = (%q, %q, %v), want the first report's", kind, reason, ok)
			}
			want := []HardBounceFact{{Address: "buyer@example.com", DeliveryID: delivery}, {Address: "cc@example.com", DeliveryID: delivery}}
			if !slices.Equal(stopped.facts, want) {
				t.Errorf("stopped %+v, want %+v", stopped.facts, want)
			}
		})
	}
}

func TestAReportOnAMailTheProviderNeverTookMarksAndStopsNothing(t *testing.T) {
	t.Parallel()
	for name, stop := range map[string]func(*storeEnv, ids.UUID) error{
		"given up on": func(e *storeEnv, delivery ids.UUID) error {
			return e.store.Park(e.ctx, delivery, "the retry ladder is exhausted")
		},
		"outcome unknown": func(e *storeEnv, delivery ids.UUID) error {
			if err := e.store.MarkInFlight(e.ctx, delivery); err != nil {
				return err
			}
			return e.store.Park(e.ctx, delivery, unknownOutcomeReason)
		},
		"stopped by its sender": func(e *storeEnv, delivery ids.UUID) error {
			ctx := principal.WithCorrelationID(e.ctx, ids.NewV7())
			return e.store.db.Tx(ctx, func(tx pgx.Tx) error {
				_, err := e.store.StopBySenderTx(ctx, tx, delivery)
				return err
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := setupStore(t)
			stopped := &stoppedAddresses{}
			e.store.bounce = stopped
			delivery := e.stage(t, e.baseInput(e.activity, "never@myco.test"))
			if err := stop(e, delivery); err != nil {
				t.Fatalf("stopping the mail: %v", err)
			}
			report := bounceFor("never@myco.test", connector.BounceHard, "550 5.1.1 user unknown")
			report.AuthorProven = true
			if marked, err := e.store.RecordBounce(e.asCapturingConnector(e.user.UUID), report); err != nil || marked || len(stopped.facts) != 0 {
				t.Errorf("marked=%v, stopped %+v, err=%v; want nothing marked or stopped", marked, stopped.facts, err)
			}
		})
	}
}

// asSharedMailboxSync is who reports a bounce out of a shared mailbox: the
// connector alone, with no member behind it.
func (e *storeEnv) asSharedMailboxSync() context.Context {
	ctx := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalConnector, ID: "connector:graph",
	})
	return principal.WithCorrelationID(ctx, ids.NewV7())
}

// sentFromMailbox sends one delivery and records the mailbox it went out
// from, as a member's reply as a shared mailbox is recorded. comms reads only
// connection_id, so the mailbox row needs no shared mailbox setup.
func (e *storeEnv) sentFromMailbox(t *testing.T, messageID string) (delivery, connection ids.UUID) {
	t.Helper()
	delivery = e.sentDelivery(t, messageID)
	ctx := context.Background()
	if err := e.owner.QueryRow(ctx, `INSERT INTO capture_connection (provider, user_id, status)
		VALUES ('gmail', $1, 'connected') RETURNING id`, e.user).Scan(&connection); err != nil {
		t.Fatalf("connecting the sending mailbox: %v", err)
	}
	if _, err := e.owner.Exec(ctx, `UPDATE comms_outbound SET connection_id = $1 WHERE id = $2`,
		connection, delivery); err != nil {
		t.Fatalf("recording the sending mailbox: %v", err)
	}
	return delivery, connection
}

// A shared mailbox has no owner. Its report is checked against the mailbox
// the message went out from, where an owner check refused it and failed the
// mailbox's whole sync.
func TestRecordSharedMailboxBounceMarksMailSentFromThatMailbox(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	id, connection := e.sentFromMailbox(t, "shared-reply@myco.test")
	ctx := e.asSharedMailboxSync()

	if _, err := e.store.RecordBounce(ctx, bounceFor("shared-reply@myco.test", connector.BounceHard, "x")); err == nil {
		t.Fatal("RecordBounce accepted a report with no mailbox owner")
	}
	marked, err := e.store.RecordSharedMailboxBounce(ctx,
		bounceFor("shared-reply@myco.test", connector.BounceHard, "550 5.1.1 user unknown"), connection)
	if err != nil {
		t.Fatalf("RecordSharedMailboxBounce: %v", err)
	}
	if !marked {
		t.Fatal("the row sent from the shared mailbox was not marked")
	}
	if kind, reason, ok := e.bounceMark(t, id); !ok || kind != "hard" || reason != "550 5.1.1 user unknown" {
		t.Errorf("mark = (%q, %q, %v), want (hard, 550 5.1.1 user unknown, true)", kind, reason, ok)
	}
}

// The mailbox check still holds for a shared mailbox. A report in it records
// nothing for a member's own mail, or for mail another mailbox sent.
func TestRecordSharedMailboxBounceRefusesMailItDidNotSend(t *testing.T) {
	t.Parallel()
	e := setupStore(t)
	own := e.sentDelivery(t, "own@myco.test")
	fromShared, connection := e.sentFromMailbox(t, "from-shared@myco.test")
	ctx := e.asSharedMailboxSync()

	if marked, err := e.store.RecordSharedMailboxBounce(ctx, bounceFor("own@myco.test", connector.BounceHard, "x"), connection); err != nil || marked {
		t.Errorf("a member's own mail: marked=%v err=%v, want false and nil", marked, err)
	}
	if marked, err := e.store.RecordSharedMailboxBounce(ctx, bounceFor("from-shared@myco.test", connector.BounceHard, "x"), ids.NewV7()); err != nil || marked {
		t.Errorf("another mailbox's report: marked=%v err=%v, want false and nil", marked, err)
	}
	if _, err := e.store.RecordSharedMailboxBounce(ctx, bounceFor("from-shared@myco.test", connector.BounceHard, "x"), ids.UUID{}); err == nil {
		t.Error("a report naming no mailbox was accepted")
	}
	for _, id := range []ids.UUID{own, fromShared} {
		if _, _, ok := e.bounceMark(t, id); ok {
			t.Errorf("a refused report left a mark on %s", id)
		}
	}
}
