// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailrole

// roleTokens are the words that name a FUNCTION rather than a contact. A local
// part containing one of them, as a whole word, is a mailbox a company
// answers.
//
// German and English both appear because this product's installations
// correspond in both, and `buchhaltung@` is exactly as much a department as
// `accounting@`. A word goes in only when it names a function in EVERY use: a
// contact may be called Bill, so `bill` stays out while `billing` goes in.
//
// Machine local parts — `noreply@`, `mailerdaemon@`, `notification@` — are NOT
// here. capture/transactional.go's machineMarkers owns that vocabulary and
// recordWorthy asks it before this list, so repeating them would be the second
// spelling this package exists to prevent. The two lists answer different
// questions: that one asks whether a reply reaches anybody, this one asks
// whether a contact is named.
//
// Words that name a function AND are ordinary business vocabulary stay OUT,
// however role-like they look: `team`, `group`, `partner`, `business`, `media`,
// `general`, `personal`, `security`, `legal`, `finance`, `payments`, `orders`,
// `contact`, `help`, `news`, `press`, `admin`, `alerts`, `care`. Each is a
// real word other lists in this tree legitimately hold — an RBAC object, a
// refusal phrase, a company-name stopword — and matching them here would refuse
// contacts on a word a contact's address may honestly contain. The AI verdict
// owns the addresses this list cannot reach; a deterministic list that guessed
// would be worse than one that abstains.
//
// This list is the single spelling of the role vocabulary. A second copy
// anywhere in the tree is two answers to one question, which is how one door
// named a contact "Billing" while another refused to.
//
// Held by: TestOnlyOnePackageDeclaresRoleMailboxes (backend/gates/rolemailboxonelist_test.go)
var roleTokens = map[string]struct{}{
	// Reaching the company. `mail` and `post` are here because a mailbox
	// called after the medium names nobody — `mail@petereich.com` was the case
	// that first put a contact called "Mail" in this tree.
	"info": {}, "kontakt": {}, "hello": {}, "hallo": {}, "enquiries": {},
	"enquiry": {}, "inquiries": {}, "office": {}, "welcome": {}, "postmaster": {},
	"mail": {}, "post": {},

	// Answering a customer. `cs` is the borderline one and it is admitted
	// deliberately: it is two letters and could be somebody's initials, but the
	// two outcomes are not symmetric. A wrong role_mailbox creates NO contact
	// and the owner can still say `business`; a wrong contact puts a service
	// desk in the shared CRM under a made-up human name, which is the defect
	// this list exists to prevent and which nothing retracts today.
	"support": {}, "helpdesk": {}, "service": {}, "servicedesk": {}, "customercare": {},
	"hotline": {}, "kundenservice": {}, "cs": {}, "customerservice": {},
	"kundendienst": {}, "kundenbetreuung": {},

	// A desk somebody walks up to, or writes to for an appointment. A clinic
	// reception and a hotel booking address answer for the company exactly
	// as a support queue does.
	"reception": {}, "rezeption": {}, "frontdesk": {}, "concierge": {},
	"booking": {}, "reservation": {}, "reservierung": {},

	// Managing a building or a tenancy — the case that put a property
	// management desk in this tree as a contact called "City Garden CS6".
	"hausverwaltung": {}, "mieterservice": {}, "tenants": {},

	// Money
	"billing": {}, "invoice": {}, "invoices": {}, "invoicing": {},
	"accounting": {}, "buchhaltung": {}, "rechnung": {}, "rechnungen": {},
	"accountsreceivable": {}, "accountspayable": {}, "dunning": {}, "mahnung": {},

	// Selling and marketing
	"sales": {}, "vertrieb": {}, "marketing": {},

	// Publishing at contacts
	"newsletter": {}, "presse": {}, "events": {}, "veranstaltung": {},

	// Contacts and hiring. `jobs`, `careers`, `karriere` and `bewerbung` are
	// deliberately absent: platform/techprofile already reads those four words
	// as WEBSITE PATH labels, and one vocabulary answering two questions is how
	// a list starts disagreeing with itself. A hiring mailbox reaches this list
	// through `recruiting@`, which names no page.
	"recruiting": {}, "recruitment": {}, "hr": {},

	// Running the thing
	"webmaster": {}, "hostmaster": {}, "abuse": {}, "datenschutz": {},
	"compliance": {}, "dpo": {},

	// Operations
	"bestellung": {}, "reservations": {}, "bookings": {}, "versand": {},
	"operations": {}, "procurement": {}, "purchasing": {}, "accounts": {},
}

