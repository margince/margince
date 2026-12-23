// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Pairs the review queue must not hold. A role label is no evidence of one
// contact. Neither is a name between two different mail domains.
// A score of 0 with only a name has nothing left to say.

import "slices"

// roleNameKeys are folded names of shared role mailboxes. Two contacts named
// "Operations" at two companies are two mailboxes, not one contact.
var roleNameKeys = []string{
	"accounts", "admin", "administration", "billing", "contact", "finance", "hello", "help", "hr",
	"info", "inquiries", "office", "operations", "orders", "procurement", "purchasing", "reception", "sales",
	"service", "support", "team",
}

// companyLinePhoneHolders is how many contacts at one mail domain make a
// number the company's line.
const companyLinePhoneHolders = 3

// isRoleName reports whether name is a role label.
func isRoleName(name string) bool {
	return slices.Contains(roleNameKeys, NormalizeContactName(name))
}

// mailDomainsDiffer reports whether both sides have addresses and no domain is
// shared. A side with no address says nothing, so it never differs.
func mailDomainsDiffer(left, right []string) bool {
	if len(left) == 0 || len(right) == 0 {
		return false
	}
	return !slices.ContainsFunc(left, func(d string) bool { return slices.Contains(right, d) })
}

// nameCollisionIsNoise reports whether a name-only collision proves nothing.
func nameCollisionIsNoise(name string, candidateDomains, heldDomains []string) bool {
	return isRoleName(name) || mailDomainsDiffer(candidateDomains, heldDomains)
}

// nameOnlyEvidence reports whether the evidence has a name line and no other
// field that matched. A one-sided line is a fact about one record only.
func nameOnlyEvidence(evidence []map[string]any) bool {
	named := false
	for _, line := range evidence {
		switch {
		case line[evidenceFieldKey] == fieldFullName:
			named = true
		case line[evidenceSignalKey] != evidenceSignalOneSided:
			return false
		}
	}
	return named
}
