// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind shape H2

package gates

// A path that changes a shareable record probes for write authority rather than
// for visibility, because a manual record grant is asymmetric between read and
// write.
//
// The class this closes is one column that nothing read. record_grant.access
// has always carried two levels and the schema has always said "write satisfies
// read", but the only consumer was the visibility arm in platform/auth, which
// matches any live grant by design — correctly, since a `read` share must let
// its holder open the record. Every mutation then gated on that same arm, so a
// `read` share was a licence to write, silently, while the sharing screen told
// the user it was not. It was not one call site: it was thirty-odd, in nine
// modules, each of them individually defensible.
//
// What the gate asks, in three derived steps:
//
//   - the VOCABULARY is platform/auth's own shareableTables — the closed set a
//     grant can name, and therefore the only tables where the two authorities
//     can differ at all. A table that becomes shareable widens this census
//     without anyone remembering to; a table that never was (a list, a saved
//     view) is out of scope because its visibility already IS its write
//     authority.
//   - the SITES are every row probe in internal/modules naming one of those
//     tables, from inside a function that MUTATES: it reaches the storekit write
//     shape, or it sits under an entry point that took auth.Require(update|
//     delete) on anything at all. Both are read out of the tree, so a new store
//     inherits the obligation.
//   - the OBLIGATION is that the probe is one of the write-authority spellings.
//     Object admission does not count and is not consulted: every site this gate
//     was written for already held auth.Require(…, ActionUpdate) and mutated on
//     a `read` share anyway — a gate that accepted it would read green over the
//     defect it exists for.
//
// One probe family is outside the census: auth.EnsureLinkTarget and its
// attach-direction twin auth.EnsureAttachTarget. They ask whether the caller
// may put this record in a row. Naming a record you can see from your own row
// needs read. Hanging a child row onto a record needs write authority over it,
// which EnsureAttachTarget asks. Which callers of the read
// probe may stay on it is attachauthority_test.go's census, not this one.
//
// The LIST predicates (auth.ScopeClauseFor, auth.VisiblePredicate) are IN the
// census, and that is a correction rather than a flourish. A first draft left
// them out on the reasoning that a mutation's row gate is a single-row probe
// and the write-path sites holding one are conflict reads about a rival row.
// Review found the counterexample inside this gate's own tier: the contracts
// module owns no owner_id, derives its whole row scope from its anchor through
// a rendered clause, and used that ONE clause as the gate in front of every
// patch, archive, status change, cancellation and renewal — so the list
// predicate WAS the mutation's row gate, and the exclusion read green over it.
//
// The tier is internal/modules, for the reason composerowscope_test.go gives
// for choosing the opposite one: a module store owns its table and is the last
// line in front of the write, which is a different question from a compose read
// model pointing at somebody else's record. Bringing compose under this gate is
// its own change with its own evidence.
//
// Exceptions are explicit, keyed by "package-dir:FuncName", each with the
// rationale that ratified it; a reasonless or stale waiver fails.

