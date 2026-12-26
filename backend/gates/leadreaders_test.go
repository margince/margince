// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gates

// `lead` is an RBAC object, and until this gate nothing held the object half of
// that anywhere outside the module that owns it.
//
// A lead is somebody who has NOT agreed to be a customer: a form fill, a list
// purchase, a conference badge scan. The grant exists because a seat with no
// business in the top of the funnel should not be able to read one — names,
// addresses, employers and a score saying how promising the company thinks
// they are.
//
// Two gates cover the compose tier and both say in their own words that they do
// not cover this: rbacgate_test.go judges only exported methods on a module's
// *Store or *Service, and composerowscope_test.go covers ROW scope and refuses
// to count object admission as satisfaction. Between them the object half had
// no fitness function outside internal/modules/contacts.
//
// So every read of the lead table either asks the object gate, or says which
// kind of read it is that does not need to. The shape, the discriminator and
// the three verdicts are edgereaders_test.go's — this is the second census over
// objectGate, and the walk is shared rather than copied.

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// leadTable is the table this census is about. Both the pattern and the failure
// messages below read it, so neither can drift from the subject.
const leadTable = "lead"

// leadGate is the subject. No platform spelling gateSeeds it: unlike the edge,
// a lead has no bespoke admission helper — `auth.Require(ctx, "lead", …)` IS
// the object gate, and objectGate reads that off the call.
//
// No row-half allowance either, and that is a finding about the tree rather
// than an omission: contacts asks auth.Require at its lead entry points, so the
// transitive resolution reaches the object gate itself and never needs the row
// clause to stand in for it.
var leadGate = objectGate{
	object:              leadTable,
	literal:             gatekit.TableReadPattern(leadTable),
	objectGateSatisfies: true,
}

