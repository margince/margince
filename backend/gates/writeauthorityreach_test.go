// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind reachability H2

package gates

// Every write of a shareable record reaches a write-authority probe.
//
// This is the EXISTENCE half of a pair. Its sibling in writeauthority_test.go
// judges the SPELLING of probes that are there — a mutation that gates on
// visibility alone accepts a read share as a licence to write. Neither of the
// two gates that existed before this one could see a mutation with NO row probe
// at all: TestEveryStoreEntryPointIsAuthGated admits any mention of the auth
// package, so a bare object gate satisfies it, and the spelling gate iterates
// probes, so a function holding none produces no sites and passes silently.
//
// The gap matters here more than it would elsewhere. Contact, company,
// lead, deal and project are read by every seat in the workspace, so the write
// predicate is the ONLY thing that scopes them — a mutation that forgets it is
// not caught by a narrower read, it simply works for everyone.
//
// The two gates keep separate waiver maps on purpose. A waiver here says "this
// write needs no row probe"; one there says "this probe decides something
// else". Merging them would let a waiver written for one obligation quietly
// discharge the other.

import (
	"go/ast"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// wantMinimumShareableWriters is the anti-vacuity floor, and it is the check
// that matters most: an extractor which stops recognising this tree's SQL finds
// no subjects and reports nothing, which reads exactly like a clean tree.
// Twenty-four files hold a literal UPDATE or DELETE of one of the five tables
// today, and the patch and lock shapes add more on top, so the floor sits well
// below the real count — losing one writer stays an ordinary change and only a
// collapse is a finding.
const wantMinimumShareableWriters = 15

// writesWithoutARowProbe ratifies a write of a shareable record that reaches no
// write-authority probe. Each entry says why a probe would be WRONG there, not
// merely inconvenient: where the probe is simply a no-op today it was added
// instead, because a no-op costs nothing and closes the drift.
var writesWithoutARowProbe = gatekit.Waive(map[string]string{
	"internal/modules/contacts:markColleagueTest":                   "the one writer of the colleague mark, reached by the data task under the system principal (auth.RequireSystem) and by a website post under the poster's create grant. It chooses leads by the posted or held address, not by caller, and a row probe would leave leads the poster cannot write unmarked and so notified. It stamps the mark and clears the score, with its audit and event",
	"internal/modules/contacts:MarkColleagueTestTx":                 "the colleague test data task marks leads that hold a colleague's address, under the system principal that auth.RequireSystem demands, through markColleagueTest; it chooses them by that address, not by caller",
	"internal/modules/contacts:ColleagueTestPost":                   "a website post asks the colleague rule about its address and marks the form's own lead, through markColleagueTest, under the create grant the post already holds; a visitor holds no write authority on a lead",
	"internal/modules/deals:SetStandingTx":                          "the standing recompute stores a derived value on a deal it selected by queue, under the system principal that auth.RequireSystem demands. The value is rebuilt from the deal's records at any time and carries no edit, so a row probe on the caller's write grant would leave deals outside it with a stale standing",
	"internal/modules/contacts:MoveDealRefsTx":                      "the deal merge repointing the leads qualified into the merged-away deal at the survivor, called from mergeDealTx after recordmerge.Pair holds both deals writable. A row probe on each lead would refuse the merge over leads a colleague owns and leave them naming an archived deal",
	"internal/modules/contacts:BackfillArrivalOriginTx":             "the arrival-origin data task runs on the system principal and records the origin each lead arrived with, from the audit trail or the lead itself; a row probe would leave leads outside one identity's scope unfilled",
	"internal/modules/contacts:CorrectContactSourcesTx":             "the source data task for contacts, decided the same way as CorrectDealSourcesTx",
	"internal/modules/contacts:CorrectCompanySourcesTx":             "the source data task for companies, decided the same way as CorrectDealSourcesTx",
	"internal/modules/contacts:CorrectLeadSourcesTx":                "the source data task for leads, decided the same way as CorrectDealSourcesTx",
	"internal/modules/deals:CorrectDealSourcesTx":                   "the source data task runs on the system principal, which storekit.CorrectRecordSources requires, and selects deals by an unlisted source, not by caller identity; a row probe would leave deals outside one identity's scope uncorrected",
	"internal/modules/projects:CorrectProjectSourcesTx":             "the source data task for projects, decided the same way as CorrectDealSourcesTx",
	"internal/modules/contacts:touchWhenAddressFilled":              "moves the version after a bought address or number was filled; ApplyProviderClaims holds the contact through auth.HoldWritableLive before any fill, so this adds no access of its own",
	"internal/modules/contacts:revivePhoneTx":                       "brings a replaced number back for the signature retraction and the profile-field restore, which probe write authority on the contact before calling it; the version move only follows that write",
	"internal/modules/contacts:touchChildSetParent":                 "moves the version of a record whose child rows its caller has just written. The caller owns the write-authority decision, so this statement adds no access of its own",
	"internal/modules/contacts:carryLeadPhone":                      "the promotion probes write authority on the matched contact (auth.WritableBy in promoteTarget) before it merges the lead in, and this adds the lead's number to that same contact",
	"internal/modules/contacts:archiveSignatureNumber":              "the signature retraction pass runs on the system principal and selects numbers by the signature source, not by caller identity; a row probe would leave numbers outside that identity's scope in place",
	"internal/modules/contacts:withdrawSignatureNumber":             "a step of the signature retraction pass, decided the same way as archiveSignatureNumber",
	"internal/modules/contacts:retractUnsupportedPhones":            "a step of the signature retraction pass, decided the same way as archiveSignatureNumber",
	"internal/modules/contacts:RetractUnsupportedSignaturePhonesTx": "the entry of the signature retraction pass for unsupported numbers, decided the same way as archiveSignatureNumber",
	"internal/modules/contacts:dropSignatureSupportTx":              "drops a narrowed mail's support and, when the employer street lost its last support, takes the street back through withdrawEmployerStreetTx, for the reason that entry gives",
	"internal/modules/contacts:withdrawEmployerStreetTx":            "takes back the street a signature filled on its signer's employer when the mail is narrowed or the fill undone, matched by the fill's own audit row. The seat who narrowed the mail may lack write on the company, and a probe would then leave the narrowed mail's content on a record every seat reads",
	"internal/modules/contacts:withdrawSignatureEmail":              "archives the address a signature read added when its last supporting mail is narrowed or the fill undone, and moves the contact's version for that child row. The seat who narrowed the mail may lack write on the contact, and a probe would then leave the narrowed mail's content on a record every seat reads",
	"internal/modules/contacts:withdrawSignatureAddress":            "takes back the address parts a signature filled when its mail is narrowed or the fill undone, as the title beside it is. The seat who narrowed the mail may lack write on the contact, and a probe would then leave the narrowed mail's content on a record every seat reads",
	"internal/modules/contacts:ClearSiteOfferDuplicatesTx":          "the system-only company profile correction selects rows by stored duplicate values and provenance, not caller identity; a row-scope write probe would leave stale mirrors outside that identity’s scope. Each company is locked and audited through the ordinary company update tail",
	"internal/modules/contacts:clearSiteOfferDuplicate":             "the locked per-company step of ClearSiteOfferDuplicatesTx, reachable only from that system-only correction; it preserves user-authored fields and writes through the ordinary company audit and event tail",
	"internal/modules/privacy:purgeAnonymizedContactJudgments":      "the retention contact anonymization clears derived judgments inside the transaction that selected and anonymized the contact; a reader-specific write grant would prevent completing that accepted privacy action",
	"internal/modules/privacy:wipeTwinsAndOriginals":                "the Art. 17 erasure of a contact decides authority once, at the eraser entry, and this wrapper only adds the destruction of the originals of messages filed on the contact's lead twins",
	"internal/modules/privacy:EraseUntoldLeadTx":                    "deletes a website lead whose Art. 14 notice could not be given, on the transaction that learned so: the bounce report, or the accept that could not stage the notice. Nobody asks for this row; the failed notice decides it, and a lead is unowned on capture, so a write probe would refuse every one of them and keep the lead untold",
	"internal/modules/privacy:deleteLeadRecordsTx":                  "the lead-row half of EraseUntoldLeadTx, split for length; reached only from it and decided the same way",
	"internal/modules/privacy:RekeyAnonymizedAddressesPageTx":       "the background re-key of the address hashes an anonymize kept, run by the data task executor as the system principal (auth.RequireSystem). Rows are chosen by a predicate on those hashes, not by a caller, and the contacts are already anonymized and archived; a row probe would leave unkeyed hashes on every contact the running principal cannot write",
	"internal/modules/contacts:RemapCompanyIndustriesTx":            "the background correction that maps stored industry text onto the fixed list, run by the data task executor as the system principal (auth.RequireSystem, and auth.Require company read). Rows are chosen by a predicate on the stored value, not by a caller, so a row-scope probe would leave every company the running principal cannot write holding text. Each row is locked and written through the ordinary patch, audit and event tail",
	"internal/modules/contacts:LockInquiryLeadTx":                   "takes a row lock on the lead or contact a website inquiry names and writes nothing on it. The assignment that follows changes the task, and a lead owner change is gated by auth.EnsureClaimable or auth.EnsureAssignable in its plan",
	"internal/modules/contacts:LockInquiryContactTx":                "takes a row lock on the lead or contact a website inquiry names and writes nothing on it. The assignment that follows changes the task, and a lead owner change is gated by auth.EnsureClaimable or auth.EnsureAssignable in its plan",
	"internal/modules/contacts:remapCompanyIndustry":                "the per-row write of RemapCompanyIndustriesTx, split for length; reached only from it and admitted the same way",
	"internal/modules/contacts:RepairUnsplitCompanyAddressesTx":     "the background correction that splits a company address stored whole in line 1, run by the data task executor as the system principal (auth.RequireSystem, and auth.Require company read). Rows are chosen by a predicate on the stored columns, not by a caller, so a row-scope probe would leave every company the running principal cannot write unsplit. Each row is locked and written through setAddress and the ordinary audit and event tail",
	"internal/modules/contacts:repairUnsplitCompanyAddress":         "the per-row write of RepairUnsplitCompanyAddressesTx, split for length; reached only from it and admitted the same way",
	"internal/modules/contacts:normalizeLeadLinkedIn":               "the per-row lead write of NormalizeLeadLinkedInTx, admitted and locked by that task entry",
	"internal/modules/contacts:normalizeContactLinkedIn":            "the per-row contact write of NormalizeContactLinkedInTx, admitted and locked by that task entry",
	"internal/modules/contacts:RetractSignatureFieldsByIDTx":        "takes back fields the signature pass wrote, for its two system callers: the misattribution sweep (auth.Require contact update, as the pass's system principal) and the signature repair data task (auth.RequireSystem). Rows are chosen by data, the sender predicate or the sender's text window, and a row probe would leave every contact the running principal cannot write holding another sender's details. Each value write is a compare and set on what the pass wrote, with the audit and event tail",
	"internal/modules/contacts:withdrawValue":                       "the per-field write of RetractSignatureFieldsByIDTx, split for length; reached only from it and admitted the same way",
	"internal/modules/contacts:takeBackSignatureFieldsTx":           "the body of RetractSignatureFieldsByIDTx and of the narrowing retraction, admitted as the entry above says. It asks auth.Require contact update and holds the contacts before it writes",
	"internal/modules/contacts:restoreSignatureDisplayTx":           "the display write of the same retraction, a compare and set on the name the pass wrote; reached only from takeBackSignatureFieldsTx",
	"internal/modules/contacts:withdrawValues":                      "the per-field loop of takeBackSignatureFieldsTx, split for length; reached only from it and admitted the same way",
	"internal/modules/contacts:RetractSignatureFieldsTx":            "the narrowing retraction, run by the audience rescope consumer as its system principal for a message just limited. The fields are chosen by the message they were read from, and a row probe would leave every contact that principal cannot write showing the limited message's content",
	"internal/modules/contacts:RetractMisattributedSignatureFields": "the misattribution sweep, run by the signature pass's system principal after auth.Require contact update; it reaches the write through RetractSignatureFieldsByIDTx, admitted above",
	"internal/modules/contacts:carryLeadWorkToLead":                 "the lead merge repointing the archived leads merged earlier into the retired lead (merged_into_id) at the survivor. Reached only from carryLeadToLeadTx inside the merge, whose mergePair holds both leads writable. A row probe on each archived lead would be the wrong test: it would refuse the merge over a lead a colleague merged and leave the redirect two hops deep",
	"internal/modules/contacts:relinkLeadsToContact":                "the contact merge repointing the leads that name the merged-away contact (promoted_contact_id, from_contact_id) at the survivor. Reached only from relinkContactReferences inside the merge, whose mergePair holds both contacts writable. A row probe on each lead would be the wrong test: it would refuse the merge over leads a colleague owns and leave them naming an archived contact",
	"internal/modules/contacts:HandOverOwnerPrivateTx":              "the member handover's move of a departed member's owner-private contacts and companies. A row probe would refuse every row: an owner-private row is visible to its owner alone, and the owner has left. It is admitted instead by the user_admin update grant (auth.Require here), the member-admin ceiling and row lock the handover takes first (identity.AdmitMemberHandover), auth.EnsureAssignee on the receiver, and a check under that lock that the owner left. The rows stay owner-private, now to the receiver",
	"internal/modules/contacts:handOverPrivateRow":                  "the per-row write of HandOverOwnerPrivateTx, split for length; reached only from it and admitted the same way",
	"internal/modules/contacts:ClaimRecord":                         "taking ownership of a record nobody owns. EnsureWritable would be the WRONG test and would refuse the write this exists to make: an unowned row is nobody's to change (writescope.go reads it as unownedIsNobodys), so a write probe answers no for exactly the rows a claim is for. The right gate is auth.EnsureClaimable — visible, and unowned or already the caller's — which storekit.ClaimOwnership takes on the locked row before it writes, together with the object grant through auth.Require at this entry point",
	"internal/modules/contacts:stampLeadRoutedTx":                   "the routed_at stamp that runs inside a claim or an assignment, on the SAME transaction and the SAME row its caller has already gated: the claim path through EnsureClaimable inside ClaimOwnership, the assignment path through ensureLeadUpdateAuthority. A second probe here would ask a different question from the act that authorized it — and for the claim path it would be the wrong one, refusing the unowned lead the claim is taking on. It locks the row LiveOnly and stamps only a lead that never had an owner",
	"internal/modules/privacy:redactIntroductionRequests": "a SELECT ... FOR UPDATE, not a mutation: it holds the erased contact so an ask created " +
		"under introductions.lockNamedContacts cannot land between this scrub's snapshot and its " +
		"commit. The extractor reads the locking SELECT as a write to `contact`; the row is never " +
		"changed here. A write probe would also be the wrong test on EITHER caller — the Art. 17 " +
		"erasure a human asked for, and the clock-driven retention anonymize, are both system " +
		"cleanup rather than a caller's write, and respecting a caller's grants would leave " +
		"standing the prose each exists to clear",
	"internal/modules/deals:ReofferClose":   "puts a close for silence back on its owner's Home. It runs only as the system principal behind auth.RequireSystem, for the stakeholder backfill that proved the close wrong, and it changes the correction's own receipt, not what the deal says. A row probe on the deal would leave a close the owner cannot otherwise write on without its offer",
	"internal/modules/deals:reofferCloseTx": "the transaction of ReofferClose, decided the same way: system-only, and the deal's own columns are untouched",
	"internal/modules/deals:HoldClosingOccurrenceTx": "a SELECT ... FOR SHARE, not a mutation. " +
		"It takes the deal's row lock so the closing it answers cannot move before its caller " +
		"writes a review against it — the extractor reads the locking SELECT as a write to " +
		"`deal`, and the row is never changed. A write probe would be the wrong test and a " +
		"stricter one: writing a review creates an ACTIVITY, gated on activity:create, and " +
		"requiring write authority over the DEAL would refuse a colleague who may perfectly well " +
		"say what they thought of an outcome they watched. The object grant is taken here through " +
		"auth.Require(deal, read), and the row scope by the reader itself",
	"internal/modules/deals:lockedAcquisitionSource":      "a SELECT ... FOR UPDATE, not a mutation. It takes the deal's row lock and re-reads one column so the acquisition-source decision is made on a value that cannot move before the write; the extractor reads the locking SELECT as a write to `deal`. A second probe would ask the same question its only caller has already asked: dealUpdatePatch runs inside updateDealInTx, which takes auth.EnsureWritable on this exact row, on this transaction, before the patch is built. Taking the lock HERE rather than leaving it to the patch is the point — the unlocked read the caller already did is fine for an audit before-image and not fine for deciding what may be assigned",
	"internal/modules/contacts:PromoteOwnCapturedContact": "the mailbox owner publishing a contact their own capture made. A row probe would be the WRONG test and a wider one: EnsureWritable answers \"may this caller edit this record\", which a write grant or a team scope satisfies — and neither is authority to publish somebody else's private correspondence. Capture privacy is the importing user's alone and does not yield to row scope (auth/rowscope.go), so the row test here is OWNERSHIP, and it is in the UPDATE's own predicate (owner_id = the authenticated principal) where nothing can route around it. A miss is ErrNotFound rather than a permission error, because existence is what the boundary hides. The object grant is still taken, through auth.Require",

	// Rows chosen by a CLOCK, not by a caller. A row-scope probe would narrow
	// each sweep to whichever seat's rows the running principal could write and
	// leave every other subject's record untouched — for retention that is the
	// storage-limitation failure the pass exists to prevent, and for the rest it
	// would make a hygiene pass silently partial.
	"internal/modules/privacy:AnonymiseContacts":            "an owner destroying the contacts their own mailbox is the only reason the CRM knows. A row-writability probe would ask the wrong question: the record IS workspace-visible — that is the defect being undone — so the probe would pass for any seat and prove nothing. What confines this is the SELECTION: capture.SelectPurgeableContactsTx admits a contact only when every live address matches the caller's own rule, no deal links them, and no other seat imported their mail, and contacts.CaptureMintedForSeatTx keeps only those capture made for the caller that nobody worked on since. The caller is checked for being a contact at the entry point above",
	"internal/modules/privacy:anonymiseOneContact":          "the per-contact half of AnonymiseContacts, on its own transaction; the same reasoning and the same selection govern it",
	"internal/modules/privacy:anonymizeContact":             "the retention engine anonymizes a contact in place because their retention clock expired, under a policy that names the table. The subject is chosen by age; there is no caller asking for this row and no authority to test beyond the policy itself",
	"internal/modules/privacy:anonymizeLead":                "the lead half of the same retention pass, chosen the same way",
	"internal/modules/privacy:archiveDeal":                  "the deal half of the same retention pass: a deal past its window is archived because of when it closed, not because somebody asked",
	"internal/modules/privacy:archiveLead":                  "the lead half of the same retention pass, archiving instead of anonymizing: an unconverted lead past its window is archived because of its age, not because somebody asked",
	"internal/modules/contacts:widenTx":                     "the one spelling of moving a contact from its owner to the workspace, shared by the verdict promotion, the reply promotion and the owner's own publish. A row probe fails here for the reason each caller's entry gives: the row is owner-scoped, which platform/auth reads as capture privacy and refuses to every principal but its owner. It decides nothing by itself — the caller names which recorded narrowings it may end and, where the authority is a seat's, pins owner_id in the same statement — and the UPDATE matches no row when the record has already moved",
	"internal/modules/contacts:adoptOwnerlessTx":            "gives a contact that has no owner the seat that retracts it, so narrowing leaves it readable by that seat alone. Reached only from RetractCaptureOnlyContactTx, whose own entry gives the authority; it matches no row once the contact has an owner",
	"internal/modules/contacts:narrowTx":                    "the one spelling of moving a contact from the workspace to its owner, recording why. Reached only from RetractCaptureOnlyContactTx, whose own entry below gives the authority; it matches no row once the record has moved",
	"internal/modules/contacts:PromoteOnReplyTx":            "publishes a contact when the address answers mail somebody here sent. A row probe fails for the reason promoteIfWorkspaceScoped gives — the row is owner-scoped. What confines it is its statement: only a row recording outbound_no_answer, which a qualifying reply to any seat makes false (capture.AddressAnsweredTx, re-read by its caller in the same transaction). The object grant is taken through auth.Require",
	"internal/modules/contacts:EndConfidentialityHoldTx":    "ends a confidentiality hold capture placed, by publishing the contact or keeping it the owner's as outbound_no_answer. A row probe fails for the reason PromoteOnReplyTx gives, since the row is owner-scoped. What confines it is its statement and its caller. The statement matches only a live row still recording confidentiality_hold. The caller first takes the hold locks of the contact's addresses and their threads and share-locks their messages, thread verdicts and ledger rows (capture.LockHoldEvidenceTx); capture's writers that insert a held message or open or answer a thread question take the same locks. It then locks the contact with LockConfidentialityHeldTx, which admits only a contact capture made, and re-reads every address's ledger rows and every live message's hold under those locks (ConfidentialityReleasableTx). The object grant is taken through auth.Require",
	"internal/modules/contacts:renarrowTx":                  "replaces one recorded narrowing reason with another on an owner-scoped row, without changing who reads it. Reached only from EndConfidentialityHoldTx, whose own entry gives the authority; it matches no row once the reason has moved",
	"internal/modules/contacts:LiftAutomaticMarkTx":         "ends a vendor mark the sender check set when the workspace has written to the contact. A row probe fails for the reason PromoteOnReplyTx gives, since the row may be owner-scoped. What confines it is its statement and its caller. The statement matches only a row whose mark the verdict actor set, so a mark a human set matches nothing. The caller locks the contact with LockAutomaticMarkTx, re-checks that the address is still a live address of that contact, and decides on evidence filed under it, all in the same transaction. The object grant is taken through auth.Require",
	"internal/modules/contacts:archiveContactRows":          "the one spelling of archiving a contact inside a transaction, and its THREE callers take their authority differently rather than sharing one probe. ArchiveContact takes auth.EnsureWritable on the row at its entry point, which is the human path. The lead demotion took it on the LEAD, which is the act that authorizes unwinding the contact a promotion created. RetractCaptureOnlyContactTx cannot take one at all — see its own entry below — and states why. A probe here would be the wrong shape for the third and redundant for the first two, and moving it here would refuse the retraction outright",
	"internal/modules/contacts:RetractCaptureOnlyContactTx": "the mirror of promoteIfWorkspaceScoped above, and a row probe fails for the same reason: the row is owner-scoped, which platform/auth reads as capture privacy — invisible to every principal but its owner — so EnsureWritable answers no for exactly the rows this withdraws. It runs under the confidentiality verdict's system principal with no human behind it. What confines it is the SELECTION and its own predicate: capture.ContactsOrphanedByPrivacyTx admits only a contact whose every thread with this seat is held personal, and the statement here then refuses anything a human created, a human has edited or published, or another seat owns. It deliberately does NOT refuse a record the SENDER verdict promoted: that promotion is another machine's guess with no human behind it, and treating it as protection let the earlier of two machine answers outrank the later one — a private medical correspondent stayed visible to a whole workspace on nothing but the order two passes ran in. A promoted record is narrowed back to its owner before the archive, because an archived workspace row is still listable by anyone asking for archived ones. It archives rather than destroys, landing the same audit row a human's archive would",
	"internal/modules/deals:SweepWorkspace":                 "the close-date hygiene pass reads every open deal in the workspace and corrects or stages the ones whose expected close has gone stale. It runs as the workspace's own system principal with no human behind it, and narrowing it to one seat's rows would leave every other rep's forecast uncorrected while the sweep reported success",
	"internal/modules/deals:settleMember":                   "the per-deal half of that same pass, and it carries the exception for the same reason: it assesses ONE member of the frozen eligible set and hands the write to correct/apply, which locks the row and re-verifies the deal is still open before patching. The pass is the unit of authority here, ratified above; a seat probe on the individual member would narrow the sweep to whoever happened to own that deal and silently leave the rest of the pipeline uncorrected",
	"internal/modules/deals:downgradeAndReview":             "the 🔻 tier of that same pass, split out of correct only so each tier's body reads on its own. Same authority and same reason as settleMember above: it runs under the workspace's system principal with no seat to narrow to, and the write it makes goes through apply, which locks the deal row and re-verifies the deal is still open. Note the UNDO of what this writes does take a row probe — RevertCorrection calls auth.EnsureWritable, because a contact taking a machine's change back is acting as themselves and must own the record they are changing",

	// The shared fill, probed by BOTH of its callers rather than by itself.
	// ApplySiteContactFields takes EnsureWritableLive and SKIPS an out-of-scope
	// match (staging a lead instead); the vCard import takes the same probe and
	// REPORTS the skip on that card's own row of the report. The two answers
	// are different because the surfaces are — a site read must not abort a
	// whole page over one employee, and an import must not silently omit a
	// card — and a probe inside the shared writer could only give one of them.

	// Capture. A colleague's mail must reach the record it is about, which is
	// the case the access model deliberately keeps open: Rep B emailing Rep A's
	// company still captures, links, and enriches what the message evidences.
	// Gating these on write authority over the incumbent would silently fork the
	// record — a second contact or company for the same human — which is worse
	// for Rep A than the write it would have prevented.
	"internal/modules/contacts:writeCompanyColumn":            "the cold-start writer's per-column half, reached only from applyColdStartTx and bounded by the same accepted proposal",
	"internal/modules/contacts:applyUnclaimedCompanyColumn":   "the fill arm of writeCompanyColumn, reached only through it, so the proposal that bounds one bounds the other. Newly visible to this census rather than newly unprobed: its statements sit in a package-level table, which the index could not read until it folded them",
	"internal/modules/contacts:setCompanyColumn":              "the company form's per-column half, reached only from writeCompanyFields. Its authority is taken two frames up in resolveOrCreateAnchor — auth.EnsureWritable on the anchor, after anchorCompany has resolved it live and locked it FOR UPDATE for the rest of the transaction. Newly visible for the same reason applyUnclaimedCompanyColumn is",
	"internal/modules/contacts:writeCompanyAddress":           "the address half of the three single-string column writers, reached only from writeCompanyColumn, applyUnclaimedCompanyColumn and setCompanyAddress, so the probe each of their callers takes bounds it too",
	"internal/modules/contacts:setCompanyAddress":             "the company form's address half of setCompanyColumn, reached only through it, and bounded by the same anchor probe in resolveOrCreateAnchor",
	"internal/modules/contacts:rewriteFullNameTx":             "the one statement under the display refresh above and under the signature apply. The refresh is reached only from the scheduled repair as the system principal. The signature apply has already asked auth.Require and held the subject live in applySignature before it calls here. Either way only a display name capture or the enrich pass chose is replaced, and a name a colleague typed is never touched",
	"internal/modules/contacts:RefreshDisplayNameTx":          "puts a name the record's own first_name and last_name already carry onto its display, for contacts that learned the name before the display followed it. Reached only from the scheduled repair, which runs as the system principal, so there is no caller whose authority a row probe could take. It writes one column to one value the row already holds elsewhere — no new fact enters the record — and only where displayNameIsStaleTx says the display is still capture's guess and does not already name both halves, which is the guard that matters here rather than who is asking",
	"internal/modules/contacts:RepairInitialsDisplayNameTx":   "shows an initials-only address's local part in place of the \"Dv\" capture guessed from it. Reached only from the initials data task, which runs as the system principal, so there is no caller whose authority a row probe could take. It writes one column to the local part of an address the contact already holds, and only where captureGuessedDisplayNamesTx says the name is still capture's and every readable stored original of the mails linked as the contact was created shows its header gave the address no name",
	"internal/modules/contacts:touchContact":                  "stamps updated_at on a contact a LinkedIn match just resolved, so the row's own change is visible to anything reading it. Reached only through writeLinkedInHandle below, on the two decided paths that each hold the contact first — the human apply and the automatic confirm",
	"internal/modules/contacts:writeLinkedInHandle":           "puts a confirmed connection's profile URL on the contact, the one write a LinkedIn match makes to a contact. Both decided paths reach it through confirmMatchWriteTail, and each HOLDS the contact through auth.HoldWritableLive before it does: the human apply at applyLinkedInMatchInTx's top, the automatic confirm at confirmOneMatch's. Extracting the shared tail put confirmMatchWriteTail between those holds and this write, so the walk's one-level suppression no longer sees the guard a frame further up — the same shape touchContact above is exempt for",
	"internal/modules/contacts:completeContactName":           "the fill above, with its result returned rather than recorded on a capture result — the same statement under the same predicate, extracted so the calendar path can reuse it instead of writing a second one. Everything said of fillMissingContactName holds here and is the reason it is exempt: it completes columns that are null, and replaces a display name only where no contact has ever set one",
	"internal/modules/contacts:FillParticipantNamesTx":        "names the contacts one meeting's attendee rows resolved to, from the name the invitation gave them. Reached from the capture transaction through a compose-wired seam, where the authority is the connector's own grant taken at sync, and from the name-recovery pass, which runs as the system principal. It writes only through completeContactName above, so the completion-not-overwrite guarantee is the same one",
	"internal/modules/contacts:fillContactNameFromAttendance": "the other ordering of that same fill: one contact, named from the newest invitation that named them, run by the cohort repair after it has promoted their attendee rows. Same statement, same predicate, same reason",
	"internal/modules/contacts:PromoteContactCohortTx":        "the cohort repair, which files a contact's already-captured mail and meetings under them and now also completes their name from the invitations they were on. It runs as the system principal on a schedule, so there is no caller whose authority a row probe could take; every write it reaches is either a link (nothing on the contact itself) or the name completion above, under that function's own predicate",
	"internal/modules/contacts:RepairContactCohort":           "the transaction wrapper around it, for the same reason",
	"internal/modules/contacts:PromoteHeldContactCohortTx":    "the same repair for a caller that already locked or wrote the contact, for the same reason",
	"internal/modules/contacts:promoteCohortTx":               "the body both repair entry points share, for the same reason",

	// Merges and sweeps whose authority is taken once, at the top.
	"internal/modules/projects:recordPhaseTransition":            "one project phase move, written for two callers whose authority is taken differently: AdvanceProject probes the project itself, and the won-deal delivery start took it on the DEAL — ensureProjectAttachable demands write authority over the project at the moment a deal is bound to one, which is the act that later authorizes advancing its phase. That is a real gate this walk cannot see, because it ran in a different function on a different record",
	"internal/modules/projects:StartDeliveryForWonDeal":          "moves a won deal's project into delivery, from the deal's own close. The authority is the DEAL's and was taken there; binding the deal to the project earlier demanded write authority over the project through ensureProjectAttachable, which is what makes this move authorized without a second probe on a record the closing caller may not own",
	"internal/modules/contacts:applyEvidenceFieldsWithOverwrite": "the company evidence writer, reached from three paths that each take the probe before calling it: the cold-start accept (gateResolvedColdStartTarget, on the company the URL resolved to), Enrich, and the site-read confirmation",

	"internal/modules/contacts:writeLeadScoreTx":         "The scoring writer follows the caller’s live row probe. RecomputeLeadScore treats an archived lead as a no-op, manual edits require a live row, and repairLeadTouchesTx checks EnsureWritable before locking. Merge and system corrections hold the affected rows before recomputing.",
	"internal/modules/contacts:recomputeUnderOverrideTx": "The override branch is called only from writeLeadScoreTx under the same caller-held lead lock and write authority.",

	"internal/modules/deals:sweepWorkspace":           "the close-date sweep's inner pass, reached only from SweepWorkspace",
	"internal/modules/deals:correct":                  "one close-date correction inside that sweep",
	"internal/modules/deals:apply":                    "the correction's write, reached only from correct",
	"internal/modules/privacy:anonymizeContactRecord": "the retention engine's contact write, reached only from the pass that selected the row by its expired clock",
	"internal/modules/privacy:anonymizeLeadTwins":     "the same pass's lead half",
})

// writeAuthorityVocabulary derives the spellings that answer "may this caller
// CHANGE this row" from platform/auth itself, rather than restating them.
//
// Every one of them funnels through ensureWriteAuthority or renders
// writeAuthorityPredicateAs, so that reachability IS the definition, and a
// ninth spelling added to that package is honoured by this gate the day it
// lands. A restated list would go stale silently, and staleness here looks
// exactly like a clean tree.
func writeAuthorityVocabulary(t *testing.T) map[string]bool {
	t.Helper()
	files := tierFiles(t, filepath.Join("internal", "platform", "auth"))
	bodies := map[string]*writeAuthorityFn{}
	for _, src := range files {
		for _, decl := range src.File.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			info := &writeAuthorityFn{calls: map[string]bool{}, requires: map[string]bool{}}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				switch n := node.(type) {
				case *ast.Ident:
					info.calls[n.Name] = true
				case *ast.SelectorExpr:
					info.calls[n.Sel.Name] = true
				}
				return true
			})
			bodies[fn.Name.Name] = info
		}
	}
	vocab := map[string]bool{}
	for name := range bodies {
		if !ast.IsExported(name) {
			continue
		}
		if reachesWriteAuthorityCore(bodies, name, map[string]bool{}) {
			vocab[name] = true
		}
	}
	// Fail loudly rather than reporting every writer as unguarded: a collapsed
	// vocabulary would make this gate scream about the whole tree, which reads
	// as a broken gate and gets waived wholesale.
	if !vocab["EnsureWritable"] {
		t.Fatalf("the write-authority vocabulary derived from platform/auth is %v, which does not "+
			"contain EnsureWritable — the derivation has lost its source", vocab)
	}
	return vocab
}

