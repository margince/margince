// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"errors"
	"fmt"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
)

func TestReminderFaultCountsNoFaultForARecordedRefusal(t *testing.T) {
	t.Parallel()
	refused := 0
	denied := fmt.Errorf("send a meeting reminder: %w", apperrors.ErrPermissionDenied)
	if err := reminderFault(denied, func() error { refused++; return nil }); err != nil {
		t.Fatalf("a refusal the pass recorded is settled, got fault %v", err)
	}
	if refused != 1 {
		t.Fatalf("the refusal is recorded once, got %d", refused)
	}
}

func TestReminderFaultKeepsARefusalItCouldNotRecord(t *testing.T) {
	t.Parallel()
	recordErr := errors.New("write the reminder status")
	err := reminderFault(apperrors.ErrPermissionDenied, func() error { return recordErr })
	if !errors.Is(err, recordErr) || !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("an unrecorded refusal stays a fault with both causes, got %v", err)
	}
}

func TestReminderFaultLeavesOtherSendFailuresAlone(t *testing.T) {
	t.Parallel()
	for name, sendErr := range map[string]error{
		"sent":    nil,
		"failure": errors.New("the provider answered with a server error"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := reminderFault(sendErr, func() error {
				t.Fatal("only a denied send is refused")
				return nil
			})
			if !errors.Is(err, sendErr) || (sendErr == nil) != (err == nil) {
				t.Fatalf("got %v, want %v", err, sendErr)
			}
		})
	}
}
