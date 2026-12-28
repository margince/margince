// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webforms

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestABuilderSecretMustBeLongEnoughNotToBeGuessed(t *testing.T) {
	for secret, ok := range map[string]bool{
		"short":                  false,
		strings.Repeat("s", 16):  true,
		strings.Repeat("s", 512): true,
		strings.Repeat("s", 513): false,
		"":                       true,
	} {
		if err := checkSenderSecret(&secret); (err == nil) != ok {
			t.Errorf("a %d-character secret: err = %v, want accepted %v", len(secret), err, ok)
		}
	}
	if err := checkSenderSecret(nil); err != nil {
		t.Errorf("no secret: %v", err)
	}
}

func TestAWebsiteListTakesOnlySecureOrigins(t *testing.T) {
	got, err := normalizeOrigins([]string{"https://WWW.Example.com/contact?x=1", "http://localhost:3000"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, " ") != "https://www.example.com http://localhost:3000" {
		t.Fatalf("normalizeOrigins = %v", got)
	}
	for _, refused := range []string{"http://example.com", "https://user@example.com", "null", "example.com"} {
		if _, err := normalizeOrigins([]string{refused}); err == nil {
			t.Errorf("%q was accepted as a website", refused)
		}
	}
}

func TestAFormNamesTwoToTwentyColleagues(t *testing.T) {
	named := func(n int) []ids.UUID {
		out := make([]ids.UUID, n)
		for i := range out {
			out[i] = ids.NewV7()
		}
		return out
	}
	for count, refused := range map[int]bool{0: false, 1: true, minClaimants: false, maxClaimants: false, maxClaimants + 1: true} {
		if err := checkDestination(nil, nil, named(count)); (err != nil) != refused {
			t.Errorf("%d colleagues: refused with %v, want a refusal: %v", count, err, refused)
		}
	}
	var told *httperr.DetailedError
	if err := refusal(errTooManyClaimants); !errors.As(err, &told) || told.Status != http.StatusUnprocessableEntity {
		t.Errorf("too many colleagues answer %v, want a 422", err)
	}
}
