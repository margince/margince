// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

type sendCheck struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
	Preview AnyMap `json:"preview"`
}

func (p *preflightEnv) sendChecks(t *testing.T) []sendCheck {
	t.Helper()
	var out struct {
		Data []sendCheck `json:"data"`
	}
	if status := p.Call(t, http.MethodGet, "/v1/scheduled-sends/send-checks", nil, nil, &out); status != http.StatusOK {
		t.Fatalf("reading the send checks → %d", status)
	}
	return out.Data
}

// scheduleBothOrigins schedules a reply and then an account-started message, and
// answers what each one's own preview is asked with.
func (p *preflightEnv) scheduleBothOrigins(t *testing.T) (previews map[string]func() AnyMap) {
	t.Helper()
	reply := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	account := AnyMap{
		"subject": "Your quote", "body": "As discussed.", "to": []string{"buyer@preflight.test"},
		"consent_purpose": "transactional", "evidence": AnyMap{"activity_id": p.activityID},
		"links": []AnyMap{{"entity_type": "contact", "entity_id": p.contactID}, {"entity_type": "deal", "entity_id": p.dealID}},
	}
	scheduled := AnyMap{"scheduled_at": clocktest.Now(t).Add(3 * time.Hour).UTC().Format(time.RFC3339), "scheduled_tz": "Europe/Berlin"}
	for key, value := range account {
		scheduled[key] = value
	}
	var created struct {
		ID string `json:"id"`
	}
	if status := p.Call(t, http.MethodPost, "/v1/emails", scheduled, nil, &created); status != http.StatusCreated {
		t.Fatalf("scheduling an account send → %d", status)
	}
	ask := func(path string, body AnyMap) func() AnyMap {
		return func() AnyMap {
			t.Helper()
			var preview AnyMap
			if status := p.Call(t, http.MethodPost, path, body, nil, &preview); status != http.StatusOK {
				t.Fatalf("previewing %s → %d", path, status)
			}
			return preview
		}
	}
	return map[string]func() AnyMap{
		reply.String(): ask("/v1/activities/"+p.activityID+"/send-email:preview", p.scheduleBody(time.Time{}, nil)),
		created.ID:     ask("/v1/emails:preview", account),
	}
}

func TestASendCheckAnswersWhatThePreviewOfThatMessageAnswers(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	previews := p.scheduleBothOrigins(t)

	assertParity := func(allowed bool) {
		t.Helper()
		reviews, audits := p.footprint(t)
		checks := p.sendChecks(t)
		if after, afterAudits := p.footprint(t); after != reviews || afterAudits != audits {
			t.Error("a send check left a review or an audit row")
		}
		if len(checks) != 2 {
			t.Fatalf("%d checks, want both waiting messages", len(checks))
		}
		for _, check := range checks {
			want := previews[check.ID]()
			if want["allowed"] != allowed {
				t.Fatalf("the preview of %s allows %v, want %t", check.ID, want["allowed"], allowed)
			}
			if check.Version != 1 || !reflect.DeepEqual(check.Preview, want) {
				t.Errorf("message %s at version %d checks as\n%v\nits preview answers\n%v", check.ID, check.Version, check.Preview, want)
			}
		}
	}
	assertParity(true)
	p.withdrawConsent(t)
	assertParity(false)
}

