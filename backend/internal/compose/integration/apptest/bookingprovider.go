// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

//nolint:tagliatelle // The fixture implements Google’s calendar wire format.
package apptest

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/margince/margince/backend/internal/platform/netguard"
)

// BookingProvider stands in for Google's OAuth and calendar hosts in front of
// fallback, holding the events the gcal adapter writes.
type BookingProvider struct {
	fallback http.RoundTripper
	calendar string
	mu       sync.Mutex
	events   map[string]json.RawMessage
	// invitations are events an organizer elsewhere sent, apart from events
	// so a free/busy read never meets one.
	invitations map[string]json.RawMessage
}

// NewBookingProvider answers for the calendar ada@example.com, and passes
// every other host to fallback.
func NewBookingProvider(fallback http.RoundTripper) *BookingProvider {
	return &BookingProvider{fallback: fallback, calendar: "ada@example.com", events: make(map[string]json.RawMessage), invitations: make(map[string]json.RawMessage)}
}

// SetCalendar changes the account's primary calendar, as a user who
// reconnects a different Google account would.
func (b *BookingProvider) SetCalendar(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.calendar = id
}

// RoundTrip answers Google's hosts from memory and sends the rest on.
func (b *BookingProvider) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host == "oauth2.googleapis.com" {
		return BookingProviderResponse(r, `{"access_token":"fixture-access","refresh_token":"fixture-refresh","scope":"https://www.googleapis.com/auth/calendar.readonly https://www.googleapis.com/auth/calendar.events.owned"}`), nil
	}
	if r.URL.Host != "www.googleapis.com" {
		return b.fallback.RoundTrip(r)
	}
	b.mu.Lock()
	calendar := b.calendar
	b.mu.Unlock()
	switch {
	case strings.HasSuffix(r.URL.Path, "/users/me/calendarList"):
		return BookingProviderResponse(r, fmt.Sprintf(`{"items":[{"id":%q,"summary":"Work","accessRole":"owner","primary":true}]}`, calendar)), nil
	case strings.HasSuffix(r.URL.Path, "/calendars/primary"):
		return BookingProviderResponse(r, fmt.Sprintf(`{"id":%q}`, calendar)), nil
	case strings.HasSuffix(r.URL.Path, "/freeBusy"):
		return BookingProviderResponse(r, fmt.Sprintf(`{"calendars":{%q:{"busy":[]}}}`, calendar)), nil
	case strings.Contains(r.URL.Path, "/events"):
		return b.event(r)
	default:
		return nil, fmt.Errorf("unexpected calendar fixture request: %s %s", r.Method, r.URL.Path)
	}
}

// BookingProviderResponse is a 200 answer to r carrying the JSON body.
func BookingProviderResponse(r *http.Request, body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}},
		Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)), Request: r,
	}
}

