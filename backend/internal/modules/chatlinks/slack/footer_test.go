// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package slack

import (
	"testing"

	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
)

func TestSlackFooterUsesANativeLinkAndKeepsMentionsLiteral(t *testing.T) {
	url := "http://localhost:8081/#/deals/test?entry=abc"
	blocks := footerBlocks(messaging.WithFooter("&lt;!channel&gt;", url))
	elements := blocks[0].Elements[0].Elements
	if len(elements) != 2 || elements[0].Type != "text" || elements[0].Text != "<!channel>\n" || elements[1].Type != "link" || elements[1].Text != "Written by Margince" || elements[1].URL != url {
		t.Fatalf("unexpected Slack elements: %+v", elements)
	}
}
