// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactdraft

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
)

func TestMeetingWords(t *testing.T) {
	langcopytest.Census(t, meetingWords)
	langcopytest.GermanStyle(t, meetingWords)
}
