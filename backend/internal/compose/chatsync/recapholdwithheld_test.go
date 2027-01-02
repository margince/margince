// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

import (
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

// A held filing is answered to a caller the note's links were not read for, so
// the answer carries no link and no content.
func TestAWithheldFilingCarriesNoLinksAndNoContent(t *testing.T) {
	t.Parallel()
	text := "the recap"
	links := []commonapi.ActivityLink{{}}
	raw := map[string]interface{}{"channel": "private"}
	note := commonapi.Activity{Subject: &text, Body: &text, SourceId: &text, Links: &links, AudienceReason: &text, Raw: &raw}
	got := withheldNote(note, 3)
	if got.Links != nil || got.Subject != nil || got.Body != nil || got.SourceId != nil || got.AudienceReason != nil || got.Raw != nil {
		t.Fatalf("withheld note still carries content or links: %+v", got)
	}
	if got.ContentState == nil || *got.ContentState != commonapi.ActivityContentStateWithheld {
		t.Fatalf("content state = %v, want withheld", got.ContentState)
	}
}
