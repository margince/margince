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
	"github.com/margince/margince/backend/internal/platform/namematch"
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
// a role label, or a mailbox name held on two different mail domains. It reads
// both contacts alike, so the order they were created in cannot change it.
func nameCollisionIsNoise(nameA string, emailsA []string, nameB string, emailsB []string) bool {
	return isRoleName(nameA) || isRoleName(nameB) ||
		mailDomainsDiffer(mailDomainsOf(emailsA), mailDomainsOf(emailsB)) &&
			(namesItsOwnMailbox(nameA, emailsA) || namesItsOwnMailbox(nameB, emailsB))
}

// namesCollideAsPair is the name-collision lane's pair test: the names collide
// and the collision is not noise. Detection and the re-check both ask it.
func namesCollideAsPair(nameA string, emailsA []string, nameB string, emailsB []string) bool {
	return contactNamesCollide(nameA, nameB) && !nameCollisionIsNoise(nameA, emailsA, nameB, emailsB)
}

// lineNameEvidence is the evidence for two contacts on one company line.
// It answers false when the names do not collide or the name is a role label.
func lineNameEvidence(created, incumbent string) ([]map[string]any, bool) {
	if !contactNamesCollide(created, incumbent) || isRoleName(created) || isRoleName(incumbent) {
		return nil, false
	}
	return nameCollisionEvidence(created, incumbent, 0), true
}

// refusesNameOnlyPair reports whether a pair must not be filed: a contact pair
// with no score whose only evidence is a role label.
func refusesNameOnlyPair(entityType string, confidence float64, evidence []map[string]any) bool {
	return entityType == entityContact && confidence == 0 && roleNameOnlyEvidence(evidence)
}

// roleNameOnlyEvidence reports whether the evidence is a role label and no other
// field that matched. A one-sided line is a fact about one record only.
func roleNameOnlyEvidence(evidence []map[string]any) bool {
	named := false
	for _, line := range evidence {
		switch {
		case line[evidenceFieldKey] == fieldFullName:
			left, _ := line[evidenceLeftKey].(string)
			right, _ := line[evidenceRightKey].(string)
			if !isRoleName(left) && !isRoleName(right) {
				return false
			}
			named = true
		case line[evidenceSignalKey] != evidenceSignalOneSided:
			return false
		}
	}
	return named
}

func phoneNamesAgree(left, right string) bool {
	if isRoleName(left) || isRoleName(right) {
		return false
	}
	if contactNamesCollide(left, right) {
		return true
	}
	givenA, familyA := namematch.SplitName(left)
	givenB, familyB := namematch.SplitName(right)
	// SplitName puts a single word in the family slot, leaving the given name empty.
	if givenA == "" {
		return familyA != "" && (strings.EqualFold(familyA, givenB) || strings.EqualFold(familyA, familyB))
	}
	if givenB == "" {
		return familyB != "" && (strings.EqualFold(familyB, givenA) || strings.EqualFold(familyB, familyA))
	}
	return namematch.CorroborateSplit(givenA, familyA, givenB, familyB)
}
