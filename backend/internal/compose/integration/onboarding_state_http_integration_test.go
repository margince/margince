// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

type onboardingStateDTO struct {
	Path             string         `json:"path"`
	Step             string         `json:"step"`
	SourceMode       *string        `json:"source_mode"`
	CompanyDraft     map[string]any `json:"company_draft"`
	SelectedFactKeys []string       `json:"selected_fact_keys"`
	VoiceSkipped     bool           `json:"voice_skipped"`
	ConnectSkipped   bool           `json:"connect_skipped"`
	Version          int            `json:"version"`
}

func onboardingStateBody(version int, step string) AnyMap {
	return AnyMap{
		"expected_version":   version,
		"step":               step,
		"source_mode":        "manual",
		"company_draft":      AnyMap{"display_name": "Acme draft"},
		"selected_fact_keys": []string{},
		"voice_skipped":      false,
		"connect_skipped":    false,
	}
}

func onboardingHeaders(key string) map[string]string {
	return map[string]string{"Idempotency-Key": key}
}

// assertOnboardingWriteReadsBack reads the newest onboarding.state_changed whose
// audit row is an action on the wizard state. That state row must share their transaction.
func assertOnboardingWriteReadsBack(t *testing.T, owner *pgx.Conn, action string) {
	t.Helper()
	var rowXact, auditXact, eventXact string
	if err := owner.QueryRow(context.Background(), `
		SELECT w.xmin::text, a.xmin::text, o.xmin::text
		  FROM event_outbox o
		  JOIN audit_log a ON a.id::text = o.envelope #>> '{trace,audit_log_id}'
		  JOIN onboarding_wizard_state w ON w.id = a.entity_id
		 WHERE o.envelope->>'type' = 'onboarding.state_changed' AND o.envelope #>> '{entity,id}' = w.id::text
		   AND a.entity_type = 'onboarding_wizard_state' AND a.action = $1
		 ORDER BY o.seq DESC LIMIT 1`, action).Scan(&rowXact, &auditXact, &eventXact); err != nil {
		t.Fatalf("reading back the onboarding %s with its audit row: %v", action, err)
	}
	if auditXact != rowXact || eventXact != rowXact {
		t.Errorf("onboarding %s: the row, audit and event were written by transactions %s, %s and %s; they must be one",
			action, rowXact, auditXact, eventXact)
	}
}

func TestOnboardingStateResumesAndRejectsStaleTabs(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)

	if status := e.Call(t, http.MethodGet, "/v1/onboarding/state", nil, nil, nil); status != http.StatusNotFound {
		t.Fatalf("initial state status = %d, want 404", status)
	}

	var created onboardingStateDTO
	status := e.Call(t, http.MethodPut, "/v1/onboarding/state",
		onboardingStateBody(0, "read"), onboardingHeaders("onboarding-create"), &created)
	if status != http.StatusOK {
		t.Fatalf("create state status = %d, want 200", status)
	}
	if created.Path != "creator" || created.Step != "read" || created.Version != 1 {
		t.Fatalf("created state = %+v, want creator/read/v1", created)
	}
	assertOnboardingWriteReadsBack(t, e.Owner, "create")

	var resumed onboardingStateDTO
	if status := e.Call(t, http.MethodGet, "/v1/onboarding/state", nil, nil, &resumed); status != http.StatusOK {
		t.Fatalf("resume state status = %d, want 200", status)
	}
	if resumed.Version != created.Version || resumed.CompanyDraft["display_name"] != "Acme draft" {
		t.Fatalf("resumed state = %+v, want the persisted draft", resumed)
	}

	var blocked AnyMap
	status = e.Call(t, http.MethodPut, "/v1/onboarding/state",
		onboardingStateBody(1, "voice"), onboardingHeaders("onboarding-blocked"), &blocked)
	if status != http.StatusConflict || blocked["code"] != "conflict" {
		t.Fatalf("creator bypass = %d %+v, want 409 conflict", status, blocked)
	}

	if status := e.Call(t, http.MethodPut, "/v1/company", wellFormedCompany(), nil, nil); status != http.StatusOK {
		t.Fatalf("saving minimum company = %d, want 200", status)
	}

	var advanced onboardingStateDTO
	status = e.Call(t, http.MethodPut, "/v1/onboarding/state",
		onboardingStateBody(1, "voice"), onboardingHeaders("onboarding-advance"), &advanced)
	if status != http.StatusOK || advanced.Path != "creator" || advanced.Version != 2 {
		t.Fatalf("advanced state = %d %+v, want creator/v2", status, advanced)
	}
	assertOnboardingWriteReadsBack(t, e.Owner, "update")

	var stale AnyMap
	status = e.Call(t, http.MethodPut, "/v1/onboarding/state",
		onboardingStateBody(1, "connect"), onboardingHeaders("onboarding-stale"), &stale)
	if status != http.StatusConflict || stale["code"] != "version_skew" {
		t.Fatalf("stale tab = %d %+v, want 409 version_skew", status, stale)
	}

	var unchanged onboardingStateDTO
	if status := e.Call(t, http.MethodGet, "/v1/onboarding/state", nil, nil, &unchanged); status != http.StatusOK {
		t.Fatalf("state after stale write = %d, want 200", status)
	}
	if unchanged.Step != "voice" || unchanged.Version != 2 {
		t.Fatalf("stale write changed state: %+v", unchanged)
	}
}

