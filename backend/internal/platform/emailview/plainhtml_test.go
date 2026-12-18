// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package emailview

import "testing"

func TestPlainHTMLIsBareParagraphsWithTheActionOnItsOwn(t *testing.T) {
	var content Content
	content.Paragraph("Hello <b>")
	content.Paragraph("Title\nTomorrow")
	content.Action("Open & see", "https://example.test/a?x=1&y=2")
	got := content.Message("Subject", "en", "preview").PlainHTML()
	want := "<p>Hello &lt;b&gt;</p>\n<p>Title<br>Tomorrow</p>\n<p><a href=\"https://example.test/a?x=1&amp;y=2\">Open &amp; see</a></p>"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestPlainHTMLNeverLinksANonWebDestination(t *testing.T) {
	var content Content
	content.Action("Go", "javascript:alert(1)")
	got := content.Message("S", "en", "").PlainHTML()
	if got != "<p>Go<br>javascript:alert(1)</p>" {
		t.Fatalf("got %s", got)
	}
}
