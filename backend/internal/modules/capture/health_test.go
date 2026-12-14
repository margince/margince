// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The classification in isolation: each connection carries its WORST
// condition and no other, a parked mailbox raises nothing even with stale
// sidecar facts on it, and a healthy one stays silent.
func TestConnectionConcernCarriesTheWorstConditionOnly(t *testing.T) {
	auth := "auth"
	failed := &BackfillRun{Status: backfillStatusError}
	for _, tc := range []struct {
		name     string
		view     ConnectionView
		wantKind string
	}{
		{"healthy connected", ConnectionView{Status: "connected"}, ""},
		{"reauth outranks everything", ConnectionView{Status: statusReauthRequired, LastErrorClass: &auth, Backfill: failed}, ConcernReauthRequired},
		{"error state", ConnectionView{Status: statusError, LastErrorClass: &auth}, ConcernConnectionError},
		{"connected but failing", ConnectionView{Status: "connected", LastErrorClass: &auth}, ConcernSyncFailing},
		{"failed history import", ConnectionView{Status: "connected", Backfill: failed}, ConcernBackfillFailed},
		{"running import is not a failure", ConnectionView{Status: "connected", Backfill: &BackfillRun{Status: "running"}}, ""},
		{"parked mailbox stays quiet", ConnectionView{Status: statusDisconnected, LastErrorClass: &auth, Backfill: failed}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if kind := connectionConcern(tc.view, time.Time{}); kind != tc.wantKind {
				t.Fatalf("connectionConcern = %q, want %q", kind, tc.wantKind)
			}
		})
	}
}

func TestBusinessChatSeatsDoNotExpectAMailboxSync(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	for _, provider := range chatSeatProviderNames {
		view := ConnectionView{Provider: provider, Status: statusConnected, ConnectedAt: now.Add(-30 * 24 * time.Hour)}
		if syncStalled(view, now) || connectionConcern(view, now) != "" {
			t.Fatalf("chat seat %s was reported as a stalled mailbox", provider)
		}
		retried := string(classInternal)
		view.LastErrorClass = &retried
		if concern := connectionConcern(view, now); concern != "" {
			t.Fatalf("chat seat %s reads %q for a failure its job still retries; its row reports failed work", provider, concern)
		}
		refused := string(classAuth)
		view.LastErrorClass = &refused
		if connectionConcern(view, now) != ConcernSyncFailing {
			t.Fatalf("chat seat %s hid its refused credentials", provider)
		}
	}
	retried := string(classInternal)
	mailbox := ConnectionView{Provider: "gmail", Status: statusConnected, LastErrorClass: &retried}
	if connectionConcern(mailbox, now) != ConcernSyncFailing {
		t.Fatal("a mailbox hid its sync failure")
	}
}

// The lane's withheld arm is the permission sentinel from the read itself: a
// principal with no human behind it is refused BEFORE any query — the
// registry here holds no database at all, so a refusal that did not precede
// the read would panic rather than pass.
func TestHealthConcernsRefusesAPrincipalWithNoHumanBehindIt(t *testing.T) {
	registry := NewRegistry(nil, nil, nil, nil)
	ctx := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalSystem, ID: "system:test",
	})
	if _, err := registry.HealthConcerns(ctx); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("HealthConcerns for a system principal = %v, want ErrPermissionDenied", err)
	}
	// The refusal also answers a request with no principal bound at all.
	if _, err := registry.HealthConcerns(context.Background()); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("HealthConcerns with no actor = %v, want ErrPermissionDenied", err)
	}
}

func TestMeetingNotesHealthRequiresTheReadGrantAndTheCalendarAccount(t *testing.T) {
	for _, tc := range []struct {
		name            string
		scopes          []string
		notes, calendar *string
		want            string
	}{
		{"missing scope", nil, new("alex@example.org"), new("alex@example.org"), ConcernNotesGrantMissing},
		{"other account", meetingNotesScopes[providerGdocs], new("alex@example.org"), new("blair@example.org"), ConcernNotesAccountMismatch},
		{"no calendar", meetingNotesScopes[providerGdocs], new("alex@example.org"), nil, ConcernNotesAccountMismatch},
		{"same account", meetingNotesScopes[providerGdocs], new("Alex <ALEX@example.org>"), new("alex@example.org"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := ConnectionView{Provider: providerGdocs, Status: statusConnected, ProviderScopes: tc.scopes, AccountLabel: tc.notes, CalendarAccountLabel: tc.calendar}
			classifyConnection(&view, time.Time{})
			if view.Concern != tc.want {
				t.Fatalf("concern = %q, want %q", view.Concern, tc.want)
			}
		})
	}
}