// Every step the contract names is a step the store and the database accept,
// in the order a creator walks them. The baseline's step check once lagged the
// contract by two steps (invite, team), so every checkpoint at either failed
// at the database and a reload reopened the company act — with the client's
// best-effort writer swallowing the refusal. The walk is spelled here rather
// than derived because the contract generator emits no value list, only a
// membership test; that test runs on every step below, so a step renamed or
// dropped from the contract fails here, and a step added to the contract is
// added to this walk when it is added to the flow.
func TestOnboardingStateAcceptsEveryStepTheContractNames(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)

	// The company act's two steps, before a company exists.
	var state onboardingStateDTO
	status := e.Call(t, http.MethodPut, "/v1/onboarding/state",
		onboardingStateBody(0, "read"), onboardingHeaders("walk-read"), &state)
	if status != http.StatusOK {
		t.Fatalf("create at read = %d, want 200", status)
	}
	status = e.Call(t, http.MethodPut, "/v1/onboarding/state",
		onboardingStateBody(state.Version, "confirm"), onboardingHeaders("walk-confirm"), &state)
	if status != http.StatusOK {
		t.Fatalf("advance to confirm = %d, want 200", status)
	}
	if status := e.Call(t, http.MethodPut, "/v1/company", wellFormedCompany(), nil, nil); status != http.StatusOK {
		t.Fatalf("saving minimum company = %d, want 200", status)
	}

	// Everything after the confirmation, ending on the terminal checkpoint.
	walk := []crmcontracts.PutOnboardingStateRequestStep{
		crmcontracts.PutOnboardingStateRequestStepBasis,
		crmcontracts.PutOnboardingStateRequestStepInvite,
		crmcontracts.PutOnboardingStateRequestStepTeam,
		crmcontracts.PutOnboardingStateRequestStepVoice,
		crmcontracts.PutOnboardingStateRequestStepResults,
		crmcontracts.PutOnboardingStateRequestStepConnect,
		crmcontracts.PutOnboardingStateRequestStepComplete,
	}
	for _, step := range walk {
		if !step.Valid() {
			t.Fatalf("step %q is not one the contract names", step)
		}
		var next onboardingStateDTO
		status := e.Call(t, http.MethodPut, "/v1/onboarding/state",
			onboardingStateBody(state.Version, string(step)), onboardingHeaders("walk-"+string(step)), &next)
		if status != http.StatusOK || next.Step != string(step) {
			t.Fatalf("checkpoint at %q = %d %+v, want 200 at that step", step, status, next)
		}
		state = next
	}
}

// The state is replaced whole, so source_mode is always sent: null before a
// choice is made, and never left out, which would read the same.
func TestOnboardingStateRefusesABodyWithoutASourceMode(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)

	body := onboardingStateBody(0, "read")
	delete(body, "source_mode")
	var problem AnyMap
	if status := e.Call(t, http.MethodPut, "/v1/onboarding/state", body,
		onboardingHeaders("onboarding-no-mode"), &problem); status != http.StatusUnprocessableEntity {
		t.Fatalf("a body without source_mode = %d %+v, want 422", status, problem)
	}

	body["source_mode"] = nil
	if status := e.Call(t, http.MethodPut, "/v1/onboarding/state", body,
		onboardingHeaders("onboarding-null-mode"), nil); status != http.StatusOK {
		t.Fatalf("a body with source_mode null = %d, want 200", status)
	}
}