// predicateLeadReads: the lead table appears only inside a JOIN or EXISTS that
// selects or routes records the caller is separately gated on, and nothing
// about the lead reaches the response. The test that puts a read here rather
// than in the gated set: removing the lead condition could only WIDEN the
// result the caller already sees.
var predicateLeadReads = gatekit.Waive(map[string]string{
	"internal/modules/contacts/ensurelinkonly.go:memberReadSQL":               "existence only: whether some live member of a shared mailbox's reader team may read the lead, checked against that member's own lead grant, so shared mail is filed only where its readers can find it. No lead field leaves the predicate",
	"internal/modules/activities/legacysystemtext.go:RestoreTaskSystemTextTx": "System-only descriptor repair asks whether the linked lead has no name or address. Only that boolean selects a catalog phrase; no lead column is returned.",

	"internal/modules/contacts/mailedlead.go:HoldMailedLeadTx":               "the morning send takes a share lock on a lead its words already name, so a handover waits for the reservation. The statement selects the constant 1 and no lead column; MailedLeadsTx then asks the lead read gate again under the lock",
	"internal/modules/privacy/notementionlocks.go:lockNoteMentions":          "the contact-delete-authorized eraser locks records linked to candidate notes so their legal-hold flags cannot change during erasure. IDs are consumed inside the transaction and no record content is disclosed",
	"internal/modules/privacy/historicalaudit.go:markerHoldSQL":              "system-only marker correction reads existence of a legal hold to refuse destruction. No record field leaves the transaction; SHARE locks keep the hold decision stable",
	"internal/modules/consent/ruleselectors.go:leadCountryCandidates":        "the marketing rule selector's lead arm: the country of the company a recipient lead is filed under picks which country's messaging rules judge the send. No lead column is selected beyond the join key; what leaves is a pack choice and the pack code a decision records",
	"internal/modules/consent/recordentity.go:recordOwnerTx":                 "the owner of a lead the engine already holds picks which legal entity answers for it: its request deadline, the controller its notice page names, the entity Margince's own mail goes out for. What leaves is an entity id, never a lead field",
	"internal/modules/consent/gateaddress.go:AddressHasSubject":              "whether any contact or lead holds a calendar guest's address. A boolean that only ever sends the address to the consent gate; nothing of the lead is selected",
	"internal/modules/capture/suggestioneligibility.go:suggestiblePartiesTx": "An exact-address existence predicate only removes already held identities from a content-gated conversation suggestion. No lead id or column leaves the query, and a missing lead read grant must not suggest a duplicate contact.",
	"internal/modules/contacts/leadorigin.go:DeleteLeadOrigin":               "`SELECT EXISTS (SELECT 1 FROM lead WHERE origin = $1)`: whether a lead still uses the origin being deleted, after the lead-vocabulary delete grant. One boolean that only refuses the delete as a conflict; nothing of a lead leaves",
	"internal/modules/contacts/leadnoticehold.go:websiteLeadNoticePending":   "the notice hold asks, inside EXISTS, whether a lead the caller is about to promote, claim, assign, route or merge is a website lead whose notice is not yet known to be delivered. One boolean leaves it and only ever refuses; every caller has already taken its own lead gate",
	"internal/modules/consent/confirmresolve.go:ResolveConfirmToken":         "the public link resolver asks only whether the lead a website lead's privacy-notice link names is still live, in an EXISTS beside the contact arm. No lead column is selected; the token is the authority, as it is for a contact's link, and a dead lead reads as an unknown link",
	"internal/modules/consent/confirmspend.go:liveLinkSubjectSQL":            "the liveness predicate of a lead's consent link at spend and lookup: an EXISTS asking only that the lead is not archived. No lead column is selected; the token is the authority, as for a contact's link, and a dead lead reads as an unknown link",
	"internal/modules/activities/awaitingreply.go":                           "the follow-up reminder's customer test: an EXISTS asking whether a message the reader sent went to a working lead. No lead column is selected; what reaches the caller is their own sent message under their activity content gate. Removing the arm hides a reminder, never discloses a lead",
	"internal/modules/contacts/mergerelink.go:relinkLeadsToContact":          "a contact merge moves the leads worked from the merged-away contact onto the survivor; `lead` is read only in the NOT EXISTS that keeps a second live lead off the survivor, and nothing is selected. The merge itself takes contact:update and holds both contacts writable",
	"internal/platform/auth/leadinquiry.go":                                  "the shared task predicate withholds untouched automatic intake tasks unsupported by a live inquiry or caused by a historical import. No lead column is selected; removing it widens the separately gated activity result",
	"internal/modules/notices/store.go:inTheReadersLane":                     "the delivery predicate withholds automatic response notices unsupported by a live inquiry. No lead column is selected; removing this predicate only widens the acting recipient's notice lane",
	"internal/modules/contacts/leadevidence.go:leadTookPartSQL":              "the qualification-evidence predicate asks, inside EXISTS, whether the lead the evidence is filed on sent the mail or was on the meeting. No lead column is selected; it narrows the evidence the lead read and the promotion already reach past their own lead gate",
	"internal/modules/contacts/leadevidence.go:leadAddressedSQL":             "the home waiting predicate asks, inside EXISTS, whether a mail the seller sent went to the lead's own address. No lead column is selected; it narrows which mail counts as a reply and the lead list read already carries the lead gate",
	"internal/modules/activities/taskbooked.go:leadGuestDeclinedSQL":         "the meeting-answer predicate asks, inside EXISTS, whether the lead a task is on declined the meeting. No lead column is selected; it only keeps a task open that the meeting would otherwise close",
	"internal/modules/contacts/leadmeetingproof.go:leadDeclinedSQL":          "the meeting-proof predicate asks, inside EXISTS, whether the lead a meeting is filed on declined its invitation. No lead column is selected; it only narrows what evidence, the score and the ladder count past their own lead gate",

	"internal/platform/database/storekit/leadidentity.go:LeadEmailHeldAtClause": "the address-history arm of capture's lead filing: an EXISTS asking whether another lead, live or retired, holds or held the address. No lead column is selected, and its only effect is to refuse filing older mail under a lead. Removing it would widen the filing, never what a caller sees",
	"internal/modules/activities/quietmailbox.go:quietRecordOwner":              "the owner arm of the cold-queue selector: the lead's owner_id — a USER id, not lead content — decides whether that seat's mailbox is visible enough to call the lead quiet. Nothing of the lead is selected; its only effect is to WITHHOLD a queue entry, never to surface one",
	"internal/modules/activities/responsemetrics.go":                            "the lead arm of \"is this a SALES thread\" in the first-response metrics: `%[3]s` renders workingLeadPredicate — a LIFECYCLE test (new/contacted/engaged, unarchived) and not a row-scope clause — so the arm only decides which inbound activities are counted. What reaches the caller is a count and a median over their own activity scope, never a lead column. Removing the arm would widen the set measured, never narrow it",
	"internal/modules/activities/waitingsql.go":                                 "two arms, both off the GATED link join: the same workingLeadPredicate sales test as responsemetrics.go, and the ownership walk's `LEFT JOIN lead ownerLead`, whose only projection is owner_id into a four-way COALESCE answering who owns a waiting thread. A USER id, not lead content, and only for threads the caller's own activity scope already admits. Removing either arm widens the worklist or leaves a thread unowned; neither narrows what a caller may see",
	"internal/modules/activities/lasttouch.go":                                  "the lead arm of the cold-queue selector, the twin of the stakeholder arm beside it that edgereaders_test.go files the same way: the lead's status and age decide which QUEUE ENTRIES are stale enough to surface, and no lead column reaches the caller. Removing the arm would widen the queue, never narrow it. The cost is that a queue entry's presence weakly reflects that a lead of the caller's is still in the working part of its lifecycle",
	"internal/modules/consent/authorizelead.go:resolveLead":                     "names the one live lead behind that same caller-supplied address, so the grant can be looked up against a subject. TWO live leads answer `found=false` rather than a guess, which is the whole point of the LIMIT 2: a silent pick would attribute one subject's consent to another. The id it resolves is consumed inside the engine; what the caller is told is authorized or not, and why",
})

