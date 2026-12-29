// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

// What a refusal means for the caller's key, which is not one answer.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/margince/margince/backend/internal/platform/database/dbtest"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A refusal gives the key back so the caller can fix the call and retry. A
// success, or a refusal after a committed write, is never released.
//
// Asserted on the DECISION rather than on the database, because the database
// half is recordClaimOutcome and releaseClaim, each already held.
func TestARefusalReleasesTheKeyAndASuccessDoesNot(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		committed bool
		release   bool
	}{
		{"a refusal", 422, false, true},
		{"a server error", 500, false, true},
		{"a success", 200, false, false},
		{"a timeout after a commit", 503, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := claimIsReleased(tc.status, tc.committed); got != tc.release {
				t.Errorf("released = %v, want %v", got, tc.release)
			}
		})
	}
}

// A claim that cannot be taken refuses a tool's call, whose caller asked for at
// most once. A REST request still runs, since a client may not mean its header.
// A pool that cannot open a transaction fails the claim.
func TestAFailedClaimRefusesOnlyAToolsCall(t *testing.T) {
	for _, tc := range []struct {
		name       string
		tool, runs bool
	}{{"a tool's call", true, false}, {"a REST request", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			ran := false
			mux := chi.NewRouter()
			mux.With(idempotency(dbtest.ClosedPool(t), nil, nil)).Post("/v1/lead-origins", func(http.ResponseWriter, *http.Request) { ran = true })
			ctx := principal.WithActor(context.Background(),
				principal.Principal{Type: principal.PrincipalAgent, ID: "agent:" + ids.NewV7().String()})
			if tc.tool {
				ctx = context.WithValue(ctx, admittedByTheToolKey{}, "POST /v1/lead-origins")
			}
			req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/lead-origins", strings.NewReader(`{}`))
			req.Header.Set(idempotencyKeyHeader, "k1")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if ran != tc.runs || tc.tool && !strings.Contains(rec.Body.String(), httperr.IdempotencyUnavailableCode) {
				t.Fatalf("the handler ran = %t, want %t (answer %d %s)", ran, tc.runs, rec.Code, rec.Body)
			}
		})
	}
}

// Both contact creates claim under one endpoint. The home route digests its body
// alone, so its claims match a replica's without the scope; the other route never does.
func TestTheContactCreatesShareOneClaimScope(t *testing.T) {
	const quick, full = "POST /v1/contacts/quick-capture", "POST /v1/contacts"
	body := []byte(`{"full_name":"Dana Buyer"}`)
	plain := sha256.Sum256(body)
	quickEndpoint, quickDigest := claimIdentity(replayableOperations[quick], quick, quick, body)
	fullEndpoint, fullDigest := claimIdentity(replayableOperations[full], full, full, body)
	if quickEndpoint != fullEndpoint {
		t.Errorf("quick capture claims under %q and the full create under %q, so one key creates twice", quickEndpoint, fullEndpoint)
	}
	if fullDigest != hex.EncodeToString(plain[:]) {
		t.Error("the full create no longer digests its body alone, so a retry across a deploy answers 409 instead of replaying")
	}
	if quickDigest == fullDigest {
		t.Error("the two routes digest one body alike, so a switch of route would replay the other route's answer")
	}
}

// A route outside a scope keeps its key per concrete path, over its body alone.
func TestAnUnscopedRouteClaimsUnderItsConcretePath(t *testing.T) {
	const route, path = "POST /v1/deals/{id}/advance", "POST /v1/deals/d-1/advance"
	body := []byte(`{"stage_id":"s-2"}`)
	endpoint, digest := claimIdentity(replayableOperations[route], path, route, body)
	sum := sha256.Sum256(body)
	if endpoint != path || digest != hex.EncodeToString(sum[:]) {
		t.Errorf("claim = %q %q, want the concrete path and the body's own digest", endpoint, digest)
	}
}

// A scope stands in for the concrete path, so its routes take no path parameter
// that would set two records apart. It is spelled as one of its own routes, so
// it names no claim of a route outside it.
func TestEveryClaimScopeIsOneOfItsOwnParameterlessRoutes(t *testing.T) {
	members := map[string][]string{}
	for route, target := range replayableOperations {
		if target.claimScope == "" {
			continue
		}
		if strings.Contains(route, "{") {
			t.Errorf("%s shares the claim scope %q but takes a path parameter", route, target.claimScope)
		}
		members[target.claimScope] = append(members[target.claimScope], route)
	}
	if len(members) == 0 {
		t.Fatal("no route shares a claim scope, so this test reads nothing")
	}
	for scope, routes := range members {
		if len(routes) < 2 || !slices.Contains(routes, scope) {
			t.Errorf("scope %q joins %v; it needs two routes and to be one of them", scope, routes)
		}
	}
}
