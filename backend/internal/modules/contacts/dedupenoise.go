// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Pairs the review queue must not hold. A role label is no evidence of one
// contact. Neither is a name between two different mail domains.
// A score of 0 with only a name has nothing left to say.

import (
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/platform/mailrole"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
)

// companyLinePhoneHolders is how many contacts at one mail domain make a
// number the company's line.
const companyLinePhoneHolders = 3

// isRoleName reports whether name is a role label.
func isRoleName(name string) bool { return mailrole.DisplayName(name) }

// mailDomainsDiffer reports whether both sides have addresses and no domain is
// shared. A side with no address says nothing, so it never differs.
func mailDomainsDiffer(left, right []string) bool {
	if len(left) == 0 || len(right) == 0 {
		return false
	}
	return !slices.ContainsFunc(left, func(d string) bool { return slices.Contains(right, d) })
}

// namesItsOwnMailbox reports whether the name is the local part of one of the
// addresses: "Operations" at operations@acme.test is a mailbox, not a contact.
func namesItsOwnMailbox(name string, emails []string) bool {
	key := NormalizeContactName(name)
	return key != "" && slices.ContainsFunc(emails, func(email string) bool {
		local, _, _ := strings.Cut(normalizeEmail(email), "@")
		return NormalizeContactName(correspondence.LocalPartBase(local)) == key
	})
}

// nameCollisionIsNoise reports whether a name-only collision proves nothing:
// a role label, or a mailbox name held on two different mail domains.
func nameCollisionIsNoise(name string, candidateEmails, heldDomains []string) bool {
	return isRoleName(name) ||
		mailDomainsDiffer(mailDomainsOf(candidateEmails), heldDomains) && namesItsOwnMailbox(name, candidateEmails)
}

// roleNameOnlyEvidence reports whether the evidence is a role label and no other
// field that matched. A one-sided line is a fact about one record only.
func roleNameOnlyEvidence(evidence []map[string]any) bool {
	named := false
	for _, line := range evidence {
		switch {
		case line[evidenceFieldKey] == fieldFullName:
			value, _ := line[evidenceLeftKey].(string)
			if !isRoleName(value) {
				return false
			}
			named = true
		case line[evidenceSignalKey] != evidenceSignalOneSided:
			return false
		}
	}
	return named
}
