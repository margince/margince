// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package whatsappedge_test

// A delivery that no saved app secret signs is still refused with a 403. The
// number it names counts it, so an admin can see that Meta's deliveries arrive
// and fail, which a wrong app secret otherwise hides.

import (
	"context"
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (e *env) health(t *testing.T, connection ids.UUID) capture.ChatHealth {
	t.Helper()
	conns, err := e.store.ListWhatsAppConnections(e.admin)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range conns {
		if c.ID == connection {
			return c.ChatHealth
		}
	}
	t.Fatalf("connection %s is not listed", connection)
	return capture.ChatHealth{}
}

func (e *env) refuse(t *testing.T, body []byte) {
	t.Helper()
	if rec := e.post(body, sign("a-rotated-secret", body)); rec.Code != http.StatusForbidden {
		t.Fatalf("status %d, want 403 for a delivery no saved secret signs", rec.Code)
	}
}

func TestARefusedDeliveryIsCountedOnTheNumberItNames(t *testing.T) {
	t.Parallel()
	e := setup(t)
	n := e.connect(t, "p20", "app-secret-20")
	bystander := e.connect(t, "p21", "app-secret-21")
	// Two items of one number are one delivery, and count once.
	body := batch(change(n.phoneID, msg("wamid.A", "hello"), msg("wamid.B", "again")))

	e.refuse(t, body)
	first := e.health(t, n.conn.ID)
	if first.RefusedDeliveries != 1 || first.RefusedSince == nil || first.LastRefusedAt == nil {
		t.Fatalf("after one refusal: %d refused since %v, last %v; want 1 with both times", first.RefusedDeliveries, first.RefusedSince, first.LastRefusedAt)
	}
	e.refuse(t, body)
	second := e.health(t, n.conn.ID)
	if second.RefusedDeliveries != 2 || !second.RefusedSince.Equal(*first.RefusedSince) || second.LastRefusedAt.Before(*first.LastRefusedAt) {
		t.Errorf("after two refusals: %d refused since %v, last %v; want 2 since the first refusal", second.RefusedDeliveries, second.RefusedSince, second.LastRefusedAt)
	}
	if other := e.health(t, bystander.conn.ID); other.RefusedDeliveries != 0 || other.RefusedSince != nil {
		t.Errorf("a number the delivery does not name counts %d refusals", other.RefusedDeliveries)
	}
	if e.rawRows(t) != 0 || e.ingestJobs(t) != 0 {
		t.Errorf("a refused delivery left %d raw rows and %d jobs", e.rawRows(t), e.ingestJobs(t))
	}
}

func TestAStoredMessageClearsTheRefusals(t *testing.T) {
	t.Parallel()
	e := setup(t)
	n := e.connect(t, "p22", "app-secret-22")
	body := batch(change(n.phoneID, msg("wamid.A", "hello")))
	e.refuse(t, body)

	if rec := e.post(body, sign(n.secret, body)); rec.Code != http.StatusOK {
		t.Fatalf("signed delivery status %d, want 200", rec.Code)
	}
	if h := e.health(t, n.conn.ID); h.RefusedDeliveries != 0 || h.RefusedSince != nil || h.LastRefusedAt == nil {
		t.Errorf("after a stored message: %d refused since %v, last %v; want 0, no start, the last refusal kept", h.RefusedDeliveries, h.RefusedSince, h.LastRefusedAt)
	}
}

func TestARefusalNamingNoLiveNumberIsNotCounted(t *testing.T) {
	t.Parallel()
	e := setup(t)
	n := e.connect(t, "p23", "app-secret-23")
	for name, body := range map[string][]byte{
		"an unknown number": batch(change("p-unknown", msg("wamid.A", "hello"))),
		"another business account": []byte(`{"object":"whatsapp_business_account","entry":[{"id":"other-waba","changes":[` +
			change(n.phoneID, msg("wamid.B", "hello")) + `]}]}`),
		"no payload at all": []byte(`not json`),
	} {
		if rec := e.post(body, sign("a-rotated-secret", body)); rec.Code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", name, rec.Code)
		}
	}
	if counted := e.count(t, `SELECT count(*) FROM capture_sync_state WHERE refused_deliveries > 0 OR last_refused_at IS NOT NULL`); counted != 0 {
		t.Errorf("%d accounts counted a refusal that named no live number of theirs", counted)
	}
}

func TestANumberTheSigningSecretDoesNotCoverCountsTheRefusal(t *testing.T) {
	t.Parallel()
	e := setup(t)
	signer := e.connect(t, "p24", "app-secret-24")
	stale := e.connect(t, "p25", "app-secret-25")
	body := batch(change(signer.phoneID, msg("wamid.A", "for the signer")), change(stale.phoneID, msg("wamid.B", "for the stale one")))

	if rec := e.post(body, sign(signer.secret, body)); rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200 for a delivery one saved secret signs", rec.Code)
	}
	if h := e.health(t, stale.conn.ID); h.RefusedDeliveries != 1 {
		t.Errorf("the number whose secret did not sign counts %d refusals, want 1", h.RefusedDeliveries)
	}
	if h := e.health(t, signer.conn.ID); h.RefusedDeliveries != 0 || h.LastRefusedAt != nil {
		t.Errorf("the signing number counts %d refusals, want none", h.RefusedDeliveries)
	}
}

func TestANumberWhoseSecretCannotBeReadCountsTheRefusal(t *testing.T) {
	t.Parallel()
	e := setup(t)
	n := e.connect(t, "p26", "app-secret-26")
	if _, err := e.owner.Exec(context.Background(), `UPDATE channel_connection SET events_credential_ref = 'a-ref-the-vault-lost' WHERE id = $1`, n.conn.ID); err != nil {
		t.Fatal(err)
	}
	body := batch(change(n.phoneID, msg("wamid.A", "hello")))
	if rec := e.post(body, sign(n.secret, body)); rec.Code != http.StatusForbidden {
		t.Fatalf("status %d, want 403 while the saved secret cannot be read", rec.Code)
	}
	if h := e.health(t, n.conn.ID); h.RefusedDeliveries != 1 {
		t.Errorf("the number counts %d refusals, want 1", h.RefusedDeliveries)
	}
}

func TestADisconnectedNumberDoesNotCountRefusals(t *testing.T) {
	t.Parallel()
	e := setup(t)
	n := e.connect(t, "p27", "app-secret-27")
	if err := e.store.DisconnectWhatsApp(e.admin, n.conn.ID); err != nil {
		t.Fatal(err)
	}
	e.refuse(t, batch(change(n.phoneID, msg("wamid.A", "hello"))))
	if counted := e.count(t, `SELECT count(*) FROM capture_sync_state WHERE refused_deliveries > 0 OR last_refused_at IS NOT NULL`); counted != 0 {
		t.Errorf("%d accounts counted a refusal naming a disconnected number", counted)
	}
}
