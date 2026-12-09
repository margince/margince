// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"testing"

	chi "github.com/go-chi/chi/v5"

	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

// A view past the answer cap is refused by name, and one under it passes whole.
func TestAViewPastTheAnswerCapIsRefused(t *testing.T) {
	view := agents.ReadView{Name: "export", Op: "export", Pattern: "/v1/export"}
	for _, tc := range []struct {
		name    string
		size    int
		refused bool
	}{
		{"under the cap", maxViewAnswerBytes - 64, false},
		{"over the cap", maxViewAnswerBytes + 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			door := &viewDoor{api: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/csv")
				for written := 0; written < tc.size; written += 1024 {
					if _, err := w.Write(bytes.Repeat([]byte("a"), min(1024, tc.size-written))); err != nil {
						t.Errorf("writing the view: %v", err)
					}
				}
			})}
			answer, err := readViewThrough(door)(context.Background(), view, nil, nil)
			var detailed *httperr.DetailedError
			switch {
			case tc.refused && !errors.As(err, &detailed):
				t.Fatalf("a %d-byte view answered %d bytes (%v), want it refused as too large", tc.size, len(answer), err)
			case !tc.refused && (err != nil || len(answer) < tc.size):
				t.Fatalf("a %d-byte view answered %d bytes (%v), want it whole", tc.size, len(answer), err)
			}
		})
	}
}

// Only an agent GET route whose verb is read_view is a view. A human-only row
// or a write that names the verb by mistake is never served.
func TestOnlyAnAgentReadIsAView(t *testing.T) {
	views := readViews(map[string]agentPolicy{
		"GET /v1/companies/{id}/360":    {Op: "getCompany360", Access: accessTool, Tool: agents.ReadViewTool, Scope: scopeRead},
		"GET /v1/installation":          {Op: "getInstallationSettings", Access: accessHumanOnly, Tool: agents.ReadViewTool, Scope: scopeRead},
		"POST /v1/companies/{id}/merge": {Op: "mergeCompany", Access: accessTool, Tool: agents.ReadViewTool, Scope: scopeRead},
	})
	if len(views) != 1 || views[0].Name != "company_360" {
		t.Fatalf("the views are %+v, want company_360 alone", views)
	}
	for _, view := range readViews(agentPolicies) {
		route := http.MethodGet + " " + view.Pattern
		if pol := agentPolicies[route]; pol.Access != accessTool || pol.Tool != agents.ReadViewTool {
			t.Errorf("view %s serves %s, whose policy is %+v", view.Name, route, pol)
		}
	}
}

