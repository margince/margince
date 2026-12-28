// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// A decision endpoint is tested at the route its HOST answers, never with a
// billed decision. The hosts are named by URL, so a scripted transport stands
// in for each and records what was asked.

type scriptedHost struct {
	t      *testing.T
	answer func(r *http.Request) (int, string)
	asked  []string
}

func (h *scriptedHost) RoundTrip(r *http.Request) (*http.Response, error) {
	asked := r.Method + " " + r.URL.String() + " auth=" + r.Header.Get("Authorization")
	if key := r.Header.Get("x-goog-api-key"); key != "" {
		asked += " goog=" + key
	}
	h.asked = append(h.asked, asked)
	status, body := h.answer(r)
	return &http.Response{
		StatusCode: status, Body: io.NopCloser(strings.NewReader(body)),
		Header: http.Header{}, Request: r,
	}, nil
}

func (h *scriptedHost) probes() keyProbes {
	return keyProbes{decider: func(lane DecisionsConfig, keys config.Lookup) (*decisionClient, error) {
		return selectDeciderOn(lane, keys, &http.Client{Transport: h})
	}}
}

func decisionBound(provider, endpoint string) RoutingConfig {
	return RoutingConfig{
		Profile:   ProfileCloudFrontier,
		Decisions: &DecisionsConfig{Provider: provider, Model: "m", BaseURL: endpoint},
	}
}

// TypeSafe's own API lists its models behind the key, beside the decision
// route — one call is both the list and the proof.
func TestJevIsTestedByListingTypeSafesModels(t *testing.T) {
	host := &scriptedHost{t: t, answer: func(*http.Request) (int, string) {
		return http.StatusOK, `{"models":[{"name":"jev-latest"},{"name":"jev-preview"}]}`
	}}
	got := probeProviderKey(context.Background(), RoutingConfig{Profile: ProfileCloudFrontier}, providerJev,
		cloudKeyFor(providerJev, "tk"), host.probes())

	if !got.OK || !got.Counted || got.ModelCount != 2 {
		t.Fatalf("a listed TypeSafe key should pass with its count: %+v", got)
	}
	want := "GET https://api.typesafe.ai/v1/models auth=Bearer tk"
	if len(host.asked) != 1 || host.asked[0] != want {
		t.Fatalf("asked %v, want [%s]", host.asked, want)
	}
}

// A proxy mounting TypeSafe's API under a prefix keeps it: the list is the
// endpoint's sibling, not the host root.
func TestJevAtAProxyIsListedBesideItsEndpoint(t *testing.T) {
	host := &scriptedHost{t: t, answer: func(*http.Request) (int, string) { return http.StatusUnauthorized, "" }}
	got := probeProviderKey(context.Background(), decisionBound(providerJev, "https://proxy.example/typesafe/v1/systemone"),
		providerJev, cloudKeyFor(providerJev, "tk"), host.probes())

	if got.OK || got.Reason != KeyTestAuthFailed {
		t.Fatalf("a refused TypeSafe key is auth_failed: %+v", got)
	}
	if !strings.HasPrefix(host.asked[0], "GET https://proxy.example/typesafe/v1/models ") {
		t.Fatalf("asked %v", host.asked)
	}
}

// OpenRouter's catalogue is public, so listing would pass any key; its key
// endpoint is the authenticated read, and it passes with no count.
func TestAnOpenRouterDecisionKeyIsTestedAtItsKeyEndpoint(t *testing.T) {
	for status, want := range map[int]KeyTestReason{
		http.StatusOK: "", http.StatusUnauthorized: KeyTestAuthFailed, http.StatusTooManyRequests: KeyTestRateLimited,
	} {
		host := &scriptedHost{t: t, answer: func(*http.Request) (int, string) { return status, `{"data":{}}` }}
		got := probeProviderKey(context.Background(),
			decisionBound(providerJevCompatible, "https://openrouter.ai/api/alpha/decisions"),
			providerJevCompatible, cloudKeyFor(providerJevCompatible, "or"), host.probes())

		if got.Reason != want || got.OK != (want == "") || got.Counted || got.Unconfirmed {
			t.Errorf("http %d: got %+v, want reason %q, no count, and a confirmed key", status, got, want)
		}
		if host.asked[0] != "GET https://openrouter.ai/api/v1/key auth=Bearer or" {
			t.Errorf("http %d: asked %v", status, host.asked)
		}
	}
}

