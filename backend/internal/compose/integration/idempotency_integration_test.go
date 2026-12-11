// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The contract's Idempotency-Key promise, end to end: a keyed POST
// replayed with the identical body returns the ORIGINAL status and body
// and creates exactly one domain row; the same key with a different
// body is refused (409 idempotency_key_conflict, per the parameter's
// contract description) instead of silently replaying mismatched
// intent; and the transport key takes precedence over the natural
// (source_system, source_id) dedupe on logActivity — the replay never
// reaches the store.

import (
	"context"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
)

func TestIdempotencyKeyReplay(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)

	apptest.BootstrapWorkspaceSession(t, e, "Idem Probe", "admin@idem.test", "Admin")

	keyed := map[string]string{"Idempotency-Key": "lead-retry-1"}
	leadReq := AnyMap{
		"full_name":    "Retry Prospect",
		"email":        "retry@example.org",
		"company_name": "Retry AG",
		"source":       "import",
	}

	var first AnyMap
	if status := e.Call(t, "POST", "/v1/leads", leadReq, keyed, &first); status != http.StatusCreated {
		t.Fatalf("keyed create lead = %d %v", status, first)
	}

	// The replay is byte-identical: same status, same body — NOT the 409
	// the natural email dedupe would answer if the request re-executed.
	var replay AnyMap
	if status := e.Call(t, "POST", "/v1/leads", leadReq, keyed, &replay); status != http.StatusCreated {
		t.Fatalf("keyed replay = %d %v, want the original 201", status, replay)
	}
	if !reflect.DeepEqual(first, replay) {
		t.Errorf("replayed response differs from the original:\n first: %v\nreplay: %v", first, replay)
	}

	// Exactly one lead landed.
	var leads struct {
		Data []AnyMap `json:"data"`
	}
	if status := e.Call(t, "GET", "/v1/leads", nil, nil, &leads); status != http.StatusOK {
		t.Fatalf("list leads = %d", status)
	}
	if len(leads.Data) != 1 {
		t.Fatalf("replayed create produced %d leads, want exactly 1", len(leads.Data))
	}

	// The same key with a DIFFERENT body is a conflict, never a replay.
	var problem AnyMap
	status := e.Call(t, "POST", "/v1/leads", AnyMap{
		"full_name": "Different Intent",
		"email":     "other@example.org",
		"source":    "import",
	}, keyed, &problem)
	if status != http.StatusConflict || problem["code"] != "idempotency_key_conflict" {
		t.Fatalf("mismatched body under a reused key = %d %v, want 409 idempotency_key_conflict", status, problem)
	}
}

// A replay is a read, and the recorded body is a frozen copy of the record.
// Once the record is gone the copy must go with it: Art. 17 erasure anonymizes
// the row in place, stamps archived_at and leaves owner_id alone, so a probe
// that only asks "is this still yours" answers yes for a tombstone and the
// middleware hands back the pre-erasure snapshot every live read path now
// refuses. The replay probe is live-only for exactly that reason.
func TestIdempotencyReplayRefusesAnArchivedRecord(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)

	apptest.BootstrapWorkspaceSession(t, e, "Idem Erase", "admin@idemerase.test", "Admin")

	keyed := map[string]string{"Idempotency-Key": "lead-erase-1"}
	leadReq := AnyMap{
		"full_name":    "Erasable Prospect",
		"email":        "erasable@example.org",
		"company_name": "Erasable AG",
		"source":       "import",
	}

	var first AnyMap
	if status := e.Call(t, "POST", "/v1/leads", leadReq, keyed, &first); status != http.StatusCreated {
		t.Fatalf("keyed create lead = %d %v", status, first)
	}
	leadID, _ := first["id"].(string)
	if leadID == "" {
		t.Fatalf("created lead carries no id: %v", first)
	}

	// The positive control, BEFORE the record goes: the replay works, so a
	// later refusal is the archive doing it and not the mechanism being broken.
	var live AnyMap
	if status := e.Call(t, "POST", "/v1/leads", leadReq, keyed, &live); status != http.StatusCreated {
		t.Fatalf("replay while the record is live = %d %v, want the original 201", status, live)
	}

	if status := e.Call(t, "DELETE", "/v1/leads/"+leadID, nil, nil, nil); status != http.StatusOK {
		t.Fatalf("archiving the lead = %d, want 200", status)
	}

	var problem AnyMap
	status := e.Call(t, "POST", "/v1/leads", leadReq, keyed, &problem)
	if status != http.StatusNotFound {
		t.Fatalf("replay after the record was archived = %d %v, want 404 — the recorded body is a snapshot of a record that no longer exists",
			status, problem)
	}
	if problem["full_name"] != nil || problem["email"] != nil {
		t.Errorf("the refused replay leaked the recorded record body: %v", problem)
	}
}

