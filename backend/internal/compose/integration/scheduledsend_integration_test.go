// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A message a rep chose to send later, over the real composition (ADR-0104).
//
// Three facts live here that nothing shorter can prove, because each is about
// what does NOT exist.
//
// THE TIMELINE STAYS SILENT. A scheduled message writes no activity and no
// delivery row until it fires. Row counts before and after are the only honest
// way to show an absence; a handler test would only show that one endpoint
// returned a 201.
//
// FIRING IS THE ORDINARY SEND. The activity, the delivery and the dispatch job
// appear together at fire, produced by the same store method an immediate send
// runs — so the assertion is that the fired message is indistinguishable from
// one sent by hand at that moment.
//
// A REFUSAL HOLDS. Consent withdrawn between scheduling and firing must stop
// the send. That gate is SQL, and a unit test with a stub gate would pass while
// the real one let the message through.
//
// On the double-send cases, mutation-checked: the message is guarded three
// times over — the worker's pre-read, the claim's own status filter, and the
// release CAS — and removing any ONE of them leaves these tests green, because
// the other two still refuse. Removing all three fails them. That redundancy is
// deliberate for an irreversible act, and is recorded here so a later reader
// does not mistake a single guard for the only thing holding the line, or read
// one passing test as proof that the guard they just deleted was dead.

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// seedConsentedRecipient creates a contact with one address and a granted
// transactional purpose — the minimum a send's consent gate demands of an
// addressee, spelled once because a multi-recipient fixture needs it per head.
func (p *preflightEnv) seedConsentedRecipient(t *testing.T, name, email string) string {
	t.Helper()
	var contact struct {
		ID string `json:"id"`
	}
	if status := p.Call(t, "POST", "/v1/contacts", AnyMap{
		"source":    "manual",
		"full_name": name,
		"emails":    []AnyMap{{"email": email}},
	}, nil, &contact); status != http.StatusCreated {
		t.Fatalf("create %s → %d", email, status)
	}
	var purposes struct {
		Data []struct {
			ID  string `json:"id"`
			Key string `json:"key"`
		} `json:"data"`
	}
	if status := p.Call(t, "GET", "/v1/consent-purposes", nil, nil, &purposes); status != http.StatusOK {
		t.Fatalf("list purposes → %d", status)
	}
	var transactional string
	for _, purpose := range purposes.Data {
		if purpose.Key == "transactional" {
			transactional = purpose.ID
		}
	}
	if transactional == "" {
		t.Fatalf("bootstrap seeded no transactional purpose: %+v", purposes.Data)
	}
	if status := p.Call(t, "POST", "/v1/contacts/"+contact.ID+"/consent", AnyMap{
		"purpose_id": transactional, "new_state": "granted", "lawful_basis": "contract",
		"wording": "Yes, you may contact me about this.",
	}, nil, nil); status != http.StatusOK {
		t.Fatalf("grant consent for %s → %d", email, status)
	}
	return contact.ID
}

// privacyAdmin binds the context both privileged privacy paths demand: a HUMAN
// holding contact.delete. Erasure and the subject-access export ask the same
// trust level on purpose — one destroys the data and the other discloses all of
// it — so the two tests share one spelling of it rather than each inventing a
// principal that walks past the gates they are supposed to exercise.
func (p *preflightEnv) privacyAdmin(t *testing.T) context.Context {
	t.Helper()
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + p.user,
		UserID:   uuidOf(t, p.user),
		SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RoleKeys: []string{"admin"},
			// The export deliberately crosses the caller's row scope: Art. 15
			// owes the subject everything held, not the slice one rep can see,
			// so a bounded caller is refused outright.
			RowScope: principal.RowScopeAll,
			Objects: map[string]principal.ObjectGrant{
				"contact":  {Create: true, Read: true, Update: true, Delete: true},
				"activity": {Create: true, Read: true, Update: true, Delete: true},
			},
		},
	})
}

// uuidOf parses a harness-held id, failing the test rather than the assertion.
func uuidOf(t *testing.T, raw string) ids.UUID {
	t.Helper()
	id, err := ids.Parse(raw)
	if err != nil {
		t.Fatalf("id %q: %v", raw, err)
	}
	return id
}

// scheduleFor issues a deferred send and returns the scheduled record's id.
func (p *preflightEnv) scheduleFor(t *testing.T, at time.Time) ids.UUID {
	t.Helper()
	// Scheduling asks the engine what the fire will ask, so the fixture's bare
	// "transactional" claim needs the evidence a real send carries.
	if p.dealID == "" {
		p.stakeADeal(t)
	}
	var scheduled struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email", AnyMap{
		"subject": "Monday morning", "body": "Written the night before.",
		"to": []string{"buyer@preflight.test"}, "consent_purpose": "transactional",
		"scheduled_at": at.UTC().Format(time.RFC3339),
		"scheduled_tz": "Europe/Berlin",
	}, nil, &scheduled)
	if status != http.StatusCreated {
		t.Fatalf("scheduling a send → %d, want 201 (a scheduled message is a new record, not an accepted send)", status)
	}
	if scheduled.Status != activities.ScheduledStatusScheduled {
		t.Fatalf("a freshly scheduled message reads %q, want %q", scheduled.Status, activities.ScheduledStatusScheduled)
	}
	id, err := ids.Parse(scheduled.ID)
	if err != nil {
		t.Fatalf("scheduling returned no id: %v", err)
	}
	return id
}

