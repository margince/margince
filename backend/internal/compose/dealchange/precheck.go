// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealchange

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/margince/margince/backend/internal/modules/approvals"
)

// Precheck refuses an edited answer: the question is accepted or declined as it stands.
func Precheck(_ context.Context, _, edited json.RawMessage) error {
	if len(edited) > 0 {
		return &approvals.InvalidEditError{Cause: errors.New("a deal change proposal is accepted or declined as it stands")}
	}
	return nil
}