// reachesWriteAuthorityCore walks platform/auth's own call graph to the two
// functions that ARE the write question.
func reachesWriteAuthorityCore(fns map[string]*writeAuthorityFn, name string, seen map[string]bool) bool {
	if seen[name] {
		return false
	}
	seen[name] = true
	info, ok := fns[name]
	if !ok {
		return false
	}
	if info.calls["ensureWriteAuthority"] || info.calls["writeAuthorityPredicateAs"] {
		return true
	}
	for callee := range info.calls {
		if reachesWriteAuthorityCore(fns, callee, seen) {
			return true
		}
	}
	return false
}

func TestEveryWriteToAShareableRecordReachesAWriteAuthorityProbe(t *testing.T) {
	t.Parallel()
	defer writesWithoutARowProbe.AssertAllMatched(t)

	tables := shareableTables(t)
	pkgs := readOnlyWriteAuthorityIndex(t)
	vocab := writeAuthorityVocabulary(t)

	subjects := 0
	// One verdict per package and function name. The index holds a view per
	// receiver and merges the package-level bucket into each, so a name reachable
	// from several receivers is judged repeatedly; reporting each pass would bury
	// the real findings under copies of themselves. A function guarded under ANY
	// view is guarded — the probe is in its body either way.
	judged := map[string]bool{}
	guarded := map[string]bool{}
	type finding struct{ dir, name, written string }
	var findings []finding
	for dir, byReceiver := range pkgs {
		// Every writer is judged, not only the entry points. A function is
		// suppressed ONLY when a caller of it in the same package is itself a
		// judged writer that IS guarded — then the probe genuinely runs before
		// this write, and reporting the helper too would ask for a second
		// waiver where there is one decision. Skipping every called function
		// outright would be a hole: `UpdateContact` on the store shares its name
		// with the HTTP handler that calls it, so a name-based roots filter
		// dropped the real store method out of the census entirely.
		views := writeAuthorityViews(byReceiver, tables, vocab)
		guardedCallers := guardedCallersIn(views)
		for _, view := range views {
			for name := range view.fns {
				if guardedCallers[name] {
					continue
				}
				written := view.written[name]
				if len(written) == 0 {
					continue
				}
				key := dir + ":" + name
				if view.probed[name] {
					guarded[key] = true
				}
				if judged[key] {
					continue
				}
				judged[key] = true
				subjects++
				findings = append(findings, finding{dir, name, strings.Join(dedupe(written), ", ")})
			}
		}
	}
	for _, f := range findings {
		if guarded[f.dir+":"+f.name] || writesWithoutARowProbe.Waived(t, f.dir+":"+f.name) {
			continue
		}
		{
			dir, name, written := f.dir, f.name, f.written
			t.Errorf("%s: %s changes %s and reaches no write-authority probe — a mutation of a "+
				"shareable record takes auth.EnsureWritable/EnsureWritableLive/WritableBy on the row "+
				"before writing it, or the exception is ratified in writesWithoutARowProbe with the "+
				"reason a row probe would be wrong there",
				dir, name, written)
		}
	}
	if subjects < wantMinimumShareableWriters {
		t.Fatalf("only %d writers of a shareable record found in %s, want at least %d — the extractor "+
			"has lost its source and this gate is reporting a clean tree it never read",
			subjects, modulesDir, wantMinimumShareableWriters)
	}
}

