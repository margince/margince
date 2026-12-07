// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
)

func TestEveryCoachingPhraseIsWrittenInEveryShippedLanguage(t *testing.T) {
	langcopytest.Census(t, coachingWords)
}