// scheduledStatus reads one scheduled row's state and hold reason.
func (p *preflightEnv) scheduledStatus(t *testing.T, id ids.UUID) (string, string) {
	t.Helper()
	var (
		status string
		reason *string
	)
	if err := apptest.InWorkspace(p.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			`SELECT status, held_reason FROM scheduled_send WHERE id = $1`, id).Scan(&status, &reason)
	}); err != nil {
		t.Fatalf("reading the scheduled send: %v", err)
	}
	if reason == nil {
		return status, ""
	}
	return status, *reason
}

// countDeliveries counts staged deliveries, which is how "nothing was handed to
// the machinery" is stated as a fact rather than an assumption.
func (p *preflightEnv) countDeliveries(t *testing.T) int {
	t.Helper()
	var n int
	if err := apptest.InWorkspace(p.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT count(*) FROM comms_outbound`).Scan(&n)
	}); err != nil {
		t.Fatalf("counting staged deliveries: %v", err)
	}
	return n
}

// fire drives the REAL timer worker for one message — the production object,
// assembled the way the worker role assembles it, so the authority rebuild, the
// gate re-run and the fire transaction are all the ones that ship.
//
// It returns whether the message was sent, read from the row afterwards rather
// than from the worker: the row is what the rest of the product sees.
func (p *preflightEnv) fire(t *testing.T, id ids.UUID) {
	t.Helper()
	ws := p.workspaceID(t)
	if err := compose.DriveScheduledSendForTest(context.Background(), p.Pool, ws, id, compose.SendOrigin{PublicBaseURL: preflightBaseURL}); err != nil {
		t.Fatalf("driving the scheduled-send timer: %v", err)
	}
}

// sent reports whether a scheduled message reached the delivery machinery.
func (p *preflightEnv) sent(t *testing.T, id ids.UUID) bool {
	t.Helper()
	status, _ := p.scheduledStatus(t, id)
	return status == activities.ScheduledStatusReleased
}

// makeDue moves a message's moment into the past so its alarm is ripe. The
// alternative is sleeping, which makes a suite slow and flaky at once.
func (p *preflightEnv) makeDue(t *testing.T, id ids.UUID) {
	t.Helper()
	p.setDueAt(t, id, time.Now().Add(-time.Minute))
}

// setDueAt places a message's moment exactly, for the cases about lateness.
func (p *preflightEnv) setDueAt(t *testing.T, id ids.UUID, at time.Time) {
	t.Helper()
	if err := apptest.InWorkspace(p.AppEnv, t, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(),
			`UPDATE scheduled_send SET scheduled_at = $1 WHERE id = $2`, at.UTC(), id)
		return err
	}); err != nil {
		t.Fatalf("moving the scheduled moment: %v", err)
	}
}

// The scheduled message resolves to correspondence on its inbound anchor.
//
// The fixture's own deal is closed first. An open deal is a legitimate-interest
// basis independent of the purpose consent below (resolveCategory's live-deal
// arm runs before any purpose is asked about), and a withdrawal scoped to one
// purpose does not reach a DIFFERENT basis — so every caller of this helper
// wants the same thing: no basis should survive but the one just withdrawn.
func (p *preflightEnv) withdrawConsent(t *testing.T) {
	t.Helper()
	p.closeDealAsLost(t)
	p.setCorrespondenceConsent(t, "withdrawn")
}

// closeDealAsLost closes the fixture's deal, when the caller staked one via
// stakeADeal, so the live-deal evidence arm can no longer fire —
// liveDealInLinks requires status = 'open'. A no-op otherwise: stakeADeal is
// opt-in, and most withdrawConsent callers have no deal to close.
func (p *preflightEnv) closeDealAsLost(t *testing.T) {
	t.Helper()
	if p.dealID == "" {
		return
	}
	stages := apptest.DiscoverSeededPipeline(t, p.AppEnv)
	if status := p.Call(t, "POST", "/v1/deals/"+p.dealID+"/advance", AnyMap{
		"to_stage_id": stages.Lost, "lost_reason": "test: closing the fixture's evidence", "lost_reason_code": "other",
	}, nil, nil); status != http.StatusOK {
		t.Fatalf("close the fixture's deal → %d", status)
	}
}

// setCorrespondenceConsent moves the recipient's correspondence grant either way,
// through the real consent surface.
func (p *preflightEnv) setCorrespondenceConsent(t *testing.T, state string) {
	t.Helper()
	var purposes struct {
		Data []struct {
			ID  string `json:"id"`
			Key string `json:"key"`
		} `json:"data"`
	}
	if status := p.Call(t, "GET", "/v1/consent-purposes", nil, nil, &purposes); status != http.StatusOK {
		t.Fatalf("list purposes → %d", status)
	}
	var correspondence string
	for _, purpose := range purposes.Data {
		if purpose.Key == "business_correspondence" {
			correspondence = purpose.ID
		}
	}
	if correspondence == "" {
		t.Fatalf("bootstrap seeded no correspondence purpose: %+v", purposes.Data)
	}
	body := AnyMap{"purpose_id": correspondence, "new_state": state, "lawful_basis": "consent"}
	// Only a grant carries it: a grant that cannot say what the subject agreed
	// to is refused, and a withdrawal demonstrates nothing, so sending it for
	// one would describe a request this helper never makes.
	if state == "granted" {
		body["wording"] = "Yes, you may contact me about this."
	}
	if status := p.Call(t, "POST", "/v1/contacts/"+p.contactID+"/consent", body, nil, nil); status != http.StatusOK {
		t.Fatalf("setting consent to %s → %d", state, status)
	}
}

func TestAScheduledMessageWritesNothingUntilItFires(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)

	activitiesBefore := p.countActivities(t, "true")
	deliveriesBefore := p.countDeliveries(t)

	if status := p.Call(t, "PUT", "/v1/me/email-signature", AnyMap{"body": "Plain fallback", "html": "<p>Old signature</p>"}, nil, nil); status != http.StatusOK {
		t.Fatalf("save initial signature: %d", status)
	}
	id := p.scheduleFor(t, time.Now().Add(2*time.Hour))
	const currentMarkup = "<p><b>Current personal signature</b></p>"
	if status := p.Call(t, "PUT", "/v1/me/email-signature", AnyMap{"body": "Plain fallback", "html": currentMarkup}, nil, nil); status != http.StatusOK {
		t.Fatalf("change signature before firing: %d", status)
	}

	// The whole point of the design: a message nobody has sent has no presence
	// on the timeline and nothing queued to carry it.
	if got := p.countActivities(t, "true"); got != activitiesBefore {
		t.Fatalf("scheduling wrote %d activities; a message nobody has sent must write none", got-activitiesBefore)
	}
	if got := p.countDeliveries(t); got != deliveriesBefore {
		t.Fatalf("scheduling staged %d deliveries; nothing may reach the machinery until it fires", got-deliveriesBefore)
	}

	// Its moment arrives.
	p.makeDue(t, id)
	p.fire(t, id)
	if !p.sent(t, id) {
		status, reason := p.scheduledStatus(t, id)
		t.Fatalf("firing a due message did not send it: %q/%q", status, reason)
	}

	var plain, markup string
	if err := apptest.InWorkspace(p.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT c.body,c.html_body FROM comms_outbound c JOIN scheduled_send s ON s.activity_id=c.activity_id WHERE s.id=$1`, id).Scan(&plain, &markup)
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plain, "Current personal signature") || !strings.Contains(markup, currentMarkup) || strings.Contains(markup, "Old signature") || strings.Contains(plain, "Plain fallback") {
		t.Fatalf("scheduled send did not render the current personal signature: plain=%q html=%q", plain, markup)
	}
	if got := p.countActivities(t, "true"); got != activitiesBefore+1 {
		t.Fatalf("firing produced %d activities, want exactly 1", got-activitiesBefore)
	}
	if got := p.countDeliveries(t); got != deliveriesBefore+1 {
		t.Fatalf("firing staged %d deliveries, want exactly 1", got-deliveriesBefore)
	}
	if status, _ := p.scheduledStatus(t, id); status != activities.ScheduledStatusReleased {
		t.Fatalf("a fired message reads %q, want %q — 'sent' would claim the provider was called, and it has not been",
			status, activities.ScheduledStatusReleased)
	}
}

