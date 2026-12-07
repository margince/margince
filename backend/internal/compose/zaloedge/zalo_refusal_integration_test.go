// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package zaloedge_test

// An event that no saved OA secret key signs is still refused with a 403. The
// Official Account it names counts it, so an admin can see that Zalo's events
// arrive and fail, which a wrong key otherwise hides.

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (e *env) health(t *testing.T, connection ids.UUID) capture.ChatHealth {
	t.Helper()
	conns, err := e.store.ListZaloOAConnections(e.admin)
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
	if rec := e.post(body, sign("a-rotated-key", body)); rec.Code != http.StatusForbidden {
		t.Fatalf("status %d, want 403 for an event no saved key signs", rec.Code)
	}
}

func TestARefusedEventIsCountedOnTheAccountItNames(t *testing.T) {
	t.Parallel()
	e := setup(t)
	a := e.connect(t, "9990020", "k20")
	bystander := e.connect(t, "9990021", "k21")
	body := inbound(a.oaID, "5550001", "msg-1", "hello")

	e.refuse(t, body)
	first := e.health(t, a.conn.ID)
	if first.RefusedDeliveries != 1 || first.RefusedSince == nil || first.LastRefusedAt == nil {
		t.Fatalf("after one refusal: %d refused since %v, last %v; want 1 with both times", first.RefusedDeliveries, first.RefusedSince, first.LastRefusedAt)
	}
	e.refuse(t, body)
	second := e.health(t, a.conn.ID)
	if second.RefusedDeliveries != 2 || !second.RefusedSince.Equal(*first.RefusedSince) {
		t.Errorf("after two refusals: %d refused since %v; want 2 since the first refusal", second.RefusedDeliveries, second.RefusedSince)
	}
	if other := e.health(t, bystander.conn.ID); other.RefusedDeliveries != 0 {
		t.Errorf("an account the event does not name counts %d refusals", other.RefusedDeliveries)
	}
	if e.rawRows(t) != 0 || e.ingestJobs(t) != 0 {
		t.Errorf("a refused event left %d raw rows and %d jobs", e.rawRows(t), e.ingestJobs(t))
	}
}

func TestAStoredMessageClearsTheRefusals(t *testing.T) {
	t.Parallel()
	e := setup(t)
	a := e.connect(t, "9990022", "k22")
	e.refuse(t, inbound(a.oaID, "5550001", "msg-1", "hello"))

	body := inbound(a.oaID, "5550001", "msg-2", "hello again")
	if rec := e.post(body, sign(a.secret, body)); rec.Code != http.StatusOK {
		t.Fatalf("signed event status %d, want 200", rec.Code)
	}
	if h := e.health(t, a.conn.ID); h.RefusedDeliveries != 0 || h.RefusedSince != nil || h.LastRefusedAt == nil {
		t.Errorf("after a stored message: %d refused since %v, last %v; want 0, no start, the last refusal kept", h.RefusedDeliveries, h.RefusedSince, h.LastRefusedAt)
	}
}

func TestARefusalNamingNoLiveAccountIsNotCounted(t *testing.T) {
	t.Parallel()
	e := setup(t)
	a := e.connect(t, "9990023", "k23")
	own := inbound(a.oaID, "5550001", "msg-1", "hello")
	for name, body := range map[string][]byte{
		"an unknown account": inbound("9990099", "5550001", "msg-1", "hello"),
		"another app":        bytes.Replace(own, []byte(`"app_id":"`+appID+`"`), []byte(`"app_id":"another-app"`), 1),
		"no event at all":    []byte(`not json`),
	} {
		if rec := e.post(body, sign("a-rotated-key", body)); rec.Code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", name, rec.Code)
		}
	}
	if counted := e.count(t, `SELECT count(*) FROM capture_sync_state WHERE refused_deliveries > 0 OR last_refused_at IS NOT NULL`); counted != 0 {
		t.Errorf("%d accounts counted a refusal that named no live account of theirs", counted)
	}
}

func TestAnAccountTheSigningKeyDoesNotCoverCountsTheRefusal(t *testing.T) {
	t.Parallel()
	e := setup(t)
	signer := e.connect(t, "9990024", "k24")
	named := e.connect(t, "9990025", "k25")
	body := inbound(named.oaID, "5550001", "msg-1", "hello")

	if rec := e.post(body, sign(signer.secret, body)); rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200 for an event one saved key signs", rec.Code)
	}
	if h := e.health(t, named.conn.ID); h.RefusedDeliveries != 1 {
		t.Errorf("the named account counts %d refusals, want 1", h.RefusedDeliveries)
	}
	if h := e.health(t, signer.conn.ID); h.RefusedDeliveries != 0 || h.LastRefusedAt != nil {
		t.Errorf("the signing account counts %d refusals, want none", h.RefusedDeliveries)
	}
	if e.rawRows(t) != 0 {
		t.Errorf("an event for an account the key does not cover left %d raw rows", e.rawRows(t))
	}
}

func TestAnEventThatIsNoMessageCountsOnAnAccountTheSigningKeyDoesNotCover(t *testing.T) {
	t.Parallel()
	e := setup(t)
	signer := e.connect(t, "9990027", "k27")
	named := e.connect(t, "9990028", "k28")
	body := []byte(fmt.Sprintf(`{"app_id":%q,"event_name":"follow","timestamp":%q,"follower":{"id":"5550001"},"oa_id":%q}`, appID, timestamp, named.oaID))

	if rec := e.post(body, sign(signer.secret, body)); rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200 for an event one saved key signs", rec.Code)
	}
	if h := e.health(t, named.conn.ID); h.RefusedDeliveries != 1 {
		t.Errorf("the named account counts %d refusals of a follow, want 1 as for an unsigned one", h.RefusedDeliveries)
	}
	if h := e.health(t, signer.conn.ID); h.RefusedDeliveries != 0 {
		t.Errorf("the signing account counts %d refusals, want none", h.RefusedDeliveries)
	}
}

func TestAnAccountWhoseKeyCannotBeReadCountsTheRefusal(t *testing.T) {
	t.Parallel()
	e := setup(t)
	a := e.connect(t, "9990026", "k26")
	if _, err := e.owner.Exec(context.Background(), `UPDATE channel_connection SET events_credential_ref = 'a-ref-the-vault-lost' WHERE id = $1`, a.conn.ID); err != nil {
		t.Fatal(err)
	}
	body := inbound(a.oaID, "5550001", "msg-1", "hello")
	if rec := e.post(body, sign(a.secret, body)); rec.Code != http.StatusForbidden {
		t.Fatalf("status %d, want 403 while the saved key cannot be read", rec.Code)
	}
	if h := e.health(t, a.conn.ID); h.RefusedDeliveries != 1 {
		t.Errorf("the account counts %d refusals, want 1", h.RefusedDeliveries)
	}
}

func TestADisconnectedAccountDoesNotCountRefusals(t *testing.T) {
	t.Parallel()
	e := setup(t)
	a := e.connect(t, "9990027", "k27")
	if err := e.store.DisconnectZaloOA(e.admin, a.conn.ID); err != nil {
		t.Fatal(err)
	}
	e.refuse(t, inbound(a.oaID, "5550001", "msg-1", "hello"))
	if counted := e.count(t, `SELECT count(*) FROM capture_sync_state WHERE refused_deliveries > 0 OR last_refused_at IS NOT NULL`); counted != 0 {
		t.Errorf("%d accounts counted a refusal naming a disconnected account", counted)
	}
}
