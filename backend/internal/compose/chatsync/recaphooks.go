// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

import (
	"context"

	"github.com/margince/margince/backend/internal/compose/chatsummary"
)

// RecapSubject names the channel and record a recap is about, for the hooks.
type RecapSubject struct {
	Provider string
	Channel  string
	Record   string
}

// RecapHooks are the places an extension may adjust a recap. Compose builds
// them with the limits and the reason check. A nil function is no hook.
type RecapHooks struct {
	// Facts returns extra lines for the model to read about the record.
	Facts func(context.Context, RecapSubject) []string
	// Note returns the recap as the note is to be written, or reply unchanged.
	Note func(context.Context, RecapSubject, chatsummary.Reply) chatsummary.Reply
}
