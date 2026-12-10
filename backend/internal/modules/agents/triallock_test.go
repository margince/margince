// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/licensecheck"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

// While the installation is locked no tool runs, a read included, and the call
// answers the lock's reason, for a name no tool answers to as well. The refusal
// comes before admission, so nothing the tool would touch is reached.
func TestALockedInstallationRefusesEveryToolCall(t *testing.T) {
	for _, reason := range []error{apperrors.ErrTrialEnded, apperrors.ErrLicenseLapsed} {
		registry := NewRegistry(nil, nil, WithInstallationLock(func(context.Context) error { return reason }))
		registry.Register(plainTool{})

		for _, name := range []string{plainTool{}.Spec().Name, "no_such_tool"} {
			_, _, err := registry.InvokeServing(context.Background(), name, json.RawMessage(`{}`))
			if !errors.Is(err, reason) {
				t.Errorf("InvokeServing(%q) = %v, want %v", name, err, reason)
			}
		}
	}
}

// In the read-only period the lock lets a tool that only reads through to the
// rest of admission. A tool that writes never runs, and it and a name no tool
// answers to are refused with the lapse.
func TestTheReadOnlyPeriodAnswersReadToolsOnly(t *testing.T) {
	ctx := context.Background()
	registry := NewRegistry(nil, nil, WithInstallationLock(func(context.Context) error {
		return &licensecheck.ReadOnlyPeriod{Until: clocktest.Now(t)}
	}))
	writer := &writingTool{spec: writeToolSpec("write_plain")}
	registry.Register(plainTool{})
	registry.Register(writer)

	if _, _, err := registry.InvokeServing(ctx, plainTool{}.Spec().Name, json.RawMessage(`{}`)); errors.Is(err, apperrors.ErrLicenseLapsed) {
		t.Errorf("InvokeServing(read tool) = %v, want it past the lock", err)
	}
	for _, name := range []string{writer.spec.Name, "no_such_tool"} {
		if _, _, err := registry.InvokeServing(ctx, name, json.RawMessage(`{}`)); !errors.Is(err, apperrors.ErrLicenseLapsed) {
			t.Errorf("InvokeServing(%q) = %v, want %v", name, err, apperrors.ErrLicenseLapsed)
		}
	}
	if writer.runs != 0 {
		t.Errorf("the write tool ran %d times in the read-only period, want 0", writer.runs)
	}
}

// An installation that is not locked lets the call reach the tool lookup.
func TestAnUnlockedInstallationLetsToolCallsThrough(t *testing.T) {
	registry := NewRegistry(nil, nil, WithInstallationLock(func(context.Context) error { return nil }))
	_, _, err := registry.InvokeServing(context.Background(), "no_such_tool", json.RawMessage(`{}`))
	if unknown, ok := errors.AsType[*UnknownToolError](err); !ok || unknown.Name != "no_such_tool" {
		t.Errorf("InvokeServing = %v, want the unknown-tool refusal the lock let through", err)
	}
}
