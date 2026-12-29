// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"bytes"
	"testing"
)

func TestKindAdmissionCapsOneKindWithoutTouchingOthers(t *testing.T) {
	a := newKindAdmission(KindAdmissionLimits{PerKind: 1}, 10)
	release, ok := a.enter("a", false)
	if !ok {
		t.Fatal("first job of a kind must be admitted")
	}
	if _, ok := a.enter("a", false); ok {
		t.Fatal("second job of a capped kind must wait")
	}
	if _, ok := a.enter("b", false); !ok {
		t.Fatal("another kind must not feel a's cap")
	}
	release()
	if _, ok := a.enter("a", false); !ok {
		t.Fatal("a released slot must admit the next job")
	}
}

func TestKindAdmissionReservesPoolShareFromBulkKinds(t *testing.T) {
	a := newKindAdmission(KindAdmissionLimits{Reserved: 6}, 10)
	for range 2 {
		if _, ok := a.enter("import", true); !ok {
			t.Fatal("bulk jobs within the allowance must run")
		}
	}
	if _, ok := a.enter("other_bulk", true); ok {
		t.Fatal("each bulk job counts two connections, so a third must wait")
	}
	if _, ok := a.enter("periodic", false); !ok {
		t.Fatal("a non-bulk kind must always find its share")
	}
}

func TestParseKindCapsRejectsUnknownKindAndBadCount(t *testing.T) {
	for _, bad := range []string{"no_such_kind=2", "x", "mail_history=0", "=2"} {
		if _, err := ParseDeclaredKindCaps([]string{bad}); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	if _, err := ParseKindCaps([]string{"no_such_kind=2"}); err != nil {
		t.Errorf("a kind the extensions may declare later must pass the early check: %v", err)
	}
}

func TestParseKindCapsReadsAnEntryWithSpacesAroundItsParts(t *testing.T) {
	caps, err := ParseDeclaredKindCaps([]string{" capture_backfill = 2"})
	if err != nil || caps["capture_backfill"] != 2 || len(caps) != 1 {
		t.Errorf("caps = %v, %v; want capture_backfill capped at 2", caps, err)
	}
}

func TestKindAdmissionWaitIsReportedOnTheMetricsEndpoint(t *testing.T) {
	recordKindWait("some_kind")
	var out bytes.Buffer
	writeKindAdmissionMetrics(&out)
	if !bytes.Contains(out.Bytes(), []byte(`margince_worker_kind_admission_wait_seconds_total{kind="some_kind"}`)) {
		t.Fatalf("wait metric missing:\n%s", out.String())
	}
}