import (
	"go/ast"
	"go/token"
	"maps"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const (
	// shareableVocabularyPkg holds shareableTables — the closed set of tables a
	// manual grant can name, and so the only tables where write authority and
	// visibility can disagree.
	shareableVocabularyPkg = "internal/platform/auth"

	// wantMinimumWriteProbes guards the way this gate fails silently: an
	// extractor that stops recognising probes finds no sites and reports
	// nothing, which is indistinguishable from a clean tier. It counts DISTINCT
	// sites — the walk reaches each one once per ancestor, so counting the raw
	// list would put the number five times higher and let a collapse to four
	// real probes sail past. Fifty-nine stand today; the floor sits well below
	// that, so removing a mutation stays an ordinary change and only a collapse
	// is a finding.
	wantMinimumWriteProbes = 20
)

// readAuthorityOnAWritePath ratifies a mutating path that probes a shareable
// record for VISIBILITY rather than for write authority. Each entry says what
// the probe is actually deciding, because that is always the answer: the probe
// is not this mutation's own row gate.
var readAuthorityOnAWritePath = gatekit.Waive(map[string]string{
	"internal/modules/deals:readCloseDateStanding":            "Reads who set the close date and writes nothing. The close-date sweep reads it again under its row lock to see that its evidence stands; the write there is admitted by ownerAllows.",
	"internal/modules/contacts:settleChosenContact":           "Asks whether the colleague who picked the contact may still see it, so a held message is never filed on a hidden one. Filing links the message and changes no contact; the account is saved on it only after EnsureWritable, through mayChangeTx.",
	"internal/modules/contacts:ChosenContact":                 "Asks whether a member may see the contact they picked, so a hidden one is never filed on. It changes no contact; whether they may save an account on it is asked separately through EnsureWritable.",
	"internal/modules/deals:attachStageMedian":                "Reads a statistic of other won deals into the response only. The caller holds the write gate on the current deal.",
	"internal/modules/contacts:callerScopeClause":             "the company name search behind a link suggestion adds the caller's row scope to a read-only candidate query, so a hidden company never appears; it changes no company",
	"internal/modules/activities:withOvernightEvidence":       "The returning activity is enriched after a write. The deal is read only to verify the task filing and owner, and the operation never changes the deal.",
	"internal/modules/chatlinks:deliverMessenger":             "the CRM record supplies context only; the writer records the caller's private send receipt and changes no company, deal or project",
	"internal/modules/chatlinks:MessengerTeam":                "the record's readable assignments supply recipients; personal identity bindings change no company, deal or project",
	"internal/modules/chatlinks:visibleLinkSlugs":             "Asks whether a channel name belongs to a link on a deal or project the caller may read, so the create neither copies nor discloses a hidden one. The write is the new link on the caller's own record, gated by requireRecordUpdate; no linked record changes.",
	"internal/modules/chatlinks:prepareAttempt":               "the CRM record supplies context only; the writer reserves a private send receipt and changes no company, deal or project",
	"internal/modules/deals:readReadableBuyer":                "Reads the offer's buyer company names under the caller's company scope before a send freezes them or a render prints them. It decides whether the offer's own operation may proceed, and no company changes.",
	"internal/modules/contacts:memberMayReadTx":               "Asks whether some member of a shared mailbox's reader team may see the contact or lead before the mail is filed under it. Filing shared mail where its readers can find it is a read decision about the mail, and the record itself does not change.",
	"internal/modules/contacts:visibleCompanyDomainsTx":       "Asks whether the caller may see an employer before the import test run reads its domains for the duplicate check. It decides what the batch is told, and no company changes.",
	"internal/modules/contacts:ownerSeesCompanies":            "Asks whether the contact's OWNER may open the two companies an employer question names, so the card never shows them a name they could not read. It narrows what is staged; the accept writes through EnsureLinkTarget and the relationship writers, and no company changes.",
	"internal/modules/activities:declineEveryOfferedDeal":     "Leaves a deal the caller cannot see out of \"none of them\", so the answer neither declines nor names it. Each deal it keeps is declined through declineDealTx, which asks EnsureChangeable before it marks a link; this probe changes no deal.",
	"internal/modules/activities:counterpartyRows":            "A reply reads contact addresses to check its recipient. It writes the outgoing activity and delivery without changing the contact.",
	"internal/modules/activities:ownCompanyTestScopes":        "Read scopes classify a meeting counterparty; the only possible mutation is on the activity. No company is changed.",
	"internal/modules/activities:ensureInContractCompany":     "Asks whether the caller may read the company's Documents list, as that list asks. The filing changes the document's contract, gated by ensureAttachmentParentWritable on the document's record and EnsureWritable on the contract's anchor; no company changes.",
	"internal/modules/activities:recipientContactsSQL":        "Names the contacts behind a scheduled message's To line when the row is read, and a move reads its row back. The name decides no write: the message changes behind its author's own read rule, and no contact changes.",
	"internal/modules/activities:recipientCompanySQL":         "Names the current employer of a contact on a scheduled message's To line when the row is read, and a move reads its row back. The name decides no write, and no company changes.",
	"internal/modules/activities:readableContactScope":        "Read scopes classify visible meeting participants. The outcome writer gates the activity separately and changes no contact.",
	"internal/modules/activities:ensureDraftAnchorVisible":    "Asks whether the caller may still see what a draft is about. The row that changes is the sender's own draft, behind the sender check of its path, and no record the draft points at changes.",
	"internal/modules/activities:withReadablePreviewSubjects": "Decides which recipients' records a send preview may name. The preview commits nothing, and no contact or lead changes; the send itself is gated at staging.",

	"internal/modules/contacts:LockInquiryLeadTx":          "holds the lead or contact a website inquiry names while its task is assigned, so the record and task lock in one order. Nothing on the record changes here; a lead owner change is gated in the assignment plan by auth.EnsureClaimable or auth.EnsureAssignable, and the visibility probe hides a record the caller cannot see",
	"internal/modules/contacts:LockInquiryContactTx":       "holds the lead or contact a website inquiry names while its task is assigned, so the record and task lock in one order. Nothing on the record changes here; a lead owner change is gated in the assignment plan by auth.EnsureClaimable or auth.EnsureAssignable, and the visibility probe hides a record the caller cannot see",
	"internal/modules/introductions:prepareAskRouteTx":     "the introduction writer names the contact and intermediary but changes neither. Create and Replace both write intro_request; the contact probes enforce disclosure, not authority to change either contact",
	"internal/modules/commissions:accrueTx":                "the accrual references the deal and the partner company on a new ledger row and changes neither. The probe admits an archived row, because a win archived before it is priced still earns, and it answers ErrNotFound only for a row that no longer exists. The only caller is the system accrual consumer",
	"internal/modules/activities:readableScope":            "Filters visible names in completion receipts and meeting rooms. Neither reader changes the linked records. WritableTasks separately controls Undo.",
	"internal/modules/privacy:sarRetainedCopySections":     "This pure subject-export query builder uses read predicates only in SELECT subqueries over the subject contact and lead twins. It performs no database writes, even when a notice caller builds its sections inside a write transaction. Domain mutations retain their own write gates.",
	"internal/modules/consent:holdReviewedContact":         "a source review writes the notice case, not the contact. When the answer records a meeting on the contact it takes auth.HoldWritableLive instead; this visibility probe only hides a contact the reviewer cannot see",
	"internal/modules/consent:sourceContactReadable":       "resolves the evidence a reviewer picks for a notice case. The row that changes is the notice case, behind the privacy-request gate; nothing on the contact changes",
	"internal/modules/consent:requireNoticeSourceRead":     "the contact page's source reads (NoticeSourceReviewsTx, ConfirmedNoticeSourceTx) write nothing. requireDSRAdmin takes its action as a parameter, so this walk reads the privacy_request admission as a possible write",
	"internal/modules/contacts:refuseParentBelow":          "reads the chosen parent's ancestors only to word the refusal of a cycle, and writes none of them. The edited company is gated by auth.EnsureChangeable in readCompanyToEdit",
	"internal/modules/initiatives:visibleRecords":          "narrows a pick or an exclusion to the records the caller may read. The row that changes is the initiative's, behind its own update gate and row scope; no lead or deal row changes",
	"internal/modules/initiatives:carriedDeals":            "a read: the deals promoted from member leads, under the reader's own row scope; no lead or deal row changes",
	"internal/modules/initiatives:memberRead":              "a read: the member list after a write, under the reader's own row scope. Nothing is written on a lead or deal",
	"internal/modules/contacts:OwnerAskableTx":             "asks whether a colleague may ASK about a record they cannot change; it writes nothing on the record. A handover's move passes auth.EnsureWritableLive as the owner on accept, and an edit access share passes auth.EnsureCanGrant as the owner",
	"internal/modules/deals:StakeholderSeats":              "names the committee a returned deal shows: its main contact on a board card, or its seats on the record. The read runs after a deal write only to describe the row the caller already changed, under the reader's contact scope; no deal or contact changes",
	"internal/modules/deals:pendingMappingsOf":             "narrows which lost deals a mapping count or apply page reads to those the operator may see. Each write then asks auth.EnsureWritable on the deal (writeMappedLossReason) and skips one the operator may not write",
	"internal/modules/deals:ListLegacyLossReasons":         "a read: the custom_field update gate names who may decide a mapping, and the deal scope clause narrows which lost deals' notes the list counts and shows. Nothing is written",
	"internal/modules/contacts:attachToSettledVerdict":     "checks visibility of a concurrently settled employer before writing an inferred employment edge; no company row changes",
	"internal/modules/contacts:employerDomainsVisible":     "filters read-only work-domain evidence; no company mutation occurs before the shared employer resolver",
	"internal/modules/contacts:previewDomainEmployerTx":    "read-only employer planning checks visibility; writes still pass the resolver and their mutation authority gates",
	"internal/modules/contacts:promotionEmployerFactsTx":   "reads whether the stored company can be an employment target; contact and relationship writes keep their own gates, and a company industry carry separately requires company update and EnsureChangeable",
	"internal/modules/contacts:EmployerNameMatchesTx":      "matches a visible company for an employment link; matching changes no existing company. New companies pass CreateCompanyTx and the edge passes contact write authority and link-target gates",
	"internal/modules/contacts:ensureCompanyAndEmployment": "checks whether a domain-matched company may be named before attaching a contact. It changes no company row; the inferred edge uses the capture employment writer and its existing contact and seat locks",

	"internal/modules/contacts:contactHoldsRefusal":            "asks whether the caller may SEE the contact that already holds a refused lead's key, so the 409 names it only to a caller who may read it. It changes no contact: the write it answers is the lead's, and that write is refused",
	"internal/modules/activities:mayDecide":                    "asks whether the caller may SEE the target the suggestion names, because the answer names it and a target the caller cannot read is a suggestion they cannot decide. It changes no target: the decision writes one suggestion row, after EnsureActivityWritable has asked for write authority over the message it belongs to. The queue read asks the same, to list only rows the caller may decide.",
	"internal/modules/activities:visibleTargetName":            "names a suggestion's target only when the caller may read it, for the queue read and the decision's answer. It changes no target; the decision's own gate is mayDecide.",
	"internal/modules/recordlinks:mayRemove":                   "asks whether the caller may SEE the record a link ends on, which decides whether the link is the caller's to know of. It changes no record on that end: the delete removes one link row, after the record the link starts on passed EnsureWritable. The list read asks the same to set removable.",
	"internal/modules/recordlinks:List":                        "the list read's own row gate on the record whose links it reads. It changes nothing; the gate reaches it because the read also answers removable through mayRemove.",
	"internal/modules/recordlinks:nameOtherEnd":                "decides whether a listed link's other end is the caller's to see, so the read leaves out a link to a record they cannot open. It changes no record.",
	"internal/modules/contacts:liveVisibleCompanies":           "the reader row scope over companies, which decides which company the lead's domain or name matches for this reader: the offer on a lead read, and the re-check under the link's lock that the requested company is still that match. It changes no company: the link writes only the lead's company_id",
	"internal/modules/contacts:scopeOrAllRows":                 "reached from the partner stage list's write echo, where it narrows which partners the returned count includes to those the caller may see. It changes no company or partner row",
	"internal/modules/contacts:linkLeadCompanyTx":              "asks whether the caller may SEE the company a lead is linked to, before any lock. It changes no company: the one write is the lead's company_id, and ensureLinkableCompany asks EnsureLinkTarget again under the lock",
	"internal/modules/activities:readGuestRows":                "the reader's contact row scope over the guests of a meeting a write returns, which decides only whether a guest is named by their contact or stays the invitation's name and address. It changes no contact, and the write's own gate is the activity's writable probe",
	"internal/modules/contacts:LinkCompanyContacts":            "asks whether the caller may SEE the company a batch links contacts to. It changes no company: each write is an employment edge anchored on the contact, whose create asks write authority over that contact and runs its own link-target probe on the company",
	"internal/modules/contacts:linkableContactClause":          "the reader row scope over contacts, composed with auth.WriteAuthorityClauseFor: the two probes EnsureWritableLive runs, as one clause for the candidate list and the batch alike. It changes no contact by itself: the batch's every edge create asks EnsureWritableLive over its contact before it writes",
	"internal/modules/contacts:ListLinkCandidates":             "a read: it asks the link's verbs only to offer no one to a caller the link would refuse, and asks whether the caller may SEE the company whose candidates it lists. It changes no company",
	"internal/modules/contacts:checkStagedEmployer":            "asks whether the decider may SEE the company a LinkedIn match card offers as employer, which is the product rule for that box. It changes no company: the write is an employment edge on the contact, whose create runs its own link-target probe on the company",
	"internal/modules/deals:suggestionVisibleClause":           "reads the company and cited evidence before deciding a suggestion; the company itself is unchanged, and existing-deal linking separately requires update authority on its locked target",
	"internal/modules/collections:recordArm":                   "the reader row scope over the record a tag suggestion names, which decides whether the caller may SEE the suggestion; it changes no record. Accepting or dismissing then asks auth.EnsureWritableLive on that record in the same transaction (openTagSuggestionForDecision) before anything is written",
	"internal/modules/activities:linkedCandidates":             "reads which contact, lead or company a written-about row is filed on, under the reader's row scope for that object, to name where Write email goes. It changes no record: it runs in the read-back of a write the caller already passed, and answers a target and an address the caller may read",
	"internal/modules/activities:resolveAuthorContacts":        "names the sender of rows a write returns by the one contact holding the stated address. It changes no contact; the object grant and row scope decide only whether the sender is named or stays an address",
	"internal/modules/activities:resolveChatSenders":           "names the sender of a one-to-one chat message a write returns by the one contact it is filed under. It changes no contact; the object grant and row scope decide only whether the sender is named or stays unnamed",
	"internal/modules/activities:readEmailPartiesOf":           "names the parties on rows a write returns. It changes no contact; the object grant and row scope decide only whether a party is named or stays an address, and the write's own gate is the activity's writable probe",
	"internal/modules/activities:hiddenProjects":               "decides which of the projects a filing names the caller may SEE, so a project out of their sight is shown unnamed and the undo refuses rather than leave a link it cannot remove. It changes no project; the undo's own row gate is the activity's writable probe taken under the lock",
	"internal/modules/collections:recordScope":                 "the reader row scope over member records, which counts and pages the Shortlist members THIS READER may see, for the list a list change answers with; it changes no member record. A membership change never changes the record it adds or removes either — it needs list authority over the list, and a read probe of the member (EnsureLinkTarget) so a list cannot name a record its curator cannot see",
	"internal/modules/contacts:recordEmploymentOutcome":        "reads the previous COMPANY reference for an audit before-image; it never changes that company. The mutation updates the contact-owned resolution ledger and relationship provenance, after ApplyEmploymentImport holds the writable live CONTACT. A read-only company grant is sufficient to retain its identity in this evidence trail",
	"internal/modules/deals:visibleDealCount":                  "counts the live deals the caller may SEE on a stage, in the stage or pipeline a stage or pipeline write answers with; it changes no deal. Those writes change stage and pipeline rows, under a pipeline grant or as the system workspace seed, and never a deal row, so a write probe would only undercount deals the caller may open. Acquisition sources reach it only through their list read",
	"internal/modules/deals:readAppliedChangeReviews":          "reads receipt state for the brief and for acceptance; it never mutates a deal. AcceptAppliedChange has already locked and passed EnsureWritable on the deal before using this read to reject stale or superseded changes. The public batch reader must remain available to colleagues with read-only access and reports write authority separately through WriteAuthorityClauseFor",
	"internal/modules/consent:authorizeCarryEvidence":          "Reads activity or deal evidence named by a consent carry preview; it changes neither evidence record. Preview admission separately requires write authority on both retiring and surviving subjects. A readable deal is sufficient to explain the transferred consent evidence, and the native carry changes only consent-owned records.",
	"internal/modules/contacts:dedupeSideWritableColumns":      "renders what the reader may decide about a pair, for the flags a decision answers with. It pairs the scope clause with auth.WriteAuthorityClauseFor on each end and changes no record; the decision itself asks the merge door or admitPairDecision",
	"internal/modules/contacts:dedupeVisibilityClause":         "the reader row scope over both ends of a duplicate pair, which decides which pairs a reader is shown and so which contacts make up the case they review. It changes no contact: a pair decision asks EnsureWritable on each end (admitPairDecision), and a case merge asks WritableBy on every selected member or admits them through auth.WithContactCaseAdmission, under the members' subject locks",
	"internal/modules/contacts:caseGone":                       "decides only how a case decision whose case dissolved is refused: 404 when the caller cannot see the contact, 409 case_changed when they can. It changes nothing; the merge it refuses never runs",
	"internal/modules/contacts:contactCreationReviewTarget":    "Names an existing contact only as a duplicate-review candidate; creation does not change that contact. The new record requires contact:create, and any held-lead promotion separately checks writable authority in previewContactPromotions.",
	"internal/modules/contacts:PreviewCompanyCreationForActor": "Names an existing company only as a fuzzy duplicate-review candidate; neither preview nor creation changes that company. The new record requires company:create.",
	"internal/modules/contacts:firstVisibleReview":             "Decides which duplicate-review contact a preview or a vCard report may NAME; that contact is written nothing, because a review match never routes, merges or adopts. The previews and the import reach it after their own gates: contact:create for a new record, promotionCandidateVisible and promotableLead for a promotion, and auth.EnsureWritableLive on an exact match's row in the import.",
	"internal/modules/contacts:skipModelReadMatch":             "Decides whether a skipped card may NAME the contact its address already belongs to. A card read from a photo writes nothing on that arm: the outcome is skipped, and the contact is left exactly as it was. Naming it only when the caller may read it is the same disclosure rule as firstVisibleReview.",

	"internal/modules/deals:currentClosingOccurrence": "the probe that decides whether the deal's " +
		"CLOSING MAY BE NAMED, never whether the caller may change the deal. It is read-only about " +
		"a fact history already holds, and it writes nothing. Its callers on the write path have " +
		"already taken their own gate before reaching it: the review seam holds the deal through " +
		"HoldClosingOccurrenceTx after auth.Require(deal, read), and the write it precedes creates " +
		"an ACTIVITY, gated on activity:create. Widening this to a write probe would refuse the " +
		"deal read on the record page to a colleague who may perfectly well open the deal",
	"internal/modules/activities:readOutcomeReview": "the disclosure decision for one review row: " +
		"whether a caller may be handed a review that names this deal. It writes nothing, and it " +
		"is reached on the write path only to read BACK the review just stored — by which point " +
		"the activity write has already passed activity:create. Widening it would withhold a " +
		"review from a colleague who can read the deal it is about, which is a worse answer rather " +
		"than a safer one",
	"internal/modules/assignments:ensureParentReadable": "the probe that decides whether an assignment ROW MAY BE SERVED, never whether the caller may change it. Its two callers are the list read, which is a read, and readAssignment, which every write verb calls at the END to hand back the row it just saved — by which point that caller has already passed auth.Require plus auth.HoldWritableLive on the same parent, so the write authority is held and this is the disclosure decision on top of it. Widening it to a write probe would change nothing about who may write and would make the LIST refuse a caller who may perfectly well read the record",
	// Conflict and disclosure probes about a RIVAL row. Each answers "may this
	// refusal NAME the incumbent I just collided with", never "may this caller
	// change it", and the record actually being written is gated on its own way
	// in. Widening one would withhold from a caller the id of a record they can
	// perfectly well open — a worse answer, not a safer one.
	"internal/modules/contacts:withVisibleCompanyTx": "the disclosure decision for one domain's row: whether the answer may NAME the company on that domain, by id and name together. The company is written NOTHING. The list reads it, and so do the re-ask (readOpenQuestionTx) and the decision read-back (readDomainAdmissionTx), whose mutation is on company_domain_disposition alone. Their callers took auth.Require(company, update) before entering the transaction, so the write authority is held and this is the disclosure decision on top of it. Widening it would withhold from a caller a company they can perfectly well open, which is a worse answer rather than a safer one",
	"internal/modules/contacts:claimedDomainOwner":   "the domain-collision probe every door shares: whether the 409 may NAME the company already holding the domain. That company is a different row from the one being written, and the write it refuses takes its own gate first — company:create on the create path, auth.EnsureWritable on the edit and profile paths",
	"internal/modules/contacts:refusedCompanyCreate": "the duplicate-domain 409's disclosure decision: it names the incumbent company only when the caller could have READ it, and writes nothing to that row. The create it is refusing is gated by company:create",
	"internal/modules/contacts:nameableLead":         "the duplicate-lead 409's disclosure decision, shared by the email, LinkedIn and worked-from-contact probes: it names the incumbent lead only when the caller could READ it, and writes nothing to that row. The lead being created, reopened or demoted takes its own gate: lead:create on create, auth.Require(lead, update) plus the writable lock in ReopenLead and DemoteLead",
	"internal/modules/contacts:claimedEmailRefusal":  "the contact twin of refusedCompanyCreate, reached from refusedContactCreate and from the email claim check shared by the create and replace paths, and the same decision: whether the 409 may NAME the contact already holding the address, or answers the held refusal that names nobody. That contact is a different row from the one being written and is never touched. Authority over the row that IS being changed is taken by its caller: contact:create on the create path, auth.EnsureWritable in UpdateContact on the replace path",

	"internal/modules/contacts:LockClaimForBulkTx":       "decides only whether the caller may SEE the claim's contact, so that a promise the caller cannot see reads as absent. It is not the mutation's gate: the same function takes auth.EnsureWritableLive on that contact right after the agent check, and the settlement write (moveClaimStatus) asks it again under the lock",
	"internal/modules/contacts:setNudgeAside":            "the contact a nudge is ABOUT. That row is written NOTHING — the mutation is a relationship_nudge_dismissal keyed on the CALLER, so it can only ever change the caller's own lane — and the probe decides one thing: whether this rep may be told that contact has gone quiet. Setting somebody aside is a judgement about the rep's own morning, and requiring write authority over a contact before a rep may stop being reminded of them would mean they could only quiet reminders about records they own, which is the opposite of what the lane is for. The liveness half is load-bearing: a dismissal must not name a contact erasure anonymized in place",
	"internal/modules/contacts:RestoreRelationshipNudge": "the undo of the above, and the same decision: the contact is written nothing, the row deleted is the caller's own, and the probe asks whether this rep may be told about that contact at all",

	"internal/modules/weeklyplan:ensureLinkVisible": "the record a commitment is ABOUT. That row is written NOTHING — the mutation is a new weekly_plan_commitment, gated by weekly_plan:update and resolved from the caller so it can only ever be their own week — and the probe decides one thing: whether this rep may NAME that record on their plan. Naming is a read, the same ruling introductions:Create makes above: requiring write authority over a contact before a rep may commit to CALLING them would mean a rep could only promise things about records they own, which is the opposite of what a plan is for. The liveness half is load-bearing and tested: a commitment must not go on naming a contact erasure anonymized in place",
	"internal/modules/introductions:Record":         "the contact a recorded introduction is ABOUT. The row is not written — the mutation is a new intro_request, gated by introduction:create and by the caller being one of the two colleagues — and the probe decides one thing: whether this rep may NAME that contact. Naming is a read, the same ruling introductions:Create makes. The liveness half is load-bearing and tested: a recorded introduction must not name a contact that is archived",
	"internal/modules/introductions:load":           "the contact of a RECORDED introduction read by a colleague who is not one of its two parties. Nothing about the contact changes; the writers load feeds (Decide, Complete, Cancel) refuse a recorded row with a conflict and write nothing. Anyone who can read the contact can read the recorded fact, so the read probe is the right one",

	"internal/modules/consent:ensureWithdrawalCredentialForSendTx": "the recipient of a marketing send, probed for the one thing this door is for: may this caller be given a link that STOPS that contact's mail. It names nobody — bindWithdrawalSubject resolves the subject from the ADDRESS the message is going to — and the send is already authorized against that recipient by the consent gate and by the activity it creates, so the probe asserts no new authority over a record the mail is reaching anyway. Requiring write authority here refused the mint for every sender without contact:update, an agent holding activity:create + contact:read among them, and refusing it does not stop the message: it ships with no working List-Unsubscribe URL, which is worse for the subject than the share this admits. The authority is also strictly less than the SIBLING mint on this same path takes: PreferenceTokenForEmail asks contact:read and this same visible probe for a credential that reads a consent state, withdraws AND grants, where this one can only stop mail. The door that lets a caller NAME a subject is EnsureWithdrawalCredentialTx beside it, and that one keeps contact:update and the writable probe — a read share is not authority to mint somebody's opt-out. Unexported, so the weaker probe cannot be reached by naming a subject. The liveness half is load-bearing and tested: LockSubjectLive holds the row so a mint racing an Art. 17 erasure cannot write a fresh capability, carrying the plaintext address, for a subject just certified erased",
	"internal/modules/capture:findLeadCollision":                   "the captured lead's incumbent probe, and its answer is to SKIP: an incumbent the granting human cannot see is neither merged into nor written around, so the record is refused and the address left for someone with the scope to act. Nothing is written to that lead on this path — the merge a human may later confirm goes through the approvals engine, which takes its own authority. Widening to write authority would turn a colleague's read share into a reason to capture a SECOND lead for the same address, forking the record across scopes, which is the outcome the skip exists to prevent",

	// Reads that sit inside a flow which also writes. Each is the read half,
	// and each names where the write half takes its own authority.
	"internal/modules/contacts:visibleLeadScope":         "the lead-vocabulary writers' returned representation carries a lead_count — a count of the leads the CALLER MAY SEE, a read decision that only narrows. The probe has its own spelling so ONLY this count inherits the waiver; a future write path reaching the shared scopeOrAllRows still fails this gate. The vocabulary row being written is gated on its own object grant before the store runs, and no lead row is changed",
	"internal/modules/contacts:readAnchorForComparison":  "the site-read comparison's CURRENT-STATE read, rendered beside the proposed one for a human to judge. The confirmation that may follow writes through resolveOrCreateAnchor, which takes the write-authority probe itself",
	"internal/modules/deals:visibleOffer":                "the READ spelling of the offer's deal-derived row scope, shared by the offer list and the single read. Its write-authority spelling is writableOffer, which calls this and then takes auth.EnsureWritable on the same deal; visibleOfferLocked adds the row lock on top for the edits that linearize. Every offer WRITE — the patch, the line edits, the lifecycle moves and the render — resolves its row through one of those two, never through this",
	"internal/modules/commissions:entriesOfVisibleDeals": "the READ spelling of a commission entry's deal-derived row scope, rendered for the ledger page, the summary and the single read through VisibleClause and for the void and the accrual's read-back through RetractableClause. It decides only whether a row may be SEEN: both paths that change one — Decide and ReverseForDeal — resolve the row through one of those two and then take WritableEntriesForDeal (auth.EnsureWritableLive) to approve or pay, or RetractableEntriesForDeal (auth.EnsureRetractable) to void, before writing anything",
	"internal/modules/contacts:employerScope":            "the employer stamped on every contact a read returns, and the expression the contacts list orders by, and the bought-employment marks on the same read, flagged only because a mutation hands back the record it wrote. The company is written NOTHING — the probe decides whether this caller may be SHOWN the account their contact works at — and the contact row that IS being changed takes its own authority at the entry: contact:create on the create path, auth.EnsureWritable on the update. Narrowing it to write authority would blank the employer for a reader entitled to see the company but not to change it, which is most readers",
	"internal/modules/privacy:AssembleSARWithExtensions": "an Art. 15 export is a READ, and read authority is the whole of what a read needs. It is flagged only because assembling a SAR records the request it answers; its Art. 17 sibling, which destroys rather than reads, uses auth.EnsureWritableForSubjectRights",

	// Writes that touch a shareable record's machinery without changing the
	// record, or anything a share can speak about.
	"internal/modules/consent:PreferenceTokenForEmail": "mints the unsubscribe capability the outbound message must carry (RFC 8058). The row is the RECIPIENT's own preference-centre credential, not a field of the contact and not something a colleague's share grants or withholds; the send that mints it is gated on the activity it creates",

	// Refusal-disclosure clauses: rendered so a refusal may NAME the rows it
	// collided with, and only the ones the caller could already read. The
	// DECISION each of them feeds is unscoped on purpose — work the caller
	// cannot see must still block the write — so narrowing the clause would not
	// tighten the refusal, only strip a legitimate caller of the ids that tell
	// them what to go and look at.
	"internal/modules/deals:refuseIfOccupied": "the stage-removal refusal's naming clause: which of the deals still sitting on the stage may be listed back. Every occupant blocks the removal, visible or not",

	// The `add` verb again (#1405), in its rendered-clause form: each of these
	// writes the row that HANGS OFF the record — a link, a participant, an
	// imported connection — and probes the record only to decide which ones may
	// be touched or named.
	"internal/modules/activities:visibleRelinkPredicate": "clears an activity's links to records the caller can see, so a relink cannot silently drop an edge to a record they cannot; what it deletes is the LINK row, and its own comment already states the one bit that escapes",
	"internal/modules/activities:displacedRowsSQL":       "moves activity_participant rows from the displaced contacts to the relink target; the row written is the participant edge, never the contact",
	// The one waiver here that is a LIMIT OF THE EXTRACTOR rather than a claim
	// about what the probe decides, and it is spelled that way on purpose.
	//
	// resolveAttachmentParent branches on its `action` argument: this probe runs
	// under principal.ActionRead alone, and every other action falls through to
	// ensureAttachmentParentWritable four lines below. The gate walks the call
	// graph, not the branch, so a mutating caller reaching the resolver looks
	// exactly like a mutation gated on visibility alone.
	//
	// Splitting the read arm into its own function does NOT help — the walk is
	// transitive and reaches the split arm just the same. What this costs is
	// real and worth stating: the waiver excuses the FUNCTION, so it would go on
	// passing if somebody wired this probe onto a genuine write path. Read the
	// `action` branch in resolveAttachmentParent before trusting it, and if the
	// attachment paths grow a third arm, revisit this rather than extend it.
	"internal/modules/activities:visibleParentClause":           "the document library's per-row visibility clause, reached from a write path only by ensureInDealDocuments — the hide's membership probe, asking whether the file is in THIS caller's view of the deal's Files area at all. It only ever NARROWS (a miss is 404), and the record being changed is the deal's listing, gated on its own way in by auth.EnsureWritable(deal) in setDealDocumentHidden before the probe runs",
	"internal/modules/activities:ensureAttachmentParentVisible": "the READ half of a pair whose caller picks between them by action: principal.ActionRead takes this one, everything else takes ensureAttachmentParentWritable. A write reaches it only through deniedChange, after the write is already refused, to choose 403 over 404; it never admits a write. The extractor sees the function, not the arm",
	"internal/modules/capture:conversationDeals":                "the deal rule's row predicate on the deals other mail of the conversation is filed under, narrowing which deal a captured reply may be FILED UNDER. The deal is referenced, never changed: the link it writes is gated on activity:update and auth.EnsureLinkTarget in linkActivityToDeal, the same read-share reasoning as projectScopeClause",
	"internal/modules/capture:projectScopeClause":               "the project-attribution ladder's row predicate, narrowing which projects a captured message may be FILED UNDER. Read authority is the whole of what it needs: the project is referenced, never changed — the rows written are the activity_link edge and the activity's own version bump, and both are gated on activity:update in linkActivityToProject. A `read` share on a project is exactly the authority to see mail land on it, so requiring write here would refuse a filing to the colleague the project was deliberately shared with",

	// Read predicates whose mutating callers take the write probe elsewhere.
	"internal/modules/contacts:applySiteContactFieldsTx": "the probe this gate sees is on the COMPANY whose published site was read, and reading it is all this does: the company is the page's subject, never the record that changes. What changes is the CONTACT, and it now takes auth.EnsureWritableLive on its own id immediately after the employment-edge match resolves it — the Live spelling because both callers are system principals, for whom the plain probe returns nil on an empty clause and would gate nothing",
})

// writeAuthorityProbes are the platform/auth spellings that ask the narrower
// question. Nothing else counts — least of all auth.Require, which every
// defective site already passed.
var writeAuthorityProbes = map[string]bool{
	"EnsureWritable": true, "EnsureWritableLive": true,
	"EnsureWritableForSubjectRights": true, "WritableBy": true,
	// HoldWritableLive is EnsureWritableLive plus the subject row lock, so it
	// answers this gate's question and one more. Listed rather than left to the
	// vocabulary derived next door because a site is recorded HERE, by spelling,
	// before that vocabulary is consulted — a probe missing from this map
	// produces no site at all, and its callers then read as ungated.
	"HoldWritableLive": true,
	// EnsureChangeable is the object grant and the seat ceiling in front of
	// EnsureWritableLive, recorded here for the same reason.
	"EnsureChangeable": true,
}

// recordAuthorityProbes are the single-row probes that answer "may this caller
// act on THIS record": the write-authority spellings above and the visibility
// ones they narrow. A site is one call to any of them, so a converted site
// stays in the census rather than dropping out of the gate's sight.
var recordAuthorityProbes = map[string]bool{
	"EnsureVisible": true, "EnsureVisibleLive": true, "EnsureVisibleExisting": true, "EnsureVisibleForSubjectRights": true,
	"VisibleTo": true, "EnsureReadable": true,
	// The rendered list predicates. They name their table in a different
	// argument, which tableArgIndex accounts for.
	"ScopeClauseFor": true, "VisiblePredicate": true,
}

// tableArgIndex is where each probe names the table it is about. The single-row
// probes take (ctx, tx, table, id); the clause renderers take (ctx, table, …).
func tableArgIndex(spelling string) int {
	switch spelling {
	case "ScopeClauseFor", "VisiblePredicate":
		return 1
	default:
		return 2
	}
}

// mutationMarkers witness that a function reaches a WRITE: the storekit write
// shape and its guarded-apply/lock family. A raw INSERT/UPDATE/DELETE literal
// counts too, read out of the SQL itself, so a store that spells its own
// statement is not outside the census.
var mutationMarkers = map[string]bool{
	"Audit": true, "Emit": true, "StampFields": true,
	"ApplyWithVersion": true, "ApplyGuarded": true, "ApplyLocked": true,
	"LockRow": true, "LockPair": true,
}

// probeSite is one record-authority probe: where it is, what it names, and
// which spelling it used.
type probeSite struct {
	dir, recv, fn string
	file          string
	line          int
	table         string
	// resolved is false when the table arrives as a parameter or a field this
	// pass cannot read — see resolveTableArg for why those stay in the census.
	resolved bool
	spelling string
}

// writeAuthorityFn is what this gate needs about one function: the probes its
// body holds, the object/action pairs it admits on, whether it reaches a write,
// and the names it mentions (the resolution edges).
type writeAuthorityFn struct {
	probes      []probeSite
	requires    map[string]bool
	mutates     bool
	previewOnly bool
	calls       map[string]bool
	// writes names the shareable tables this function's own body CHANGES, and
	// dynamicWrite records a mutation whose target this pass could not read.
	// mutates answers "does a write happen here at all"; these answer "to
	// which record", which is the question the reach gate
	// (writeauthorityreach_test.go) asks and this one does not.
	writes       map[string]bool
	dynamicWrite []string
}

// noteWrite records that this function changes the named table.
func (f *writeAuthorityFn) noteWrite(table string) {
	if f.writes == nil {
		f.writes = map[string]bool{}
	}
	f.writes[table] = true
}

func TestEveryMutationOfAShareableRecordProbesForWriteAuthority(t *testing.T) {
	t.Parallel()
	defer readAuthorityOnAWritePath.AssertAllMatched(t)

	pkgs := cloneWriteAuthorityIndex(readOnlyWriteAuthorityIndex(t))
	classifyReadOnlyPreviewAdmissions(t, pkgs)

	// DISTINCT sites, deduplicated by where they are. The walk reaches one probe
	// once per ancestor that can call it, and the package-level bucket is merged
	// into every receiver's view, so the raw list runs five times the real
	// census — which would make the floor below vacuous: an extractor left
	// finding four real probes would still count past twenty and report a clean
	// tier. The floor has to measure what a reader would count.
	seen := map[string]bool{}
	var sites []probeSite
	for _, byReceiver := range pkgs {
		for recv, fns := range byReceiver {
			visible := visibleWriteAuthorityFns(byReceiver, recv)
			for name := range fns {
				for _, site := range mutatingProbesUnder(visible, name) {
					where := site.file + ":" + strconv.Itoa(site.line)
					if seen[where] {
						continue
					}
					seen[where] = true
					sites = append(sites, site)
				}
			}
		}
	}
	if len(sites) < wantMinimumWriteProbes {
		t.Fatalf("only %d distinct record-authority probes found on mutating paths in %s, want at least %d — the probe extractor lost its source",
			len(sites), modulesDir, wantMinimumWriteProbes)
	}

	for _, site := range sites {
		if writeAuthorityProbes[site.spelling] {
			continue
		}
		if readAuthorityOnAWritePath.Waived(t, site.dir+":"+site.fn) {
			continue
		}
		where := site.file + ":" + strconv.Itoa(site.line)
		named := strconv.Quote(site.table)
		if !site.resolved {
			named = "a record whose table this gate cannot read"
		}
		t.Errorf("%s: %s probes %s with auth.%s on a path that CHANGES it — a manual grant widens VISIBILITY at "+
			"either access level, so this admits a caller holding only a `read` share; use auth.EnsureWritable/"+
			"EnsureWritableLive/WritableBy, or ratify the probe in readAuthorityOnAWritePath",
			where, site.fn, named, site.spelling)
	}
}

// shareableTables reads platform/auth's own shareableTables map. Deriving the
// vocabulary rather than restating it is what makes a newly shareable table
// widen this census on its own; a restated copy would go quietly stale, and the
// staleness would look exactly like a clean tier.
func shareableTables(t *testing.T) map[string]bool {
	t.Helper()
	consts := map[string]string{}
	var written map[string]bool
	for _, src := range tierFiles(t, shareableVocabularyPkg) {
		for _, decl := range src.File.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gen.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok || len(value.Names) != 1 || len(value.Values) != 1 {
					continue
				}
				if gen.Tok == token.CONST {
					if text, ok := stringConst(value.Values[0]); ok {
						consts[value.Names[0].Name] = text
					}
					continue
				}
				if gen.Tok == token.VAR && value.Names[0].Name == "shareableTables" {
					written = map[string]bool{}
					collectMapKeys(t, value.Values[0], written)
				}
			}
		}
	}
	if len(written) == 0 {
		t.Fatalf("%s declares no shareableTables map — teach this gate where the grant vocabulary moved", shareableVocabularyPkg)
	}
	resolved := make(map[string]bool, len(written))
	for key, spelledAsIdent := range written {
		text, isConst := consts[key]
		switch {
		case isConst:
			resolved[text] = true
		case spelledAsIdent:
			t.Fatalf("%s: shareableTables is keyed by %s, which resolves to no string const this pass collected — "+
				"teach this gate where the table name is declared", shareableVocabularyPkg, key)
		default:
			resolved[key] = true
		}
	}
	return resolved
}