// DRAFT-AC-N-10a. Firing hands the message to the delivery machinery and stops
// at `released`, which is honest at that instant — the provider has not been
// called. When it IS called and confirms, the scheduled row has to follow: a
// message this system sent reads "sent" whether a rep scheduled it or pressed
// the button. Anything else leaves a rep looking at a message that demonstrably
// arrived while its record still says it was merely handed over.
func TestAConfirmedReceiptCarriesTheScheduledSendToSent(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)

	id := p.scheduleFor(t, time.Now().Add(2*time.Hour))
	p.makeDue(t, id)
	p.fire(t, id)

	// Handed over, not yet delivered. This is the state the fire leaves behind.
	if status, _ := p.scheduledStatus(t, id); status != activities.ScheduledStatusReleased {
		t.Fatalf("a fired message reads %q, want %q before the provider is called",
			status, activities.ScheduledStatusReleased)
	}

	// A real dispatch through the real connector to a real receipt.
	activityID := p.releasedActivity(t, id)
	deliveryID, _ := p.deliveryFor(t, activityID)
	p.transmit(t, deliveryID, "")

	if status := p.scheduledStatusThroughAPI(t, id); status != activities.ScheduledStatusSent {
		t.Fatalf("after the provider confirmed receipt the message reads %q, want %q — a rep would be looking at a message that has arrived while its record says it was only handed over",
			status, activities.ScheduledStatusSent)
	}
}