// TestAPromoteReplayStillWorksThoughItArchivedItsOwnLead is the boundary the
// companion probe has to respect.
//
// Promoting a lead ARCHIVES it, and the response names that lead. A companion
// probe that asked whether the lead is still LIVE would answer no on every
// promote — refusing the retry the idempotency key exists to serve, which is a
// worse failure than the disclosure it was meant to close. What a companion
// discloses is an id, so what it is checked against is row SCOPE.
func TestAPromoteReplayStillWorksThoughItArchivedItsOwnLead(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	apptest.BootstrapWorkspaceSession(t, e, "Idem Promote", "admin@idempromote.test", "Admin")

	var lead AnyMap
	if status := e.Call(t, "POST", "/v1/leads", AnyMap{
		"full_name":    "Promotable Prospect",
		"email":        "promotable@example.org",
		"company_name": "Promotable AG",
		"source":       "import",
	}, nil, &lead); status != http.StatusCreated {
		t.Fatalf("create lead = %d %v", status, lead)
	}
	leadID, _ := lead["id"].(string)
	if leadID == "" {
		t.Fatalf("created lead carries no id: %v", lead)
	}

	keyed := map[string]string{"Idempotency-Key": "promote-retry-1"}
	var first AnyMap
	promoteReq := AnyMap{"trigger": "human_qualify"}
	if status := e.Call(t, "POST", "/v1/leads/"+leadID+"/promote", promoteReq, keyed, &first); status != http.StatusOK {
		t.Fatalf("promote = %d %v", status, first)
	}
	if first["lead_id"] == nil {
		t.Fatalf("the promotion names no lead, so this test would prove nothing about the companion: %v", first)
	}

	// The lead is archived BY the promotion, so this is the retry a live probe
	// would have refused.
	var replay AnyMap
	if status := e.Call(t, "POST", "/v1/leads/"+leadID+"/promote", promoteReq, keyed, &replay); status != http.StatusOK {
		t.Fatalf("promote replay = %d %v, want the original 200 — the lead it archived is not a lost companion", status, replay)
	}
	if !reflect.DeepEqual(first, replay) {
		t.Errorf("replayed response differs from the original:\n first: %v\nreplay: %v", first, replay)
	}
}

// TestIdempotencyKeyReplay_createOfferTemplate proves the promise where the
// store ALSO carries a natural key, which is the case the two arms below
// separate.
//
// A retried create here is refused by offer_template_name_unique whether or
// not transport idempotency exists, so the row count alone proves nothing.
// What it proves is the SHAPE of the answer: a replay under the same key
// returns the original 201 and the original body, not the 409 the name
// constraint would raise on its own. A caller retrying a request it never
// saw the answer to gets told the record it made, rather than told that
// somebody else already made one.
func TestIdempotencyKeyReplay_createOfferTemplate(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)

	keyed := map[string]string{"Idempotency-Key": "offer-template-retry-1"}
	templateReq := AnyMap{
		"name":   "Retried Standard DE",
		"layout": AnyMap{"logo_url": "https://example.test/logo.png"},
	}

	var first AnyMap
	if status := e.Call(t, "POST", "/v1/offer-templates", templateReq, keyed, &first); status != http.StatusCreated {
		t.Fatalf("keyed create offer template = %d %v", status, first)
	}
	var replay AnyMap
	if status := e.Call(t, "POST", "/v1/offer-templates", templateReq, keyed, &replay); status != http.StatusCreated {
		t.Fatalf("keyed replay = %d %v, want the original 201", status, replay)
	}
	if !reflect.DeepEqual(first, replay) {
		t.Errorf("replayed response differs from the original:\n first: %v\nreplay: %v", first, replay)
	}

	var templates struct {
		Data []AnyMap `json:"data"`
	}
	if status := e.Call(t, "GET", "/v1/offer-templates", nil, nil, &templates); status != http.StatusOK {
		t.Fatalf("list offer templates = %d", status)
	}
	if len(templates.Data) != 1 {
		t.Fatalf("replayed create produced %d offer templates, want exactly 1", len(templates.Data))
	}
	// The replay is the RECORDED answer, not a second write refused by the
	// name constraint: a 409 here would also have left exactly one row.
	if replay["id"] != first["id"] {
		t.Errorf("the replay answered about a different record: first %v, replay %v",
			first["id"], replay["id"])
	}

	// The same key with a DIFFERENT body is a conflict, never a replay.
	var problem AnyMap
	status := e.Call(t, "POST", "/v1/offer-templates", AnyMap{
		"name":   "A Different Template",
		"layout": AnyMap{"logo_url": "https://example.test/other.png"},
	}, keyed, &problem)
	if status != http.StatusConflict || problem["code"] != "idempotency_key_conflict" {
		t.Fatalf("mismatched body under a reused key = %d %v, want 409 idempotency_key_conflict", status, problem)
	}
}