// lifecycleLeadReads: cascades, merges, lawful-processing sweeps, capture and
// enrichment resolution, seeders. Each is gated by the WRITE it belongs to, or
// runs as PrincipalSystem — which auth.Require short-circuits outright
// (platform/auth/rbac.go), so the gate would admit them anyway and the entry
// records why asking was never the point.
var lifecycleLeadReads = gatekit.Waive(map[string]string{
	"internal/modules/contacts/leadcolleaguetest.go:colleagueTestsDue":           "the daily sweep lists the ids of marked test leads that are a week old, under the system principal that auth.RequireSystem demands; each is then closed through the gated DisqualifyLead and no lead column leaves the sweep",
	"internal/modules/contacts/leadcolleaguetest.go:colleagueCandidatesSQL":      "the data task pages the ids of open website-form leads that hold an address, under the system principal that auth.RequireSystem demands; each is judged and marked in its own lock, and no lead column leaves the paging",
	"internal/modules/contacts/leadcolleaguetest.go:markColleagueTest":           "reads one lead after locking it, to decide the mark from its current address, source and status. The callers gate it: the data task by auth.RequireSystem and the lead update grant, a website post by the lead create grant. Only a boolean leaves it",
	"internal/modules/activities/colleagueleadrepair.go:colleagueLeadFilingsSQL": "the repair of one lead asks which meetings and mail are filed on it by its colleague address, under the system principal; it selects activity ids for the retraction and no lead column leaves the statement",
	"internal/modules/activities/attachmentownerkeys.go:KeyAttachmentOwnersTx":   "system-only owner repair asks only whether the lead exists; no record column leaves the statement, and missing owners follow the attachment key cascade rule",
	"internal/modules/activities/retiredwork.go:colleagueWorkSQL":                "Only an already marked test lead qualifies for system retirement. No lead detail leaves the predicate.",
	"internal/modules/activities/duplicatesystemtasks.go:RetireTx":               "System-only duplicate repair locks lead identities before tasks in the qualification writer order. IDs remain inside the repair transaction.",

	"internal/modules/initiatives/enrolment.go:estimatedJoin":                        "the upgrade task's estimate reads only the created_at of a lead or deal the membership evaluation already admitted, to date its enrolment row. It runs under the system data task, and no field of the record leaves the statement",
	"internal/modules/privacy/anonymizedsubject.go:subjectStillNamedSQL":             "the missed-receipt sweep asks whether a lead it is about to name in a notice was erased or anonymized, and leaves such leads out of its read. One boolean per lead leaves it, and it only ever withholds a notice; no lead column reaches any caller",
	"internal/platform/database/storekit/stopaddress.go:LockSubjectsStopAddresses":   "consent and erasure writers read addresses only to lock their stop keys inside the same transaction. The helper returns only an error and discloses no lead field; its caller owns the permission for the mutation",
	"internal/modules/consent/qualifyingsubject.go:bindQualifyingAddresses":          "The authorized promotion or merge holds the source subject and binds carried exchanges to their original addresses. Only the email of the lead named by that evidence row is read; no lead row is returned, and this private fragment is used only by the satellite carrier.",
	"internal/modules/privacy/sarretainedcopies.go:sarRetainedCopySections":          "The subject export follows only its authenticated contact and lead twins. AssembleSAR requires a human with contact.delete and unbounded scope; this private builder returns SELECT queries, not lead rows or mutations.",
	"internal/modules/privacy/heldrecords.go:heldRecordRule":                         "the system-only audit cleanup and copy retention read only a lead's legal-hold flag (the cleanup under a row lock). Both run as the system, and the flag prevents destruction rather than disclosing a lead",
	"internal/modules/contacts/linkedinrepair.go:NormalizeLeadLinkedInTx":            "the bounded data task reads stored profile values under auth.RequireSystem so it can rewrite old LinkedIn host spellings through the ordinary audit and event shape. The values leave only as the corrected lead row and its audit image",
	"internal/modules/weeklyplan/linkedkeys.go":                                      "the backfill of the per-type record keys asks only whether the lead its row names still exists, under the system principal behind auth.RequireSystem. The answer decides whether the row is keyed or ends as the key's ON DELETE action would end it, and no lead column leaves the statement",
	"internal/modules/contacts/deduperecheck.go:readLeadSide":                        "the nightly duplicate re-check reads both leads of an open pair, under the system principal behind auth.RequireSystem, to re-score it. Its only effect is whether the pair stays on the review queue; no lead column reaches any caller",
	"internal/modules/contacts/captureorigin.go:linkedFromALeadSQL":                  "an EXISTS over lead naming a contact as promoted into or made from, read by the mailbox purge and the seat contact step to keep such a contact. It returns no lead and no lead column",
	"internal/modules/privacy/sarreporting.go:sarReportingSections":                  "Subject access export follows promoted leads to include every copied fact about the authenticated rights-case subject, regardless of the operator’s lead visibility.",
	"internal/modules/privacy/reportingquestions.go:heldQuestionSource":              "Retention lifecycle checks legal holds on every record behind a kept question answer before selecting an edition for expiry; it returns edition ids to the audited eraser, not source records to a reader.",
	"internal/modules/privacy/reportingquestions.go:subjectQuestionSources":          "Subject access and erasure follow the rights-case subject to every kept question answer a record about them was counted in, regardless of the operator's own visibility; the ids stay inside that export or erasure.",
	"internal/modules/privacy/reportingbindings.go:subjectBindingValues":             "Subject access and erasure follow the rights-case subject to the leads that are them, so a kept question filtering on such a lead's id is handed over or erased; only the ids leave the statement, and they stay inside that export or erasure.",
	"internal/modules/privacy/reportingretention.go:reportingRetentionSelector":      "Retention lifecycle checks legal holds across all linked subjects before selecting an edition for expiry; it returns edition ids to the audited eraser, not source records to a reader.",
	"internal/modules/privacy/reportingredaction.go:redactSubjectReporting":          "Subject erasure must find every copied contribution before destroying the identifying links; source identifiers remain inside the erasure transaction.",
	"internal/modules/privacy/sar.go:subjectReach":                                   "the subject-access export must enumerate every lead that was promoted into this contact, or into a record later merged into them, or the export it produces is incomplete — a lawful-processing defect. It reads ids and nothing else, to reach the lead-keyed proof A6 leaves on the lead rather than on the survivor. Runs as the system principal on a request a human already authorised. The cost is that this path resolves one subject's lead twins with no per-caller gate",
	"internal/modules/privacy/sarsections.go:sarRecordSections":                      "the lead record AS the export: every column of it is what Art. 15 owes the data subject about themselves, so a grant that narrowed it would make the answer wrong rather than safer. Runs as the system principal on a request a human already authorised, and the rows it reads are already bounded to the subject's own lead twins. The cost is unlimited lead reach for the export, bounded by that subject binding",
	"internal/modules/privacy/sarsections.go:sarProvenanceSections":                  "the handoff provenance arm of the same export, reaching the subject's leads through the same promoted_contact_id join for the same reason. The cost is the same",
	"internal/modules/privacy/erasuretimeline.go:deleteSubjectHandoffs":              "the erasure's handoff arm names sdr_handoff_event and sdr_handoff explicitly rather than leaving them to a cascade, so both this census and the next reader auditing what Art. 17 destroys can see them. The lead subquery only RESOLVES which handoffs belong to the subject, by promotion; no lead column leaves the statement and the statement is a DELETE. Respecting a caller's grants here would under-delete, which is a worse defect than the disclosure this census fixes",
	"internal/modules/privacy/retention_leadrecord.go:anonymizeLead":                 "the retention scrub reads the lead's email FOR UPDATE so a standing objection is detached onto the address it applies to before the UPDATE beside it nulls that address — read after the scrub and the objection is orphaned, and a re-capture from the same address comes back mailable. Runs as the system principal on the retention sweep; the address never leaves the transaction that erases it. The cost is that the sweep reads one lead's address with no per-caller gate, which is the whole of what makes the erasure durable",
	"internal/shared/kernel/retentionscope/retentionscope.go:HeldThroughRecordLinks": "the legal-hold exclusion reads lead.legal_hold to REFUSE erasing an activity still held through a lead. Its only effect is to keep a row, never to disclose one: no lead column leaves the predicate and the statement it joins is an erase bound. A selector that could not see a lead would delete a row under hold, which is the failure this arm exists to prevent It is also read by the undo of a project filing and the judgement of a filing about to be made (activities readFilingBlockers): there the arm's boolean becomes the legal_hold or qualifying-deal refusal, so the caller learns only that a hold exists or that another basis keeps the activity — which the refusal has to say to be actionable — and never a field of the record.",
	"internal/shared/kernel/retentionscope/retentionscope.go:HeldThroughAnyLink":     "the same legal-hold exclusion, spelled for the retention selectors: it asks whether a linked lead holds the row and, if so, leaves it alone. Same shape, same cost — a lead it could not see would be a row deleted under hold It is also read by the undo of a project filing and the judgement of a filing about to be made (activities readFilingBlockers): there the arm's boolean becomes the legal_hold or qualifying-deal refusal, so the caller learns only that a hold exists or that another basis keeps the activity — which the refusal has to say to be actionable — and never a field of the record.",
	"internal/shared/kernel/retentionscope/retentionscope.go:LockHeldLinks":          "the archive deletion share-locks the lead rows an activity is linked to, so a legal hold placed while it runs is seen. It selects only a constant, so no lead column leaves the statement, and its only effect is to make a hold wait or be read.",
	"internal/platform/database/storekit/leadidentity.go:identityHoldersSQL":         "the identity check behind LockIdentityHolders and IdentityHoldersOf: which live leads hold an address or a normalised LinkedIn profile, so a contact write can refuse to make a lead a contact too. The statement is a fixed literal and the keys are bind parameters. A refusal names a lead only after nameableLead asks auth.VisibleTo for it; the CSV import's test run and a provider fill turn the answer into a boolean. No lead column leaves it",
	"internal/platform/database/storekit/leadidentity.go:liveLeadBy":                 "the exclusive-key dedupe probe behind LiveLeadByEmail and LiveLeadByLinkedInURL: it answers whether a live lead already holds this address or profile, so a write can refuse a duplicate rather than mint one. Its predicate is a fixed literal chosen by the two exported wrappers and never caller text. The callers are contacts' gated lead create and update paths, capture's lead sink under the system principal, and the CSV import's test run, which reaches it only past createRefusal's lead create grant to predict the refusal its commit will meet. What leaves is an id that becomes a conflict, or a boolean that becomes a skipped row, never a lead column",
	"internal/modules/activities/followupownership.go:leadOwner":                     "reads the lead's current owner so the follow-up task it owns can be reassigned to match. It is a workflow handler answering lead.updated on the bus, under the principal the workflow runner binds, and the write it leads to is on this module's OWN table. A direct read rather than a call into contacts because a module never imports a sibling",
	"internal/modules/search/embedgen.go":                                            "the per-entity source text the embedding lane indexes, mirroring each record's search_tsv columns so the vector and lexical lanes agree about one text. It runs on the indexing path under the system principal, and what it produces is a vector on the index row; the SEARCH that later reads that row carries the caller's own scope. A grant asked here would leave a lead unindexed for everyone rather than hidden from one reader",
	"internal/modules/privacy/retentionselectors.go":                                 "the retention selectors themselves, including `lead/unconverted`: they select the IDS a retention rule is due to act on, under the system principal on the sweep's schedule. No lead column reaches any caller — the output is a delete or scrub bound — and a selector that respected a caller's grants would under-delete, which is the defect the sweep exists to prevent",
	"internal/modules/capture/participantfiling.go":                                  "capture resolution: which live lead holds a participant's exact address, so the activity being captured is filed under it. It runs under the connector principal of the mailbox that captured the activity, and each lead it names passes auth.ReadGranted and auth.EnsureLinkTarget for that seat before a link is written. What leaves is a link the seat could have written by hand, never a lead column",
	"internal/modules/capture/leadfilingrepair.go":                                   "the lead filing backfill selects activities whose participant address a live lead holds, under the system principal behind auth.RequireSystem and the data_task read grant. It answers activity ids to inspect and a bounded count; each lead is then admitted for the importing seat by participantRecords' own checks",
	"internal/modules/contacts/ensurerecords.go:heldByMigratedLeadTx":                "capture resolution: when a connected mailbox mints a contact, it asks whether a live lead imported from the previous CRM still holds that address, to record the contact's acquisition as crm_migration rather than unknown_legacy. One boolean leaves it, consumed inside the capture write under the connector principal; no lead id or column reaches anyone. A gate here would refuse the connector and leave a migrated counterparty owing a privacy notice nobody owes",
	"internal/modules/consent/pinnedsubject.go:pinnedSubjectTx":                      "controller-mail resolution follows only the filed lead's stored merge and promotion lineage, then checks whether the surviving subject holds the recipient address or its suppression. The subject ids stay inside the consent engine under the staging or transmit principal; no lead columns reach a caller, and the pin never selects an unrelated subject by address",
	"internal/modules/consent/optoutack.go:liveLeadEmailSQL":                         "the address a lead's opt-out receipt is sent to, read inside the transaction that records the lead's own refusal. The receipt is a legal duty the refusal owes, so no seat's grant may decide whether it goes. The address becomes the receipt's recipient and reaches no caller",
	"internal/modules/contacts/linkedinrepair.go:CountStoredLinkedIn":                "the data-task estimate counts at most its supplied cap plus one stored profile. It returns only the count to a caller already gated on data_task:read, never a lead id or field",
})