// TestNoMutationOfAShareableRecordHidesItsTableFromThisGate is the tripwire
// under the census. Every mutation in the module tree names its table as a
// literal today, which is what lets the parsing above be exact; a table
// assembled at run time would fall out of the census silently, and silence is
// indistinguishable from safety.
func TestNoMutationOfAShareableRecordHidesItsTableFromThisGate(t *testing.T) {
	t.Parallel()
	for dir, byReceiver := range readOnlyWriteAuthorityIndex(t) {
		for _, fns := range byReceiver {
			for name, info := range fns {
				for _, stmt := range info.dynamicWrite {
					t.Errorf("%s: %s mutates a table this gate cannot name (%q) — every mutation in the "+
						"module tree spells its table as a literal, which is what makes this census exact. "+
						"Teach mutatedTables to resolve the target rather than letting the write fall out "+
						"of the gate's sight", dir, name, stmt)
				}
			}
		}
	}
}

// guardedCallersOf names the functions whose write is already answered for: EVERY
// caller of them in the package writes a shareable record and reaches a
// write-authority probe. The probe then runs before this write on every path
// that reaches it, so the helper is covered rather than exempt.
//
// It has to be every caller, not any. Suppressing on one guarded caller is how a
// helper reached by a probed wrapper AND by an unprobed path reads as safe: the
// wrapper answers for the write, and the other path walks straight past it.
// PromoteCompanyNameTx was exactly that shape — its wrapper took the probe while
// compose called the Tx form directly on both of its real paths.
//
// A helper with any caller that does NOT write, or does not reach a probe, stays
// in the census, which is the point.
func guardedCallersOf(byReceiver map[string]map[string]*writeAuthorityFn,
	tables map[string]bool, vocab map[string]bool,
) map[string]bool {
	return guardedCallersIn(writeAuthorityViews(byReceiver, tables, vocab))
}

