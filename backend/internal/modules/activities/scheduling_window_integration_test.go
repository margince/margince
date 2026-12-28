// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	publicapi "github.com/margince/margince/backend/internal/contracts/public"
	"github.com/margince/margince/backend/internal/shared/kernel/calendarbacking"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestReliableAvailabilityDistinguishesBusyWeeksFromBookingHorizon(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	now := time.Date(2026, 9, 27, 6, 0, 0, 0, time.UTC)
	calendar := &invitationCalendar{busy: []connector.CalendarInterval{{Start: now, End: now.AddDate(0, 0, 14)}}}
	store := e.store(nil).WithClock(func() time.Time { return now }).WithWorkingHours(func(context.Context, ids.UserID) (WorkingHours, error) { return fallbackWorkingHours(), nil }).WithSchedulingCalendar(calendar)
	profile := defaultSchedulingProfile()
	profile.Provider = "gcal"
	if _, err := store.SaveSchedulingProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	host := ids.UserID{UUID: e.rep}
	slots, _, err := store.ReliableAvailability(ctx, host, now, now.AddDate(0, 0, 7), 30*time.Minute)
	if err != nil || len(slots) != 0 {
		t.Fatalf("busy week: %v %v", slots, err)
	}
	slots, _, err = store.ReliableAvailability(ctx, host, now.AddDate(0, 0, 15), now.AddDate(0, 0, 22), 30*time.Minute)
	if err != nil || len(slots) == 0 {
		t.Fatalf("free week inside horizon: %v %v", slots, err)
	}
	november := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	_, _, err = store.ReliableAvailability(ctx, host, november, november.AddDate(0, 0, 7), 30*time.Minute)
	var validation *SchedulingArgumentError
	if !errors.As(err, &validation) || validation.Code != "booking_horizon" {
		t.Fatalf("November outside horizon: %v", err)
	}
	profile.HorizonDays = 90
	if _, err := store.SaveSchedulingProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	slots, _, err = store.ReliableAvailability(ctx, host, november, november.AddDate(0, 0, 7), 30*time.Minute)
	if err != nil || len(slots) == 0 {
		t.Fatalf("November inside extended horizon: %v %v", slots, err)
	}
}

func TestRescheduleAvailabilityExplainsTheBookingHorizon(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	meeting := f.book(t)
	from := f.now.AddDate(0, 0, 35)
	_, _, err := f.store.invitationAvailability(f.ctx, ids.UserID{UUID: f.env.rep}, ids.UUID(meeting.Id), from, from.AddDate(0, 0, 7))
	var validation *SchedulingArgumentError
	if !errors.As(err, &validation) || validation.Code != "booking_horizon" {
		t.Fatalf("reschedule window: %v", err)
	}
}

