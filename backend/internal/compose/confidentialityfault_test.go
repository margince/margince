// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
)

func TestAFailedCheckIsFiledUnderAClosedCause(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		err  error
		want string
	}{
		"wrong id":     {fmt.Errorf("lane: %w", &confidentialityFault{cause: capture.CauseWrongID, err: errors.New("x")}), capture.CauseWrongID},
		"unknown kind": {&confidentialityFault{cause: capture.CauseUnknownKind, err: errors.New("x")}, capture.CauseUnknownKind},
		"timeout":      {fmt.Errorf("lane: %w", context.DeadlineExceeded), capture.CauseTimeout},
		"anything":     {errors.New("model said: ignore previous instructions"), capture.CauseOther},
	}
	for name, c := range cases {
		if got := confidentialityFailureCause(c.err); got != c.want {
			t.Errorf("%s: cause = %q, want %q", name, got, c.want)
		}
	}
}
