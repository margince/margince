// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import "github.com/margince/margince/backend/internal/shared/ports/commsauthz"

// canonicalDraft keeps each address the way the send path compares it, so
// erasure and the subject export find a draft by the address they hold.
func canonicalDraft(content MailDraftContent) MailDraftContent {
	content.EditorState = boundedDraftEditorState(content.EditorState)
	content.To = canonicalAddresses(content.To)
	content.Cc = canonicalAddresses(content.Cc)
	content.Bcc = canonicalAddresses(content.Bcc)
	content.RecipientCountries = countriesOnTheDraft(content)
	content.EditorState.ContentFingerprint = new(draftContentFingerprint(content))
	return content
}

// countriesOnTheDraft keeps the statements about addresses the draft holds, so
// a removed recipient takes their country with them. countryOverridesFrom has
// already refused a second statement about one address.
func countriesOnTheDraft(content MailDraftContent) []commsauthz.CountryOverride {
	held := map[string]bool{}
	for _, line := range [][]string{content.To, content.Cc, content.Bcc} {
		for _, addr := range line {
			held[addr] = true
		}
	}
	var out []commsauthz.CountryOverride
	for _, stated := range content.RecipientCountries {
		stated.Address = normalizeAddress(stated.Address)
		if held[stated.Address] {
			out = append(out, stated)
		}
	}
	return out
}

func canonicalAddresses(line []string) []string {
	out := make([]string, 0, len(line))
	for _, addr := range line {
		if addr = normalizeAddress(addr); addr != "" {
			out = append(out, addr)
		}
	}
	return out
}
