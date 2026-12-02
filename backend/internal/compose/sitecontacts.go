// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The deep read's contact lane: a crawled team
// page spends its per-page category budget on CONTACTS — who the site
// itself publishes, and nothing more. The gate is stricter than the fact
// gate because this is the NEVER-8 boundary (thin, published-only): a
// contact survives only when name AND role are verbatim on the page, and a
// published_email / linkedin_url is kept only when the page prints it
// verbatim — otherwise the contact detail is stripped while the contact
// survives. Nothing is fabricated, nothing enriched from elsewhere.
// Contact pages keep their company category call and get NO contacts call:
// one call per page, and a contact page's deliberate content is the
// company's own contact identity, not a roster.

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// siteLeadProposalKind is the staged per-contact proposal's wire identity —
// one spelling for the staging worker and the accept executor
// (siteleadaccept.go). One 🟡 per contact: each is decided on its own.
const siteLeadProposalKind = "site_lead"

// siteLeadProposal is the thin staged payload — exactly what the site
// published, plus the provenance the accept effect and the inbox need.
type siteLeadProposal struct {
	CompanyID  ids.UUID `json:"company_id"`
	SiteReadID ids.UUID `json:"site_read_id"`
	// NaturalKey is siteLeadSourceID for this contact — the SAME key the accept
	// effect captures the lead under, carried in the payload because the
	// approval's logical identity has to be a field the payload contains
	// (approvals.canonicalIdentity). It is what makes a re-read supersede the
	// undecided proposal from the last read instead of stacking beside it, and
	// it is normalized, so a page that reflows the name to "  anna   MUSTER "
	// still resolves to one question.
	NaturalKey      string `json:"natural_key"`
	Name            string `json:"name"`
	Role            string `json:"role"`
	PublishedEmail  string `json:"published_email,omitempty"`
	LinkedinURL     string `json:"linkedin_url,omitempty"`
	EvidenceSnippet string `json:"evidence_snippet"`
	SourceURL       string `json:"source_url"`
}

// siteContact is one gate-surviving published contact from a team page.
// Confidence stays extraction-internal (it ranks the cross-page merge);
// the staged payload carries only what the site published.
type siteContact struct {
	Name            string
	Role            string
	PublishedEmail  string
	LinkedinURL     string
	EvidenceSnippet string
	SourceURL       string
	Confidence      float32
}

// verbatimOrEmpty keeps a claimed contact detail only when the page text
// itself prints it — the site published it, so relaying it stays inside
// the published-only boundary. Anything else is dropped, never repaired.
func verbatimOrEmpty(claimed, pageText string) string {
	claimed = strings.TrimSpace(claimed)
	if claimed == "" || !strings.Contains(pageText, claimed) {
		return ""
	}
	return claimed
}

// siteContactIdentity is who a published contact is, for the page lane's fold
// and the cross-page merge. The contacts key unaccents, so the printed address
// is part of it. Colleagues named "José Silva" and "Jose Silva" print two
// addresses, and a fold on the name alone would drop one of them.
func siteContactIdentity(name, publishedEmail string) string {
	return withPublishedEmail(contacts.NormalizeContactName(name), publishedEmail)
}

func withPublishedEmail(nameKey, publishedEmail string) string {
	if e := correspondence.Fold(publishedEmail); e != "" {
		nameKey += "|" + e
	}
	return nameKey
}

// siteLeadSourceID is the lead's idempotency key under source_system
// "siteread": the COMPANY plus the contact's name and address. A page-URL key
// would duplicate a contact found on /team and /about, or after a layout move.
// The name key is the stored one, since leads already carry ids hashed from it.
func siteLeadSourceID(companyID ids.UUID, name, publishedEmail string) string {
	identity := withPublishedEmail(contacts.StoredContactNameKey(name), publishedEmail)
	digest := sha256.Sum256([]byte(companyID.String() + "|" + identity))
	return hex.EncodeToString(digest[:])
}
