// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

// Written copy for identity resolution. See toolcopy.go for what each field
// answers.

var resolveEntitiesCopy = toolCopy{
	Purpose: "Find out whether the contacts and companies named in something you are holding already " +
		"exist here, matched on addresses, phone numbers and company domains rather than on text.",
	Limits: "It reads only. Nothing is created, changed or merged. It asks about contacts and " +
		"companies; a contact also matches the live lead that holds one of its addresses, as a " +
		"create would be refused over it. A near match comes back `ambiguous` however close it is.",
	Instead: "Use search_records to find a record you know exists, and resolve_duplicates once a contact " +
		"has decided that two records are one.",
	Retain: "Call this BEFORE creating a contact or company, whoever named it. Act on " +
		"`matched`; on `ambiguous` ask which is meant; on `unresolved` say what you will create: " +
		"a miss is not proof nothing exists. A match on a lead means the person is a lead: " +
		"promote_lead makes them the contact, and a create is refused.",
}