// A decision key is tested at its provider's endpoint even before the
// decisions lane binds it.
func TestDecisionKeyTest_UsesTheProviderEndpointWithNoBinding(t *testing.T) {
	host := &scriptedHost{t: t, answer: func(*http.Request) (int, string) { return http.StatusOK, `{"data":{}}` }}
	cfg := RoutingConfig{
		Profile:   ProfileCloudFrontier,
		Providers: map[string]ProviderSettings{providerJevCompatible: {BaseURL: "https://openrouter.ai/api/alpha/decisions"}},
	}
	got := probeProviderKey(context.Background(), cfg, providerJevCompatible,
		cloudKeyFor(providerJevCompatible, "or"), host.probes())
	if !got.OK || len(host.asked) != 1 || host.asked[0] != "GET https://openrouter.ai/api/v1/key auth=Bearer or" {
		t.Fatalf("got %+v after asking %v, want a pass at the provider's key endpoint", got, host.asked)
	}
}

// Any other Jev-wire server promises the decision route and nothing else. An
// empty body is refused as malformed only once the caller is let in, so a 400
// is a pass — and with no model named, nothing is billed.
func TestAnyOtherDecisionServerIsProbedWithAnEmptyDecision(t *testing.T) {
	for status, want := range map[int]KeyTestReason{
		http.StatusBadRequest:          "",
		http.StatusUnprocessableEntity: "",
		http.StatusOK:                  KeyTestUnreachable,
		http.StatusFound:               KeyTestUnreachable,
		http.StatusUnauthorized:        KeyTestAuthFailed,
		// An operator's endpoint: its 403 may be a bad key, so it reads as one.
		http.StatusForbidden:  KeyTestAuthFailed,
		http.StatusBadGateway: KeyTestUnreachable,
	} {
		host := &scriptedHost{t: t, answer: func(r *http.Request) (int, string) {
			body, err := io.ReadAll(r.Body)
			if err != nil || string(body) != "{}" {
				t.Errorf("the probe sent %q, want an empty object", body)
			}
			return status, ""
		}}
		got := probeProviderKey(context.Background(),
			decisionBound(providerJevCompatible, "http://decider.internal:8767/v1/systemone"),
			providerJevCompatible, noCloudKeys(), host.probes())

		if got.Reason != want || got.OK != (want == "") || got.Counted || got.OK != got.Unconfirmed {
			t.Errorf("http %d: got %+v, want reason %q, and a pass marked unconfirmed", status, got, want)
		}
		if host.asked[0] != "POST http://decider.internal:8767/v1/systemone auth=" {
			t.Errorf("http %d: asked %v — a keyless server is sent no header", status, host.asked)
		}
	}
}