// The filter has to read the SAME state the projection renders. A derived
// status rendered on the way out while the raw column is filtered on the way in
// is the shape where `?status=sent` returns nothing and `?status=released`
// returns rows that read "sent" — each half correct, the pair useless.
func TestFilteringByStatusFindsTheStateTheListActuallyShows(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)

	id := p.scheduleFor(t, time.Now().Add(2*time.Hour))
	p.makeDue(t, id)
	p.fire(t, id)
	activityID := p.releasedActivity(t, id)
	deliveryID, _ := p.deliveryFor(t, activityID)
	p.transmit(t, deliveryID, "")

	// The list renders it as sent, so the sent filter must find it.
	if got := p.listScheduledIDs(t, activities.ScheduledStatusSent); !slices.Contains(got, id.String()) {
		t.Errorf("?status=sent did not return the message the list renders as sent: %v", got)
	}
	// …and the released filter must not, because no rep sees it that way.
	if got := p.listScheduledIDs(t, activities.ScheduledStatusReleased); slices.Contains(got, id.String()) {
		t.Errorf("?status=released returned a message the list renders as sent: %v", got)
	}
}

// heldCard is the inbox card as a rep sees it.
type heldCard struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
}

// heldCardFor finds the card raised for one message, through the endpoint a
// rep's inbox reads — a row written to a table nothing serves is not a card
// anybody sees. Matched on the message named in the payload: the card carries no
// target id, because a held message produced no activity to point at.
func (p *preflightEnv) heldCardFor(t *testing.T, id ids.UUID) (heldCard, bool) {
	t.Helper()
	var page struct {
		Data []struct {
			heldCard
			ProposedChange *struct {
				ScheduledSendID string `json:"scheduled_send_id"`
			} `json:"proposed_change"`
		} `json:"data"`
	}
	if status := p.Call(t, "GET", "/v1/approvals?status=pending", nil, nil, &page); status != http.StatusOK {
		t.Fatalf("reading the approval inbox → %d", status)
	}
	for _, row := range page.Data {
		if row.ProposedChange != nil && row.ProposedChange.ScheduledSendID == id.String() {
			return row.heldCard, true
		}
	}
	return heldCard{}, false
}

// forceStatus moves a scheduled row directly, standing in for whatever else
// could have moved it while a card sat in an inbox.
func (p *preflightEnv) forceStatus(t *testing.T, id ids.UUID, status string) {
	t.Helper()
	if err := apptest.InWorkspace(p.AppEnv, t, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(),
			`UPDATE scheduled_send SET status = $1, held_reason = NULL WHERE id = $2`, status, id)
		return err
	}); err != nil {
		t.Fatalf("moving the scheduled send to %s: %v", status, err)
	}
}

// grantCorrespondenceConsent restores the grant the withdrawal removed, so a rep
// accepting a held card has actually fixed what stopped it.
func (p *preflightEnv) grantCorrespondenceConsent(t *testing.T) {
	t.Helper()
	p.setCorrespondenceConsent(t, "granted")
}

// rescheduleTo moves a message through the endpoint a rep uses, version header
// and all — the guarded path, not a direct write.
func (p *preflightEnv) rescheduleTo(t *testing.T, id ids.UUID, at time.Time) {
	t.Helper()
	var current struct {
		Version int64 `json:"version"`
	}
	if status := p.Call(t, "GET", "/v1/scheduled-sends/"+id.String(), nil, nil, &current); status != http.StatusOK {
		t.Fatalf("reading the scheduled send before moving it → %d", status)
	}
	status := p.Call(t, "PATCH", "/v1/scheduled-sends/"+id.String(),
		AnyMap{
			"scheduled_at": at.UTC().Format(time.RFC3339),
			"scheduled_tz": "Europe/Berlin",
		},
		map[string]string{"If-Match": strconv.FormatInt(current.Version, 10)}, nil)
	if status != http.StatusOK {
		t.Fatalf("rescheduling → %d, want 200", status)
	}
}

// alarmsFor counts the River jobs queued to wake one message. Recovery's whole
// job is to put one of these back, so it is what a recovery test must count.
func (p *preflightEnv) alarmsFor(t *testing.T, id ids.UUID) int {
	t.Helper()
	var n int
	if err := apptest.InWorkspace(p.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			`SELECT count(*) FROM river_job
			  WHERE kind = 'comms_scheduled_send'
			    AND args->>'scheduled_send_id' = $1`, id.String()).Scan(&n)
	}); err != nil {
		t.Fatalf("counting the alarms for %s: %v", id, err)
	}
	return n
}

