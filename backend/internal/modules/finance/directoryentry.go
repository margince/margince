// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package finance

import (
	"github.com/margince/margince/backend/internal/platform/owndomain"
)

// directoryEntryOf is the mirrored form of one source customer.
//
// The hash covers the domain only when there is one. So an entry whose source
// states no website or mail address keeps the hash it was mirrored under. The
// pass that first reads the field then restates nothing.
func directoryEntryOf(customer SourceCustomer) externalCustomerImage {
	domain := customerDomain(customer)
	parts := []string{customer.ExternalID, customer.DisplayName}
	if domain != "" {
		parts = append(parts, domain)
	}
	return externalCustomerImage{DisplayName: customer.DisplayName, Domain: domain, SyncHash: hashOf(parts...)}
}

// customerDomain is the customer's web domain in the form company_domain
// stores one. The website's host comes first, then the mail address's domain;
// "" when neither names a host. A free-mail domain is kept here. The matcher
// drops it, because the free-mail list is a setting that may change later.
func customerDomain(customer SourceCustomer) string {
	if parsed, err := owndomain.ParseDomain(customer.Website); err == nil {
		return parsed.String()
	}
	if parsed, err := owndomain.ParseDomain(owndomain.OfAddress(customer.Email)); err == nil {
		return parsed.String()
	}
	return ""
}