func TestAFailedSendCheckLeavesTheOthersChecked(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	id := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	p.cloneScheduled(t, id, 2, activities.ScheduledStatusCancelled, p.user, false)
	p.cloneScheduled(t, id, 2, activities.ScheduledStatusScheduled, p.user, false)
	// A payload this build did not write cannot be asked about.
	if _, err := p.Owner.Exec(t.Context(), `UPDATE scheduled_send SET payload_version = 1 WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	checks := p.sendChecks(t)
	if len(checks) != 3 || checks[0].ID != id.String() {
		t.Fatalf("the checks are %+v, want the three waiting messages, the soonest first", checks)
	}
	for i, check := range checks {
		if want := i > 0; (check.Preview != nil) != want {
			t.Errorf("message %d is checked: %t, want %t", i, check.Preview != nil, want)
		}
	}
}

// countingPreviewer answers every question at once and counts them.
type countingPreviewer struct{ asked int }

func (c *countingPreviewer) Preview(context.Context, commsauthz.Request) (commsauthz.DecisionSet, error) {
	c.asked++
	return commsauthz.DecisionSet{}, nil
}

func (c *countingPreviewer) PreviewTx(ctx context.Context, _ pgx.Tx, req commsauthz.Request) (commsauthz.DecisionSet, error) {
	return c.Preview(ctx, req)
}

func TestSendChecksAskAboutTheFiftySoonestAndListTheRest(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	id := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	p.cloneScheduled(t, id, 52, activities.ScheduledStatusScheduled, p.user, false)
	reader, engine := p.scheduledReader(t, uuidOf(t, p.user), nil), &countingPreviewer{}
	store := activities.NewStore(p.DB())
	waiting, err := store.ListScheduledSends(reader, activities.ScheduledSendFilter{})
	if err != nil {
		t.Fatal(err)
	}
	checks, err := store.CheckWaitingSends(reader, engine, time.Hour)
	if err != nil || len(checks) != 53 || len(waiting) != 53 || engine.asked != 50 {
		t.Fatalf("%d of %d messages listed and %d asked about: %v; want all 53 and 50", len(checks), len(waiting), engine.asked, err)
	}
	for i, check := range checks {
		if check.ID != waiting[i].ID || i > 0 && waiting[i].ScheduledAt.Before(waiting[i-1].ScheduledAt) {
			t.Errorf("message %d is %s, want %s, the next soonest", i, check.ID, waiting[i].ID)
		}
		if want := i < 50; (check.Preview != nil) != want {
			t.Errorf("message %d is checked: %t, want %t", i, check.Preview != nil, want)
		}
	}
}

// cancellingPreviewer ends the request on the first question.
type cancellingPreviewer struct {
	cancel context.CancelFunc
	asked  int
}

func (c *cancellingPreviewer) Preview(ctx context.Context, _ commsauthz.Request) (commsauthz.DecisionSet, error) {
	c.asked++
	c.cancel()
	return commsauthz.DecisionSet{}, ctx.Err()
}

func (c *cancellingPreviewer) PreviewTx(ctx context.Context, _ pgx.Tx, req commsauthz.Request) (commsauthz.DecisionSet, error) {
	return c.Preview(ctx, req)
}

func TestSendChecksStopWithTheRequestAndNeedTheSendGrant(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	id := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	p.cloneScheduled(t, id, 3, activities.ScheduledStatusScheduled, p.user, false)
	store := activities.NewStore(p.DB())
	ctx, cancel := context.WithCancel(p.scheduledReader(t, uuidOf(t, p.user), nil))
	defer cancel()
	engine := &cancellingPreviewer{cancel: cancel}
	if _, err := store.CheckWaitingSends(ctx, engine, time.Hour); !errors.Is(err, context.Canceled) || engine.asked != 1 {
		t.Errorf("an ended request asked %d times and answered %v, want one question and the cancellation", engine.asked, err)
	}
	if _, err := store.CheckWaitingSends(p.scheduledReader(t, uuidOf(t, p.user), nil, "activity"), engine, time.Hour); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a seat that may not send reads %v, want a refusal", err)
	}
	if checks, err := store.CheckWaitingSends(p.scheduledReader(t, ids.NewV7(), nil), engine, time.Hour); err != nil || len(checks) != 0 {
		t.Errorf("another seat reads %d checks: %v", len(checks), err)
	}
	asked := engine.asked
	checks, err := store.CheckWaitingSends(p.scheduledReader(t, uuidOf(t, p.user), nil), engine, 0)
	if err != nil || len(checks) != 4 || engine.asked != asked {
		t.Fatalf("with no time left %d checks and %d questions: %v; want the four messages listed and none asked", len(checks), engine.asked-asked, err)
	}
	for _, check := range checks {
		if check.Preview != nil {
			t.Error("a message nobody asked about carries an answer")
		}
	}
}