func (p *preflightEnv) rowVersion(t *testing.T, id ids.UUID) int64 {
	t.Helper()
	var version int64
	if err := apptest.InWorkspace(p.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			`SELECT version FROM scheduled_send WHERE id = $1`, id).Scan(&version)
	}); err != nil {
		t.Fatalf("reading the row version: %v", err)
	}
	return version
}

// holdAs drives the store's hold directly under an observed version, standing in
// for a worker whose attempt failed and is now holding what it saw.
func (p *preflightEnv) holdAs(t *testing.T, id ids.UUID, reason string, observed int64) error {
	t.Helper()
	return compose.HoldScheduledSendForTest(context.Background(), p.Pool, p.workspaceID(t), id, reason, observed,
		compose.SendOrigin{PublicBaseURL: preflightBaseURL})
}

// runRecovery drives the recovery pass once, through the production worker on
// the context River gives it — no workspace injected, because the pass has none
// and a helper that supplied one would prove only that the helper works.
func (p *preflightEnv) runRecovery(t *testing.T) error {
	t.Helper()
	return compose.DriveScheduledSendRecoveryForTest(context.Background(), p.Pool, compose.SendOrigin{PublicBaseURL: preflightBaseURL})
}

// releasedActivity reads the activity a fired scheduled send produced.
func (p *preflightEnv) releasedActivity(t *testing.T, id ids.UUID) ids.UUID {
	t.Helper()
	var activityID ids.UUID
	if err := apptest.InWorkspace(p.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			`SELECT activity_id FROM scheduled_send WHERE id = $1`, id).Scan(&activityID)
	}); err != nil {
		t.Fatalf("reading the activity the fire produced: %v", err)
	}
	return activityID
}

// scheduledStatusThroughAPI reads the status the way a REP sees it — through the
// endpoint, where the derived state is computed. scheduledStatus reads the raw
// column, which stays 'released': the difference between the two IS the
// behaviour under test.
func (p *preflightEnv) scheduledStatusThroughAPI(t *testing.T, id ids.UUID) string {
	t.Helper()
	var got struct {
		Status string `json:"status"`
	}
	if status := p.Call(t, "GET", "/v1/scheduled-sends/"+id.String(), nil, nil, &got); status != http.StatusOK {
		t.Fatalf("reading the scheduled send → %d", status)
	}
	return got.Status
}

// listScheduledIDs reads the rep's list filtered by one status, through the
// endpoint rather than the table: the filter and the projection are the two
// halves this asserts agree.
func (p *preflightEnv) listScheduledIDs(t *testing.T, status string) []string {
	t.Helper()
	var rows []struct {
		ID string `json:"id"`
	}
	if code := p.Call(t, "GET", "/v1/scheduled-sends?status="+status, nil, nil, &rows); code != http.StatusOK {
		t.Fatalf("listing scheduled sends with status=%s → %d", status, code)
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ID)
	}
	return out
}

func TestConsentWithdrawnBeforeFiringHoldsTheMessage(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)

	id := p.scheduleFor(t, time.Now().Add(2*time.Hour))
	deliveriesBefore := p.countDeliveries(t)

	// The recipient changes their mind after the rep scheduled the message.
	p.withdrawConsent(t)

	p.makeDue(t, id)
	p.fire(t, id)
	if p.sent(t, id) {
		t.Fatal("a message whose recipient withdrew consent was transmitted — the fire-time gate did not run")
	}
	status, reason := p.scheduledStatus(t, id)
	if status != activities.ScheduledStatusHeld {
		t.Fatalf("a refused message reads %q, want %q", status, activities.ScheduledStatusHeld)
	}
	if reason != activities.HeldConsentWithdrawn {
		t.Fatalf("held for %q, want %q — the rep has to be told which gate refused", reason, activities.HeldConsentWithdrawn)
	}
	if got := p.countDeliveries(t); got != deliveriesBefore {
		t.Fatalf("a held message staged %d deliveries; a refusal must reach the machinery not at all", got-deliveriesBefore)
	}
}