// A path argument is one segment however it is spelled, so it cannot reach a
// second route. A list reaches a query parameter as repeated values.
func TestAViewArgumentStaysInItsPlace(t *testing.T) {
	var gotID string
	var gotQuery url.Values
	router := chi.NewRouter()
	router.Get("/v1/companies/{id}/360", func(w http.ResponseWriter, r *http.Request) {
		gotID, gotQuery = chi.URLParam(r, "id"), r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{}`)); err != nil {
			t.Errorf("answering: %v", err)
		}
	})
	view := agents.ReadView{Name: "company_360", Pattern: "/v1/companies/{id}/360", PathParams: []string{"id"}}
	query := url.Values{"tag": {"a", "b"}}
	if _, err := readViewThrough(&viewDoor{api: router})(context.Background(), view,
		map[string]string{"id": "../../users"}, query); err != nil {
		t.Fatalf("reading the view: %v", err)
	}
	if gotID != url.PathEscape("../../users") || !slices.Equal(gotQuery["tag"], []string{"a", "b"}) {
		t.Errorf("the route read id %q and tag %v, want the argument as one segment and both tags", gotID, gotQuery["tag"])
	}
}

// A route's refusal keeps its kind through the tool.
func TestAViewRefusalKeepsItsKind(t *testing.T) {
	for status, want := range map[int]error{
		http.StatusUnauthorized: apperrors.ErrPermissionDenied, http.StatusForbidden: apperrors.ErrPermissionDenied,
		http.StatusNotFound: apperrors.ErrNotFound, http.StatusConflict: apperrors.ErrConflict,
		http.StatusPreconditionFailed: apperrors.ErrVersionSkew, http.StatusTooManyRequests: apperrors.ErrBudgetExceeded,
		http.StatusBadRequest: apperrors.ErrInvalidArgument,
	} {
		door := &viewDoor{api: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })}
		_, err := readViewThrough(door)(context.Background(), agents.ReadView{Pattern: "/v1/x"}, nil, nil)
		if !errors.Is(err, want) {
			t.Errorf("a route answering %d surfaced as %v, want %v", status, err, want)
		}
	}
	failing := &viewDoor{api: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})}
	_, err := readViewThrough(failing)(context.Background(), agents.ReadView{Pattern: "/v1/x"}, nil, nil)
	var detailed *httperr.DetailedError
	if err == nil || errors.As(err, &detailed) {
		t.Errorf("a route failing with 500 surfaced as %v, want a server fault, not the caller's bad argument", err)
	}
	busy := &viewDoor{api: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { httperr.Write(w, r, httperr.WriteContention("busy")) })}
	if _, err := readViewThrough(busy)(context.Background(), agents.ReadView{Pattern: "/v1/x"}, nil, nil); !errors.As(err, &detailed) || detailed.Code != httperr.WriteContentionCode {
		t.Errorf("a busy route surfaced as %v, want its write_contention, which the caller sends again", err)
	}
}

// A route this installation does not offer answers as not offered here, with
// or without words of its own.
func TestAViewTheInstallationDoesNotOfferIsNotOfferedHere(t *testing.T) {
	bare := &viewDoor{api: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotImplemented) })}
	_, err := readViewThrough(bare)(context.Background(), agents.ReadView{Pattern: "/v1/x"}, nil, nil)
	var detailed *httperr.DetailedError
	if !errors.As(err, &detailed) || detailed.Status != http.StatusNotImplemented || detailed.Detail != http.StatusText(http.StatusNotImplemented) {
		t.Errorf("a bare 501 surfaced as %v, want not offered here", err)
	}
	if _, err := readViewThrough(nil)(context.Background(), agents.ReadView{Pattern: "/v1/x"}, nil, nil); !errors.Is(err, apperrors.ErrUnsupportedBySoR) {
		t.Errorf("a view read outside the API process surfaced as %v, want not offered here", err)
	}
}

// The marker a tool sets admits only the route it meant. A path value that
// spells a fixed sibling lands on that route instead, and a human-only one must
// still be refused there.
func TestTheViewMarkerAdmitsOnlyAViewsOwnRoute(t *testing.T) {
	const meant = "GET /v1/imports/{id}"
	for pattern, want := range map[string]bool{
		"/v1/imports/{id}":     true,
		"/v1/imports/template": false,
	} {
		route := chi.NewRouteContext()
		route.RoutePatterns = []string{pattern}
		ctx := context.WithValue(context.WithValue(context.Background(), admittedByTheToolKey{}, meant), chi.RouteCtxKey, route)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "/x", nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := admittedByTheTool(req); got != want {
			t.Errorf("a marked request on %s is admitted %v, want %v", pattern, got, want)
		}
	}
}

// A marker naming one route admits nothing else: not the same pattern under
// another method, and not a marker of the wrong type.
func TestTheMarkerAdmitsOnlyTheMethodItMeant(t *testing.T) {
	route := chi.NewRouteContext()
	route.RoutePatterns = []string{"/v1/imports/{id}"}
	for name, tc := range map[string]struct {
		marker any
		method string
	}{
		"another method":   {"GET /v1/imports/{id}", http.MethodDelete},
		"a boolean marker": {true, http.MethodGet},
		"an empty marker":  {"", http.MethodGet},
	} {
		ctx := context.WithValue(context.WithValue(context.Background(), admittedByTheToolKey{}, tc.marker), chi.RouteCtxKey, route)
		req, err := http.NewRequestWithContext(ctx, tc.method, "/x", nil)
		if err != nil {
			t.Fatal(err)
		}
		if admittedByTheTool(req) {
			t.Errorf("%s: admitted, want gated", name)
		}
	}
}