// The picker's list: TypeSafe's names, OpenRouter's catalogue narrowed to
// TypeSafe's models, and nothing for a server that publishes no list.
func TestDecisionModelsComeFromWhereEachHostPublishesThem(t *testing.T) {
	catalogue := `{"data":[{"id":"typesafe/jev-1.13","name":"Jev 1.13"},{"id":"~typesafe/jev-latest"},{"id":"openai/gpt-5"}]}`
	host := &scriptedHost{t: t, answer: func(*http.Request) (int, string) { return http.StatusOK, catalogue }}
	client, err := selectDeciderOn(DecisionsConfig{Provider: providerJevCompatible, BaseURL: "https://openrouter.ai/api/alpha/decisions"},
		noCloudKeys(), &http.Client{Transport: host})
	if err != nil {
		t.Fatal(err)
	}
	models, listed, err := client.decisionModels(context.Background(), providerJevCompatible)
	if err != nil || !listed || len(models) != 2 || models[0].ID != "typesafe/jev-1.13" || models[0].Lane != "decisions" {
		t.Fatalf("got %+v listed=%v err=%v", models, listed, err)
	}
	if !strings.HasPrefix(host.asked[0], "GET https://openrouter.ai/api/v1/models?output_modalities=all ") {
		t.Fatalf("asked %v — without every modality the catalogue leaves Jev out", host.asked)
	}

	self, err := selectDeciderOn(DecisionsConfig{Provider: providerJevCompatible, BaseURL: "http://decider.internal/v1/systemone"},
		noCloudKeys(), &http.Client{Transport: refuseDial{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, listed, err := self.decisionModels(context.Background(), providerJevCompatible); listed || err != nil {
		t.Fatalf("a self-hosted server publishes no list: listed=%v err=%v", listed, err)
	}
}

// Google answers a bad key with 400, so a decision POST cannot tell a refused
// key from a refused body. Its model list can, and costs nothing.
func TestGooglesDecisionKeyIsTestedOnItsModelList(t *testing.T) {
	host := &scriptedHost{t: t, answer: func(*http.Request) (int, string) { return http.StatusOK, `{"models":[]}` }}
	got := probeProviderKey(context.Background(), RoutingConfig{Profile: ProfileCloudFrontier}, providerGeminiDecision,
		cloudKeyFor(providerGeminiDecision, "gk"), host.probes())
	if !got.OK || got.Unconfirmed || got.Counted {
		t.Fatalf("a listed Google key is a confirmed pass with no count: %+v", got)
	}
	want := "GET https://generativelanguage.googleapis.com/v1beta/models?pageSize=1 auth= goog=gk"
	if len(host.asked) != 1 || host.asked[0] != want {
		t.Fatalf("asked %v, want [%s]", host.asked, want)
	}

	refused := &scriptedHost{t: t, answer: func(*http.Request) (int, string) {
		return http.StatusBadRequest, `{"error":{"code":400,"details":[{"reason":"API_KEY_INVALID"}]}}`
	}}
	got = probeProviderKey(context.Background(), RoutingConfig{Profile: ProfileCloudFrontier}, providerGeminiDecision,
		cloudKeyFor(providerGeminiDecision, "bad"), refused.probes())
	if got.OK || got.Reason != KeyTestAuthFailed {
		t.Fatalf("Google's API_KEY_INVALID is auth_failed: %+v", got)
	}
}

func TestEveryPricedGoogleDecisionModelIsOfferedWithoutACall(t *testing.T) {
	client, err := selectDeciderOn(DecisionsConfig{Provider: providerGeminiDecision},
		cloudKeyFor(providerGeminiDecision, "gk"), &http.Client{Transport: refuseDial{}})
	if err != nil {
		t.Fatal(err)
	}
	models, listed, err := client.decisionModels(context.Background(), providerGeminiDecision)
	want := []model.Info{{ID: geminiDecisionModel, Lane: model.LaneDecisions}, {ID: geminiDecisionTwo, Lane: model.LaneDecisions}}
	if err != nil || !listed || !slices.Equal(models, want) {
		t.Fatalf("got %+v listed=%v err=%v, want %+v", models, listed, err, want)
	}
}

// The list sits beside the decision route, whatever shape the stored endpoint
// takes: no path, a trailing slash, or a prefix a proxy mounts it under.
func TestTheModelListIsFoundBesideAnyEndpointShape(t *testing.T) {
	for endpoint, want := range map[string]string{
		"https://api.typesafe.ai/v1/systemone":         "https://api.typesafe.ai/v1/models",
		"https://api.typesafe.ai/v1/systemone/":        "https://api.typesafe.ai/v1/models",
		"https://proxy.example":                        "https://proxy.example/models",
		"https://proxy.example/":                       "https://proxy.example/models",
		"https://proxy.example/typesafe/v1/systemone":  "https://proxy.example/typesafe/v1/models",
		"https://proxy.example/v1/systemone?region=eu": "https://proxy.example/v1/models",
	} {
		got, err := siblingURL(endpoint, "models")
		if err != nil || got != want {
			t.Errorf("siblingURL(%q) = %q, %v; want %q", endpoint, got, err, want)
		}
	}
	if got, err := originURL("https://openrouter.ai/api/alpha/decisions", "/api/v1/key"); err != nil ||
		got != "https://openrouter.ai/api/v1/key" {
		t.Errorf("originURL = %q, %v", got, err)
	}
}

// A `jev` lane pointed at OpenRouter still speaks TypeSafe's API: its key is
// sent to the model list beside its endpoint, never to the broker's key route.
func TestJevOnAnOpenRouterHostIsNotAskedTheBrokersKeyRoute(t *testing.T) {
	host := &scriptedHost{t: t, answer: func(*http.Request) (int, string) { return http.StatusOK, `{"models":[]}` }}
	probeProviderKey(context.Background(), decisionBound(providerJev, "https://openrouter.ai/api/v1/systemone"),
		providerJev, cloudKeyFor(providerJev, "tk"), host.probes())
	if !strings.HasPrefix(host.asked[0], "GET https://openrouter.ai/api/v1/models ") {
		t.Fatalf("asked %v", host.asked)
	}
}

func TestADecisionEndpointThatIsNotAURLIsRefused(t *testing.T) {
	if _, err := siblingURL("not a url", "models"); err == nil {
		t.Fatal("a sibling of a non-URL was built")
	}
	if _, err := originURL("/relative/only", "/api/v1/key"); err == nil {
		t.Fatal("an origin of a relative path was built")
	}
}

// A 200 that is not TypeSafe's list — a proxy answering `{}` — proves no key
// and is not a pass; an empty list that IS the list still is.
func TestAJevAnswerWithNoModelListIsNotAPass(t *testing.T) {
	for body, wantOK := range map[string]bool{`{}`: false, `{"models":[]}`: true} {
		host := &scriptedHost{t: t, answer: func(*http.Request) (int, string) { return http.StatusOK, body }}
		got := probeProviderKey(context.Background(), RoutingConfig{Profile: ProfileCloudFrontier}, providerJev,
			cloudKeyFor(providerJev, "tk"), host.probes())
		if got.OK != wantOK {
			t.Errorf("body %s: got %+v, want ok=%v", body, got, wantOK)
		}
	}
}