// guardedCallersIn is guardedCallersOf over views already judged, so the census
// walks each function's reach once for both questions.
func guardedCallersIn(views map[string]writeAuthorityView) map[string]bool {
	known := map[string]bool{}
	for _, view := range views {
		for name := range view.fns {
			known[name] = true
		}
	}
	callers, guardedBy := map[string]int{}, map[string]int{}
	for _, view := range views {
		for name, info := range view.fns {
			for callee := range info.calls {
				if !known[callee] || callee == name {
					continue
				}
				callers[callee]++
				if view.probed[name] {
					guardedBy[callee]++
				}
			}
		}
	}
	covered := map[string]bool{}
	for name, total := range callers {
		if total > 0 && guardedBy[name] == total {
			covered[name] = true
		}
	}
	return covered
}

// writeAuthorityView is one receiver's visible functions, each judged once: the
// shareable tables it reaches a write of, and whether such a writer reaches a probe.
type writeAuthorityView struct {
	fns     map[string]*writeAuthorityFn
	written map[string][]string
	probed  map[string]bool
}

func writeAuthorityViews(byReceiver map[string]map[string]*writeAuthorityFn,
	tables map[string]bool, vocab map[string]bool,
) map[string]writeAuthorityView {
	views := make(map[string]writeAuthorityView, len(byReceiver))
	for recv := range byReceiver {
		visible := visibleWriteAuthorityFns(byReceiver, recv)
		view := writeAuthorityView{fns: visible, written: map[string][]string{}, probed: map[string]bool{}}
		for name := range visible {
			written := writtenTablesUnder(visible, name, tables, map[string]bool{})
			view.written[name] = written
			view.probed[name] = len(written) > 0 && reachesWriteAuthorityProbe(visible, name, vocab, map[string]bool{})
		}
		views[recv] = view
	}
	return views
}