// writeAuthorityIndex parses internal/modules and returns, per package dir, the
// receiver-bucketed function index. Receiver bucketing is rbacgate's, and for
// its reason: a handler and a store in one package routinely spell the same
// method name, and a flat by-name index lets one answer for the other.
func writeAuthorityIndex(t *testing.T, tables map[string]bool) map[string]map[string]map[string]*writeAuthorityFn {
	t.Helper()
	pkgs := map[string]map[string]map[string]*writeAuthorityFn{}
	files := tierFiles(t, modulesDir)
	// One pass for the constants first. Probe resolution stays FILE-scoped — a
	// probe and the const it names sit together — but the write census must be
	// package-scoped: deals/project_update.go patches a table named by a const
	// declared in project.go, and a file-scoped lookup drops that writer out of
	// the census entirely while the gate reports a clean tree.
	dirSources := map[string][]*ast.File{}
	for _, src := range files {
		dir := filepath.ToSlash(filepath.Dir(src.Path))
		dirSources[dir] = append(dirSources[dir], src.File)
	}
	dirConsts := make(map[string]map[string]string, len(dirSources))
	for dir, sources := range dirSources {
		dirConsts[dir] = gatekit.StringConstantsOf(t, sources)
	}
	// The statements each package holds in its package-level vars and consts,
	// read once per package. A statement hoisted out of a function body is
	// executed by whoever NAMES it, and the write is that function's — reading
	// only body literals left the company column writers, the company
	// form's and the cold-start fill's alike, outside this census entirely.
	// Not reported as a gap: silently absent, which is the one way a census must
	// not fail. updateguard folded the same shape in for the same reason.
	heldCache := map[string]map[string][]string{}
	for _, src := range files {
		dir := filepath.ToSlash(filepath.Dir(src.Path))
		consts := gatekit.StringConstantsOf(t, []*ast.File{src.File})
		held := heldStatements(t, heldCache, dir)
		var imported []map[string][]string
		for _, importDir := range inModuleImportDirs(src.File) {
			imported = append(imported, heldStatements(t, heldCache, importDir))
		}
		for name, value := range dirConsts[dir] {
			if _, local := consts[name]; !local {
				consts[name] = value
			}
		}
		if pkgs[dir] == nil {
			pkgs[dir] = map[string]map[string]*writeAuthorityFn{}
		}
		for _, decl := range src.File.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			recv := receiverName(fn)
			if pkgs[dir][recv] == nil {
				pkgs[dir][recv] = map[string]*writeAuthorityFn{}
			}
			info := pkgs[dir][recv][fn.Name.Name]
			if info == nil {
				info = &writeAuthorityFn{requires: map[string]bool{}, calls: map[string]bool{}}
				pkgs[dir][recv][fn.Name.Name] = info
			}
			at := probeSite{dir: dir, recv: recv, fn: fn.Name.Name, file: src.Path}
			indexWriteAuthorityBody(fn, info, tables, consts, at, src)
			indexHeldStatements(statementsJudged(fn, held, imported), info)
		}
	}
	if len(pkgs) == 0 {
		t.Fatalf("%s holds no packages — teach this gate where the module tier moved", modulesDir)
	}
	return pkgs
}

