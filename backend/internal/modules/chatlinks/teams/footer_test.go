// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package teams

import (
	"testing"

	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
)

func TestTeamsFooterIsAnAnchorWithLiteralSurroundingText(t *testing.T) {
	text, format := botText(messaging.WithFooter("<at>everyone</at>", "http://localhost:8081/#/deals/test?entry=abc&view=history"))
	want := `&lt;at&gt;everyone&lt;/at&gt;<br/><a href="http://localhost:8081/#/deals/test?entry=abc&amp;view=history">Written by Margince</a>`
	if format != "xml" || text != want {
		t.Errorf("%s: %s", format, text)
	}
}