// wholeRoleTokens name a function only when they are the ENTIRE local part.
//
// `contact@` is a company's front door and names nobody — a live import put a
// record called "Contact" in the CRM off contact@bajricsanel.com. But "contact"
// is unlike every other word in roleTokens: it appears as an ordinary field in
// human addresses, and this tree is full of them (`real.contact@`,
// `known.contact@`, `old.contact@`). Adding it to roleTokens, where a match on
// any dot-separated field is enough, turned all of those into nobody.
//
// So the rule is narrower than membership: the whole local part, or nothing.
// The same asymmetry roleTokens' own `cs` comment describes applies in reverse
// here — a wrong role_mailbox creates no contact, but this word is common
// enough in real addresses that the wrong direction stops being rare.
//
// NOT in Tokens(), and the reason is measured rather than feared. That corpus
// feeds the one-list gate, which flags any composite literal naming three role
// words. With "contact" in it the gate fires on
// agents/commandsingle_test.go:185 — a table of command-validation cases whose
// three "role words" are a message body ("hello"), a RECORD TYPE
// (RecordType: "contact") and an ENTITY TYPE (EntityType: "invoice"). None is a
// mailbox. The gate's own comment anticipates this: role words are ordinary
// words, and three co-occur by coincidence once one of them is the product's
// most common record noun.
//
// The cost of the omission is bounded and stated: the gate cannot see a second
// copy of THIS set. It holds one word, which is not a copy worth the name, and
// the words in it are exactly the ones too ordinary for a census to judge.
var wholeRoleTokens = map[string]struct{}{
	"contact": {},
}

// roleQualifiers modify a department without naming a contact: a region, a size,
// a word like "team". They matter only for DisplayName, where "APAC Billing"
// and "Support Team" must read as departments rather than as contacts.
//
// They are deliberately NOT matched in a local part on their own: `apac@` says
// nothing about whether a contact answers it, and refusing it would lose a real
// mailbox on no evidence.
var roleQualifiers = map[string]struct{}{
	"apac": {}, "emea": {}, "amer": {}, "americas": {}, "asia": {},
	"europe": {}, "global": {}, "international": {}, "regional": {},
	"team": {}, "dept": {}, "department": {}, "abteilung": {}, "group": {},
	"desk": {}, "center": {}, "centre": {}, "hub": {}, "the": {}, "und": {},
	"and": {}, "de": {}, "uk": {}, "us": {}, "eu": {},
}

// helpdeskVendors host their customers' support queues. Mail from one names the
// vendor's routing address, never a contact: a ticket reply arrives from
// `support+<ticket-id>@<tenant>.zendesk.com` however the human behind it signed
// it.
//
// Matched on the registrable domain and its subdomains, so a lookalike
// registration cannot borrow the rule.
var helpdeskVendors = map[string]struct{}{
	"zendesk.com":       {},
	"freshdesk.com":     {},
	"freshservice.com":  {},
	"helpscout.net":     {},
	"helpscoutapp.com":  {},
	"intercom-mail.com": {},
	"intercom.io":       {},
	"zohodesk.com":      {},
	"jitbit.com":        {},
	"kayako.com":        {},
	"groovehq.com":      {},
	"frontapp.com":      {},
	"helpshift.com":     {},
	"gorgias.help":      {},
	"reamaze.com":       {},
}