// indexWriteAuthorityBody records one function's probes, admissions, write
// markers and call edges.
func indexWriteAuthorityBody(fn *ast.FuncDecl, info *writeAuthorityFn, tables map[string]bool,
	consts map[string]string, at probeSite, src tierFile,
) {
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.CallExpr:
			indexWriteAuthorityCall(n, info, tables, consts, at, src)
		case *ast.BasicLit:
			if text, isString := stringConst(n); isString {
				if writesSQL(text) {
					info.mutates = true
				}
				tables, dynamic := mutatedTables(text)
				for _, table := range tables {
					info.mutates = true
					info.noteWrite(table)
				}
				info.dynamicWrite = append(info.dynamicWrite, dynamic...)
			}
		}
		return true
	})
}

// indexHeldStatements folds the statements a function NAMES but does not spell —
// a package-level table of UPDATEs it indexes by column, which is how three of
// the company writers send theirs. Read exactly as a body literal is, so a
// statement moved out of a body does not change what this census believes about
// the function that runs it.
func indexHeldStatements(statements []string, info *writeAuthorityFn) {
	for _, text := range statements {
		if writesSQL(text) {
			info.mutates = true
		}
		written, dynamic := mutatedTables(text)
		for _, table := range written {
			info.mutates = true
			info.noteWrite(table)
		}
		info.dynamicWrite = append(info.dynamicWrite, dynamic...)
	}
}