// calleeGatedLeadReads: a private helper whose every caller asks the object
// gate at the entry point above it — usually, but not only, inside the module
// that OWNS the lead object.
//
// A verdict of its own rather than folded into lifecycle, which is where
// edgereaders_test.go puts the same shape. The edge's helpers are cascades and
// sweeps and the word fits them; the lead surface is mostly one store, and
// calling a plain single-row read "lifecycle" would empty that word of meaning
// in the census where it matters most.
//
// What each entry has to establish, and what the reason therefore names: EVERY
// caller of this function asks auth.Require(ctx, "lead", …). One that does not
// makes the entry false, and the entry is where a reviewer checks it — this
// census resolves gates FORWARD (a function that reaches a gate) and cannot
// resolve them caller-ward, because the call graph is by NAME and a gated
// Store.X would then vouch for an ungated Handlers.X. rbacgate_test.go's header
// records being bitten by exactly that.
var calleeGatedLeadReads = gatekit.Waive(map[string]string{
	"internal/modules/contacts/homeleads.go:where":                             "the unassigned arm of the Home lead read: an inner select of lead ids, built only as the WHERE of HomeLeadsTx. That caller asks auth.Require(lead, read) first and renders the reader's row scope beside it; the ids stay inside the one statement",
	"internal/compose/recordowner/recordowner.go:recordOwners":                 "the owner and name of a record a colleague asks its owner about: a handover, or edit access. Read after contacts.OwnerAskableTx asked the record type's read and update grants and its row scope, for the decision precheck under the deciding owner, or for the line telling the colleague who asked, under the decider or the expiry sweep's system principal; the name goes only to the colleague who asked for that record while they could see it",
	"internal/modules/consent/lift.go:liveStopsOf":                             "the lead's address, read to find the stops held on it. Both callers ask first: ListLeadStops asks auth.Require(lead, read) and EnsureReadable, the lift asks auth.Require(lead, update) and EnsureRetractable. The address never leaves the transaction; the stop rows do, under that gate",
	"internal/modules/consent/confirmguards.go:linkAddressTx":                  "the address a lead's consent link is mailed to, read after admitLinkTx held the live lead under auth.HoldWritableLive and issueLink asked auth.Require(lead, update). The address becomes the mail recipient and reaches no caller",
	"internal/compose/schedulingattendees.go:attendeeCandidates":               "the lead ids that hold one invited address, before the host's row scope is asked. resolveAttendee hands each id to contacts.GetLead under the host's principal, which asks the lead object gate and row scope; an id the host may not read never leaves, and only says the consent gate must clear that address",
	"internal/modules/activities/emailtarget.go:leadCandidatesSQL":             "the record an email about a written-about row goes to (activities.emailTargets). linkedCandidates asks auth.ReadGranted for the object it reads and renders that object's row scope, so a caller with no lead grant is told about none; the census cannot see it because the object arrives as a PARAMETER",
	"internal/modules/contacts/leadcompany.go:leadLinkedCompany":               "the company a lead row is linked to, read for LinkLeadCompany, QualifyLead and MergeLead (each asking auth.Require(lead, update)), for UpdateLead's unlink (lead update) and for GetLead's match offer (lead read); one uuid column, and every wire read of a lead withholds it through withholdUnreadableCompanies",
	"internal/modules/contacts/leadidentity.go:workedFromContact":              "the contact a lead row was worked from, read for ReopenLead, DemoteLead and the lead merge, each of which asks auth.Require on lead first; one uuid column, never handed to a caller",
	"internal/compose/magic/undoversion.go":                                    "the version an undo on the magic receipt is sent with, for the restore route's If-Match; no other column. Reached only from magic.Service.Read and LineRecords, and only for a record their done lane already placed through doneForType, which asks auth.Require for the object grant and renders auth.ScopeClauseFor on the same row; the restore write re-asks everything under its own lock",
	"internal/modules/contacts/lead_read.go:readLead":                          "the shared single-row lead read, and the spine every lead surface goes through. Its eight callers are DemoteLead, PromoteLead and its preview, MergeLead, CreateLead/CreateLeadTx, UpdateLead and GetLead — each of which asks auth.Require for the lead object at its own entry, and most of which take a row probe as well. The cost is that the spine trusts its callers rather than re-asking eight times in one transaction",
	"internal/modules/contacts/demote.go:promotedContactOf":                    "reads which contact a lead was promoted into, so DemoteLead can lock that contact BEFORE the lead — the order MergeContact takes, and taking it in the other order is the whole of a deadlock. Its one caller asks auth.Require(lead, update) and auth.EnsureWritable on the lead before reaching it, which its own doc records as owed one frame earlier precisely because the lock moved one frame earlier. No lead column beyond that pointer leaves the function",
	"internal/modules/contacts/demote.go:isSharedByOthers":                     "the guard that refuses archiving a promoted contact something else still depends on: it asks whether another lead points at the same contact, and its answer is the refusal. Reached only through unwindContact from DemoteLead, past the lead's own Require and EnsureWritable and the contact's. No lead column reaches the caller, only a boolean, and that boolean only ever KEEPS a record",
	"internal/modules/contacts/lead.go:replayedLead":                           "the source-key idempotency probe: a create carrying the same source_system/source_id answers the standing lead instead of minting a second. It takes the ROW half itself — auth.VisibleTo on the lead it found, answering ErrConflict rather than the row when the caller may not see it — and its two callers, CreateLead and CreateLeadTx, each ask auth.Require(lead, create) first. The census cannot see VisibleTo because it is not Require-shaped, which is what this entry records",
	"internal/modules/contacts/leaddedupe.go:fuzzyLead":                        "the near-match scan a lead write owes its review queue: it reads live leads to find the one this write reads like. Reached only through recordLeadNearMatch, from CreateLead, CreateLeadTx and UpdateLead, each of which asks auth.Require for the lead object at its entry. What it produces is a review row inside the caller's own transaction, not a response",
	"internal/modules/contacts/leadmerge.go:carryResponseClock":                "when the two leads of one merge were made, reminded of and first answered, from mergeLeadTx. MergeLead asks auth.Require(lead, update) and holds both rows' locks before it. What it reads is written onto the survivor in the same transaction",
	"internal/modules/contacts/leadmerge.go:readLeadMergeState":                "one end of a lead merge, passed to mergePair as a function value from mergeLeadTx. Its only caller is MergeLead, which asks auth.Require(lead, update) and then takes the pair lock. The archived branch answers the merge pointer and ErrNotFound, which is what makes a merged-away id resolve to where it went",
	"internal/modules/contacts/leadrecompute.go:writeLeadScoreTx":              "Lead scoring reads the locked row for its update. Recompute and manual edits hold write authority, and repairLeadTouchesTx checks update and row authority before locking. No row leaves scoring.",
	"internal/modules/contacts/leadscorehistory.go:appendOverrideScoreHistory": "records a Commercial Judgement override as its own point in the score series, reading the previous entry so the machine numbers are carried forward rather than re-derived. Its one caller is UpdateLead, past auth.Require(lead, update) and the lead's own row probe. Its only effect is a history row on the lead the caller just changed",
	"internal/modules/contacts/leadrouting.go:ownerCapacity":                   "counts each candidate owner's open lead load so routing can place work under the cap. Reached by live routing and its read-only preview through planLeadRouting, which asks auth.Require(lead, update). Live routing also holds the assignment lock. What it answers is a number per USER and never a lead column — and the eligibility half deliberately says what auth.EnsureAssignee says on the manual path, so the machine cannot place work a human could not have placed",
	"internal/modules/contacts/leadslabreach.go:BreachFoundLate":               "one yes or no for the escalation of a breach, asked while it writes a reminder. Its caller has read the lead as the reminded colleague first, and nothing of the lead leaves this read",
	"internal/modules/contacts/leadslabreach.go:markBreaches":                  "the breach pass of ScanLeadSLA, which asks auth.Require(lead, update) at its entry and holds the transaction this runs in. It locks the overdue leads, judges each on its activities and marks the miss; what leaves it is the breaches the escalation acts on",
	"internal/modules/contacts/leadslabreach.go:dayAnswerCandidates":           "the candidate read of ScanLeadSLA's day-answer pass, past its auth.Require(lead, update). It reads only lead ids, and each one stampDayAnswers stamps goes through recordFirstResponseTx, which takes the row probe itself. Nothing it reads leaves the scan",
	"internal/modules/contacts/leadsla.go:recordFirstResponseTx":               "the one spelling of what counts as a lead's first response, shared by the outbox subscriber and the breach scan so the two cannot disagree about it. It takes the ROW half itself (auth.EnsureWritableLive on the lead) and its named caller RecordLeadFirstResponse asks auth.Require(lead, update); the breach scan reaches it holding the lead row it is about to judge. It reads one timestamp, to refuse moving a stamp already set",
	"internal/modules/contacts/leadpartner.go:readStoredLeadPartner":           "the lead's stored partner and acceptance stamp, read past the read's blanking so a decision about the link sees what the row holds. Its callers are setLeadPartner, reached through updateLeadInTx from UpdateLead, FillEmptyLeadFieldsTx and ReassignLeadTx, each past auth.Require(lead, update), and AcceptPartnerLead, which asks auth.Require on partner and lead update. The two columns decide a refusal and fill the audit image; neither reaches the caller",
	"internal/compose/meetingbrief/leadattendees.go:leadAttendeesSQL":          "the leads in the pre-meeting brief's room: name, title, company field and last touch. roomClauses renders its row scope through scopeFor, which asks auth.ReadGranted(ctx, \"lead\") and answers the never-match clause without the grant, so a caller with no lead grant sees no lead in the room. The census cannot see it because the object arrives as a PARAMETER",
	"internal/modules/contacts/mergeface.go:readLeadFaces":                     "the label and detail line a merge card shows for each side of a pair. Its only caller is DescribeForMerge, which asks auth.Require(entityType, read) — the object name arrives as a parameter, which is why no static reader can see the gate from here — and then narrows the ids through auth.VisibleSubset, so a lead the caller cannot see is absent before this runs",

	"internal/modules/contacts/leadcallcorrection.go:leadsACallWasFiledOn":       "the ids of the leads a call is or was filed on, for releaseCallStamps alone. releaseCallStampTx asks auth.Require(lead, update) and probes each row before it reads or writes it, and no id leaves the subscriber",
	"internal/modules/contacts/leadloggedcalls.go:countLeadsLoggedCalls":         "whether a colleague placed the lead on its step, read under its row lock. Its one caller CountLoggedCallsTx asks requireLeadRepair, which is auth.RequireSystem and auth.Require(lead, update), and only counts and the page cursor leave it",
	"internal/modules/contacts/leadfirstresponserelease.go:displacedMark":        "whether the lead restampFromTouchesTx holds locked still stands past New, so that a mark a colleague made still counts. ReleaseFirstResponse and releaseCallStampTx asked auth.Require(lead, update) first, and only the lead's own stamp moves",
	"internal/modules/contacts/leadfirstresponserelease.go:restampFromTouchesTx": "the stamp and creation time of a lead its caller has locked. ReleaseFirstResponse and releaseCallStampTx each ask auth.Require(lead, update) and probe the row before they lock it. It returns only whether the stamp moved",
})

