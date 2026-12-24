// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package signals

// The signals family: drives the payload-builder functions this package's
// emit sites call — detectedPayload (signal.go's CreateSignal) and
// resolvedPayload (resolver.go's resolveTx) — then round-trips each result
// through JSON exactly as storekit.EmitEvent marshals it into the outbox
// envelope's payload column. There is no non-integration harness in this
// repo that drives a Store method against a real Postgres (every such test
// lives under compose/integration, gated `//go:build integration`, needing
// db-up); testing the production payload-construction functions directly —
// the one place a schema/code mismatch would show up — is the honest
// substitute.

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	signalsapi "github.com/margince/margince/backend/internal/contracts/signals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

var (
	signalPayloadTestSignalID  = openapi_types.UUID(ids.MustParse("11111111-1111-1111-1111-111111111111"))
	signalPayloadTestCompanyID = openapi_types.UUID(ids.MustParse("22222222-2222-2222-2222-222222222222"))
)

// TestDetectedPayload_Unresolved proves the raw (no subject yet) shape: no
// entity_type/entity_id, no resolution_confidence.
func TestDetectedPayload_Unresolved(t *testing.T) {
	sig := signalsapi.Signal{
		Id:              signalPayloadTestSignalID,
		Kind:            "stalled_deal",
		SourceChannel:   "derived",
		ResolutionState: "unresolved",
		Severity:        "info",
	}
	payload := detectedPayload(sig)

	if !reflect.DeepEqual(payload.EventType(), "signal.detected") {
		t.Errorf("got %v, want %v", payload.EventType(), "signal.detected")
	}
	if !reflect.DeepEqual(payload.EntityType(), "signal") {
		t.Errorf("got %v, want %v", payload.EntityType(), "signal")
	}
	if !reflect.DeepEqual(payload.SignalId, signalPayloadTestSignalID) {
		t.Errorf("got %v, want %v", payload.SignalId, signalPayloadTestSignalID)
	}
	if !reflect.DeepEqual(payload.Kind, "stalled_deal") {
		t.Errorf("got %v, want %v", payload.Kind, "stalled_deal")
	}
	if !reflect.DeepEqual(payload.SourceChannel, "derived") {
		t.Errorf("got %v, want %v", payload.SourceChannel, "derived")
	}
	if !reflect.DeepEqual(payload.ResolutionState, "unresolved") {
		t.Errorf("got %v, want %v", payload.ResolutionState, "unresolved")
	}
	if !reflect.DeepEqual(payload.Severity, "info") {
		t.Errorf("got %v, want %v", payload.Severity, "info")
	}
	if payload.SubjectEntityType != nil {
		t.Errorf("expected nil, got %v", payload.SubjectEntityType)
	}
	if payload.SubjectEntityId != nil {
		t.Errorf("expected nil, got %v", payload.SubjectEntityId)
	}
	if payload.ResolutionConfidence != nil {
		t.Errorf("expected nil, got %v", payload.ResolutionConfidence)
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(string(raw), "entity_type") {
		t.Errorf("an absent entity_type must be omitted from the wire body, not marshaled as null: should not contain %v", "entity_type")
	}
	if strings.Contains(string(raw), "resolution_confidence") {
		t.Errorf("%q should not contain %q", string(raw), "resolution_confidence")
	}
	var decoded eventsapi.PublicEventSignalDetected
	if json.Unmarshal(raw, &decoded) != nil {
		t.Fatalf("unexpected error: %v", json.Unmarshal(raw, &decoded))
	}
	if !reflect.DeepEqual(decoded, payload) {
		t.Errorf("got %v, want %v", decoded, payload)
	}
}

// TestDetectedPayload_WithSubject proves a signal created ABOUT a known
// record carries entity_type/entity_id (created already resolved).
func TestDetectedPayload_WithSubject(t *testing.T) {
	entityType := signalsapi.SignalEntityType("company")
	confidence := float32(0.95)
	sig := signalsapi.Signal{
		Id:                   signalPayloadTestSignalID,
		Kind:                 "champion_left",
		SourceChannel:        "inbound",
		ResolutionState:      "resolved",
		Severity:             "warn",
		EntityType:           &entityType,
		EntityId:             &signalPayloadTestCompanyID,
		ResolutionConfidence: &confidence,
	}
	payload := detectedPayload(sig)

	if payload.SubjectEntityType == nil {
		t.Fatalf("expected non-nil value")
	}
	if !reflect.DeepEqual(*payload.SubjectEntityType, "company") {
		t.Errorf("got %v, want %v", *payload.SubjectEntityType, "company")
	}
	if payload.SubjectEntityId == nil {
		t.Fatalf("expected non-nil value")
	}
	if !reflect.DeepEqual(*payload.SubjectEntityId, signalPayloadTestCompanyID) {
		t.Errorf("got %v, want %v", *payload.SubjectEntityId, signalPayloadTestCompanyID)
	}
	if payload.ResolutionConfidence == nil {
		t.Fatalf("expected non-nil value")
	}
	if math.Abs(float64(*payload.ResolutionConfidence)-float64(0.95)) > 0.0001 {
		t.Errorf("got %v, want %v +/- %v", *payload.ResolutionConfidence, 0.95, 0.0001)
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var decoded eventsapi.PublicEventSignalDetected
	if json.Unmarshal(raw, &decoded) != nil {
		t.Fatalf("unexpected error: %v", json.Unmarshal(raw, &decoded))
	}
	if !reflect.DeepEqual(decoded, payload) {
		t.Errorf("got %v, want %v", decoded, payload)
	}
}

// TestResolvedPayload_Dropped proves the zero-candidate (dropped) shape: no
// resolved_company_id/resolved_contact_id, no matched_on/match_confidence.
func TestResolvedPayload_Dropped(t *testing.T) {
	sig := signalsapi.Signal{
		Id:              signalPayloadTestSignalID,
		ResolutionState: "dropped",
	}
	payload := resolvedPayload(sig, nil)

	if !reflect.DeepEqual(payload.EventType(), "signal.resolved") {
		t.Errorf("got %v, want %v", payload.EventType(), "signal.resolved")
	}
	if !reflect.DeepEqual(payload.EntityType(), "signal") {
		t.Errorf("got %v, want %v", payload.EntityType(), "signal")
	}
	if !reflect.DeepEqual(payload.SignalId, signalPayloadTestSignalID) {
		t.Errorf("got %v, want %v", payload.SignalId, signalPayloadTestSignalID)
	}
	if !reflect.DeepEqual(payload.ResolutionState, "dropped") {
		t.Errorf("got %v, want %v", payload.ResolutionState, "dropped")
	}
	if payload.ResolvedCompanyId != nil {
		t.Errorf("expected nil, got %v", payload.ResolvedCompanyId)
	}
	if payload.ResolvedContactId != nil {
		t.Errorf("expected nil, got %v", payload.ResolvedContactId)
	}
	if payload.MatchedOn != nil {
		t.Errorf("expected nil, got %v", payload.MatchedOn)
	}
	if payload.MatchConfidence != nil {
		t.Errorf("expected nil, got %v", payload.MatchConfidence)
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(string(raw), "matched_on") {
		t.Errorf("%q should not contain %q", string(raw), "matched_on")
	}
	var decoded eventsapi.PublicEventSignalResolved
	if json.Unmarshal(raw, &decoded) != nil {
		t.Fatalf("unexpected error: %v", json.Unmarshal(raw, &decoded))
	}
	if !reflect.DeepEqual(decoded, payload) {
		t.Errorf("got %v, want %v", decoded, payload)
	}
}

// TestResolvedPayload_ResolvedToCompany proves the single-candidate (resolved)
// shape: resolved_company_id, matched_on/match_confidence all set.
func TestResolvedPayload_ResolvedToCompany(t *testing.T) {
	companyID := ids.From[ids.CompanyKind](ids.UUID(signalPayloadTestCompanyID))
	sig := signalsapi.Signal{
		Id:                signalPayloadTestSignalID,
		ResolutionState:   "resolved",
		ResolvedCompanyId: &signalPayloadTestCompanyID,
	}
	candidates := []candidate{{CompanyID: companyID, MatchedOn: "domain", Confidence: 0.95}}
	payload := resolvedPayload(sig, candidates)

	if payload.ResolvedCompanyId == nil {
		t.Fatalf("expected non-nil value")
	}
	if !reflect.DeepEqual(*payload.ResolvedCompanyId, signalPayloadTestCompanyID) {
		t.Errorf("got %v, want %v", *payload.ResolvedCompanyId, signalPayloadTestCompanyID)
	}
	if payload.MatchedOn == nil {
		t.Fatalf("expected non-nil value")
	}
	if !reflect.DeepEqual(*payload.MatchedOn, "domain") {
		t.Errorf("got %v, want %v", *payload.MatchedOn, "domain")
	}
	if payload.MatchConfidence == nil {
		t.Fatalf("expected non-nil value")
	}
	if math.Abs(float64(*payload.MatchConfidence)-float64(0.95)) > 0.0001 {
		t.Errorf("got %v, want %v +/- %v", *payload.MatchConfidence, 0.95, 0.0001)
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var decoded eventsapi.PublicEventSignalResolved
	if json.Unmarshal(raw, &decoded) != nil {
		t.Fatalf("unexpected error: %v", json.Unmarshal(raw, &decoded))
	}
	if !reflect.DeepEqual(decoded, payload) {
		t.Errorf("got %v, want %v", decoded, payload)
	}
}
