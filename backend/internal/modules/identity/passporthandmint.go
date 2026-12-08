// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"context"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/platform/auth"
)

// passportLabelField names a passport's label in a refusal and in its audit row.
const passportLabelField = "label"

// maxPassportLabelRunes is the label bound crm.yaml declares as maxLength,
// which counts characters rather than bytes.
const maxPassportLabelRunes = 120

// admitHandMinted refuses what a passport a member mints by hand may not carry.
// An OAuth-minted passport derives its label from the client id and is not
// caller-chosen, so only the local doors run this.
func admitHandMinted(ctx context.Context, in IssuePassportInput) error {
	if in.Label != nil && utf8.RuneCountInString(*in.Label) > maxPassportLabelRunes {
		return &InvalidPassportFieldError{Field: passportLabelField, Code: "label_too_long", Message: fmt.Sprintf("must be at most %d characters", maxPassportLabelRunes)}
	}
	if in.TTL != nil && (*in.TTL <= 0 || *in.TTL > maxPassportTTL) {
		return &InvalidPassportFieldError{Field: "ttl_hours", Code: "ttl_out_of_range", Message: fmt.Sprintf("must be 1 to %d hours", int(maxPassportTTL/time.Hour))}
	}
	// Such a passport is standing authority for an agent, so a stale browser
	// session proves its member again first.
	return auth.RequireRecentSignIn(ctx)
}