// ruledLeadReads: a DISCLOSING read the product has ruled needs no lead grant.
var ruledLeadReads = gatekit.Waive(map[string]string{
	"internal/modules/contacts/recordsourcecorrect.go:leadSourceSQL":            "the id and source of leads whose source is off the fixed list, read under the row lock by the source data task. storekit.CorrectRecordSources asks auth.RequireSystem before the statement runs, and only ids leave it",
	"internal/modules/contacts/recordsourcecorrect.go:CountUnlistedLeadSources": "how many leads still hold a source off the fixed list, for the source data task's estimate. Its one caller asks auth.Require for data_task read, and only a capped count leaves",
	"internal/modules/privacy/noticedisclosurelead.go:readLeadNotice":           "the Art. 14 page behind a website lead's notice link names which KINDS of data the lead holds and whether the lead is still open. It reads presence flags only and returns no value, so the page discloses what is held, never who. The link is the authority, and AssembleNoticeDisclosure admits only the public edge's system principal",
	"internal/modules/consent/privacyinfo.go:assembleLeadDisclosure":            "the Art. 14 page behind a website lead's notice link reads one column, the lead's created_at, to date the acquisition the page discloses. The link is the authority, as for a contact's notice; the lead's name, address and title are never read, so the page discloses when and how, not who",
	"internal/modules/privacy/erasure_untoldlead.go:deleteLeadRecordsTx":        "deleting a website lead whose notice failed joins its own lead row only to find the raw original captured under the same source key, and deletes that original. Nothing is selected or returned; the deletion runs on the bounce or accept transaction that decided the lead may not be kept, where a caller's grants would under-delete",
	"internal/modules/activities/projectfiling.go":                              "the undo of a project filing locks the linked record FOR SHARE so a legal hold placed on it cannot land between the undo reading the holds and clearing the class. It takes a shared row lock (shareLockQualifyingRecords) on the records the activity is linked to, so the undo of a project filing serializes with a hold or a stamp being written; it selects only a row count, no field, and returns nothing to the caller.",
	"internal/modules/privacy/legalholdlist.go":                                 "the litigation-hold census: one UNION over the five holdable tables, selecting an id and a display name for rows where legal_hold is set. Gated on the retention-policy authority and refused to a non-human principal at its own entry, which is the posture the sibling restricted-records list already takes — a controller asked what a hold is preserving has to be told which records those are, and the grant that governs the retention ladder is the one that governs seeing what overrides it. No field of the record is read beyond its name",
})