// EnableGoogleBookingPage connects the signed-in caller's Google calendar
// through the real OAuth callback and switches their booking page on.
func EnableGoogleBookingPage(t *testing.T, e *AppEnv) {
	t.Helper()
	var connection struct {
		AuthorizeURL string `json:"authorize_url"`
	}
	if status := e.Call(t, "POST", "/v1/connectors/gcal/connect", nil, nil, &connection); status != http.StatusOK {
		t.Fatalf("calendar connect: %d", status)
	}
	auth, err := url.Parse(connection.AuthorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	redirect := e.Client.CheckRedirect
	e.Client.CheckRedirect = netguard.RefuseRedirect
	status := e.Call(t, "GET", "/v1/connectors/gcal/callback?code=fixture&state="+url.QueryEscape(auth.Query().Get("state")), nil, nil, nil)
	e.Client.CheckRedirect = redirect
	if status != http.StatusFound && status != http.StatusSeeOther {
		t.Fatalf("calendar callback: %d", status)
	}
	zone := json.RawMessage(`{"timezone":"UTC","source":"chosen"}`)
	if status := e.Call(t, "PUT", "/v1/me/timezone", zone, nil, nil); status != http.StatusOK {
		t.Fatalf("time zone: %d", status)
	}
	hours := json.RawMessage(`{"start_time":"09:00","end_time":"17:00","days":[1,2,3,4,5]}`)
	if status := e.Call(t, "PUT", "/v1/me/working-hours", hours, nil, nil); status != http.StatusOK {
		t.Fatalf("working hours: %d", status)
	}
	profile := map[string]any{"provider": "gcal", "calendar_id": "ada@example.com", "enabled": true, "duration_minutes": 30, "notice_minutes": 0, "buffer_minutes": 0, "horizon_days": 30, "title": "Meeting", "host_name": "Ada", "location": "Video call"}
	if status := e.Call(t, "PUT", "/v1/scheduling/profile", profile, nil, nil); status != http.StatusOK {
		t.Fatalf("enable booking page: %d", status)
	}
}

// Invite puts on the calendar an event that invites its owner, as an organizer
// elsewhere would; uid is the event's iCalendar UID.
func (b *BookingProvider) Invite(uid string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	id := fmt.Sprintf("invitation%d", len(b.invitations)+1)
	b.invitations[id] = json.RawMessage(fmt.Sprintf(
		`{"id":%q,"iCalUID":%q,"attendees":[{"email":%q,"self":true,"responseStatus":"needsAction"}]}`, id, uid, b.calendar))
}

// DeliveredEvent is the event body the gcal adapter last sent for one invitation.
// A new event takes its invitation's id as its own.
func (b *BookingProvider) DeliveredEvent(t *testing.T, invitationID string) json.RawMessage {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	event, found := b.events[strings.ReplaceAll(invitationID, "-", "")]
	if !found {
		t.Fatalf("Google holds no event for invitation %s", invitationID)
	}
	return event
}

// AmendEvent sets fields on the event delivered for one invitation, as Google
// does when it attaches a call's notes after the call.
func (b *BookingProvider) AmendEvent(t *testing.T, invitationID string, fields map[string]any) {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	id := strings.ReplaceAll(invitationID, "-", "")
	var event map[string]any
	if err := json.Unmarshal(b.events[id], &event); err != nil {
		t.Fatalf("reading the event delivered for invitation %s: %v", invitationID, err)
	}
	maps.Copy(event, fields)
	amended, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	b.events[id] = amended
}

func (b *BookingProvider) event(r *http.Request) (*http.Response, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, id, _ := strings.Cut(r.URL.Path, "/events/")
	if _, invited := b.invitations[id]; invited && r.Method == http.MethodPatch {
		return b.saveInto(b.invitations, r, id, false)
	}
	if r.Method == http.MethodPost || r.Method == http.MethodPatch {
		return b.saveInto(b.events, r, id, true)
	}
	if id != "" {
		event, found := b.events[id]
		if r.Method == http.MethodDelete {
			delete(b.events, id)
			return BookingProviderResponse(r, `{}`), nil
		}
		response := BookingProviderResponse(r, string(event))
		if !found {
			response.StatusCode = http.StatusNotFound
		}
		return response, nil
	}
	events, err := b.listed(r.URL.Query().Get("iCalUID"))
	if err != nil {
		return nil, err
	}
	// A capture sync of the calendar needs the token Google ends every list with.
	encoded, err := json.Marshal(struct {
		Zone      string            `json:"timeZone"`
		Events    []json.RawMessage `json:"items"`
		SyncToken string            `json:"nextSyncToken"`
	}{"UTC", events, "fixture-sync"})
	if err != nil {
		return nil, err
	}
	return BookingProviderResponse(r, string(encoded)), nil
}

// listed answers an events list: what the calendar holds, or with a UID only
// the events and invitations that carry it.
func (b *BookingProvider) listed(uid string) ([]json.RawMessage, error) {
	events := make([]json.RawMessage, 0, len(b.events))
	if uid == "" {
		for _, event := range b.events {
			events = append(events, event)
		}
		return events, nil
	}
	for _, held := range []map[string]json.RawMessage{b.events, b.invitations} {
		for _, event := range held {
			var named struct {
				UID string `json:"iCalUID"`
			}
			if err := json.Unmarshal(event, &named); err != nil {
				return nil, err
			}
			if named.UID == uid {
				events = append(events, event)
			}
		}
	}
	return events, nil
}

// saveInto stores an event as Google answers it. Google keeps the iCalendar UID
// it gave the event, and names the calendar's owner as the organizer of an
// event the owner wrote.
func (b *BookingProvider) saveInto(held map[string]json.RawMessage, r *http.Request, id string, own bool) (*http.Response, error) {
	if r.URL.Query().Get("sendUpdates") != "all" {
		return nil, errors.New("calendar write omitted attendee notification")
	}
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	var event map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
		return nil, err
	}
	if id == "" {
		if err := json.Unmarshal(event["id"], &id); err != nil {
			return nil, err
		}
	}
	encodedID, err := json.Marshal(id)
	if err != nil {
		return nil, err
	}
	event["id"] = encodedID
	if err := b.stampAsGoogle(event, held[id], id, own); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}
	held[id] = encoded
	return BookingProviderResponse(r, string(encoded)), nil
}

// keptOrNewUID is the iCalUID the event already has, or the one Google gives
// a new event.
func keptOrNewUID(prior json.RawMessage, id string) (json.RawMessage, error) {
	var kept struct {
		UID json.RawMessage `json:"iCalUID"`
	}
	if prior != nil {
		if err := json.Unmarshal(prior, &kept); err != nil {
			return nil, err
		}
	}
	if kept.UID != nil {
		return kept.UID, nil
	}
	return json.Marshal(id + "@google.com")
}

func (b *BookingProvider) stampAsGoogle(event map[string]json.RawMessage, prior json.RawMessage, id string, own bool) error {
	if _, stated := event["iCalUID"]; !stated {
		uid, err := keptOrNewUID(prior, id)
		if err != nil {
			return err
		}
		event["iCalUID"] = uid
	}
	if _, stated := event["organizer"]; own && !stated {
		organizer, err := json.Marshal(struct {
			Email string `json:"email"`
			Self  bool   `json:"self"`
		}{b.calendar, true})
		if err != nil {
			return err
		}
		event["organizer"] = organizer
	}
	return nil
}