// DRAFT-AC-N-11a. A message the system stopped is a decision waiting for a rep,
// and a state they must go looking for is one they find late. It has to reach
// the inbox this product already uses for "something needs you".
//
// Visibility is only half. The card carries the same Accept/Reject buttons every
// other card carries, and if they did nothing a rep would click one, watch the
// card vanish, and still have a message sitting stopped — a decision reported
// but never made. So this asserts the ACTION, not the appearance.
func TestARepCanRetryAHeldMessageFromTheirInbox(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)

	id := p.scheduleFor(t, time.Now().Add(2*time.Hour))
	p.withdrawConsent(t)
	p.makeDue(t, id)
	p.fire(t, id)

	if status, _ := p.scheduledStatus(t, id); status != activities.ScheduledStatusHeld {
		t.Fatalf("the message reads %q, want %q — this test is about what a hold raises", status, activities.ScheduledStatusHeld)
	}
	card, found := p.heldCardFor(t, id)
	if !found {
		t.Fatal("a message stopped and no card appeared — a rep would only find out by going looking")
	}
	if !strings.Contains(card.Summary, "Monday morning") || !strings.Contains(strings.ToLower(card.Summary), "consent") {
		t.Errorf("the card does not say which message stopped or why: %q", card.Summary)
	}

	// The rep fixes the problem and clicks Accept.
	p.restoreConsent(t)
	if status := p.Call(t, "POST", "/v1/approvals/"+card.ID+"/approve", AnyMap{}, nil, nil); status != http.StatusOK {
		t.Fatalf("accepting the card → %d, want 200", status)
	}

	// Accept has to DO something: the message is armed again, not merely
	// dismissed from the list.
	status, reason := p.scheduledStatus(t, id)
	if status != activities.ScheduledStatusScheduled {
		t.Fatalf("after Accept the message reads %q/%q, want %q — the card was dismissed and the message left stopped",
			status, reason, activities.ScheduledStatusScheduled)
	}
	if _, still := p.heldCardFor(t, id); still {
		t.Error("the card outlived the rep's answer")
	}
}

// Accept asks the send check before the decision. A message the engine still
// refuses is not re-armed, and its card stays pending. The rep can fix the
// cause and press Accept again.
func TestAnAcceptTheEngineStillRefusesLeavesTheCardPending(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)

	id := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	p.withdrawConsent(t)
	p.makeDue(t, id)
	p.fire(t, id)
	card, found := p.heldCardFor(t, id)
	if !found {
		t.Fatal("no card raised — this test is about accepting one")
	}

	if status := p.Call(t, "POST", "/v1/approvals/"+card.ID+"/approve", AnyMap{}, nil, nil); status != http.StatusConflict {
		t.Fatalf("accepting a card the engine still refuses → %d, want 409", status)
	}
	if status, _ := p.scheduledStatus(t, id); status != activities.ScheduledStatusHeld {
		t.Fatalf("a refused Accept left the message %q, want %q", status, activities.ScheduledStatusHeld)
	}
	if _, still := p.heldCardFor(t, id); !still {
		t.Fatal("a refused Accept took the card out of the inbox; the decision committed although nothing was re-armed")
	}
}

// The other button. Reject means "give up on this one", and without a declined
// effect the card would leave the inbox while the message waited forever for a
// decision nobody would make again.
func TestARepCanAbandonAHeldMessageFromTheirInbox(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)

	id := p.scheduleFor(t, time.Now().Add(2*time.Hour))
	p.withdrawConsent(t)
	p.makeDue(t, id)
	p.fire(t, id)

	card, found := p.heldCardFor(t, id)
	if !found {
		t.Fatal("no card to reject — this test is about rejecting one")
	}
	if status := p.Call(t, "POST", "/v1/approvals/"+card.ID+"/reject", AnyMap{}, nil, nil); status != http.StatusOK {
		t.Fatalf("rejecting the card → %d, want 200", status)
	}

	if status, _ := p.scheduledStatus(t, id); status != activities.ScheduledStatusCancelled {
		t.Fatalf("after Reject the message reads %q, want %q — the card was dismissed and the message left stopped",
			status, activities.ScheduledStatusCancelled)
	}
}

// Reject and the cancellation it releases commit together, or neither does.
//
// The failure this closes is specific: reject the card, have the cancellation
// fail afterwards, and the card is already rejected — a retry is refused as
// already-decided while the message is still held. The rep answered, the system
// recorded the answer, and nothing happened.
//
// Driven by rejecting a card whose message was cancelled out from under it: the
// cancel then finds no pending row and fails, which must take the rejection down
// with it rather than leaving a decided card over a message in the wrong state.
func TestARejectionThatCannotCancelLeavesTheCardRetryable(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)

	id := p.scheduleFor(t, time.Now().Add(2*time.Hour))
	p.withdrawConsent(t)
	p.makeDue(t, id)
	p.fire(t, id)

	card, found := p.heldCardFor(t, id)
	if !found {
		t.Fatal("no card raised — this test is about rejecting one")
	}

	// The message reaches a state the cancel cannot act on, behind the card's
	// back — a rep on another device, or a sweep. Cancelled rather than
	// released: the state-shape CHECK requires a released row to name the
	// activity it produced, and inventing one would be a fixture the writer
	// never produces.
	p.forceStatus(t, id, activities.ScheduledStatusCancelled)

	// The rejection must now fail as a whole rather than commit half of itself.
	status := p.Call(t, "POST", "/v1/approvals/"+card.ID+"/reject", AnyMap{}, nil, nil)
	if status == http.StatusOK {
		t.Fatal("the rejection reported success while its cancellation could not run — the card would be decided and the message left in the wrong state")
	}

	// And the card is still there to try again, because the decision rolled back
	// with the work.
	if _, still := p.heldCardFor(t, id); !still {
		t.Error("the card was consumed by a rejection that did no work — a retry would be refused as already decided")
	}
}