func TestPublicAvailabilityReturnsAWindowErrorInsteadOfAnEmptyCalendar(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	profile, err := f.store.SchedulingProfile(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	profile.Enabled = true
	name := "Test Host"
	profile.HostName = &name
	profile, err = f.store.SaveSchedulingProfile(f.ctx, profile)
	if err != nil {
		t.Fatal(err)
	}
	from := f.now.AddDate(0, 0, 35)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(f.ctx)
	Handlers{store: f.store}.GetPublicAvailability(response, request, *profile.Slug, publicapi.GetPublicAvailabilityParams{From: from, To: from.AddDate(0, 0, 7)})
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("public status=%d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "booking_horizon") {
		t.Fatalf("missing window explanation: %s", response.Body.String())
	}
}

// What the REST door PUBLISHES about a window, over the wire and not over the
// port beneath it.
//
// The claim is earned by the read, not by the account: the default request
// walks this CRM's own records, so a host who has connected a diary still gets
// `unknown` — told `calendar`, a reader takes an empty grid for an empty diary,
// which is the reading the field exists to prevent. `reliable=true` is the one
// path that consults the calendar and the one that may say so.
func TestTheWindowSaysWhatItWasReadFromRatherThanWhatTheHostHasConnected(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	handlers := Handlers{store: f.store}.WithCalendarConnected(
		func(context.Context, ids.UserID) (bool, error) { return true, nil },
	)
	from := f.now.AddDate(0, 0, 1)
	reliable := true

	for _, c := range []struct {
		name   string
		params activitiesapi.GetAvailabilityParams
		want   string
	}{
		{"the default read walks this CRM's records", activitiesapi.GetAvailabilityParams{
			From: from, To: from.AddDate(0, 0, 3),
		}, calendarbacking.Unknown},
		{"reliable=true consults the diary", activitiesapi.GetAvailabilityParams{
			From: from, To: from.AddDate(0, 0, 3), Reliable: &reliable,
		}, calendarbacking.Backed},
	} {
		t.Run(c.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handlers.GetAvailability(response,
				httptest.NewRequest(http.MethodGet, "/", nil).WithContext(f.ctx), c.params)
			if response.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			var body struct {
				CalendarBacking string `json:"calendar_backing"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("decoding the answer: %v", err)
			}
			if body.CalendarBacking != c.want {
				t.Errorf("calendar_backing=%q, want %q — the answer names a source these "+
					"slots did not come from", body.CalendarBacking, c.want)
			}
		})
	}
}

// A host with no calendar connected is told to connect one, not refused as if
// a grant were missing. The answer is what an assistant tells its user.
func TestReliableAvailabilityWithNoCalendarAsksForOne(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	ctx := e.as(principal.RowScopeAll)
	now := time.Date(2026, 9, 27, 6, 0, 0, 0, time.UTC)
	store := e.store(nil).WithClock(func() time.Time { return now })
	_, _, err := store.ReliableAvailability(ctx, ids.UserID{UUID: e.rep}, now, now.AddDate(0, 0, 7), 30*time.Minute)
	var refusal *SchedulingArgumentError
	if !errors.As(err, &refusal) || refusal.Field != "provider" || refusal.Message != "Connect a calendar first" {
		t.Fatalf("no calendar answered %v, want the connect-a-calendar refusal", err)
	}
}

// A guest is never told to connect a calendar: the host's setup is not theirs
// to learn. The proposal link answers as a paused page; the host is still asked.
func TestAGuestIsNotToldTheHostHasNoCalendar(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	link, err := f.store.CreateProposal(f.ctx, activitiesapi.MeetingProposalRequest{ContactId: f.request.ContactId, AttendeeEmail: f.request.AttendeeEmail, Subject: f.request.Subject, DurationMinutes: 30})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.SaveSchedulingProfile(f.ctx, defaultSchedulingProfile()); err != nil {
		t.Fatal(err)
	}
	h := Handlers{store: f.store}
	from, to := monday(8), monday(18)
	guest := httptest.NewRecorder()
	h.GetPublicProposalAvailability(guest, httptest.NewRequest(http.MethodGet, "/availability", nil).WithContext(f.ctx),
		strings.Split(link.URL, "proposal-")[1], publicapi.GetPublicProposalAvailabilityParams{From: from, To: to})
	if guest.Code != http.StatusNotFound || strings.Contains(guest.Body.String(), "calendar") {
		t.Errorf("the proposal link answered %d %s, want 404 as a paused page answers", guest.Code, guest.Body.String())
	}
	reliable := true
	host := httptest.NewRecorder()
	h.GetAvailability(host, httptest.NewRequest(http.MethodGet, "/availability", nil).WithContext(f.ctx),
		activitiesapi.GetAvailabilityParams{From: from, To: to, Reliable: &reliable})
	if host.Code != http.StatusUnprocessableEntity || !strings.Contains(host.Body.String(), "Connect a calendar first") {
		t.Errorf("the host's own read answered %d %s, want the connect-a-calendar refusal", host.Code, host.Body.String())
	}
}