func indexWriteAuthorityCall(call *ast.CallExpr, info *writeAuthorityFn, tables map[string]bool,
	consts map[string]string, at probeSite, src tierFile,
) {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		info.calls[fun.Name] = true
	case *ast.SelectorExpr:
		if pkg, isPkg := fun.X.(*ast.Ident); isPkg && pkg.Name == "auth" {
			recordAuthCall(fun.Sel.Name, call, info, tables, consts, at, src)
			return
		}
		// recordmerge.Pair takes EnsureWritable on the source and WritableBy on
		// the target before it reads either end. A merge reaching it holds the
		// write probe on the table named in its third argument.
		if pkg, isPkg := fun.X.(*ast.Ident); isPkg && pkg.Name == "recordmerge" && fun.Sel.Name == "Pair" {
			recordAuthCall("EnsureWritable", call, info, tables, consts, at, src)
		}
		if mutationMarkers[fun.Sel.Name] {
			info.mutates = true
			if table, ok := patchTargetTable(fun.Sel.Name, call, consts); ok && tables[table] {
				info.noteWrite(table)
			}
		}
		info.calls[fun.Sel.Name] = true
	}
}

// recordAuthCall reads one platform/auth call: a record-authority probe becomes
// a site, an admission becomes an object/action pair.
func recordAuthCall(spelling string, call *ast.CallExpr, info *writeAuthorityFn, tables map[string]bool,
	consts map[string]string, at probeSite, src tierFile,
) {
	if spelling == "Require" && len(call.Args) == 3 {
		object, _ := resolveTableArg(call.Args[1], consts)
		action, literal := call.Args[2].(*ast.SelectorExpr)
		if !literal || (action.Sel.Name != "ActionRead" && action.Sel.Name != "ActionCreate") {
			info.requires[object] = true
		}
		return
	}
	if !recordAuthorityProbes[spelling] && !writeAuthorityProbes[spelling] {
		return
	}
	names := tableArgIndex(spelling)
	if len(call.Args) <= names {
		return
	}
	table, resolved := resolveTableArg(call.Args[names], consts)
	if resolved && !tables[table] {
		return
	}
	site := at
	site.table, site.resolved = table, resolved
	site.spelling, site.line = spelling, src.Line(call.Pos())
	info.probes = append(info.probes, site)
}

