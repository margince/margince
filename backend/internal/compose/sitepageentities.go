// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The legal-entity lane of a page call: the census a legal notice states,
// and the no-guess gate over the identity details printed with each entry.
// Split from the fact lane (sitepagefacts.go) for size, along the seam
// that was already there — a legal page answers this lane, no other page
// kind does, and its rules are about attribution rather than evidence.

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
)

func gatePageEntities(parsed pageFactsReply, page crawlPage, idx snippetIndex, drop func(lane, field, value, reason string)) []corpusLegalEntity {
	// The census is checked against the WHOLE page, not the cited
	// passage: the abstention's completeness must not hinge on where the
	// site's own layout breaks a second entity's name across passages —
	// an undercounted census silently applies the wrong company's legal
	// identity, the exact failure the census exists to prevent.
	pageNorm := normalizeEvidence(page.Text)
	var out []corpusLegalEntity
	for _, e := range parsed.Entities {
		name := strings.TrimSpace(e.N)
		switch {
		case name == "":
			drop(laneLegal, e.N, "", dropEmptyValue)
		case page.Kind != companiesapi.SiteReadPageKindImpressum || !legalAuthorityPage(page.URL):
			drop(laneLegal, name, "", dropLegalNotFromLegalPage)
		case groundedDetail(pageNorm, name) == "":
			// The same whole-token rule the details get, so a name cannot
			// pass on a partial token either. Only the SCOPE differs: the
			// census reads the whole page, because a layout can break an
			// entity's name across passages and an undercounted census
			// applies the wrong company's legal identity — the failure the
			// abstention exists to prevent. A hallucinated entity must not
			// force a false abstention either, which is what this rejects.
			drop(laneLegal, name, "", dropValueNotInSnippet)
		default:
			entity := corpusLegalEntity{Name: name, SourceURL: page.URL}
			// The block this entity was cited from. The census NAME check
			// deliberately spans the whole page (a layout can split a name
			// across passages), but a DETAIL must come from the entity's own
			// block or it belongs to a sibling company.
			blockNorm := ""
			block, refusal := legalEvidenceBlock(idx, e.E, name)
			if refusal == "" {
				entity.EvidenceSnippet = block
				blockNorm = normalizeEvidence(block)
			}
			// The block's details carry the same no-guess rule as the name:
			// printed on this page, or absent. A dropped detail costs one
			// field a human can type; an invented registration number is a
			// legal identity that was never theirs.
			entity.RegisteredAddress = groundedDetail(blockNorm, e.A)
			entity.RegisterNumber = groundedDetail(blockNorm, e.R)
			entity.VatNumber = groundedDetail(blockNorm, e.V)
			// A detail the model stated but the page does not print is the
			// no-guess gate working; report it rather than dropping it in
			// silence, so a systematically-lost field is visible. Each number
			// is reported under the field it would have filled, so a lane
			// losing register entries is not read as losing VAT IDs.
			for field, claimed := range map[string]string{
				fieldRegisteredAddress: e.A,
				fieldRegisterNumber:    e.R,
				fieldRegisterVat:       e.V,
			} {
				if strings.TrimSpace(claimed) != "" && groundedDetail(blockNorm, claimed) == "" {
					// The block's own refusal when it had one: a detail
					// printed on the page under a sibling's name is a
					// different defect from one the page never prints, and
					// telling them apart is what makes either actionable.
					reason := refusal
					if reason == "" {
						reason = dropValueNotInSnippet
					}
					drop(laneLegal, field, claimed, reason)
				}
			}
			out = append(out, entity)
		}
	}
	return out
}

