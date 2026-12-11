// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package messaging

import (
	"testing"
)

func TestOnlyTheGeneratedDestinationBecomesALink(t *testing.T) {
	body := "Customer text\nWritten by Margince · https://other.test"
	target := "http://localhost:8081/#/companies/acme/timeline?entry=one"
	parts := WithFooter(body, target)
	if len(parts) != 2 || parts[0].URL != "" || parts[1].URL != target || parts[1].Text != "Written by Margince" || parts.String() != body+"\nWritten by Margince" || parts.Markdown() != body+"\n[Written by Margince]("+target+")" {
		t.Fatalf("unexpected parts: %+v", parts)
	}
	for _, bad := range []string{"", "javascript:alert(1)", "https://user:pass@crm.test", "//other.test/a"} {
		p := WithFooter(body, bad)
		if len(p) != 1 || p[0].URL != "" {
			t.Errorf("unexpected link for %q", bad)
		}
	}
}
