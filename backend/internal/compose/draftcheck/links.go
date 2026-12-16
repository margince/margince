// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftcheck

import (
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/specifics"
)

// LinksIn lists the links the texts carry, by the extractor the rewrite check
// reads, so both agree on what a link is.
func LinksIn(texts ...string) []string { return specifics.LinksIn(texts...) }

// linkKey is what two spellings of one address share: no scheme, no fragment,
// no "www.", a lower-case host and no trailing slash. The path keeps its case
// because a booking slug is case-sensitive.
func linkKey(link string) string {
	rest := strings.TrimSpace(link)
	if at := strings.Index(rest, "://"); at >= 0 {
		rest = rest[at+len("://"):]
	}
	rest, _, _ = strings.Cut(rest, "#")
	host, tail := rest, ""
	if at := strings.IndexAny(rest, "/?"); at >= 0 {
		host, tail = rest[:at], rest[at:]
	}
	host = strings.TrimPrefix(correspondence.Fold(host), "www.")
	return host + strings.TrimRight(tail, "/")
}

// linkFindings flags the first link in the body that is not among the supplied
// ones. One finding, because the correction names what to stop doing.
func linkFindings(body string, supplied []string) []Finding {
	for _, link := range LinksIn(body) {
		if suppliesLink(supplied, link) {
			continue
		}
		return []Finding{{
			Rule: RuleInventedLink, Phrase: link,
			Why: "nobody supplied that link. A draft may carry only the sender's own booking_link, " +
				"a link the sender wrote, or one an earlier message from our side carried. " +
				"To propose a meeting, use booking_link; with none, ask for a time and write no link",
		}}
	}
	return nil
}

func suppliesLink(supplied []string, link string) bool {
	key := linkKey(link)
	for _, known := range supplied {
		if linkKey(known) == key {
			return true
		}
	}
	return false
}

// InventsLink says whether the body carries a link that is not among the
// supplied ones. The serving sites refuse such a draft, since cutting the link
// out would leave a sentence that points at nothing.
func InventsLink(body string, supplied []string) bool {
	return len(linkFindings(body, supplied)) > 0
}