// notTheLeadTable: the read pattern matched SQL's OWN `lead()` window function
// rather than the table named lead.
//
// gatekit.TableReadPattern counts an opening paren as a delimiter on purpose —
// `FROM rollup($1)` is a read of the rollup, and a census that stopped seeing a
// relation the day it became set-returning would be under-recognising. That
// same rule makes `extract(epoch FROM lead(h.changed_at) OVER …)` look like a
// read, and only for a table whose name is also a SQL keyword.
//
// Declared rather than fixed in gatekit: narrowing the shared pattern to refuse
// `FROM <name>(` would cost every other census the set-returning case, to spare
// one table one entry. Over-recognition answered by a named declaration is the
// safe direction; the alternative is a pattern that reads green over a real
// read somewhere else.
var notTheLeadTable = gatekit.Waive(map[string]string{
	"internal/modules/deals/wonstints.go:wonStints": "`extract(epoch FROM lead(h.changed_at) OVER moves - h.changed_at)` — the window function that reads the NEXT row's value, measuring how long a deal sat in each stage. The statement never names the lead table",
})

var leadVerdicts = []namedVerdict{
	{"predicate", predicateLeadReads},
	{"lifecycle", lifecycleLeadReads},
	{"callee-gated", calleeGatedLeadReads},
	{"not-the-table", notTheLeadTable},
	{"ruled", ruledLeadReads},
}

// sweepLeadVerdicts fails a verdict no read matched any more. The
// gate census asks for each sweep by name, so the list is written out.
func sweepLeadVerdicts(t *testing.T) {
	t.Helper()
	predicateLeadReads.AssertAllMatched(t)
	lifecycleLeadReads.AssertAllMatched(t)
	calleeGatedLeadReads.AssertAllMatched(t)
	notTheLeadTable.AssertAllMatched(t)
	ruledLeadReads.AssertAllMatched(t)
}

// wantMinimumGatedLeadSites is the floor below the count of sites that satisfy
// the gate today. An extractor that stops recognising SQL finds no sites and
// reports nothing, which reads the same as a clean tree.
const wantMinimumGatedLeadSites = 1
