// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A same-key retry of an outcome that archived its lead answers the first result.
// It does so only while the lead and its new records are still as it left them.

import (
	"context"
	"net/http"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

// replayWorld presses a closing outcome once and answers its key and body.
type replayWorld struct {
	a    *outcomeApp
	lead string
	body AnyMap
	key  string
	out  crmcontracts.CallOutcomeResult
}

func newReplayWorld(t *testing.T, opensDeal bool) replayWorld {
	t.Helper()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	body := AnyMap{"item": AnyMap{"kind": "lead", "id": lead}, "outcome": "not_interested", "reason_id": a.noInterestReasonID()}
	if opensDeal {
		body = a.leadMeeting(lead, AnyMap{"open_deal": true})
	}
	w := replayWorld{a: a, lead: lead, body: body, key: "replay-key"}
	status, out := a.outcomeKeyed(body, w.key)
	if status != http.StatusOK {
		t.Fatalf("the first press answered %d, want 200", status)
	}
	w.out = out
	if status, _ := a.outcomeKeyed(body, w.key); status != http.StatusOK {
		t.Fatalf("the plain same-key retry answered %d, want 200", status)
	}
	return w
}

// retryFindsNoRecord holds that a same-key retry answers 404 once the record it
// would return is out of the caller's reach.
func (w replayWorld) retryFindsNoRecord(why string) {
	w.a.t.Helper()
	if status, _ := w.a.outcomeKeyed(w.body, w.key); status != http.StatusNotFound {
		w.a.t.Errorf("the same-key retry %s answered %d, want 404", why, status)
	}
}

func (w replayWorld) sql(query string, args ...any) {
	w.a.t.Helper()
	if _, err := w.a.e.Owner.Exec(context.Background(), query, args...); err != nil {
		w.a.t.Fatalf("%s: %v", query, err)
	}
}

func TestAReplayAfterTheLeadWasErasedAnswers404(t *testing.T) {
	t.Parallel()
	w := newReplayWorld(t, false)
	w.sql(`UPDATE lead SET full_name = 'Anonymized Lead', email = NULL WHERE id = $1`, w.lead)
	w.retryFindsNoRecord("after the lead was anonymized")
}

func TestAReplayAfterTheLeadWentUnderLegalHoldAnswers404(t *testing.T) {
	t.Parallel()
	w := newReplayWorld(t, false)
	w.sql(`UPDATE lead SET legal_hold = true WHERE id = $1`, w.lead)
	w.retryFindsNoRecord("after a legal hold")
}

func TestAReplayAfterTheLeadWasReopenedAndClosedAgainAnswers404(t *testing.T) {
	t.Parallel()
	w := newReplayWorld(t, false)
	if status := w.a.e.Call(t, "POST", "/v1/leads/"+w.lead+"/reopen", nil, nil, nil); status != http.StatusOK {
		t.Fatalf("reopening answered %d, want 200", status)
	}
	closing := AnyMap{"reason_id": w.a.noInterestReasonID(), "note": "again"}
	if status := w.a.e.Call(t, "DELETE", "/v1/leads/"+w.lead, closing, nil, nil); status != http.StatusOK {
		t.Fatalf("closing again answered %d, want 200", status)
	}
	w.retryFindsNoRecord("after a reopen and a second close")
}

func TestAReplayAfterTheOpenedContactWasArchivedAnswers404(t *testing.T) {
	t.Parallel()
	w := newReplayWorld(t, true)
	w.sql(`UPDATE contact SET archived_at = now() WHERE id = $1`, w.out.Opened.ContactId)
	w.retryFindsNoRecord("after the new contact was archived")
}

func TestAReplayAfterTheOpenedDealWasArchivedAnswers404(t *testing.T) {
	t.Parallel()
	w := newReplayWorld(t, true)
	w.sql(`UPDATE deal SET archived_at = now() WHERE id = $1`, w.out.Opened.DealId)
	w.retryFindsNoRecord("after the new deal was archived")
}
