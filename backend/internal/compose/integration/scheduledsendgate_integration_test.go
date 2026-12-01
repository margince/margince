// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Scheduling asks the send engine the question the fire will ask, and an edited
// copy replaces its original in one transaction.

import (
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// scheduleBody is the reply a sender schedules, as the composer posts it.
func (p *preflightEnv) scheduleBody(at time.Time, extra AnyMap) AnyMap {
	body := AnyMap{
		"subject": "Monday morning", "body": "Written the night before.",
		"to": []string{"buyer@preflight.test"}, "consent_purpose": "transactional",
	}
	if !at.IsZero() {
		body["scheduled_at"] = at.UTC().Format(time.RFC3339)
		body["scheduled_tz"] = "Europe/Berlin"
	}
	maps.Copy(body, extra)
	return body
}

// countScheduled counts the rows that will fire on their own.
func (p *preflightEnv) countScheduled(t *testing.T) int {
	t.Helper()
	return len(p.listScheduledIDs(t, activities.ScheduledStatusScheduled))
}

// restoreConsent lifts what withdrawConsent set: the grant is back and a live
// deal evidences the message again, so the send check passes.
func (p *preflightEnv) restoreConsent(t *testing.T) {
	t.Helper()
	p.grantCorrespondenceConsent(t)
	p.stakeADeal(t)
}

// countRows counts every scheduled_send row whatever its status, so a refused
// message that was held for review shows up as the second row it is.
func (p *preflightEnv) countRows(t *testing.T) int {
	t.Helper()
	var n int
	if err := p.Owner.QueryRow(t.Context(), `SELECT count(*) FROM scheduled_send`).Scan(&n); err != nil {
		t.Fatalf("counting scheduled sends: %v", err)
	}
	return n
}

// footprint counts what a refusal could leave behind besides scheduled_send
// rows: reviews a human would act on, and audit rows.
func (p *preflightEnv) footprint(t *testing.T) (reviews, audits int) {
	t.Helper()
	if err := p.Owner.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM communication_review), (SELECT count(*) FROM audit_log)`).
		Scan(&reviews, &audits); err != nil {
		t.Fatalf("counting what a refusal left: %v", err)
	}
	return reviews, audits
}

// A message the engine already refuses is turned away at scheduling, with the
// recipient and the reason, and no row waits to fire.
//
// Mutation: remove the preflightSchedule call from scheduleSend and the 409
// becomes a 201.
func TestSchedulingTurnsAwayAMessageTheEngineAlreadyRefuses(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.withdrawConsent(t)

	var refused struct {
		Code    string `json:"code"`
		Details struct {
			ReviewID         string   `json:"review_id"`
			AvailableActions []string `json:"available_actions"`
			Refusals         []struct {
				Address    string `json:"address"`
				ReasonCode string `json:"reason_code"`
			} `json:"refusals"`
		} `json:"details"`
	}
	reviewsBefore, auditsBefore := p.footprint(t)
	status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email",
		p.scheduleBody(clocktest.Now(t).Add(2*time.Hour), nil), nil, &refused)
	if reviews, audits := p.footprint(t); reviews != reviewsBefore || audits != auditsBefore {
		t.Fatalf("a refused schedule left %d review(s) and %d audit row(s), want none of either", reviews-reviewsBefore, audits-auditsBefore)
	}
	if status != http.StatusConflict || refused.Code != "consent_not_granted" {
		t.Fatalf("scheduling a refused message → %d %q, want 409 consent_not_granted", status, refused.Code)
	}
	if len(refused.Details.Refusals) != 1 || refused.Details.Refusals[0].Address != "buyer@preflight.test" ||
		refused.Details.Refusals[0].ReasonCode == "" {
		t.Fatalf("the refusal names %+v, want the blocked recipient and the engine's reason", refused.Details.Refusals)
	}
	if len(refused.Details.AvailableActions) != 0 {
		t.Fatalf("a refused schedule offers %v, want no recorded exception for a message nobody accepted", refused.Details.AvailableActions)
	}
	if got := p.countRows(t); got != 0 {
		t.Fatalf("%d scheduled_send row(s) of any status after a refused schedule, want 0: the sender keeps it in the composer", got)
	}
	if got := p.countDeliveries(t); got != 0 {
		t.Fatalf("a refused schedule staged %d deliveries, want 0", got)
	}
}

// An edited copy and its original never both go out. The copy cancels the
// original in the transaction that accepts it, so the original's timer finds a
// cancelled row.
func TestAScheduledReplacementCancelsItsOriginalInOneTransaction(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	original := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))

	var copyOf struct {
		ID string `json:"id"`
	}
	status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email",
		p.scheduleBody(clocktest.Now(t).Add(3*time.Hour), AnyMap{"replaces_scheduled_send_id": original.String()}), nil, &copyOf)
	if status != http.StatusCreated {
		t.Fatalf("scheduling the replacement → %d, want 201", status)
	}
	if got, _ := p.scheduledStatus(t, original); got != activities.ScheduledStatusCancelled {
		t.Fatalf("the original reads %q after its replacement was accepted, want cancelled", got)
	}

	p.makeDue(t, original)
	p.fire(t, original)
	if got := p.countDeliveries(t); got != 0 {
		t.Fatalf("the original's timer staged %d deliveries after it was replaced, want 0", got)
	}
	copyID := uuidOf(t, copyOf.ID)
	p.makeDue(t, copyID)
	p.fire(t, copyID)
	if got := p.countDeliveries(t); got != 1 {
		t.Fatalf("%d deliveries after both timers ran, want exactly the copy's one", got)
	}
}

// Send now on an edited copy sends it once and cancels the original with it.
func TestSendingAnEditedCopyNowCancelsTheOriginal(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	original := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))

	status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email",
		p.scheduleBody(time.Time{}, AnyMap{"replaces_scheduled_send_id": original.String()}), nil, new(AnyMap))
	if status != http.StatusAccepted {
		t.Fatalf("sending the replacement now → %d, want 202", status)
	}
	if got, _ := p.scheduledStatus(t, original); got != activities.ScheduledStatusCancelled {
		t.Fatalf("the original reads %q after its replacement went out, want cancelled", got)
	}
	p.makeDue(t, original)
	p.fire(t, original)
	if got := p.countDeliveries(t); got != 1 {
		t.Fatalf("%d deliveries, want the one the replacement staged", got)
	}
}

// The original came due while the sender edited: it already went out, so the
// edited copy is not accepted and nothing is sent twice.
func TestAReplacementOfAMessageThatAlreadyWentOutIsRefused(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	original := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	p.makeDue(t, original)
	p.fire(t, original)
	before := p.countDeliveries(t)
	if before != 1 {
		t.Fatalf("%d deliveries after the original fired, want 1", before)
	}

	for name, at := range map[string]time.Time{"schedule": clocktest.Now(t).Add(3 * time.Hour), "send now": {}} {
		status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email",
			p.scheduleBody(at, AnyMap{"replaces_scheduled_send_id": original.String()}), nil, new(AnyMap))
		if status != http.StatusConflict {
			t.Fatalf("%s: replacing a message that already went out → %d, want 409", name, status)
		}
	}
	if got := p.countDeliveries(t); got != before {
		t.Fatalf("%d deliveries after refused replacements, want still %d", got, before)
	}
	if got := p.countScheduled(t); got != 0 {
		t.Fatalf("%d message(s) wait to fire after refused replacements, want 0", got)
	}
}

// A replacement the engine refuses commits nothing, so the original is still
// waiting and the sender loses neither copy.
func TestARefusedReplacementLeavesTheOriginalWaiting(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	original := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	p.withdrawConsent(t)

	reviewsBefore, auditsBefore := p.footprint(t)
	status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email",
		p.scheduleBody(clocktest.Now(t).Add(3*time.Hour), AnyMap{"replaces_scheduled_send_id": original.String()}), nil, new(AnyMap))
	if status != http.StatusConflict {
		t.Fatalf("scheduling a refused replacement → %d, want 409", status)
	}
	if reviews, audits := p.footprint(t); reviews != reviewsBefore || audits != auditsBefore {
		t.Fatalf("a refused replacement left %d review(s) and %d audit row(s), want none of either", reviews-reviewsBefore, audits-auditsBefore)
	}
	if got, _ := p.scheduledStatus(t, original); got != activities.ScheduledStatusScheduled {
		t.Fatalf("the original reads %q after its replacement was refused, want still scheduled", got)
	}
	if got := p.countRows(t); got != 1 {
		t.Fatalf("%d scheduled_send row(s) of any status after a refused replacement, want only the original", got)
	}
}

// The exploit this closes: a refused replacement was held as a second message,
// and a later exception or reschedule released it beside the original. Whatever
// the sender does next, at most one of the two ever goes out.
func TestARefusedReplacementCanNeverBeReleasedBesideItsOriginal(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	original := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	p.withdrawConsent(t)

	var refused struct {
		Details struct {
			ReviewID string `json:"review_id"`
		} `json:"details"`
	}
	for name, at := range map[string]time.Time{"schedule": clocktest.Now(t).Add(3 * time.Hour), "send now": {}} {
		status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email",
			p.scheduleBody(at, AnyMap{"replaces_scheduled_send_id": original.String()}), nil, &refused)
		if status != http.StatusConflict {
			t.Fatalf("%s: a refused replacement → %d, want 409", name, status)
		}
		if refused.Details.ReviewID != "" {
			t.Fatalf("%s: a refused replacement names review %s, want none: nothing is held to decide", name, refused.Details.ReviewID)
		}
		if reviews, _ := p.footprint(t); reviews != 0 {
			t.Fatalf("%s: %d communication_review row(s) after a refused replacement, want 0", name, reviews)
		}
	}
	if got := p.countRows(t); got != 1 {
		t.Fatalf("%d scheduled_send row(s) after refused replacements, want only the original", got)
	}
	p.makeDue(t, original)
	p.fire(t, original)
	if got := p.countDeliveries(t); got != 0 {
		t.Fatalf("%d deliveries with consent withdrawn, want 0 from the original", got)
	}
}

// A reschedule asks the engine as a new schedule does. A refused one keeps the
// row and its moment, and the same move passes once the refusal is gone.
func TestRescheduleAsksTheSendCheckLikeAScheduleDoes(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	id := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	var row struct {
		Version int64 `json:"version"`
	}
	if status := p.Call(t, "GET", "/v1/scheduled-sends/"+id.String(), nil, nil, &row); status != http.StatusOK {
		t.Fatalf("reading the row → %d", status)
	}
	move := AnyMap{"scheduled_at": clocktest.Now(t).Add(5 * time.Hour).UTC().Format(time.RFC3339), "scheduled_tz": "Europe/Berlin"}
	headers := map[string]string{"If-Match": fmt.Sprint(row.Version)}

	p.withdrawConsent(t)
	var refused struct {
		Details struct {
			Refusals []struct {
				Address string `json:"address"`
			} `json:"refusals"`
		} `json:"details"`
	}
	if status := p.Call(t, "PATCH", "/v1/scheduled-sends/"+id.String(), move, headers, &refused); status != http.StatusConflict {
		t.Fatalf("rescheduling a message the engine now refuses → %d %+v, want 409", status, refused)
	}
	if len(refused.Details.Refusals) != 1 || refused.Details.Refusals[0].Address != "buyer@preflight.test" {
		t.Fatalf("the refused reschedule names %+v, want the blocked recipient as a refused schedule names it", refused.Details.Refusals)
	}
	var after struct {
		Version     int64  `json:"version"`
		ScheduledAt string `json:"scheduled_at"`
	}
	if status := p.Call(t, "GET", "/v1/scheduled-sends/"+id.String(), nil, nil, &after); status != http.StatusOK || after.Version != row.Version {
		t.Fatalf("a refused reschedule changed the row: %d %+v, want version %d", status, after, row.Version)
	}

	p.restoreConsent(t)
	if status := p.Call(t, "PATCH", "/v1/scheduled-sends/"+id.String(), move, headers, new(AnyMap)); status != http.StatusOK {
		t.Fatalf("rescheduling once the refusal is gone → %d, want 200", status)
	}
}

// The fire's authority decides at scheduling. A passport that is no longer live
// cannot send, and the schedule it asks for is turned away rather than held later.
func TestAnAgentScheduleIsJudgedAsItsFireWillBe(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	user := uuidOf(t, p.user)
	passport := p.issuePassport(t)
	agent := principal.Principal{
		Type: principal.PrincipalAgent, ID: "agent:" + passport.String(), PassportID: passport,
		UserID: user, OnBehalfOf: user, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RoleKeys: []string{"admin"},
			Objects: map[string]principal.ObjectGrant{
				objActivity: {Create: true, Read: true, Update: true},
				objContact:  {Create: true, Read: true, Update: true},
			},
			RowScope: principal.RowScopeAll,
		},
	}
	id := p.scheduleAsAgent(t, agent, clocktest.Now(t).Add(2*time.Hour))
	var status string
	if err := p.Owner.QueryRow(t.Context(), `SELECT status FROM scheduled_send WHERE id = $1`, id).Scan(&status); err != nil || status != "scheduled" {
		t.Fatalf("an agent schedule its fire would allow is %q (%v), want a scheduled row", status, err)
	}
	p.revokePassport(t, passport)
	if _, err := compose.ScheduleAsAgentForTest(t.Context(), p.Pool, p.workspaceID(t), agent,
		ids.From[ids.ActivityKind](uuidOf(t, p.activityID)),
		activities.SendEmailInput{Recipients: []string{"buyer@preflight.test"}, Subject: "Again", Body: "Again.", ConsentPurpose: "transactional"},
		clocktest.Now(t).Add(4*time.Hour), compose.SendOrigin{PublicBaseURL: preflightBaseURL}); err == nil {
		t.Fatal("an agent whose passport is revoked scheduled a message its fire would hold")
	}
	if got := p.countRows(t); got != 1 {
		t.Fatalf("%d scheduled_send row(s), want only the first agent schedule %s", got, id)
	}
}

// A switched-off record kind takes no new filing on an immediate send either,
// and a send naming nothing of the kind is unchanged.
func TestASendNamingASwitchedOffRecordKindIsRefused(t *testing.T) {
	t.Parallel()
	var disabled []string
	p := setupPreflightAt(t, func(string) []compose.Option {
		return []compose.Option{preflightGmailApp(), compose.WithDisabledCoreFeatures(disabled)}
	})
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	company := p.seedCompany(t, "Soon hidden")
	disabled = []string{"companies"}
	p.Close()
	p.AppEnv = p.Reboot(t)

	body := p.scheduleBody(time.Time{}, AnyMap{"also_links": []AnyMap{{"entity_type": "company", "entity_id": company.String()}}})
	if status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email", body, nil, new(AnyMap)); status != http.StatusForbidden {
		t.Fatalf("an immediate send filed under a switched-off kind → %d, want 403", status)
	}
	if got := p.countDeliveries(t); got != 0 {
		t.Fatalf("%d deliveries staged behind the refused send, want 0", got)
	}
	if status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email", p.scheduleBody(time.Time{}, nil), nil, new(AnyMap)); status != http.StatusAccepted {
		t.Fatalf("the same send naming no switched-off kind → %d, want 202", status)
	}
}

// Another sender's message is not found, never cancelled.
func TestAReplacementCannotCancelAnotherSendersMessage(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email",
		p.scheduleBody(clocktest.Now(t).Add(3*time.Hour), AnyMap{"replaces_scheduled_send_id": ids.NewV7().String()}), nil, new(AnyMap))
	if status != http.StatusNotFound {
		t.Fatalf("replacing a message that is not the caller's → %d, want 404", status)
	}
	if got := p.countScheduled(t); got != 0 {
		t.Fatalf("%d message(s) wait after a refused replacement, want 0", got)
	}
}

// The agent tool that moves a scheduled message runs the HTTP PATCH route.
// A move the engine refuses is refused there too, and the row stays.
func TestTheRescheduleToolAsksTheSendCheckLikeThePatchDoes(t *testing.T) {
	t.Parallel()
	p := setupPreflightServingMCP(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	id := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	var before struct {
		Version     int64  `json:"version"`
		ScheduledAt string `json:"scheduled_at"`
	}
	if status := p.Call(t, "GET", "/v1/scheduled-sends/"+id.String(), nil, nil, &before); status != http.StatusOK {
		t.Fatalf("reading the row → %d", status)
	}
	agent := apptest.NewMCPClient(p.AppEnv, apptest.MCPBearerToken(t, p.AppEnv, "scheduling agent", "read", "write"))
	move := map[string]any{
		"action": "reschedule_send", "id": id.String(), "if_version": before.Version,
		"request_body": AnyMap{"scheduled_at": clocktest.Now(t).Add(5 * time.Hour).UTC().Format(time.RFC3339), "scheduled_tz": "Europe/Berlin"},
	}

	p.withdrawConsent(t)
	text := agent.CallRefused(t, "change_activities", move)
	if !strings.Contains(text, "may not be written to") {
		t.Fatalf("the refused move does not say why:\n%s", text)
	}
	var after struct {
		Version     int64  `json:"version"`
		ScheduledAt string `json:"scheduled_at"`
	}
	if status := p.Call(t, "GET", "/v1/scheduled-sends/"+id.String(), nil, nil, &after); status != http.StatusOK || after != before {
		t.Fatalf("a refused move changed the row: %d %+v, want %+v", status, after, before)
	}
}