// A message whose alarm ran out of attempts is held, bound to the version that
// attempt saw. A rep who rescheduled in between has made a newer decision, and
// stopping their fresh intention for a reason about the older one would undo a
// choice they had just made.
func TestAStaleAttemptDoesNotHoldAMessageTheRepJustRescheduled(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)

	id := p.scheduleFor(t, time.Now().Add(2*time.Hour))
	before := p.rowVersion(t, id)

	// The rep moves it — the version they moved it to is now the live one.
	p.rescheduleTo(t, id, time.Now().Add(48*time.Hour))
	if after := p.rowVersion(t, id); after == before {
		t.Fatal("rescheduling did not move the row version, so this test cannot tell the two apart")
	}

	// A stale attempt now tries to hold under the version it saw earlier.
	if err := p.holdAs(t, id, activities.HeldTimerExhausted, before); err != nil {
		t.Fatalf("the stale hold errored rather than declining: %v", err)
	}

	if status, reason := p.scheduledStatus(t, id); status != activities.ScheduledStatusScheduled {
		t.Fatalf("a message the rep had just rescheduled reads %q/%q — a stale attempt held their newer intention",
			status, reason)
	}
}

// An attempt can also fail BEFORE it claims the row — a begin error, a pool
// timeout — and then it has no version to report. It must still not hold what
// the rep has since rescheduled: a verdict from an attempt that never read the
// row is a verdict about nothing, so the honest answer is to decline and let the
// next alarm decide against the row that is actually there.
//
// The distinction is what activities.UnobservedVersion exists for. A refusal
// reached before the fire path runs at all (a sender whose account is gone) may
// hold on its own claim; a failed attempt may not, and sharing one sentinel
// between them would let this case take that arm.
func TestAnAttemptThatNeverReadTheRowDoesNotHoldARescheduledMessage(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)

	id := p.scheduleFor(t, time.Now().Add(2*time.Hour))
	p.rescheduleTo(t, id, time.Now().Add(48*time.Hour))

	// Zero: what FireScheduledSend reports when it died before claiming.
	if err := p.holdAs(t, id, activities.HeldTimerExhausted, 0); err != nil {
		t.Fatalf("the unobserved hold errored rather than declining: %v", err)
	}

	if status, reason := p.scheduledStatus(t, id); status != activities.ScheduledStatusScheduled {
		t.Fatalf("a message reads %q/%q — an attempt that never read the row held it anyway",
			status, reason)
	}
}

// A message left scheduled with no live alarm is the one failure the send path
// cannot see: nothing wakes it and nobody is told, because being told is what
// the fire path does and the fire path never runs.
//
// Simulated by scheduling a message and letting its moment pass without ever
// driving the timer — which is exactly the state a discarded job leaves behind.
func TestARecoveryPassReArmsAMessageWhoseAlarmIsGone(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)

	id := p.scheduleFor(t, time.Now().Add(2*time.Hour))
	// Well past the recovery grace, so the pass treats it as stranded rather
	// than mid-flight.
	p.setDueAt(t, id, time.Now().Add(-2*time.Hour))

	armedBefore := p.alarmsFor(t, id)
	if err := p.runRecovery(t); err != nil {
		t.Fatalf("the recovery pass failed: %v", err)
	}

	// The ALARM is what recovery restores, so the alarm is what this asserts.
	// Driving the fire path directly afterwards would pass whether or not
	// anything was enqueued — the test would then prove the fire path works,
	// which was never in doubt, while a recovery that silently enqueued nothing
	// sailed through.
	armedAfter := p.alarmsFor(t, id)
	if armedAfter <= armedBefore {
		t.Fatalf("recovery left %d alarm(s) for a message that had %d and no live timer — nothing will ever wake it",
			armedAfter, armedBefore)
	}

	// And the alarm it queued reaches a verdict rather than sitting there.
	p.fire(t, id)
	if status, _ := p.scheduledStatus(t, id); status == activities.ScheduledStatusScheduled {
		t.Fatal("the message is still waiting after its recovered alarm fired")
	}
}

func TestAMessageFiredTooLateIsHeldRatherThanSent(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)

	id := p.scheduleFor(t, time.Now().Add(2*time.Hour))

	// Its moment came and went while nothing was running.
	p.setDueAt(t, id, time.Now().Add(-4*time.Hour))
	p.fire(t, id)

	if p.sent(t, id) {
		t.Fatal("a message four hours past its moment was still transmitted — mail timed for 09:00 must not arrive at 13:00")
	}
	status, reason := p.scheduledStatus(t, id)
	if status != activities.ScheduledStatusHeld || reason != activities.HeldMissedWindow {
		t.Fatalf("a missed message reads %q/%q, want %q/%q",
			status, reason, activities.ScheduledStatusHeld, activities.HeldMissedWindow)
	}
}