// resolveTableArg reads the table name an argument names: a string literal by
// its text, an identifier through the file's string consts.
//
// It reports whether it resolved, and that second return is what keeps the
// gate's blind spot from being silent. A probe whose table arrives as a
// parameter or a struct field — mergePair's kind, consent's subject entity —
// names a table this pass cannot see, and dropping those would mean the census
// read green over exactly the polymorphic write paths that are hardest to
// review by hand. They stay in, judged on the SPELLING alone: a write-authority
// probe is at least as narrow as a visibility one whatever table it turns out
// to name, so demanding one costs nothing on a table no grant can widen.
func resolveTableArg(expr ast.Expr, consts map[string]string) (string, bool) {
	if text, ok := stringConst(expr); ok {
		return text, true
	}
	if ident, ok := expr.(*ast.Ident); ok {
		if text, isConst := consts[ident.Name]; isConst {
			return text, true
		}
	}
	return "", false
}

// writesSQL reports whether a string literal is a statement that changes rows.
func writesSQL(text string) bool {
	upper := strings.ToUpper(strings.TrimLeft(text, " \t\r\n"))
	for _, verb := range []string{"INSERT ", "UPDATE ", "DELETE "} {
		if strings.HasPrefix(upper, verb) {
			return true
		}
	}
	return false
}

