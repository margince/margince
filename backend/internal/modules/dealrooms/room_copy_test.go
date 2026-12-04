// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealrooms

import (
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestACopiedTitleReplacesTheDealNameOnlyAsWholeWords(t *testing.T) {
	for _, tc := range []struct{ title, from, to, want string }{
		{"IT rollout", "IT", "Globex", "Globex rollout"},
		{"Q1 AUDIT", "IT", "Globex", "Q1 AUDIT"},
		{"IT and IT", "IT", "IT Services", "IT Services and IT Services"},
		{"Acme: proposal", "Acme", "Initech", "Initech: proposal"},
		{"Agreement", "Acme", "Initech", "Agreement"},
		{"IT\u0301 rollout", "IT", "Globex", "IT\u0301 rollout"},
	} {
		if got := replaceName(tc.title, tc.from, tc.to); got != tc.want {
			t.Errorf("replaceName(%q, %q, %q) = %q, want %q", tc.title, tc.from, tc.to, got, tc.want)
		}
	}
}

func TestACopyTakesABlankTitleAsNoneAndANullWelcomeAsCleared(t *testing.T) {
	source := openapi_types.UUID(ids.NewV7())
	blank := "   "
	in, err := createInput(crmcontracts.CreateDealRoomRequest{
		DealId: openapi_types.UUID(ids.NewV7()), Source: "user", Title: &blank, SourceRoomId: &source,
	}, []string{"welcome_message"})
	if err != nil {
		t.Fatalf("createInput: %v", err)
	}
	if in.Title != "" || !in.WelcomeCleared {
		t.Errorf("title %q, welcome cleared %v; want no title, so the copy takes the source's, and a cleared welcome", in.Title, in.WelcomeCleared)
	}
	if _, err := createInput(crmcontracts.CreateDealRoomRequest{
		DealId: openapi_types.UUID(ids.NewV7()), Source: "user", Title: &blank,
	}, nil); err == nil {
		t.Error("a blank title with no source room was accepted")
	}
}