func TestACancelledMessageIsNotSentWhenItsTimerFires(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)

	id := p.scheduleFor(t, time.Now().Add(2*time.Hour))
	activitiesBefore := p.countActivities(t, "true")

	if status := p.Call(t, "POST", "/v1/scheduled-sends/"+id.String()+"/cancel", nil, nil, nil); status != http.StatusNoContent {
		t.Fatalf("cancelling → %d, want 204", status)
	}

	// The alarm still rings: cancelling does not chase the job down, because a
	// row that is no longer pending is the whole answer.
	p.makeDue(t, id)
	p.fire(t, id)
	if p.sent(t, id) {
		t.Fatal("a cancelled message was transmitted when its timer fired")
	}
	if got := p.countActivities(t, "true"); got != activitiesBefore {
		t.Fatalf("firing a cancelled message wrote %d activities, want none", got-activitiesBefore)
	}
	if status, _ := p.scheduledStatus(t, id); status != activities.ScheduledStatusCancelled {
		t.Fatalf("a cancelled message reads %q after its timer fired, want %q", status, activities.ScheduledStatusCancelled)
	}
}

func TestTwoTimersFiringTheSameMessageSendItOnce(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)

	id := p.scheduleFor(t, time.Now().Add(2*time.Hour))
	activitiesBefore := p.countActivities(t, "true")
	p.makeDue(t, id)

	// Rescheduling enqueues a FRESH alarm and deliberately leaves the old one
	// live, so two timers for one message is the ordinary case, not an edge.
	p.fire(t, id)
	if !p.sent(t, id) {
		t.Fatal("the first timer did not send the message")
	}
	p.fire(t, id)
	if got := p.countActivities(t, "true"); got != activitiesBefore+1 {
		t.Fatalf("two timers produced %d activities, want exactly 1", got-activitiesBefore)
	}
}

// TestAScheduledReplyFilesItselfUnderWhatTheComposerNamed holds the two paths
// against each other.
//
// A scheduled send re-derives its origin at fire, and the anchor's links are
// exactly the thing that SHOULD be re-derived — a record added to the
// conversation while the message waited belongs on it. What cannot be
// re-derived is the record the caller named: nothing at fire knows which one
// they meant. Frozen at composition and replayed, or a scheduled reply files
// differently from the immediate one written beside it.
func TestAScheduledReplyFilesItselfUnderWhatTheComposerNamed(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)

	// A record the anchor does not carry — the shape a project attached to the
	// deal after the conversation began takes.
	company := p.seedCompany(t, "Zephyr Freight")

	var scheduled struct {
		ID string `json:"id"`
	}
	status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email", AnyMap{
		"subject": "Monday morning", "body": "Written the night before.",
		"to": []string{"buyer@preflight.test"}, "consent_purpose": "transactional",
		"scheduled_at": time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339),
		"scheduled_tz": "Europe/Berlin",
		"also_links":   []AnyMap{{"entity_type": "company", "entity_id": company.String()}},
	}, nil, &scheduled)
	if status != http.StatusCreated {
		t.Fatalf("scheduling a reply with also_links → %d, want 201", status)
	}
	id, err := ids.Parse(scheduled.ID)
	if err != nil {
		t.Fatalf("scheduling returned no id: %v", err)
	}

	p.makeDue(t, id)
	p.fire(t, id)
	if !p.sent(t, id) {
		st, reason := p.scheduledStatus(t, id)
		t.Fatalf("firing did not send: %q/%q", st, reason)
	}

	if got := p.countLinks(t, id, "company", company); got != 1 {
		t.Errorf("the fired reply is filed under the named company %d times, want once — a scheduled reply "+
			"must file the way the immediate one written beside it does", got)
	}
}

// seedCompany creates a company this workspace's rep can read.
func (p *preflightEnv) seedCompany(t *testing.T, name string) ids.UUID {
	t.Helper()
	var created struct {
		ID string `json:"id"`
	}
	if status := p.Call(t, "POST", "/v1/companies",
		AnyMap{"source": "manual", "display_name": name}, nil, &created); status != http.StatusCreated {
		t.Fatalf("seeding %s → %d, want 201", name, status)
	}
	id, err := ids.Parse(created.ID)
	if err != nil {
		t.Fatalf("the created company has no id: %v", err)
	}
	return id
}

// countLinks counts the activity links a fired scheduled send left on one
// record. It reads the activity the row released rather than the row itself:
// the filing is a property of the timeline entry, which is what a reader opens.
func (p *preflightEnv) countLinks(t *testing.T, scheduledID ids.UUID, entityType string, entity ids.UUID) int {
	t.Helper()
	var count int
	if err := p.DB().Tx(context.Background(), func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			SELECT count(*)
			  FROM activity_link al
			  JOIN scheduled_send s ON s.activity_id = al.activity_id
			 WHERE s.id = $1 AND al.entity_type = $2 AND al.company_id = $3`,
			scheduledID, entityType, entity).Scan(&count)
	}); err != nil {
		t.Fatalf("counting the fired reply's links: %v", err)
	}
	return count
}
