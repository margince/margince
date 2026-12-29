// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/pkg/extension"
)

func TestPreflightRefusesAChatHookWithoutADeclaredReason(t *testing.T) {
	keep := func(_ context.Context, _ extension.ChatView, w extension.ChatCounterparty) (extension.ChatCounterparty, error) {
		return w, nil
	}
	err := preflightFailureClasses(extension.Extension{Name: "u", ChatHooks: extension.ChatHooks{Counterparty: keep}})
	if err == nil {
		t.Fatal("a chat hook with no declared reason must be refused at boot")
	}
}
