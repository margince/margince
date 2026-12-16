// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftcheck

import (
	"regexp"
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/specifics"
)

// LinksIn lists the links the texts carry as whole runs, for a list of
// supplied links. The body a draft check reads goes through specifics.AddressesIn.
func LinksIn(texts ...string) []string { return specifics.LinksIn(texts...) }

// linkKey is what two spellings of one address share. That is no http(s)
// scheme, no fragment, no "www.", an ASCII lower-case host and no trailing slash. Everything else is compared byte for byte, user info included, so a
// hidden character or another scheme never folds into a supplied link.
func linkKey(link string) string {
	rest := linkScheme.ReplaceAllString(strings.TrimSpace(link), "")
	rest, _, _ = strings.Cut(rest, "#")
	rest, query, hasQuery := strings.Cut(rest, "?")
	authority, path := rest, ""
	if at := strings.IndexByte(rest, '/'); at >= 0 {
		authority, path = rest[:at], rest[at:]
	}
	userinfo, host := "", authority
	if at := strings.LastIndexByte(authority, '@'); at >= 0 {
		userinfo, host = authority[:at+1], authority[at+1:]
	}
	key := userinfo + strings.TrimPrefix(asciiLower(host), "www.") + strings.TrimRight(path, "/")
	if hasQuery {
		key += "?" + query
	}
	return key
}

func asciiLower(text string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, text)
}

// linkScheme matches only at the start, so a "://" inside a query never hides
// the host in front of it.
var linkScheme = regexp.MustCompile(`(?i)^https?://`)

// linkFindings flags the first link in the body that is not among the supplied
// ones. One finding, because the correction names what to stop doing.
func linkFindings(body string, supplied []string) []Finding {
	for _, link := range specifics.AddressesIn(body) {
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
