// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/platform/jobs"
)

// In the read-only period mail and calendar sync runs, and the lanes that send
// mail or reach outside Margince wait. Each kind is held to the pause its
// declaration names.
func TestTheReadOnlyPeriodRunsCaptureAndHoldsEverythingThatSends(t *testing.T) {
	readOnly := &jobRegistry{
		paused:        func(context.Context) bool { return true },
		capturePaused: func(context.Context) bool { return false },
	}
	cases := map[string]bool{
		"gmail_sync":                   false,
		"capture_sync":                 false,
		"graph_watch_renew_connection": false,
		"comms_send_email":             true,
		"comms_scheduled_send":         true,
		"notification_email":           true,
		"webhook_retry":                true,
		"initiative_enrolment_sweep":   true,
		"finance_sync":                 true,
	}
	for kind, wantPaused := range cases {
		spec, ok := jobs.SpecFor(kind)
		if !ok {
			t.Fatalf("api/jobs.yaml declares no kind %q", kind)
		}
		if got := pausedNow(readOnly, spec); got != wantPaused {
			t.Errorf("%s in the read-only period: paused = %v, want %v", kind, got, wantPaused)
		}
	}
}

// A runner wired with no capture pause holds capture to the full pause, so a
// lock never lets it through by omission.
func TestCaptureFallsBackToTheFullPause(t *testing.T) {
	locked := &jobRegistry{paused: func(context.Context) bool { return true }}
	spec, ok := jobs.SpecFor("capture_sync")
	if !ok {
		t.Fatal("api/jobs.yaml declares no kind capture_sync")
	}
	if !locked.pausedFor(spec)(context.Background()) {
		t.Error("capture_sync ran under a lock with no capture pause wired")
	}
}

// A retention sweep deletes under every lock, so its window holds while nobody
// can use Margince. Every other kind waits on a full lock.
func TestRetentionSweepsRunUnderAFullLock(t *testing.T) {
	locked := &jobRegistry{
		paused:        func(context.Context) bool { return true },
		capturePaused: func(context.Context) bool { return true },
	}
	cases := map[string]bool{
		"capture_trace_sweep":   false,
		"idempotency_retention": false,
		"stored_object_reap":    false,
		"privacy_retention":     true,
		"capture_sync":          true,
		"webhook_retry":         true,
	}
	for kind, wantPaused := range cases {
		spec, ok := jobs.SpecFor(kind)
		if !ok {
			t.Fatalf("api/jobs.yaml declares no kind %q", kind)
		}
		if got := pausedNow(locked, spec); got != wantPaused {
			t.Errorf("%s under a full lock: paused = %v, want %v", kind, got, wantPaused)
		}
	}
}

// pausedNow reads the pause a kind is registered with. No pause never waits.
func pausedNow(reg *jobRegistry, spec jobs.Spec) bool {
	paused := reg.pausedFor(spec)
	return paused != nil && paused(context.Background())
}