func TestIdempotencyKeyReplay_logActivity(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)

	apptest.BootstrapWorkspaceSession(t, e, "Idem Activity", "admin@idem-act.test", "Admin")

	var contact AnyMap
	if status := e.Call(t, "POST", "/v1/contacts", AnyMap{
		"linkedin_url": apptest.ContactProfile(),
		"full_name":    "Idem Contact", "source": "manual",
	}, nil, &contact); status != http.StatusCreated {
		t.Fatalf("create contact = %d %v", status, contact)
	}

	keyed := map[string]string{"Idempotency-Key": "act-retry-1"}
	logReq := AnyMap{
		"kind":    "note",
		"subject": "Keyed note",
		"source":  "manual",
		"links":   []AnyMap{{"entity_type": "contact", "entity_id": contact["id"]}},
	}

	var first, replay AnyMap
	if status := e.Call(t, "POST", "/v1/activities", logReq, keyed, &first); status != http.StatusCreated {
		t.Fatalf("keyed log activity = %d %v", status, first)
	}
	if status := e.Call(t, "POST", "/v1/activities", logReq, keyed, &replay); status != http.StatusCreated {
		t.Fatalf("keyed activity replay = %d %v, want the original 201", status, replay)
	}
	if first["id"] != replay["id"] {
		t.Errorf("replay returned a different activity: %v vs %v", first["id"], replay["id"])
	}

	var activities struct {
		Data []AnyMap `json:"data"`
	}
	if status := e.Call(t, "GET", "/v1/activities", nil, nil, &activities); status != http.StatusOK {
		t.Fatalf("list activities = %d", status)
	}
	if len(activities.Data) != 1 {
		t.Fatalf("replayed log produced %d activities, want exactly 1", len(activities.Data))
	}
}

// TestAScheduledSendReplayProbesTheScheduleNotTheActivity is the alt-table half
// of the replay probe.
//
// One route answers two tables behind the same "id": the outbound ACTIVITY when
// the message went now, the SCHEDULED SEND when the caller asked for later, and
// scheduled_at is what tells them apart. Probing the activity table for a
// scheduled send would look up an id that is not there and refuse every retry.
func TestAScheduledSendReplayProbesTheScheduleNotTheActivity(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)

	route := "/v1/activities/" + p.activityID + "/send-email"
	keyed := map[string]string{"Idempotency-Key": "schedule-retry-1"}
	req := AnyMap{
		"subject": "Monday morning", "body": "Written the night before.",
		"to": []string{"buyer@preflight.test"}, "consent_purpose": "transactional",
		"scheduled_at": time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339),
		"scheduled_tz": "Europe/Berlin",
	}

	var first AnyMap
	if status := p.Call(t, "POST", route, req, keyed, &first); status != http.StatusCreated {
		t.Fatalf("keyed schedule = %d %v", status, first)
	}
	if first["scheduled_at"] == nil {
		t.Fatalf("the answer carries no scheduled_at, so the replay would be gated on the activity table and this test would prove nothing: %v", first)
	}

	var replay AnyMap
	if status := p.Call(t, "POST", route, req, keyed, &replay); status != http.StatusCreated {
		t.Fatalf("keyed replay = %d %v, want the original 201", status, replay)
	}
	if !reflect.DeepEqual(first, replay) {
		t.Errorf("replayed response differs from the original:\n first: %v\nreplay: %v", first, replay)
	}
}