// patchTargetTable reads the table a storekit patch or row lock names, for the
// writes that carry no SQL literal at the call site at all.
//
// storekit.Patch.ApplyGuarded(ctx, tx, "deal", …) and LockRow(ctx, tx, "contact",
// …) are how the main human-facing update paths write — contact.go, deal_update.go
// and lead_update.go among them. A census reading SQL literals alone would
// report green while covering none of the writers that matter most.
//
// ApplyLocked takes a RowLock rather than a name, so the table it writes is the
// one its LockRow named; both appear in the same function body, and the LockRow
// arm is what puts that table into the census.
func patchTargetTable(spelling string, call *ast.CallExpr, consts map[string]string) (string, bool) {
	switch spelling {
	case "ApplyWithVersion", "ApplyGuarded", "ApplyGuardedIn", "LockRow", "LockPair":
	default:
		return "", false
	}
	if len(call.Args) < 3 {
		return "", false
	}
	return resolveTableArg(call.Args[2], consts)
}

// mutatedTables reads the tables one SQL literal CHANGES, plus the first line of
// any mutation whose target it could not name.
//
// The table name is matched as a WHOLE identifier, never a prefix. This tree
// holds contact_email, contact_consent, contact_profile_field, company_domain
// and some twenty more children that all begin with one of the five shareable
// names, and a prefix match would drag every one of them into the census — the
// "add a row that hangs off the record" paths that are deliberately outside it.
//
// INSERT is deliberately absent. A create has no row yet for a grant to widen
// or an owner to hold. A create is gated by its object grant alone.
//
// The scan runs over the WHOLE literal rather than its first word, because a
// statement in this tree routinely starts on the line after the backtick.
func mutatedTables(text string) (tables []string, dynamic []string) {
	upper := strings.ToUpper(text)
	for _, verb := range []string{"UPDATE ", "DELETE FROM "} {
		for at := 0; ; {
			hit := strings.Index(upper[at:], verb)
			if hit < 0 {
				break
			}
			hit += at
			at = hit + len(verb)
			// A verb must start its own word: "SELECT ... FOR UPDATE " is not a
			// mutation, and neither is a column called delete_from.
			if hit > 0 && isSQLWordByte(text[hit-1]) {
				continue
			}
			// And it must start the LITERAL, or follow a statement break. An
			// error message that happens to read "update %d carries no message"
			// is prose, and treating its %d as a dynamic table would make the
			// tripwire fire on wording rather than on SQL.
			if !startsStatement(text, hit) {
				continue
			}
			name, ok := sqlTableName(text, upper, at)
			if !ok {
				// The literal ends at the verb, so the table name is being
				// concatenated on. Report it only when a SHAREABLE table could
				// be what follows: the merge relinkers build
				// `UPDATE activity_link SET `+column, where the dynamic half is
				// the column and the table is a literal the next fragment
				// carries. Those are not writes this census can lose.
				if endsAtVerb(text, at) || !looksLikeSQL(text) {
					continue
				}
				dynamic = append(dynamic, strings.TrimSpace(firstLineFrom(text, hit)))
				continue
			}
			tables = append(tables, name)
		}
	}
	return tables, dynamic
}