var (
	readOnlyWriteAuthorityIndexOnce  sync.Once
	readOnlyWriteAuthorityIndexValue map[string]map[string]map[string]*writeAuthorityFn
)

// readOnlyWriteAuthorityIndex is built once and shared: read it, never change
// it. The spelling gate marks preview admissions on its own copy.
func readOnlyWriteAuthorityIndex(t *testing.T) map[string]map[string]map[string]*writeAuthorityFn {
	t.Helper()
	readOnlyWriteAuthorityIndexOnce.Do(func() {
		readOnlyWriteAuthorityIndexValue = writeAuthorityIndex(t, shareableTables(t))
	})
	if readOnlyWriteAuthorityIndexValue == nil {
		t.Fatal("the write-authority index was not built: the gate that built it first reports why")
	}
	return readOnlyWriteAuthorityIndexValue
}

// writtenTablesUnder collects the shareable tables a function changes, its
// same-package callees included.
func writtenTablesUnder(fns map[string]*writeAuthorityFn, name string,
	tables map[string]bool, seen map[string]bool,
) []string {
	if seen[name] {
		return nil
	}
	seen[name] = true
	info, ok := fns[name]
	if !ok {
		return nil
	}
	var out []string
	for table := range info.writes {
		if tables[table] {
			out = append(out, table)
		}
	}
	for callee := range info.calls {
		out = append(out, writtenTablesUnder(fns, callee, tables, seen)...)
	}
	return out
}

// reachesWriteAuthorityProbe answers whether the function, or anything it calls
// in the same package, asks the write question.
func reachesWriteAuthorityProbe(fns map[string]*writeAuthorityFn, name string,
	vocab map[string]bool, seen map[string]bool,
) bool {
	if seen[name] {
		return false
	}
	seen[name] = true
	info, ok := fns[name]
	if !ok {
		return false
	}
	// A probe is recorded as a probeSite rather than as a plain call edge, so
	// this reads the site list; info.calls never names one.
	for _, site := range info.probes {
		if vocab[site.spelling] {
			return true
		}
	}
	for callee := range info.calls {
		if reachesWriteAuthorityProbe(fns, callee, vocab, seen) {
			return true
		}
	}
	return false
}

// dedupe collapses a table named by several statements in one function.
func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}