// legalEvidenceBlock forgives a passage boundary inside one entity's legal
// block. Addresses and registry lines commonly follow the company name in
// the next 300-rune passage. Adjacent text joins only while it does not look
// like a different registered company, preserving the sibling-entity gate.
//
// It answers the drop reason rather than a bare bool, because the two ways a
// block can be unusable are not the same finding and a reader acts on each
// differently.
func legalEvidenceBlock(idx snippetIndex, id, currentName string) (string, string) {
	ref, ok := idx.resolve(id)
	if !ok {
		return "", dropSnippetIDUnknown
	}
	// THE CITED PASSAGE MUST NAME THE ENTITY IT IS TESTIFYING FOR.
	//
	// Without this, a reply may name entity A while citing entity B's block,
	// and B's grounded address and register number attach to A. Both halves
	// are printed on the page, so nothing downstream can tell — which is the
	// shape a group imprint listing several subsidiaries produces, and it
	// lands without human confirmation on the auto-enrichment path.
	//
	// It is the CITED passage rather than the joined block: a reply citing a
	// sibling's block would otherwise pass on a neighbour that happens to
	// print this entity's name, which is the ordinary layout of exactly the
	// page this guards.
	//
	// A name the layout broke across this boundary therefore loses its
	// details. That is the safe direction — the entity still stands in the
	// census, and a human types an address — where the other one prints a
	// register number that was never this company's.
	if groundedDetail(ref.norm, currentName) == "" {
		return "", dropLegalBlockNotThisEntity
	}
	var n int
	if _, err := fmt.Sscanf(id, "s%d", &n); err != nil {
		return ref.passage, ""
	}
	parts := []string{ref.passage}
	for _, adjacent := range []int{n - 1, n + 1} {
		if adjacent < 0 || adjacent >= len(idx.refs) || idx.refs[adjacent].pageURL != ref.pageURL {
			continue
		}
		if looksLikeDifferentLegalEntity(idx.refs[adjacent].norm, currentName) {
			continue
		}
		if adjacent < n {
			parts = append([]string{idx.refs[adjacent].passage}, parts...)
		} else {
			parts = append(parts, idx.refs[adjacent].passage)
		}
	}
	return strings.Join(parts, " "), ""
}

func looksLikeDifferentLegalEntity(passageNorm, currentName string) bool {
	if strings.Contains(passageNorm, normalizeEvidence(currentName)) {
		return false
	}
	for _, form := range []string{
		" gmbh", " ag ", " se ", " inc ", " llc", " ltd", " limited", " bv ", " b v ",
		" pte ", " plc", " sarl", " s a r l", " sas ", " oy ", " ab ", " sp z o o",
	} {
		if strings.Contains(" "+passageNorm+" ", form) {
			return true
		}
	}
	return false
}

// groundedDetail keeps a claimed value only when the text it is judged
// against actually prints it. The CALLER chooses that scope, and the two
// scopes differ for a reason: an entity's name is judged against the whole
// page, because a layout can break it across passages and an undercounted
// census applies the wrong company's legal identity; a detail is judged
// against the entity's own cited block, because a notice lists several
// companies and a sibling's registered address must not attach to the one
// a human then selects.
//
// An address survives a round trip through a model with its punctuation
// rearranged — a block printing "Singapore (179433)" comes back
// "Singapore 179433" — and refusing that costs the human the field they
// came for. So the test is that every content token of the value was
// printed in that text, WHOLE: "1234" is not evidence from a notice that
// printed "HRB 123456", and a truncated register number is a legal
// identifier the company does not have. Substring containment would accept
// exactly that, which is why it is not used.
//
// Block scoping is only as strong as the page's own layout: passages pack
// short lines together, so a legal notice compact enough to fit one
// passage IS the cited block, and a sibling's address inside it cannot be
// told apart from this entity's. The human picking from the census remains
// the check that catches that.
func groundedDetail(blockNorm, value string) string {
	value = strings.TrimSpace(value)
	if value == "" || blockNorm == "" {
		return ""
	}
	claimed := contentTokens(normalizeEvidence(value))
	if len(claimed) == 0 {
		return ""
	}
	if !printedInOrder(contentTokens(blockNorm), claimed) {
		return ""
	}
	return value
}

// printedInOrder reports whether claimed appears in printed as a
// CONTIGUOUS run. A set test would accept a value assembled from tokens
// the block happens to contain separately — a notice printing "24114
// Kiel" and "HRB 123456" would vouch for the invented "HRB 24114" —
// which is how a fabricated legal identifier gets confirmed as fact.
// Contiguity still tolerates the punctuation the model rearranges,
// because punctuation is not a token.
func printedInOrder(printed, claimed []string) bool {
	if len(claimed) > len(printed) {
		return false
	}
	for start := 0; start+len(claimed) <= len(printed); start++ {
		if slices.Equal(printed[start:start+len(claimed)], claimed) {
			return true
		}
	}
	return false
}

// contentTokens splits normalized text into its letter/digit runs — the
// units a whole-token comparison compares.
func contentTokens(normalized string) []string {
	return strings.FieldsFunc(normalized, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}