// sqlTableName reads the identifier a mutation verb names, skipping whitespace
// and an ONLY keyword. It reports false when the target is not a plain
// identifier — a format verb, or a literal that ends mid-statement — so the
// caller can say so out loud rather than dropping the write from the census.
func sqlTableName(text, upper string, at int) (string, bool) {
	for at < len(text) && (text[at] == ' ' || text[at] == '\t' || text[at] == '\n' || text[at] == '\r') {
		at++
	}
	if strings.HasPrefix(upper[at:], "ONLY ") {
		return sqlTableName(text, upper, at+len("ONLY "))
	}
	end := at
	for end < len(text) && isSQLWordByte(text[end]) {
		end++
	}
	if end == at {
		return "", false
	}
	return text[at:end], true
}

// startsStatement reports whether the offset begins a SQL statement: the start
// of the literal, or the first word after a semicolon or an opening parenthesis.
// Everything before it must be whitespace or a statement terminator.
func startsStatement(text string, at int) bool {
	for i := at - 1; i >= 0; i-- {
		switch text[i] {
		case ' ', '\t', '\n', '\r':
		case ';', '(':
			return true
		default:
			return false
		}
	}
	return true
}

// endsAtVerb reports whether the literal stops immediately after the mutation
// verb, which is the shape of a statement assembled from fragments. The table
// name then lives in the NEXT fragment, so this literal names no table at all
// rather than naming one dynamically.
func endsAtVerb(text string, at int) bool {
	for at < len(text) {
		switch text[at] {
		case ' ', '\t', '\n', '\r':
			at++
		default:
			return false
		}
	}
	return true
}

// firstLineFrom returns the line the offset sits on, for an error that has to
// name a statement this pass could not read.
func firstLineFrom(text string, at int) string {
	rest := text[at:]
	if before, _, ok := strings.Cut(rest, "\n"); ok {
		return before
	}
	return rest
}

// visibleWriteAuthorityFns returns the functions a name in this receiver can
// reach: its own methods plus the package-level ones, merging a name held by
// both — a bare foo(...) and an s.foo(...) are the same token in this index, so
// it cannot tell which was meant and must not drop either's edges.
func visibleWriteAuthorityFns(byReceiver map[string]map[string]*writeAuthorityFn, recv string) map[string]*writeAuthorityFn {
	fns := make(map[string]*writeAuthorityFn, len(byReceiver[""])+len(byReceiver[recv]))
	maps.Copy(fns, byReceiver[""])
	for name, info := range byReceiver[recv] {
		pkgLevel, both := fns[name]
		if !both {
			fns[name] = info
			continue
		}
		merged := &writeAuthorityFn{
			previewOnly: pkgLevel.previewOnly && info.previewOnly,
			mutates:     pkgLevel.mutates || info.mutates,
			requires:    map[string]bool{},
			calls:       map[string]bool{},
		}
		for _, src := range []*writeAuthorityFn{pkgLevel, info} {
			merged.probes = append(merged.probes, src.probes...)
			merged.dynamicWrite = append(merged.dynamicWrite, src.dynamicWrite...)
			for key := range src.writes {
				merged.noteWrite(key)
			}
			for key := range src.requires {
				merged.requires[key] = true
			}
			for key := range src.calls {
				merged.calls[key] = true
			}
		}
		fns[name] = merged
	}
	return fns
}

// mutatingProbesUnder returns the probes reachable from one function that sit on
// a MUTATING path, judged two ways because a store splits the two shapes.
//
// The first is the probe's own frame: the function holding it also reaches a
// write, which is the ordinary store method that gates then writes. The second
// is the frame above: this function admits on update or delete of table X and
// reaches a probe on X somewhere below, which is the gate-helper shape —
// promotableLead and mergePair hold the probe and write nothing themselves,
// and only their callers say what the probe is for.
func mutatingProbesUnder(fns map[string]*writeAuthorityFn, name string) []probeSite {
	reached := reachableWriteAuthority(fns, name, map[string]bool{})
	var sites []probeSite
	for _, site := range reached.probes {
		switch {
		case reached.byFrame[site.fn]:
		case len(reached.requires) > 0:
			// The match is the ADMISSION, not the table: this path admits on
			// update or delete of something and probes a shareable row on the
			// way down. Insisting the two name the same table looked tighter and
			// was wrong — a contract admits on `contract` and inherits its row
			// scope from `deal`, so the pairing never fired over the module
			// this gate's own review found. What the looser match costs is
			// conflict-disclosure reads inside a write flow, which are ratified
			// below and each say what they are deciding.
		default:
			continue
		}
		sites = append(sites, site)
	}
	return sites
}

// reachedSet is what one downward walk collected.
type reachedSet struct {
	probes   []probeSite
	requires map[string]bool
	// byFrame names the functions that both hold a probe and reach a write
	// through their own callees.
	byFrame map[string]bool
}

func reachableWriteAuthority(fns map[string]*writeAuthorityFn, name string, seen map[string]bool) reachedSet {
	out := reachedSet{requires: map[string]bool{}, byFrame: map[string]bool{}}
	if seen[name] {
		return out
	}
	seen[name] = true
	info, indexed := fns[name]
	if !indexed {
		return out
	}
	out.probes = append(out.probes, info.probes...)
	for key := range info.requires {
		out.requires[key] = true
	}
	if len(info.probes) > 0 && reachesMutation(fns, name, map[string]bool{}) {
		out.byFrame[name] = true
	}
	for call := range info.calls {
		below := reachableWriteAuthority(fns, call, seen)
		out.probes = append(out.probes, below.probes...)
		for key := range below.requires {
			out.requires[key] = true
		}
		for key := range below.byFrame {
			out.byFrame[key] = true
		}
	}
	if info.previewOnly {
		clear(out.requires)
	}
	return out
}

// reachesMutation resolves "this function writes" transitively over
// same-package calls; seen breaks recursion cycles.
func reachesMutation(fns map[string]*writeAuthorityFn, name string, seen map[string]bool) bool {
	if seen[name] {
		return false
	}
	seen[name] = true
	info, indexed := fns[name]
	if !indexed {
		return false
	}
	if info.mutates {
		return true
	}
	for call := range info.calls {
		if reachesMutation(fns, call, seen) {
			return true
		}
	}
	return false
}