// TestAScheduledSendReplayRefusesAMessageThatIsNoLongerTheCallersOwn is the
// refusal that probe exists for.
//
// A scheduled message is the SENDER's own: an unsent body and its blind-copy
// list are not workspace-readable the way a sent activity is, so the scope
// asked here is the scheduled_by predicate the store itself reads with. The
// row moving to another sender is what the test reaches through SQL — the
// transport key is scoped per principal, so nothing in the API can hand one
// caller another's key today, and this is the guard for the day something can.
func TestAScheduledSendReplayRefusesAMessageThatIsNoLongerTheCallersOwn(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)

	route := "/v1/activities/" + p.activityID + "/send-email"
	keyed := map[string]string{"Idempotency-Key": "schedule-retry-2"}
	req := AnyMap{
		"subject": "Monday morning", "body": "Written the night before.",
		"to": []string{"buyer@preflight.test"}, "consent_purpose": "transactional",
		"scheduled_at": time.Now().Add(3 * time.Hour).UTC().Format(time.RFC3339),
		"scheduled_tz": "Europe/Berlin",
	}

	var first AnyMap
	if status := p.Call(t, "POST", route, req, keyed, &first); status != http.StatusCreated {
		t.Fatalf("keyed schedule = %d %v", status, first)
	}

	colleague := SeedIDRow(t, p.Owner,
		`INSERT INTO app_user (id, email, display_name) VALUES ($1, 'other@preflight.test', 'Other Sender')`)
	if _, err := p.Owner.Exec(context.Background(),
		`UPDATE scheduled_send SET scheduled_by = $1 WHERE id = $2`, colleague, first["id"]); err != nil {
		t.Fatalf("handing the schedule to another sender: %v", err)
	}

	// Existence-hiding, like every other row scope: somebody else's message is
	// not found rather than forbidden.
	var replay AnyMap
	if status := p.Call(t, "POST", route, req, keyed, &replay); status != http.StatusNotFound {
		t.Fatalf("replay of a schedule now owned by another sender = %d %v, want 404", status, replay)
	}
}

// One form sends either contact create under one key, by what is filled in. A
// key spent on one route is spent on the other. So a retry that switches route
// after the first save landed is refused, and makes no second contact.
func TestTheContactCreatesSpendOneKey(t *testing.T) {
	t.Parallel()
	quick := func() AnyMap { return AnyMap{"full_name": "Dana Buyer", "profile_url": apptest.ContactProfile()} }
	full := func() AnyMap {
		return AnyMap{"full_name": "Dana Buyer", "last_name": "Buyer", "linkedin_url": apptest.ContactProfile(), "source": "manual"}
	}
	for _, tc := range []struct {
		name                  string
		first, second         string
		firstBody, secondBody AnyMap
	}{
		{"quick capture, then the full create", "/v1/contacts/quick-capture", "/v1/contacts", quick(), full()},
		{"the full create, then quick capture", "/v1/contacts", "/v1/contacts/quick-capture", full(), quick()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := apptest.SetupApp(t)
			apptest.BootstrapWorkspaceSession(t, e, "Idem Contact", "admin@idemcontact.test", "Admin")
			before := contactCount(t, e.Owner)
			keyed := map[string]string{"Idempotency-Key": "contact-form-1"}

			var first, replay AnyMap
			if status := e.Call(t, http.MethodPost, tc.first, tc.firstBody, keyed, &first); status != http.StatusCreated {
				t.Fatalf("keyed %s = %d %v", tc.first, status, first)
			}
			if status := e.Call(t, http.MethodPost, tc.first, tc.firstBody, keyed, &replay); status != http.StatusCreated || !reflect.DeepEqual(first, replay) {
				t.Fatalf("unchanged retry on %s = %d %v, want the original 201 %v", tc.first, status, replay, first)
			}
			var problem AnyMap
			status := e.Call(t, http.MethodPost, tc.second, tc.secondBody, keyed, &problem)
			if status != http.StatusConflict || problem["code"] != "idempotency_key_conflict" {
				t.Fatalf("the spent key on %s = %d %v, want 409 idempotency_key_conflict", tc.second, status, problem)
			}
			if after := contactCount(t, e.Owner); after != before+1 {
				t.Errorf("the form's key made %d contacts, want exactly 1", after-before)
			}
		})
	}
}

// A quick capture refused before it saved anything gives the key back, so the
// form's next save under it may go to the full create.
func TestARefusedQuickCaptureLeavesTheKeyForTheFullCreate(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	apptest.BootstrapWorkspaceSession(t, e, "Idem Refused", "admin@idemrefused.test", "Admin")
	keyed := map[string]string{"Idempotency-Key": "contact-form-2"}

	var refused AnyMap
	if status := e.Call(t, http.MethodPost, "/v1/contacts/quick-capture",
		AnyMap{"full_name": "Receipts", "email": "receipts@doors.example"}, keyed, &refused); status != http.StatusUnprocessableEntity {
		t.Fatalf("quick capture of an address that names no one = %d %v, want 422", status, refused)
	}
	var created AnyMap
	if status := e.Call(t, http.MethodPost, "/v1/contacts", AnyMap{
		"full_name": "Dana Buyer", "linkedin_url": apptest.ContactProfile(), "source": "manual",
	}, keyed, &created); status != http.StatusCreated {
		t.Fatalf("the full create under the released key = %d %v, want 201", status, created)
	}
}
