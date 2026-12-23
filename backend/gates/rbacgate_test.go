// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind reachability H2

package gates

// Store and Service entry points must reach an auth gate or carry a ratified reason.
// Gatedness is resolved transitively over same-package calls, matched
// by name within the RECEIVER the entry point is declared on, plus the
// package-level functions every receiver may call. Bucketing by receiver
// is what stops an unrelated same-named method from vouching for a store:
// *Store and Handlers in one module routinely spell the same names
// (GetActivity, ListActivities, SendEmail), and a flat by-name index let
// the handler's gate answer for the store's.
//
// Optimism is kept where dispatch is genuinely unresolvable rather than
// merely unbucketed: a name held by BOTH the receiver and the package
// level merges, because a bare `foo(...)` and a `s.foo(...)` are the same
// token in the index this gate builds, so it cannot tell which was meant.
//
// Exceptions are explicit, keyed by "package-dir:FuncName", each with
// the rationale that ratified it; a reasonless or stale waiver fails. The
// key names the function, not the receiver. Two receivers with one ungated
// name would share a waiver. None do; if one does, key it by receiver.
//
// The tree the gate reads is itself proven rather than assumed:
// storeEntryPointScope sweeps the whole module for the same entry-point
// shape and reports any that lies outside internal/modules, so a store
// that grows in another tier fails this gate instead of falling out of
// its reach unnoticed.

import (
	"go/ast"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// ungatedEntryPoints are the ratified auth-free store/service methods.
// Each is a place a read or write reaches the database without an authorization
// gate, and `platform/auth` alone decides who may see what (ADR-0091). Each
// rationale states what bounds the call: a CAS on a job's id, an SQL
// predicate, an empty aggregate, or authentication. "No row leaves
// this call" is a reason; "a sweep runs it" is not.
var ungatedEntryPoints = gatekit.Waive(map[string]string{
	"internal/modules/comms:AdoptHandSentTx":              "capture calls this hook inside the seat mailbox transaction after provider attestation; it only stops that seat and connection own waiting delivery, never discloses a record, and records audit and outbox together",
	"internal/modules/consent:BookingPrivacyInformation":  "returns only the controller privacy page or privacy contact intentionally published on anonymous booking forms; it returns no contact, consent, or private installation settings",
	"internal/modules/activities:DefaultMeetingSubject":   "reads only the installation language to render the built-in booking caption, which anonymous booking pages already publish; it reads and returns no activity or account data",
	"internal/modules/identity:OwnerReadingAuthorityTx":   "The grants a deal owner holds whatever their status, which the deal standing recompute computes a derived reading with under the system principal. It admits no call, and every reader's own access is checked again when the reading is shown.",
	"internal/modules/identity:EffectiveAuthorityTx":      "The same current identity authority snapshot as EffectiveAuthority, inside a caller transaction. This supplies RBAC to an admission gate, so gating it on itself would recurse; the service method also serializes the live member with mutation.",
	"internal/modules/identity:ReadingLanguage":           "reads only the reading language of the actor it is given: that seat's own saved locale, else the installation base language through the gated settings read. It reads and returns no record, and it runs for an actor the caller has already resolved",
	"internal/modules/identity:HeldAuthorityTx":           "The same authority snapshot as EffectiveAuthorityTx, under the shared authorization lock and with no member row lock. It supplies RBAC to the capture admission check, so gating it on itself would recurse; every role, team, seat and deactivation change takes that lock exclusively.",
	"internal/modules/contacts:TellContactOwnerOfLead":    "the follow-up to a refusal the caller's own gated lead write produced: it acts only on a ContactHoldsIdentityError that a create behind auth.Require(lead, create) returned, and files a task for the contact's owner as the system. It reads and returns no record; the caller learns only whether the owner was told",
	"internal/modules/contacts:TellContactOwnerOfArrival": "the same follow-up for a door that found the contact itself: the capture sink after its lead create was gated by auth.Require(lead, create), and TellContactOwnerOfLead. It reads only the contact's owner, to address the task, and returns no record",
	"internal/modules/contacts:AskHolderToShare":          "the follow-up to a refusal the caller's own gated write produced: it acts only on a ContactHeldByColleagueError that a create, replace or promotion behind auth.Require returned, and files a share request for the contact's owner to decide. It reads and returns no record; the caller learns only whether a request is open",
	"internal/modules/contacts:RestrictedEmailsTx":        "the chat summary engine's restricted-author check, run under the system principal (system:chat_links), where no user RBAC context exists for a gate to consult. It takes the chat author addresses the caller already holds and answers a boolean set keyed by those same input addresses: which belong to a contact under a live stop or erased or anonymized in place. No row leaves this call and no contact field is disclosed to any principal, so there is nothing for a gate to withhold; an object gate here would refuse its only caller",
	"internal/modules/activities:ClaimOrganizerHostTx":    "names a synced meeting's organizer as its host when the organizer is a colleague whose own calendar holds it. It refuses any principal but a system job or a calendar sync, and moves the host only on a row a sync created and the app did not book. No human grant can cover it, because the meeting may be a colleague's row. It returns whether the host moved, not a record",
	"internal/modules/activities:CarryBookedCopyTx":       "moves the work a calendar copy holds onto the booked meeting it duplicates. It refuses any principal but a system job or a calendar sync, and its callers prove first that the copy's own seat stored it and that its calendar binds the event to the booking. No human grant can cover it, because the copy may be a colleague's row. It returns no record",
	"internal/modules/activities:RetireMeetingCopyTx":     "archives one meeting row onto another live row holding the same meeting. It refuses any principal but a system job or a calendar sync, and both callers prove first that the copy's own seat stored it and that its calendar binds the event to the survivor. No human grant can cover it, because the copy may be a colleague's row. It returns no record",
	"internal/modules/activities:DoneRows":                "answers which of the named Worklist rows the CALLER marked done, read by the caller's own user id and refused to any principal without a human behind it. It takes no object grant because it reads the reader's own choices and no record: a privacy officer without activity read still has a Worklist, and their Done must still hide their rows",
	"internal/modules/activities:WorklistRowsAlreadyDone": "answers which of the named Worklist rows the CALLER already put down, in worklist_done or as handled on the reader's own activity_reader_state, read by the caller's own user id. Like DoneRows it reads the reader's own choices and no record, so it takes no object grant",
	"internal/compose/attention:ReopenRows":               "the undo behind Done. It removes only the caller's own Done rows, keyed by their user id, and the store refuses a caller with no human behind it. A row on an activity keeps the activity grant and content gate in the store. Nothing it reaches is a record the caller could not already see",
	"internal/modules/contacts:NewLogoBase":               "mints a key string for the caller to put bytes under. It writes nothing and reads only the installation's stored-key id, which every object key already carries. What may be stored there is decided by the upload handler's own gate or by the site-read worker, which is not a human principal and which the human's authority started",
	"internal/modules/contacts:RecordLogoIntent":          "declares a mark's key provisional before its bytes are put. It writes one row naming a key the caller already holds, reads nothing, and discloses nothing — and what may then be DELETED is decided by the sweep's reference check against the mark columns, never by this row. Gating it on the company write grant would refuse the site-read worker, which calls it and is itself ungated for the reason RecordSiteReadLogo gives: the worker is not a human principal and the human's authority was checked when the read was started",
	"internal/modules/deals:RecordOfferPdfIntent":         "the same declaration for a rendered offer PDF: one row naming the key the handler is about to put, written immediately before it. The handler's own grant governs the render, and the sweep's reference check against offer.pdf_asset_ref governs deletion — this row only asks that the key be looked at",
	"internal/modules/contacts:MailLetterheadTx":          "MailLetterhead inside the caller's transaction, for privacy notices staged in one: the same fixed projection of the installation's own company name and logo key, nothing written",
	"internal/modules/contacts:MailLetterhead":            "the system relay heads its mail (password resets included, which run with no member) with the installation's own company name and logo key. The anchor selector fixes the record, the caller names nothing, and nothing is written; the key stays on the server and only the sized image leaves inside mail the installation sends as itself",
	"internal/modules/contacts:PublicBookingBrand":        "anonymous booking pages show the name and logo of the legal entity the page's host works for. The caller names a host, never a company or an entity; this fixed projection exposes no private profile fields, and writes nothing",
	"internal/modules/capture:ReaderAddressesTx":          "answers one seat's OWN email addresses \u2014 their login, what they declared about themselves, and the labels of the mailboxes they connected. It takes no object grant because there is no object: these are private aliases rather than a record, and the RBAC vocabulary has no verb for them. What bounds it is selfOnly, in the function: a human principal may ask only about themselves, and a system principal is admitted because the overnight assembly reads for a named seat with no acting human to compare against \u2014 bounded there by the caller, which resolves the id from the reader it is assembling for and never from a request. A read for another seat is refused with ErrPermissionDenied",
	"internal/modules/contacts:AnchorProfileStanding":     "answers whether this installation has described ITSELF yet, and whether the description carries the minimum a reader may rely on \u2014 two booleans about us, and no field of the profile. The administered read beside it (GetAnchorCompany) is where the legal name, the website and every typed field live, and that one is an administrator's. This one is not, and the growth fit is the case that decides it: GrowthFitService.Get is a reading aid any human seat opens on any account, and it caps the band it reports when this installation has not said what it offers \u2014 so a seat that could not resolve this would either be refused a page they may read or be handed a stronger band than the evidence supports. The onboarding conversation asks the same question to decide whether it is speaking about a company that exists. Widening it to return the company would make it the administered read under another name, which is the borrowing #470 exists to undo",
	"internal/modules/contacts:DecidableForMerge":         "answers WHICH of the given rows this caller could merge — a permission map, not data. It deliberately requires no object grant, because a reader whose role lacks the update verb is a legitimate caller whose answer is \"no verb for you\", and refusing the read would cost them the merge card they are entitled to see. WritableSubset omits every row they cannot see, so the map never names a record the caller could not have listed",
	"internal/modules/consent:Disclosures":                "the same answer as DisclosuresFor below, for a caller that holds no transaction \u2014 the send path composes a body outside one, so this opens its own and delegates. Ungated for exactly the reason that one is: the disclosures a message carries must apply to whoever composes it, and a rep holds contact grants and no settings grant, so a gate here would REFUSE the send outright for a rep who may write to the contact perfectly well, turning an operator permission into a precondition for correspondence. It reads nothing about any subject, taking only a category, and answers the installation's own public identity \u2014 the words it prints at the bottom of its mail, which any recipient already has in their inbox",

	"internal/modules/consent:DisclosuresFor": "answers which legally required disclosures a message must carry and what words meet them \u2014 the controller's own name, address, privacy contact and objection route. It is ungated because it must apply to WHOEVER composes the message: a rep writing a reply, a worker dispatching a scheduled send under the system principal, and the controller lane mailing a privacy notice all need it, and a gate here would mean a message went out WITHOUT its legally required disclosure because the sender lacked an operator permission. There is nothing to withhold: the value is the installation's own public identity, the words it prints at the bottom of its mail, so any recipient already has them in their inbox \u2014 and it reads nothing about any subject, taking only a category. WRITING the particulars stays gated on installation_settings at update, through the settings store that owns the table, which is where the trust actually sits",

	"internal/modules/consent:PrivacyInformationFor": "assembles the Art. 14 disclosure behind a mailed notice link: how this contact was obtained, what their data is used for, and the rights they hold. It is gated by the LINK rather than by an object grant, the same authority every other public confirm page runs on \u2014 whoever holds the plaintext proved the mailbox, and the reader is a member of the public with no seat to grant anything to. Requiring a grant would make the page unreachable by the one reader entitled to it. What bounds it is the KIND check in the function plus the token resolution above it: the one HTTP path that reaches this resolves the token first (handlers_confirm.go), and a reference of any other link kind is refused here so a record or consent link cannot be turned into a disclosure. It discloses less than the record page it sits beside \u2014 no name, no employer, no address, no phone, no provenance \u2014 because the message that carried the link promised to tell somebody what is held, not to show them their file",

	"internal/modules/consent:RecordInquiry": "records that a contact asked for the meeting they have just booked. Its one caller is the PUBLIC booking door, which has no session and no seat to grant anything to — a gate here would make the row unwritable by the only caller entitled to write it, and the basis would then be missing for exactly the contacts who initiated contact. What bounds it is the fact it records rather than a principal: the door has committed a meeting this contact booked, in the same request, and the row cites that meeting as its evidence. It asserts nothing a seat could not read off the record, and the hand-recorded verbs beside it — a named human claiming an exchange with no other evidence — keep their RequireHuman",

	"internal/modules/consent:LockStopsTx": "takes an advisory lock on the subjects it is handed and does nothing else \u2014 no statement reads a row, writes one, or returns one, so there is no data for a gate to withhold and no state a caller can change through it. It exists because the ORDER of two locks matters: recording a stop takes this lock and then reads the contact row, while a merge locks the contact rows and then reaches for this lock inside CarryStopsTx, which is a deadlock. Splitting the lock out lets the merge take it first. The write it precedes, CarryStopsTx, IS gated and stays gated; gating the lock as well would refuse the merge paths that legitimately hold lead:update or contact:create rather than contact:update, which is the refusal that made this seam wrong in the first place. The worst a caller with no grant achieves is to make their own transaction wait",

	"internal/modules/activities:LabeledCaptureCountSince": "a COUNT and nothing else: it answers how many captured activities the classify pass settled (labeled or declined) since a date, for the AI-cost arithmetic on the backfill preview. No row, no id and no text leaves it, so there is nothing for a row gate to withhold — and the number is the installation's, not one caller's. Reached from a signed-in human's preview request rather than a worker, which is why the bound is stated as the shape of the answer rather than the principal",

	"internal/modules/capture:CorrespondsWith": "a bool the verdict engine asks itself while deciding whether an address corresponds with us, under the system principal on the capture path. It returns no row and reaches no caller: the answer goes into a verdict that is itself audited, and a human never invokes it",

	"internal/modules/capture:TimesJudgedNotAContact": "a COUNT the verdict engine asks itself before letting one creating answer overturn an address's own settled history, under the system principal on the capture path. What leaves the call is an integer — never a row, never an address, never a kind or a confidence — so there is nothing for a row gate to withhold. Its subject is not caller-chosen in the sense a gate protects: the address comes off the ledger row the pass already claimed, never from a request, and the answer is the same for anyone who could name that address. Same posture and same bound as CorrespondsWith above, which the same engine asks on the same store",

	"internal/modules/capture:ListMine": "the caller's OWN traffic, and the predicate is the caller: it reads the actor off the context and refuses an invocation naming no member, then selects on that user id. There is no id from the request to gate — a caller can only ever ask about themselves",

	"internal/modules/capture:ReleaseIfHidden":                "the confidentiality engine releases a claimed thread under the system principal on the background pass when its first mail was hidden since the claim. It returns only a bool and returns no mail, so it discloses nothing to any caller.",
	"internal/modules/capture:SweepOlderThan":                 "a retention sweep that deletes traces past their window and returns a count. Run by the worker under the system principal, on a clock rather than a request; no caller names a row and nothing is disclosed",
	"internal/modules/capture:SlimBatch":                      "the raw-capture part sweep, run by the worker under the system principal on a clock rather than a request. Same posture as SweepOlderThan above and bounded the same way: no caller names a row, no id or value comes from a request, and its subject is derived entirely from the database — the unstamped rows, and the attachment rows already joined to them. It returns COUNTS (rows considered, rows slimmed, parts it could not prove, payload bytes freed) and never a row, an id or any message text, so there is nothing for a row gate to withhold. An object gate would refuse the only caller: the system principal holds no object grants, and a human cannot invoke this at all. What it writes is narrower than what a gate would protect — it removes an attachment's octets from raw_capture only after proving the object store holds them, and TestTheSweepSlimsOnlyWhatItCanProve holds that a message whose bytes were never staged keeps them", // #nosec G101 -- waiver rationales for the fitness gate, not credentials
	"internal/modules/knowledge:ReconcileHandbook":            "brings the shipped handbook corpus in line with the pages THIS BINARY carries, reached from nothing but the api boot step, which runs under a system principal holding no object grants at all \u2014 so there is no human grant a gate here could consult, and adding one would refuse the only caller rather than protect anything. Nothing about its subject is caller-chosen: the pages come from the embedded filesystem compiled into the binary, and every row it touches is found by `managed_source = 'handbook'`, so a corpus or document a contact created is unreachable from here by construction \u2014 TestTheReconciliationLeavesAWorkspacesOwnCorpusAlone holds that. The tenant is bound the way every boot write is: bootLedgerScope resolves the installation's workspace and binds the transaction to it, and the boot cannot pick another. It returns a COUNT of pages written, never a row and never any prose",
	"internal/modules/knowledge:EmbedDocument":                "gives one document's passages their vectors, reached from the ingest worker and from the drift sweep, both of which run under a system principal holding no object grants. There is no human grant to consult and no row a caller chose: it takes a document id the calling job already read from a row, reads only that document's passages, and writes only vectors back onto them. It exposes NOTHING — no text leaves, no row is returned, and the count it answers is a number of rows touched. A gate here would refuse the only two callers and protect no one. Reading what a passage says is the ask's business, and the ask is gated",
	"internal/modules/knowledge:SweepAbandonedIngests":        "closes the ingests that stopped without saying so \u2014 a document left `running` by a process that died on its LAST attempt, which River cannot rescue because there is no attempt left to run. Reached only from the periodic drift sweep, under the same system principal and the same workspace binding as SweepCorpusDrift beside it, and bounded the same way: the sweep's args declare one workspace and workspaceJobCtx binds the transaction to it. It takes no id and no caller-chosen value \u2014 its subject is derived entirely from the database's own clock against ingest_started_at \u2014 and it returns a count, never a row. A gate here would refuse the only caller and protect nothing; what it protects AGAINST is a corpus permanently unaskable because one upload's worker was killed",
	"internal/modules/knowledge:EmbedIngest":                  "EmbedDocument for the attempt BeginIngest opened, reached only from the knowledge_ingest worker under a system principal with no object grants, so there is no human grant to consult. It takes the document id the admitted job carries and the source BeginIngest returned for that same document, and writes back only vectors that document itself held before the attempt, or ones the embed lane computed for its passages. Like EmbedDocument it returns no row and no text, only a count of model calls",
	"internal/modules/knowledge:SweepCorpusDrift":             "re-embeds the workspace's passages whose vectors were computed under a binding that is no longer live. It repairs an index over the WHOLE workspace rather than one caller's row scope \u2014 the same posture as search's SweepWorkspaceEmbeddingDrift, which it rides beside \u2014 so a row-scope gate would be the wrong shape and an object gate would refuse the periodic worker that is its only caller. The tenant is bound as every job's is: the sweep's args declare one workspace and workspaceJobCtx binds the transaction to it. Like EmbedDocument it returns no row and no text, only a count of what it repaired",
	"internal/modules/knowledge:BeginIngest":                  "the ingest job's own lifecycle, reached from nothing but the knowledge_ingest worker, which runs under a system principal with no object grants at all — so there is no human grant a gate here could consult, and adding one would refuse the worker rather than protect anything. What bounds the call is the DOCUMENT ID the admitted job carries: every statement is keyed on it, and the job is only ever enqueued inside the transaction that writes that row, by an upload that HAS passed knowledge_document:create. The tenant is bound the same way every job's is — the args declare one workspace, workspaceJobCtx binds the transaction to it, and a worker cannot pick its own. Anything a contact may do to a corpus document — upload it, list it, delete it — is a separate gated entry point. BeginIngest additionally writes nothing a caller chose: it moves the row to running, reads the vectors of what the previous attempt left for the same document, and deletes it",
	"internal/modules/knowledge:IngestOwed":                   "the ingest job's own lifecycle, reached from nothing but the knowledge_ingest worker, which runs under a system principal with no object grants at all — so there is no human grant a gate here could consult, and adding one would refuse the worker rather than protect anything. What bounds the call is the DOCUMENT ID the admitted job carries: every statement is keyed on it, and the job is only ever enqueued inside the transaction that writes that row, by an upload that HAS passed knowledge_document:create. The tenant is bound the same way every job's is — the args declare one workspace, workspaceJobCtx binds the transaction to it, and a worker cannot pick its own. Anything a contact may do to a corpus document — upload it, list it, delete it — is a separate gated entry point. IngestOwed writes nothing and answers one yes or no about the row the job carries",
	"internal/modules/knowledge:WriteChunks":                  "the ingest job's own lifecycle, reached from nothing but the knowledge_ingest worker, which runs under a system principal with no object grants at all — so there is no human grant a gate here could consult, and adding one would refuse the worker rather than protect anything. What bounds the call is the DOCUMENT ID the admitted job carries: every statement is keyed on it, and the job is only ever enqueued inside the transaction that writes that row, by an upload that HAS passed knowledge_document:create. The tenant is bound the same way every job's is — the args declare one workspace, workspaceJobCtx binds the transaction to it, and a worker cannot pick its own. Anything a contact may do to a corpus document — upload it, list it, delete it — is a separate gated entry point. WriteChunks re-reads the document's archived_at under a row lock before it writes, so an archive that raced the attempt still wins",
	"internal/modules/knowledge:FinishIngest":                 "the ingest job's own lifecycle, reached from nothing but the knowledge_ingest worker, which runs under a system principal with no object grants at all — so there is no human grant a gate here could consult, and adding one would refuse the worker rather than protect anything. What bounds the call is the DOCUMENT ID the admitted job carries: every statement is keyed on it, and the job is only ever enqueued inside the transaction that writes that row, by an upload that HAS passed knowledge_document:create. The tenant is bound the same way every job's is — the args declare one workspace, workspaceJobCtx binds the transaction to it, and a worker cannot pick its own. Anything a contact may do to a corpus document — upload it, list it, delete it — is a separate gated entry point. FinishIngest only closes a row this attempt opened",
	"internal/modules/knowledge:FailIngest":                   "the ingest job's own lifecycle, reached from nothing but the knowledge_ingest worker, which runs under a system principal with no object grants at all — so there is no human grant a gate here could consult, and adding one would refuse the worker rather than protect anything. What bounds the call is the DOCUMENT ID the admitted job carries: every statement is keyed on it, and the job is only ever enqueued inside the transaction that writes that row, by an upload that HAS passed knowledge_document:create. The tenant is bound the same way every job's is — the args declare one workspace, workspaceJobCtx binds the transaction to it, and a worker cannot pick its own. Anything a contact may do to a corpus document — upload it, list it, delete it — is a separate gated entry point. FailIngest has TWO callers and the record names both: the ingest worker, once River's attempts are exhausted, and SweepAbandonedIngests, for a document whose worker died on its LAST attempt \u2014 where no attempt was ever exhausted because there was nothing left to rescue. Both run under the same system principal and the same workspace binding, so the waiver holds for both; a rationale naming one of them would be a ratification record that is quietly false",
	"internal/modules/contacts:RetractCaptureOnlyContactTx":   "withdraws a contact CAPTURE created, once a classifier's verdict disowned it. It has THREE callers and the record names all of them: the confidentiality verdict engine's apply, for a thread judged the mailbox owner's private life; the counterparty verdict engine's noise arm, for a sender judged newsletter, transactional or spam; and the link-reconcile retraction sweep, for senders whose noise verdict or standing keep_out predates that arm. Every one runs under a system principal holding no object grants — the two engines inside the transaction that carries the verdict, the sweep in a per-row transaction that first re-reads the answer that selected the contact (NoiseJudgedStandsTx) — so there is no human grant a gate here could consult, and adding one would refuse every caller. Nothing about its subject is caller-chosen in the sense a gate protects: each caller derives WHICH records from capture's own tables, and this refuses every record that is not narrowly its own to withdraw — a human-created one, one a human has edited, one already promoted to the workspace, or one belonging to another seat. It archives, which is reversible and audited: archiveContactRows lands the write shape, so a retraction leaves the same audit row a human's archive would. It returns a bool, never a row and never any of the contact's data",
	"internal/modules/contacts:CaptureOnlyHoldersOfAddressTx": "the candidate scan feeding RetractCaptureOnlyContactTx: which capture-created, still owner-scoped contacts hold this address. Reached only from the counterparty verdict engine's noise arm, on the verdict's own transaction, under a system principal holding no object grants — no human grant exists for a gate to consult, and one would refuse the only caller. Its subject is not caller-chosen in the sense a gate protects: the address comes off the ledger row being resolved, which capture wrote from the message's own headers. It returns ids and owner ids only — never a name, an email row or any of the contact's data — and every id it returns is handed to the retraction beside it, which re-checks the full eligibility predicate before touching anything",
	"internal/modules/capture:NoiseJudgedStandsTx":            "the per-retraction recheck the two entries above already name as what confines their write: it re-asks, on the retraction's own transaction, the very predicate NoiseJudgedContacts selected on, because the scan and the archive are separate transactions and a keep_out withdrawn or a verdict corrected between them must call the archive off. Run under the system principal with no request and no human actor, from the link-reconcile sweep and nowhere else — so there is no human grant a gate could consult, and one would refuse the only caller. It writes nothing and returns a BOOL: never a row, never an address, never anything about the contact. Its subject is not caller-chosen in the sense a gate protects — the email and owner id come off the row the sweep's own selector produced from capture's tables, and it answers the same question for any caller who could name that pair. Ratified alongside its siblings rather than gated, on the same argument they carry",
	"internal/modules/capture:AdoptStrandedMail":              "the link-reconcile sweep that imports mail a seat holds at an address they own but claimed too late, run under the system principal with no request and no human actor — the same posture as NoiseJudgedContacts beside it, and a gate here would refuse its only caller. It grants nobody anything a gate could withhold: the import row it writes says this seat's own mailbox received this message, and the SELECTION is what confines that — the address must already be in capture_owner_identity for the seat, and the message must have been captured by that seat's own connector credential. Both facts are the product's own, neither is caller-supplied. What it fixes is mail imported for NOBODY: held under a classified posture with no confidentiality question ever opened, which reads to every seat as the product being broken and let an unjudged thread pass for business in the retraction that follows",
	"internal/modules/capture:NoiseJudgedContacts":            "the link-reconcile retraction sweep's selector, run under the system principal with no request and no human actor — the same posture as StrandedContacts beside it. It reads contacts, the ledger and the sender overrides to find capture-only contacts an already-settled noise verdict or standing keep_out has disowned; it writes nothing. What confines the write that follows is not RBAC but three re-reads on the retraction's own transaction: NoiseJudgedStandsTx re-asks the very predicate this scan selected on, the correspondence bound is re-read beside it, and contacts.RetractCaptureOnlyContactTx re-checks the full eligibility under the contact row's lock",
	"internal/modules/capture:SettledPersonalThreads":         "the link-reconcile sweep's own selector, run under the system principal with no request and no human actor — the same posture as NoiseJudgedContacts beside it, and a gate here would refuse its only caller. It writes nothing, and it discloses nothing about a contact: the contact table is reached only inside an EXISTS, so no contact column leaves the query. What it ANSWERS is a thread key and the seat's own user id — which private conversations still have work owing, never who is on them. The write that follows is confined by ContactsOrphanedByPrivacyTx re-read on the retraction's own transaction, and by contacts.RetractCaptureOnlyContactTx re-checking the full eligibility under the contact row's lock",
	"internal/modules/knowledge:OpenDocument":                 "streams a stored document's bytes for the ingest worker, by the stored source (key and checksum) BeginIngest returned from a row the same attempt just read — not by anything a caller supplies. It takes no id, resolves no row and reaches no table, so there is no subject for a row-scope gate to bound; what bounds it is that the only way to obtain a source is to have read the row that holds it, and that read is gated. The human path to a document's content is its own gated entry point, not this one",
	// Reached only from worker sweeps, approvals effect executors, or a
	// service that owns the gate above them. Each entry states which.
	// The Deal Room buyer edge. A buyer holds no seat, and every gate in
	// platform/auth refuses the buyer principal by kind, so the seat gates are
	// not what bounds these calls — the SESSION is. ResolveSession turns a
	// presented token into (participant, room) through one indexed lookup that
	// joins the participant on (id, room_id), and every other method here takes
	// that Session and puts its room and participant into the WHERE clause: a
	// buyer reaches their own row, their own room's latest release and their own
	// room's documents and conversation, and nothing else. TestPublicHandlersReachOnlyTheSessionScopedStore
	// and TestSessionScopedStoreNeverConsultsTheSeatGates (dealrooms) hold the
	// shape; the three anonymous operations are bounded by the credential digest
	// itself, which is the authentication.
	// Tx opens a transaction and runs the caller's function in it. It reads no
	// row and writes none, so there is nothing here for a gate to admit or
	// refuse: the gate belongs to the statements the caller then runs, and every
	// one of them takes its own. Exported only because storekit's list helper
	// takes the transaction opener rather than a database handle of its own.
	"internal/modules/automation:Claim":                       "the effect-level idempotency claim the workflow engine's create executor takes before writing (automation_effect_claim): reached only from ApplyActions inside a dispatched firing, which runs under the engine's system principal holding no object grants — so there is no human grant a gate could consult, and adding one would refuse the only caller. Nothing about its subject is caller-chosen: handler and trigger event come from the engine's own dispatch (engine_run.go stamps them onto the effect), the fingerprint is derived from the planned action, and the row it writes carries nothing but those three values and a timestamp. It answers a boolean and never returns a row. What a contact may do to the records the claim guards — the task the create then mints — is gated where that write happens, in the datasource provider's own store path",
	"internal/modules/automation:Confirm":                     "Claim's other half, and ungated for Claim's reasons: it stamps applied_at on the row that same firing just took, from inside the same dispatched firing under the same system principal. It takes no argument a caller chose — the three values addressing the row are the ones Claim was given — and it writes one timestamp, returning nothing. It cannot reach a row another firing holds: the statement matches only a claim still unapplied, so a late Confirm from a firing whose claim was reclaimed changes nothing. Without it a create that landed would look abandoned once its lease expired, and the record would be written a second time — which is the corruption the claim exists to stop",
	"internal/modules/deals:Tx":                               "opens a transaction and runs the caller's function in it; reads and writes nothing itself, and every statement inside takes its own gate",
	"internal/modules/projects:Tx":                            "opens a transaction and runs the caller's function in it; reads and writes nothing itself, and every statement inside takes its own gate",
	"internal/modules/dealrooms:PeekCredential":               "anonymous by design: answers only whether a credential digest is exchangeable, one EXISTS over the invitation joined to its live participant and unarchived room; no row leaves the call",
	"internal/modules/dealrooms:ExchangeCredential":           "the authentication itself: consumes the credential in one UPDATE whose WHERE is the exchangeable predicate, so the row it writes is the one the presented secret names; the session it opens is attributed to that participant",
	"internal/modules/dealrooms:ResolveSession":               "the session lookup every buyer request runs: one SELECT keyed on the token digest, joined to the participant on (id, room_id); it is what BINDS the buyer's authority, so there is no earlier gate for it to take",
	"internal/modules/dealrooms:SignOut":                      "revokes the session row whose id, participant and room the resolved Session names, and nothing else",
	"internal/modules/dealrooms:NoteLinkRequest":              "the self-service link request's record half: refuses every actor but linkRequestPrincipal and stamps only link_requested_at on live, non-preview seats matching the address — no content, no credential, no row created",
	"internal/modules/dealrooms:ReissueByEmail":               "the self-service link request: refuses every actor but linkRequestPrincipal, finds seats by the address the mail will go to, and hands credentials to the mailer only — the response body never carries them",
	"internal/modules/dealrooms:BuyerView":                    "reads the caller's own participant row and their room's latest release, both predicated on the Session's (participant, room); the live deal is never read",
	"internal/modules/dealrooms:BuyerThreads":                 "reads the threads and comments WHERE room_id = the session's room, after the room's standing says it serves content",
	"internal/modules/dealrooms:OpenBuyerThread":              "writes a thread and its first comment into the session's room, attributed to the session's participant, after liveRoomForBuyerWrite settled that the room is live and the capability admits writing; a document thread must name one the latest release publishes",
	"internal/modules/dealrooms:ReplyAsBuyer":                 "appends a comment to an open thread WHERE room_id = the session's room, under the same liveRoomForBuyerWrite gate",
	"internal/modules/dealrooms:BuyerDocuments":               "reads the manifest frozen in the latest release of the session's room — the snapshot column of one deal_room_release row selected by room_id — and nothing else",
	"internal/modules/dealrooms:BuyerDocumentLocator":         "resolves one published document to its storage key through deal_room_document WHERE id AND room_id = the session's room AND attachment_id = what the release froze; a document of another room, or one removed and never published, is absent",
	"internal/modules/dealrooms:NoteDocumentDelivered":        "records that the session's own seat received one document: a single INSERT of (the Session's room, the Session's participant, the document, 'document_downloaded'), never a read, and a preview seat records nothing. The Session IS the authority, and it was already resolved and used to serve the bytes this row reports",
	"internal/modules/contacts:LookupPlace":                   "the place cache holds no customer data: a place NAME and the coordinates a public geocoder gave for it — 'stuttgart' → 48.77, 9.18. Nothing in it is about a company, a contact or a workspace, and it is installation-global on purpose because a place is a place whoever asks. There is no subject for a grant to be about. The caller that reaches it (the geocode worker) is already gated on company.read for the company whose address it is resolving",
	"internal/modules/contacts:RememberPlace":                 "the write half of the same cache, with the same rationale: what it stores is a public coordinate for a public place name. The lookup that produced it was already authorized as a company read",
	"internal/modules/contacts:LookupPlaceCountries":          "the country half of the place cache: a place NAME and the country codes a public geocoder gave for it. Nothing in it is about a company, a contact or a workspace. The one caller, the address country check, is gated on read of the record whose address it checks",
	"internal/modules/contacts:RememberPlaceCountries":        "the write half of the same country cache, with the same rationale: a public place name and its country codes, no subject for a grant to be about",
	"internal/modules/contacts:LookupTechnical":               "the technical lookup cache holds no customer data: a DOMAIN and what the public internet answered about it — the MX host that receives its mail, the service labels its certificates reveal. Nothing in it is about a contact, and it is installation-global on purpose because a domain's DNS records are the same for every tenant that holds that domain. There is no subject for a grant to be about. The caller that reaches it (the technical lookup worker) is already gated on company.read for the company whose domain it is reading",
	"internal/modules/contacts:RememberTechnical":             "the write half of the same cache, with the same rationale, plus one of its own: what it stores has already been through the classifier, so the raw certificate hostnames — the only part that could ever carry a personal name — never reach it. The lookup that produced it was already authorized as a company read",
	"internal/platform/settings:WriteTx":                      "a transaction wrapper only: it opens the workspace-bound transaction and runs the caller's function, and every settings write inside goes through SetRawTx, which takes the entry's own update gate per key — the gate sits where the key is known, one level down",
	"internal/modules/activities:ReconcileExtractionActivity": "worker path (compose/jobs_aiactivity.go): the pass re-announces the CURRENT state of readings the AI-activity projection may be stale about, under the system principal. It changes no reading — it re-publishes what the rows already say, plus the rotation marker that keeps a bounded pass moving — so there is no decision here for a grant to govern, and a row-scope gate would narrow the repair to one rep's readings and leave every other contact's display permanently wrong. Attribution survives being ungated because reannounceCtx stamps each announcement with the READING's own requester as on-behalf-of, which is the actor the projection resolves ownership from; TestTheRepairKeepsTheReadingWithTheContactWhoAskedForIt holds that, and fails when the pass announces as itself",
	"internal/modules/aiactivity:Mine":                        "aiactivity.Store.Mine — the personal AI-activity read. It writes nothing, so there is no mutation for this gate to be the last line in front of, and its row scope is not an RBAC object but the attribution predicate itself: both statements filter on actor_user_id = the authenticated caller, so an occurrence this colleague did not cause is not reachable through it. The two ways an occurrence belongs to nobody are distinct columns and neither matches: work that is workspace-scoped by nature carries a NULL actor_user_id, and so does a departed contact's history, which stays as history and is shown to no one. The transport refuses a principal with no user identity before the store is called, and the operation is x-agent-access: human-only, which the generated agent-policy table enforces. Ratified here only as a subject the roots do not cover",
	"internal/modules/aiactivity:Troubled":                    "aiactivity.Store.Troubled — the personal troubled-runs read behind the ai_work_health lane. Ratified on Mine's ground, stated beside it: it writes nothing, both arms filter on actor_user_id = the authenticated caller, and the store itself refuses a caller with no contact behind it with the permission sentinel before any query — the arm the lane's withheld rendering depends on, held by TestTroubledWithNoContactIsRefusedWithTheSentinel",
	"internal/modules/aiactivity:ApplyStateChange":            "the projection's only writer, reached only from HandleEvent on cg:ai-activity under the system principal. There is no request and no human actor to gate: the event's own actor is what the row is attributed to, and it is read out of the envelope rather than chosen by any caller. The read that will serve these rows is where a contact's scope binds, and it is scoped to the caller's own user id per statement",
	"internal/modules/aiactivity:PurgeSettledBefore":          "worker path (compose/jobs_aiactivity.go): the retention pass drops settled occurrences past the installation's window, under the system principal. It is a whole-table delete by age with no subject and no actor — narrowing it by a grant would leave one contact's aged rows behind because nobody with the grant happened to run the pass",
	"internal/modules/aiactivity:CloseAbandonedRuns":          "worker path (compose/jobs_aiactivity.go): the same retention pass settles live occurrences whose lease ran out long ago with no settle behind it, under the system principal. A router start is closed only by a best-effort flush, and any source whose terminal event never landed leaves a live row nothing else reaches — the live feed has no time bound and the settled purge only sees settled rows. Like the purge beside it this is a whole-table sweep by age with no subject and no actor, and narrowing it by a grant would strand one contact's abandoned rows because nobody with the grant happened to run the pass. A carrier that still works re-arms with a higher attempt, which the projection admits over a row this closed",
	"internal/modules/activities:RefreshWaitingHorizon":       "worker path (compose/jobs_waitinghorizon.go): measures the installation's waiting horizon under the system principal and stores one number. It takes no id and no caller-chosen value, and the measurement is deliberately unscoped (waitingHorizonFor says why: two colleagues must be judged by one number), so a row-scope gate would make the stored horizon depend on who ran the pass. Nothing leaves it but a duration in days; no human invokes it",
	"internal/modules/activities:OverdueScheduledSends":       "worker path: the recovery pass reads messages whose moment has passed and whose alarm is gone, under the system principal. It returns IDS and no content, and it exists precisely to find rows no human is watching — a row-scope gate would narrow it to one rep's messages and leave everybody else's stranded, which is the failure it exists to end",
	"internal/modules/activities:ClearNotMineOnHandOff":       "the hand-off reconcile (compose/workflows.go, registered as system workflows on the four ownership events). Exempt from OBJECT RBAC because no human's grants can narrow a fact about who owns a record now, and a row-scope gate would be the wrong shape besides: the judgements it ends belong to OTHER readers, and narrowing to the caller's own would clear the one row a hand-off has no business clearing. NOT ungated: onlyTheOwnershipReconcile admits the system principal and refuses everyone else, because an open bulk write here would let any authenticated user put a record's whole thread back on every colleague's Worklist at once, each row indistinguishable from one a hand-off produced (TestAHumanMayNotReArmAColleaguesSetAside). Nothing else is caller-chosen: the record id comes off the event envelope the bus delivered, the owner is read from the record itself rather than supplied, and it returns a COUNT rather than any row",
	"internal/modules/activities:RearmScheduledSend":          "worker path: the recovery pass re-enqueues the alarm a message lost, under the system principal. It changes nothing about the message — not its moment, not its state — so there is no decision here for a grant to govern; what it restores is the ordinary fire path, which takes every gate itself when it runs",
	"internal/modules/activities:HoldScheduledSend":           "worker path: the scheduled-send timer hands a message back to a human when the sender no longer resolves or the ladder is exhausted, under the system principal — the human whose authority it WOULD have used is exactly the one that failed to resolve, so there is no actor to gate on",
	"internal/modules/activities:RescheduleInTx":              "the write half of RescheduleScheduledSend, which takes the gate; split so a decision releasing this work can consume its approval and do it in ONE transaction (approvals.RedeemAndApply). Both callers gate first — the endpoint through its public half, the held-card effect through the decision the inbox already narrowed to this rep",
	"internal/modules/activities:CancelInTx":                  "the write half of CancelScheduledSend, gated by the same two callers and split for the same reason: a rejection and the cancellation it releases have to commit together, which a method opening its own transaction cannot do",
	"internal/modules/ai:CostReport":                          "aggregates this installation's ai_call rows into totals and returns no record; the cost surface above it takes the grant, and there is nothing here for object RBAC to narrow",
	"internal/modules/ai:DueDeferredBuilds":                   "worker sweep: walks the fleet workspace-by-workspace for builds to re-offer, under the system principal — no human actor exists to gate",
	"internal/modules/ai:RateFor":                             "reads the provider rate card (model pricing), not tenant data — it returns no record and there is no object to grant on",
	"internal/modules/ai:ServedTaskTotals":                    "aggregate of this installation's calls for compose/costestimate; returns counts and totals, never a record, so there is no row whose visibility a gate could decide",
	"internal/modules/approvals:MarkLapsedRedemptions":        "worker sweep (compose/jobs_approvalexpiry.go), riding the same tick as ExpireDue beside it and holding the same posture. It EXECUTES NOTHING \u2014 an agent-minted staging has no server-side executor by design (ADR-0055), which is the whole reason its work can go undone silently \u2014 and writes only the effect-failure mark decide.go already writes, on rows whose subject nothing about the caller chose: the predicate is the redemption clock. Exempt from OBJECT RBAC because no human's grants can narrow a fact about a window that closed, but NOT ungated: onlyTheExpirySweep admits the system principal presenting ExpiryActor and refuses everyone else, because an open bulk write here would let any authenticated user tell every approver in the workspace that their decisions were never carried out, each row indistinguishable from one this sweep found (TestOnlyTheExpirySweepMayMarkLapsedRedemptions)",
	"internal/modules/introductions:ExpireDue":                "worker sweep (compose/jobs_introexpiry.go): it records the answer a PASSED DEADLINE already gave — a colleague's silence — which is why the audit row names the clock and not a human. Exempt from OBJECT RBAC because no human's grants can narrow a close no human chose, and a row-scope gate would be the wrong shape besides: an ask is between two colleagues and the sweep is party to neither. NOT ungated: onlyTheExpirySweep admits the system principal presenting ExpiryActor and refuses everyone else, because an open bulk-close would let any authenticated user cancel every open introduction in the installation at once, each one audited as though the clock had done it (TestOnlyTheClockMayExpireIntroductions). Nothing is caller-chosen: it takes no id, its subject is derived entirely from the database's own clock against due_at, and it returns a COUNT rather than any row",
	"internal/modules/capture:AgeOutReviewTx":                 "age-out sweep write inside the caller's transaction",
	"internal/modules/capture:AwaitingReview":                 "review-queue sweep (compose/captureverdictsweeps.go) under the system principal",
	"internal/modules/capture:RecordOutcomeTx":                "writes the confidentiality verdict onto the seat's own import row, on the SAME transaction as ResolveAs, which the sweep already claimed the ledger row under. The claim is the authority and there is no principal to gate: the pass runs as the system principal, which bypasses object RBAC anyway. What confines the write is provenance — the user_id it stamps comes from the ledger row, written at capture from the authenticated connector principal",
	"internal/modules/capture:RecordOutcomeOnThreadTx":        "the same verdict write as RecordOutcomeTx, applied to the messages of the thread this seat had ALREADY imported when the answer came back. Same transaction, same claim, same absence of a principal — and the same confinement: user_id comes from the ledger row and the stamp is scoped to it, so one seat's answer never reaches a colleague's contribution. The thread and seat are the CALLER's to supply and this function does not verify they were claimed together — the one caller passes the claimed row's own fields, and a second caller owes the same. What bounds WHICH messages it may open is not RBAC but the admission rule it shares with inheritedVerdictTx: a sibling takes an opening verdict only from a party the verdict actually read",
	"internal/modules/capture:RecordOutcomeOnRowTx":           "RecordOutcomeTx and RecordOutcomeOnWholeThreadTx for a mail question, or the same verdict stamp on the messages of a chat burst the model read. Same transaction, same claim, same absence of a principal, and the same confinement: user_id comes from the claimed ledger row and every stamp is scoped to it",
	"internal/modules/capture:RecordOutcomeOnWholeThreadTx":   "RecordOutcomeOnThreadTx repeated in the same transaction until a pass stamps less than a full batch, for the live verdict path. It adds no write and no input of its own, so it carries the same confinement: the seat comes from the ledger row and every stamp is scoped to it",
	"internal/modules/capture:ThreadsWithUndecidedMessages":   "the repair sweep's selector, run by the confidentiality job under the system principal — no request and no human actor. It reads the ledger and the seat's own import rows to find questions whose answer never reached their messages; it writes nothing. The rows it returns are unlocked snapshots; re-reading each under a lock before acting is the CALLER's obligation, which FinishSettledThreads meets through LockSettledThreadTx and a second caller would owe too",
	"internal/modules/capture:LockSettledThreadTx":            "takes the ledger row the selector named and re-reads its answer under the lock, so the repair applies the answer the row still holds rather than the one the listing saw. Same sweep, same system principal — which this function does not itself verify: it is reached only from the confidentiality job, and a caller on a request path would be the thing to refuse. A pending row is refused because a question nobody has answered is the classifier's, not the repair's",
	"internal/modules/capture:StrandedContacts":               "the link-reconcile sweep's selector, run under the system principal with no request and no human actor. It reads contacts and the ledger to find captured contacts nobody was ever asked about; it writes nothing. What confines the WRITE that follows is not RBAC but provenance: the owner it carries is the contact row's own owner_id, set at capture from the authenticated connector principal, and a row without one is skipped rather than assigned to somebody",
	"internal/modules/capture:AskWhoseRecord":                 "opens the question the capture path could not, through the same askWhoseRecordTx that path uses — same table, same ceiling, same terminal-answer check. Same sweep and same system principal as the selector above; the address and owner come from the row it was handed, never from a request",
	"internal/modules/capture:EnsureTx":                       "opens a thread's confidentiality question from INSIDE the capture transaction, under the connector principal the sink already took the grant for; a gate here would ask a second time about the same admission, and a message that landed would have nobody scheduled to judge it",
	"internal/modules/capture:ClaimDue":                       "worker sweep (compose/captureverdict.go): claims due pending counterparties under the system principal; no request, no human actor",
	"internal/modules/capture:PassCap":                        "answers one integer, the cap on how many threads the confidentiality pass judges, to the pass itself under the system principal that holds no capture_settings grant. It returns no row and names no record; the admin-facing read and write of the same value go through the SettingsStore gate",
	"internal/modules/capture:ClaimReviewForAgeOut":           "the claim that serializes the age-out sweep; system principal, no request path",
	"internal/modules/capture:CorrectResolution":              "sweep correction of a verdict it wrote itself, inside the caller's transaction",
	"internal/modules/capture:Defer":                          "sweep bookkeeping for a claimed row — reschedule with backoff; reached only from the same system-principal loop as ClaimDue",
	"internal/modules/capture:ExpireExhausted":                "auto-enrich sweep expiring exhausted budget slots",
	"internal/modules/privacy:Posture":                        "PostureStore.Posture reads one setting through config.StoredVal, which takes settings.RequireRead first — the object grant PER SETTING against the object the entry declares (auth.Require(def.Object(), ActionRead)), which for privacy.RetainOnly is retention_policy. internal/platform/settings is one of THIS gate's roots, so that gate is judged here directly rather than assumed; re-gating in the wrapper would re-check the same read against the same object, the capture:Get shape exactly. SetPosture beside it DOES gate, because its nil branch never reaches the settings write",
	"internal/modules/capture:AutoEnrichOn":                   "the same shape as capture:Get above: one setting read through config.StoredVal, whose settings.RequireRead takes the entry's capture_settings read grant, so re-gating here would check the same read twice",
	"internal/modules/capture:SiteReadLimits":                 "the same shape as capture:Get above: each limit is read through config.StoredValTx, whose settings.RequireRead takes the per-setting object grant (capture_settings for all three), so re-gating here would check the same read twice",
	"internal/modules/capture:LadderByActivityID":             "the bound is a PREDICATE IN THE SQL, not a grant: the lookup selects `user_id = <caller>` and can express nothing else, so it reaches only rows the calling member's own connection produced. There is no object to gate on because capture_trace rows answer to their owner rather than to a grant — 0258 is categorical that no grant widens them — and an auth.Require here would check the wrong question. The sibling LadderByTraceID asks auth.Allows itself, but only to decide whether to ALSO admit workspace-owned rows (user_id IS NULL), and hides such a row with auth.HideRow when the answer is no; this call has no such branch, since a shared binding's rows are reached through the trace id, never through somebody's activity",
	"internal/modules/capture:LinkProposal":                   "sweep bookkeeping: binds the staged proposal to the pending row it was raised from",
	"internal/modules/capture:ListDueCompanies":               "auto-enrich sweep (compose/captureautoenrich.go) under the system principal",
	"internal/modules/capture:MarkQueued":                     "auto-enrich sweep bookkeeping for a company it just queued",
	"internal/modules/capture:MarkResolved":                   "records the outcome of an auto-applied deep read; effect-executor path, the approval is the authority",
	"internal/modules/capture:NoiseMailForTx":                 "sweep read inside the caller's transaction, selecting the loop's own claimed activities",
	"internal/modules/capture:NoiseMailToHide":                "retention sweep read: noise mail eligible for hiding",
	"internal/modules/capture:NoiseMailToRedact":              "retention sweep read: noise mail past its redaction window",
	"internal/modules/capture:ClaimNoiseMailForRedactionTx":   "retention sweep lock inside the caller's transaction, re-asking the redaction predicate of one message the same sweep selected",
	"internal/modules/capture:StalledBacklogSeats":            "sweep read: which seats have pending dispositions nothing has touched. It answers seat ids and counts, never an address or a subject, and its only caller runs under the verdict pass's system principal to tell each seat their own backlog stopped moving",
	"internal/modules/capture:PurgeRawCaptureTx":              "retention sweep purge inside the caller's transaction, over activities the same sweep selected",
	"internal/modules/capture:ReconcileDeclined":              "sweep reconciling declined proposals back onto their pending rows",
	"internal/modules/capture:ReleaseBudget":                  "returns the slot ReserveBudget took, same sweep",
	"internal/modules/capture:ReserveBudget":                  "auto-enrich budget reservation for the sweep's own slot; an accounting write with no record and no actor",
	"internal/modules/capture:Resolve":                        "sweep verdict write for a row the loop already claimed; the claim is the authority and there is no principal to gate",
	"internal/modules/contacts:ContactsOwedACohortRepair":     "the nightly repair's selector: it lists contacts whose captured mail is not on their record yet, reads nothing but ids, and is reached only from the link_reconcile sweep under the system principal — there is no human in a sweep for object-RBAC to admit",
	"internal/modules/contacts:RepairContactCohort":           "PromoteContactCohortTx on its own transaction for the sweep that owns no other write; the repair it runs is ratified beside it, and attaching mail the workspace already holds to a record it already has creates nothing and admits nobody",
	"internal/modules/contacts:DomainsOwedTheirContacts":      "the same sweep's other selector: companies whose domain has contacts with no employer. It runs as the system BECAUSE no human may do it — attaching a contact to a company is a write about the CONTACT, and a rep naming a company holds no authority over contacts they cannot see",
	"internal/modules/contacts:AttachDomainBacklog":           "the plant that answers that selector, the same one the domain-triage verdict runs: it never reassigns anybody a human already placed, takes its own row locks, and is reached only from the sweep",
	"internal/modules/contacts:PromoteContactCohortTx":        "the repair that makes a contact's captured cohort independent of the order it arrived in: it attaches mail the workspace already holds to a record it already has, and creates nothing. Reached from the verdict sweep on its transaction and from the contact-event consumer, neither of which has a human principal for object-RBAC to admit; the rows it can touch are bounded by the contact's own live addresses",
	"internal/modules/contacts:PromoteHeldContactCohortTx":    "PromoteContactCohortTx for a caller that has already locked or written the contact: the same repair, which skips an activity another transaction holds. Reached from the verdict, the held-contact release and the owner's publish, each of which has run its own authority check on the contact before it calls this",
	"internal/modules/contacts:SuppressBulkSenderDomainTx":    "the verdict engine's own effect, inside the transaction that concluded the sender is bulk mail; it runs under the system principal with no human actor, exactly like the ClaimDue sweep that reaches it",
	"internal/modules/capture:ResolveAs":                      "the same sweep verdict write as Resolve, recording the sender kind alongside the status; same claim, same absence of a principal",
	"internal/modules/capture:ResolveReviewed":                "approvals EFFECT EXECUTOR (compose/captureverdictaccept.go): it runs after a human approved the staged review, and the approval record is the authority — the approvals surface took the grant",
	"internal/modules/capture:ResolveReviewedAs":              "the same approvals effect executor as ResolveReviewed, recording the sender kind the human's acceptance implies; same approval record, same authority",
	"internal/modules/capture:ParkedByExhaustion":             "operator recovery read: the sender questions an outage parked in a named window. Runs under the installation's system principal from the worker command, with no seat to narrow to, the same posture as the sweeps that retire them; it hands back ledger ids only to the reopen that follows",
	"internal/modules/capture:CountParkedByExhaustion":        "the dry-run count of ParkedByExhaustion: one number, no row, under the same system principal",
	"internal/modules/capture:ClaimParkedForReopen":           "operator recovery: locks one parked sender question so a concurrent human decision is ordered against the reopen. System principal from the worker command, the same path as ClaimReviewForAgeOut; it re-checks that the row is still the one the window parked",
	"internal/modules/capture:ReopenParkedTx":                 "operator recovery write: puts a parked sender question back in the queue on the caller's transaction and audits it. System principal from the worker command, the same posture as RetireExhausted, which parked it; a human's decision moves the row out of `unsure` and so out of its reach",
	"internal/modules/capture:ParkedEnrichments":              "operator recovery read: the companies whose auto-enrich an outage exhausted in a named window. System principal from the worker command, the posture of the auto-enrich sweep that exhausted them; it hands back company ids only to the reopen that follows",
	"internal/modules/capture:CountParkedEnrichments":         "the dry-run count of ParkedEnrichments: one number, no row, under the same system principal",
	"internal/modules/capture:ReopenEnrichment":               "operator recovery write: gives one exhausted auto-enrich cursor a fresh allowance and audits it. System principal from the worker command, the posture of ExpireExhausted, which stopped it; it skips a company that is archived or already has a dossier",
	"internal/modules/capture:Retire":                         "sweep bookkeeping: retires a pending row the loop has finished with, same system-principal path as ClaimDue",
	"internal/modules/capture:RetireExhausted":                "sweep retiring rows that exhausted their attempts",
	"internal/modules/capture:StaleReviews":                   "sweep read: reviews past their window, for the age-out loop",
	"internal/modules/identity:GetInstallation":               "reads the three installation settings through platform/settings.Store.Raw, which takes the object grant PER SETTING against the object each entry declares — and which THIS gate judges directly, since internal/platform/settings is one of its roots. Gating again here would re-check the same thing against a coarser object; the lock-state probe beside it reads no setting value, only whether a deal has converted",
	// The kill switch inside the caller's transaction, for a caller with its
	// own half of the same fact to commit — withdrawing a standing overnight
	// grant ends the answer and the credential together. Bounded by the
	// ownership check the shared revokePassportTx performs on every path: a
	// passport whose on_behalf_of is not the caller reads as absent unless they
	// hold the admin role, so this exported form can no more reach a
	// colleague's credential than the pool-opening one it wraps.
	"internal/modules/identity:MintSetupToken":                 "pre-authentication by construction (ADR-0105): it issues the credential a claim is made WITH, and it REFUSES on an installation that holds a company — checked in its own transaction under the installation advisory lock, so the sentence is enforced rather than assumed of its callers. Before that point there are no roles, no users and nobody who could hold a grant. What bounds abuse is the single-outstanding partial index: a second call while one is live is refused rather than issuing a rival credential",
	"internal/modules/identity:EnsureServiceMembers":           "the boot step that gives each composed unit that lands records its service member. It runs as the system principal before anything serves, so there is no caller to hold a grant. It takes no input from a request: the units are the compiled-in set. It is idempotent under the authorization lock and never touches a unit whose member row already exists, archived or not",
	"internal/modules/identity:ChangePassword":                 "acts on the CALLER's own row and nobody else's: it reads the user id off the bound principal rather than taking one, so there is no other account it could reach and no object for a grant to narrow. What authorizes it is not the session but the CURRENT PASSWORD, verified inside the transaction — a stricter bar than any role, and the reason a stolen session cannot use it. A caller with no user behind it (agent seat, system principal) is refused outright",
	"internal/modules/identity:MyDelivery":                     "reads the CALLER's own row and nobody else's: the user id comes off the bound principal rather than from a parameter, so there is no other account it could reach and no object for a grant to narrow — the same shape as SaveMyLocale below. It refuses every principal that is not a human seat, agents included, because what lands in a contact's inbox is theirs and an agent acting under their authority must not read it",
	"internal/modules/identity:SaveMyDisplayName":              "writes the CALLER's own row and nobody else's, on the same terms as SaveMyLocale below: the id comes off the bound principal rather than from a parameter, so there is no other account it could reach and no object for a grant to narrow. It refuses every principal that is not a human seat, agents included, because an agent carrying its grantor's authority must not rename its grantor. The name is trimmed, bounded by the contract's own length, and written only to a LIVE member — a deactivated seat is refused, so a departed colleague cannot go on renaming themselves in the pickers their old records appear in",
	"internal/modules/identity:SetMyAvatar":                    "writes the CALLER's own row and nobody else's, on the same terms as SaveMyTimezone: selfScoped takes the id off the principal and no parameter names an account, so it can set no other seat's picture. An agent is refused, because the face colleagues recognize a member by is that member's call. It writes only a LIVE member",
	"internal/modules/identity:RemoveMyAvatar":                 "writes the CALLER's own row and nobody else's, on the same terms as SetMyAvatar above: selfScoped takes the id off the principal and no parameter names an account. Taking one's own picture off is that member's call, an agent is refused, and only a LIVE member is written",
	"internal/modules/identity:SaveMyGreetingName":             "writes the CALLER's own row and nobody else's, on the same terms as SaveMyDisplayName above: the id comes off the bound principal rather than from a parameter, and every principal that is not a human seat is refused, agents included. The name is flattened to one line, bounded by the contract's own length, and written only to a LIVE member",
	"internal/modules/identity:MyWorkingHours":                 "reads the CALLER's own row and nobody else's, on the same terms as MyDelivery above: the user id comes off the bound principal rather than from a parameter, so there is no other account it could reach. It answers when this contact is bookable and whether they chose it, which is a fact about their own week",
	"internal/modules/identity:SaveMyTimezone":                 "writes the CALLER's own row and nobody else's, on the same terms as SaveMyWorkingHours: selfScoped takes the id off the principal and no parameter names an account. An agent acting under someone's authority is refused, because the zone a user reads in is that user's call",
	"internal/modules/identity:SaveMyWorkingHours":             "writes the CALLER's own row and nobody else's, on the same terms as SaveMyLocale below: the id comes off the principal and no parameter names an account. An agent acting under someone's authority is refused, because when a contact is bookable is that contact's call — and an installation-wide version of this setting, which an admin WOULD gate, is the shape the design refuses (docs/explanation/scheduling.md)",
	"internal/modules/identity:ListSessions":                   "reads the CALLER's own rows and nobody else's, on the same terms as MyWorkingHours above: the user id comes off the bound principal via selfScoped rather than from a parameter, so there is no other account it could reach and no object for a grant to narrow. It lists the sessions open under that member's account — a fact about their own sign-ins — and the opaque token behind each is never read back. A principal with no human behind it is refused",
	"internal/modules/identity:RevokeSession":                  "acts on the CALLER's own rows and nobody else's: the user id comes off the bound principal via selfScoped, not a parameter, and every statement is scoped to it, so a session id belonging to anyone else is a row-scope miss answered as not-found rather than a reachable object. Ending one's own session is session self-management, the same self-scoping ChangePassword above relies on, and a principal with no human behind it is refused outright",
	"internal/modules/identity:StartTOTPEnrolment":             "acts on the CALLER's own enrolment and nobody else's: selfScoped takes the user id off the bound principal, never a parameter, so it can enrol no other account. Setting up a second factor is a member's own choice about their own login, the same self-scoping SaveMyWorkingHours relies on; a principal with no human behind it is refused",
	"internal/modules/identity:ConfirmTOTP":                    "confirms the CALLER's own pending enrolment and nobody else's: selfScoped takes the user id off the bound principal, not a parameter, so it can confirm no other account's factor. Authorized by the caller's current password, verified as ChangePassword verifies it, and by a valid code against the caller's own sealed secret; a non-human principal is refused",
	"internal/modules/identity:MFAEnrolment":                   "reads the CALLER's own second-factor state and nobody else's: the user id comes off the bound principal via selfScoped, not a parameter, so there is no other account it could report on. It answers whether this member has a factor and how many recovery codes remain, a fact about their own login, and refuses a principal with no human behind it",
	"internal/modules/identity:Reauthenticate":                 "renews the proof time of the CALLER's own session and nobody else's: selfScoped takes the user id off the bound principal, and the session row must belong to it. What authorizes it is the current password or a current second-factor code, verified inside the transaction, so a stolen session cannot use it to pass the recent sign-in check",
	"internal/modules/identity:DisableMFA":                     "removes the CALLER's own factor and nobody else's: selfScoped takes the user id off the bound principal, not a parameter, so it can disable no other account's second factor. Turning off one's own MFA is self-management like ChangePassword beside it, and removing a CONFIRMED factor additionally demands a current authenticator or recovery code in the same transaction — a session alone must not strip the factor guarding it; a principal with no human behind it is refused",
	"internal/modules/identity:SaveMyLocale":                   "writes the CALLER's own row and nobody else's: the user id comes off the bound principal rather than from a parameter, so there is no other account it could reach and no object for a grant to narrow — the same shape as ChangePassword above. It refuses every principal that is not a human seat, agents included, because a display language is a preference about a contact's own screen and an agent acting under someone's authority must not change what they read. The value is confined to the languages the product ships a catalog for; nothing else is written, and nothing is read back that the caller did not already have",
	"internal/modules/identity:SSOEnforced":                    "pre-authentication by construction: it reads the installation-wide enforced-SSO policy on an anonymous login request to decide whether that request may use the password path at all — gating it would demand the very credential the login is about to establish. It returns a single boolean about the installation, never anything about an account, and reads as the installation (system actor), the same anonymous posture the sign-in provider policy read already takes for the login screen",
	"internal/modules/identity:AdmissionSettings":              "pre-authentication by construction, the sibling of SSOEnforced: it reads the installation-wide require-MFA policy and the individual-performance switch so admission can decide whether a member with no factor is confined to the enrolment routes — two booleans about the installation, nothing about an account, both declared MachineryApplied. Gating it would demand a grant to answer a question that gates access itself",
	"internal/modules/identity:GroupRoleMap":                   "pre-authentication by construction, the third sibling of SSOEnforced and AdmissionSettings: it reads the installation-wide group→role grant map while a federated login is deciding what the arriving member holds — gating it would demand the very session the login is about to mint. It returns installation policy, never anything about an account, read as the installation (system actor); what a caller can do with it is bounded by resolveFederatedUser, which has already refused everyone the installation never invited",
	"internal/modules/identity:CompleteMFAChallenge":           "pre-authentication by construction, the second half of a password login: the signed 202 challenge the handler verified is the authorization, so there is no session principal to gate on — gating it would demand the very session it is about to mint. What authorizes it is possession of the second factor, verified against the member's own sealed secret or an unused recovery code inside the transaction, the same shape checkCredentials has on the password path; a wrong code is a neutral refusal and no session is minted",
	"internal/modules/identity:ClaimInstallation":              "pre-authentication by construction (ADR-0105): it CREATES the first admin, so there is no principal to gate on — gating it would require the grant it is about to mint. The setup token is the authorization, checked inside the same transaction as the create, and an installation that already holds a company is refused before the token is even read",
	"internal/modules/identity:RotateSetupToken":               "operator-only recovery, the same posture as reset-password beside it (ADR-0061 §4): reachable only from cmd/migrate with the OWNER DSN, never over HTTP, because rotating invalidates a live claim credential and that is precisely what an attacker wants while the operator still holds one. Like MintSetupToken it refuses on an installation that holds a company, under the installation advisory lock — before that point there is no principal to gate on, and after it there is nothing left to claim",
	"internal/modules/identity:SetupTokenOutstanding":          "answers one boolean — is this installation waiting to be claimed — to a caller who cannot authenticate because no user exists yet. It reads no tenant data and returns no record; the same fact is already visible to any stranger from the 503 every other route answers while unprovisioned, so there is nothing here a grant could withhold",
	"internal/modules/identity:ActorIdentity":                  "answers who the CALLER is, and nothing else: it reads display_name and email off the one app_user row the principal already authenticated as, resolving UserID then OnBehalfOf so an agent writes as the human whose authority it holds. There is no object to grant on for the same reason SeatNames has none — a seat is not a record — and this is one step narrower than SeatNames, which names colleagues where this names only the asker. Nothing here is disclosure: the caller presented these credentials to make the call, and the row it reads back is the one those credentials named. A principal with no human behind it, and a seat the installation does not hold, both answer empty rather than erroring, because an unsigned draft is the specified outcome there (DRAFT-AC-E-6)",
	"internal/modules/identity:ActorProfile":                   "ActorIdentity's fuller answer, for a surface that must NAME the caller rather than sign as them: the same one app_user row the principal already authenticated as, resolved the same way (UserID then OnBehalfOf), plus the locale and timezone that row holds. Everything above applies unchanged — a seat is not a record, so there is no object to grant on, and nothing here is disclosure because the caller presented these credentials to make the call. It is what the whoami tool answers, and an assistant that cannot say who it acts for cannot set an owner, assign a task, or write stored prose in the reader's language",
	"internal/modules/identity:Get":                            "onboarding wizard state, SELF-scoped: onboardingActor resolves the authenticated human and the query is keyed on user_id, so no object grant applies to your own checkpoint",
	"internal/modules/identity:Put":                            "the write half of the same self-scoped wizard state; onboardingActor is the gate and the row is keyed on the acting user",
	"internal/modules/integrations:ExecuteSubmit":              "worker execution (compose/jobs_providerruns.go) under the system principal: advances a run that QueueRun already object-gated (integrations grant) AND row-gated (EnsureVisible on the contact) when it was queued; the run id comes from the durable job the same transaction committed, no request path reaches it, and the egress lease inside it bounds what the call may touch",
	"internal/modules/integrations:Get":                        "SettingsStore.Get reads one integrations setting through config.StoredVal, which calls settings.RequireRead — the object grant PER SETTING against the object the entry declares (auth.Require(def.Object(), ActionRead)), which for AutomaticLookup is integrations. internal/platform/settings is one of THIS gate's roots, so that gate is judged here directly rather than assumed; re-gating in the wrapper would re-check the same read against the same object, the capture:Get shape exactly. Update beside it DOES gate, because its nil-patch branch never reaches the settings write",
	"internal/modules/integrations:RunDueSweep":                "worker sweep (compose/jobs_providerruns.go) under the system principal: drains runs already admitted at queue time — polls, claim recoveries and expiries on rows the sweep's own predicates select; no record is returned and no human actor exists on this path",
	"internal/modules/finance:RecordSyncFailure":               "the sweep's own bookkeeping for the pass it just failed, on the same connector-principal path as SyncConnection; it writes no tenant record, only the connection's attempt stamp, status and error code — and the audit row that names the transition, from the same principal that stamped the connection's own captured_by",
	"internal/modules/finance:SyncConnection":                  "the finance sweep's mirror write, under the worker's connector principal; the accounting source is the authority for what it says, there is no request and no human actor on this path, and the module exposes no other write at all. Every row it writes commits its audit_log row in the same transaction, so what a grant would have decided is instead RECORDED — the provenance is on the row and on its history, not asserted by a gate nobody could hold",
	"internal/modules/contacts:ExhaustedDomains":               "triage sweep (compose/capturedomaintriage.go) under the system principal: reads domains whose crawl attempts are spent so the sweep can settle them rather than strand them; no record, no human actor",
	"internal/modules/contacts:GetMyEmailSignature":            "self-only: reads the CALLER's own email_signature row, keyed on the authenticated principal's user id, and there is no path here to another member's; a signature is the words a contact signs their name with and no seat including admin has a reason to read one",
	"internal/modules/contacts:SaveMyEmailSignature":           "self-only, same row and same key as GetMyEmailSignature — a member writing the sign-off that goes out under their own name, which nobody may write on their behalf",
	"internal/modules/contacts:GetMyLinkedInAccount":           "self-only: reads the CALLER's own linkedin_account row, keyed on the authenticated principal's user id, and there is no path here to another member's; an object grant would be the wrong question because a member needs no permission to see their own profile",
	"internal/modules/contacts:RetireStaleTriageRead":          "triage sweep bookkeeping under the system principal: finishes a dossier that stopped reporting so its domain can be asked again; touches no record and has no human actor",
	"internal/modules/contacts:ListDueDomains":                 "triage sweep (compose/capturedomaintriage.go) under the system principal: reads domains still owed a company verdict, no record and no human actor — the twin of capture:ListDueCompanies",
	"internal/modules/contacts:MarkTriageQueued":               "triage sweep bookkeeping for a domain it just enqueued a crawl for; arms the retry cursor, touches no record",
	"internal/modules/contacts:MyLinkedInMatchTotals":          "self-only: counts the CALLER's own ghosts, keyed on the authenticated principal's user id, and returns two integers rather than a record; a member needs no permission to be told where their own import stands",
	"internal/modules/contacts:RenormalizeLinkedInCompanyKeys": "worker maintenance under the system principal: rewrites a DERIVED column (normalized_company) and collapses the duplicates an older normalizer left; no human actor exists to gate, and it returns counts rather than any record",
	"internal/modules/contacts:SaveMyLinkedInAccount":          "self-only, same row and same key as GetMyLinkedInAccount — a member editing their own LinkedIn profile URL, which no seat including admin may do on their behalf",
	// Authentication IS the gate these methods implement: they run
	// before a principal exists, or mint/retire the session itself.
	"internal/modules/identity:Login":                     "pre-principal: password verification is what admits the actor; there is no principal to gate yet",
	"internal/modules/identity:LoginViaFederatedIdentity": "pre-principal, same posture as Login: a verified Google ID token is what admits the actor here instead of a password, and there is no principal to gate until the session it mints exists",
	"internal/modules/identity:Logout":                    "session retirement; the bearer's possession of the session IS the authority being revoked",
	"internal/modules/identity:Authenticate":              "pre-principal: this resolves the session cookie INTO the principal every other gate consumes",
	"internal/modules/identity:AuthenticateAgent":         "pre-principal: passport verification is what admits the agent actor (every call re-authenticates, ADR-0055)",
	"internal/modules/identity:AuthenticateAgentByID":     "pre-principal: the by-id half of passport verification, same admission seam",
	"internal/modules/identity:AgentForStoredWork":        "passport verification again, for the agent whose queued work is about to run: the same predicate AgentForStagedCallTx reads",
	"internal/modules/identity:AgentForStagedCallTx":      "passport verification again, for the agent whose staged call an approval will release: the approvals engine asks it so a preview and a context pin read as that agent. It answers about a credential the approval row already names, never about a record",
	"internal/modules/identity:InstallationWorkspace":     "singleton-company resolution (ADR-0061), bound by the middleware before any principal exists",
	"internal/modules/identity:BootstrapInstallation":     "boot-time provisioning under the system principal (ADR-0061); no human principal can exist before it",
	"internal/modules/identity:FillRbacDefaults":          "boot-time fill of a unit's declared starting grants, admitted to a system principal only: the function refuses any other, so no human reaches it. An admin changes a grant through SetRoleObjectGrant, which is gated, and the fill writes only an entry the document does not have, so it never overrides one",
	"internal/modules/identity:CreatePasswordReset":       "pre-principal by design (A74): the caller is locked out; enumeration-resistant token mint, authority is control of the mailbox",
	"internal/modules/identity:ConfirmMemberMerge":        "pre-principal by design: possession of the single-use mailed token IS the authority being verified, and it can do nothing but mark its own confirmation given",
	"internal/modules/identity:RedeemPasswordReset":       "pre-principal by design (A74): possession of the single-use emailed token IS the authority being verified",
	"internal/modules/identity:EffectiveRBAC":             "this LOADS the merged role policy the auth gate enforces — gating it on itself would recurse",
	"internal/modules/identity:SeatType":                  "seat-tier lookup feeding the auth gate (scope ∧ tier); same layer as EffectiveRBAC, not above it",
	"internal/modules/identity:EffectiveAuthority":        "the two above, read in ONE snapshot; it is the same layer as both and gating it on itself would recurse for the same reason",
	"internal/modules/identity:AdmittedAuthority":         "the same snapshot again, with the passport's own liveness asked beside it — what the admission gate reads at every tool call, so it IS the gate's own read and gating it would recurse. It answers about a credential the caller already presented rather than about any record",

	// Public-by-design token surfaces: possession of the emailed or
	// published capability is the authority; there is no authenticated
	// principal. What bounds each capability differs — single use, a
	// signature, an expiry, or nothing but its entropy — so each entry
	// names its own, rather than this header claiming one for all of them.
	"internal/modules/activities:ResolveMeetingToken":  "pre-authentication capability resolver; validates the hashed token and expiry, returns only the bound invitation and host, and writes nothing",
	"internal/modules/activities:ResolveProposalToken": "pre-authentication capability resolver; validates the hashed token and expiry, returns only the bound proposal and host, and writes nothing",
	"internal/modules/activities:ResolveBookingPage":   "public booking page (A16): resolved by slug for the anonymous visitor; writes nothing",
	"internal/modules/consent:ResolvePreferenceToken":  "public preference-center resolve: possession of the emailed capability token IS the authority (no session exists). It is NOT signed and NOT single-use — the preference centre is revisitable by design, and one message's link must keep working after the next goes out — so the bounds that stand in for those properties are named here: 256-bit crypto/rand, expiry plus an age ceiling the send path rotates at (0144), and deletion by Art. 17 erasure",
	"internal/modules/consent:StopForCredentialTx":     "records the stop a withdrawal link presses when its subject holds no per-purpose consent to withdraw — a lead, or an address no record holds. It WRITES, unlike the three resolves beside it, so the ratification has to say what bounds it rather than that it discloses nothing. Three things do. The SUBJECT IS NOT CALLER-CHOSEN: it takes a WithdrawalRef, which only ResolveWithdrawalToken produces, from a credential whose hash the caller had to present — so the rows it can touch are the ones whose link the caller holds. The EFFECT IS BOUNDED to one row of one kind: a marketing objection at MACHINE authority, which any seat may lift, deliberately not the subject level a hand-recorded objection takes, because possession of a mailed link is good evidence of a press and not proof of who made it. That row is as NARROW as the link that pressed it — an all-marketing link writes the broad row, a single-subscription link one bound to that purpose alone — so the effect never exceeds the authority the recipient was handed. And it is IDEMPOTENT: a replay writes nothing. A gate here would refuse the only caller — the anonymous one-click POST, which RFC 8058 requires to work from a mail client with no session — and protect nobody, since the worst a holder achieves is stopping mail to the address their own link names",
	"internal/modules/consent:StopForCredential":       "the same write in its own transaction, for the public handler that has none; bounded exactly as the Tx form above is",
	"internal/modules/consent:ResolveWithdrawalToken":  "public withdrawal resolve: possession of the emailed link IS the authority, on the same session-less edge as the two resolves below. Its bounds are DIFFERENT from theirs and deliberately so, because this credential is meant to outlive them: 256-bit crypto/rand, sha256 at rest (the preference token beside it is plaintext, which is tolerable only because that one is short-lived), a 24-month ceiling matching what the mail itself is retained for, and revocation by erasure, merge and the admin compromise route. What makes the long life safe is the NARROWNESS: the ref it returns carries an address and a scope and nothing else, so a holder cannot read a consent state, cannot grant, and cannot reach business correspondence. Unknown, revoked and expired all read as absent, so the surface is not an oracle for which it was",
	"internal/modules/consent:ResolveConfirmToken":     "confirm-details resolve: possession of the emailed link IS the authority, on the same session-less edge as the preference resolve above and with strictly tighter bounds, because this one DISPLAYS the record rather than a list of switches. 256-bit crypto/rand, sha256 at rest so a stolen table opens nobody's record, a 14-day expiry, spent on first submit, superseded by any fresh issuance, and deleted by both Art. 17 erasure and the retention anonymizer. Unknown, expired and spent all read as absent, so the surface is not an oracle for which it was",
	"internal/modules/approvals:LockPendingOfKindInTx": "takes row locks on the CALLER's transaction and answers the ids and payloads of the pending approvals of one kind against one target. Its one caller is the system suggester, which reads back only the questions it raised itself, to keep one open per deal. No user-facing read goes through it, and every user read of an approval stays behind the inbox's own grants",
	"internal/modules/approvals:LockPendingGroupInTx":  "takes row locks on the CALLER's transaction and answers nothing but an error — no record, no count, not even whether the group it locked is empty — so there is nothing an ungated caller could learn from it. The batch stagers that call it hold their grant before the transaction opens, and each proposal they go on to stage is gated on its own way in; a gate here would re-ask that question against a coarser object",
	"internal/modules/approvals:AutoApplyMode":         "reads whether the CALLER has put one kind on automatic. It takes no user id: the subject is the principal on the context, so there is no row a caller can ask for but not be, which bounds it more tightly than a grant would — a grant can be held over somebody else. There is also no object to gate on, `approval` not being in the closed core set, so a Require here would have to invent a vocabulary entry to check nothing extra. It answers one enum value about the caller's own preference and returns no record and no count. A principal with no contact behind it is refused outright rather than reading a zero-uuid row",
	"internal/modules/approvals:Redeem":                "redeems an approved call by its approval id: the decided approval, bound to the passport that staged it and to the call's diff, is the authority. The decider check (decidable) runs inside the redemption only when it releases an automatic apply, on that apply's own context, so it is not what bounds these entry points",
	"internal/modules/approvals:RedeemRecords":         "returns both record pins after redeemRow validates the approved token, passport and exact effect; the native writers still enforce record authority. The decider check (decidable) runs inside the redemption only when it releases an automatic apply, on that apply's own context, so it is not what bounds these entry points",
	"internal/modules/approvals:RedeemInTx":            "transactional form of Redeem: the decided approval, its token and its passport rules are the authority; the caller supplies only the commit boundary. The decider check (decidable) runs inside the redemption only when it releases an automatic apply, on that apply's own context, so it is not what bounds these entry points",
	"internal/modules/approvals:RedeemAndApply":        "atomic approval-effect boundary: Redeem performs the token and passport checks and the callback runs only inside that same transaction. The decider check (decidable) runs inside the redemption only when it releases an automatic apply, on that apply's own context, so it is not what bounds these entry points",
	"internal/modules/approvals:RedeemAndApplyAfter":   "RedeemAndApply with a step run first in the same transaction, before the approval row is locked, for an effect that takes a member's authorization hold; same boundary and the same token and passport checks",
	"internal/modules/approvals:RedeemAndApplyPinned":  "RedeemAndApply for an effect whose write needs the pinned version: same boundary and same token and passport checks, and the version reaches the callback so the compare happens inside the one transaction. The decider check (decidable) runs inside the redemption only when it releases an automatic apply, on that apply's own context, so it is not what bounds these entry points",
	"internal/modules/approvals:SetAutoApply":          "writes the CALLER's own preference for one kind, and takes no user id for the same reason the read does not: the row is keyed by the principal on the context, so a rep cannot put a colleague on automatic and there is no cross-user write for a grant to authorize. What it may write is bounded twice over — the mode is one of two constants this function chooses, never a caller string, and the kind must be in AutoApplyKinds, which is the closed set of reversible kinds the applier will honour. A preference to apply is not itself an authority to write anything: every apply it later enables runs through the same Decide a click runs, gated on the owner's own grants, seat and row-scope visibility of the target, so turning this on changes WHEN that rep is asked and never WHAT may be released",
	"internal/modules/approvals:AutoApplySettings":     "the list form of AutoApplyMode, ungated for the same reason and on the same subject: it takes no user id, so it reads the rows of the principal on the context and there is no row a caller can ask for but not be. What it adds over the single-kind read is that rep's own decision counts for the kinds they may automate, which is a fact about their history and nobody else's — no record, no cross-user total, and nothing about a target's existence. A principal with no contact behind it is refused outright rather than reading a zero-uuid row",
	"internal/modules/approvals:TaskState":             "gated by the STAGING PASSPORT rather than by object RBAC, and that is the right gate: an MCP task polls the agent's own proposal, of which it has exactly one, so ownProposal answers ErrNotFound for any approval this passport did not stage. It returns a status and a window, never a record",
	"internal/modules/approvals:ProposedChange":        "same passport binding as TaskState, over the payload the agent itself staged — read live because a human edit rewrites it, and answered only to the passport that proposed it",
	"internal/modules/approvals:Withdraw":              "same passport binding, over the agent's own live proposal: it retracts what this passport staged and nothing else, and a human's decision is never the caller's to take back (WithdrawInTx refuses a decided row)",
	// Engine/system seams that never carry a human principal: the
	// worker loop and cross-module effects run as the system actor, and
	// the admission happened at the surface that staged the work.
	"internal/modules/agents/runner:StartRun":                 "agent-runner persistence driven by the worker loop under the system principal; admission happened at the tool gate that enqueued the run",
	"internal/modules/agents/runner:SaveOutcome":              "agent-runner persistence driven by the worker loop under the system principal; admission happened at the tool gate that enqueued the run",
	"internal/modules/agents/runner:MarkFailed":               "agent-runner persistence driven by the worker loop under the system principal; admission happened at the tool gate that enqueued the run",
	"internal/modules/agents/runner:ClaimSuspendedByApproval": "agent-runner persistence driven by the worker loop under the system principal; admission happened at the tool gate that enqueued the run",
	"internal/modules/agents/runner:PeekSuspendedByApproval":  "the read half of the same claim, on the same bus path and under the same system principal: it answers whether a parked run can resume at all, before the one-way claim is taken",
	"internal/modules/agents/runner:ClaimAndClose":            "the claim and its terminal status in one write, for a run the subscriber has already decided cannot resume; same worker loop, same system principal, and no caller-chosen subject — the approval id comes off the envelope",
	"internal/modules/agents/runner:EnqueueJob":               "agent-runner persistence driven by the worker loop under the system principal; admission happened at the tool gate that enqueued the run",
	"internal/modules/agents/runner:ClaimDueJobs":             "agent-runner persistence driven by the worker loop under the system principal; admission happened at the tool gate that enqueued the run",
	// A rep's own standing decision, and the bound is the SIGNATURE rather than
	// a grant: MyGrant takes no user id. It reads the acting principal from the
	// context and selects on it, so there is no argument a handler could pass to
	// reach a colleague's row, and an auth.Require would be asking the wrong
	// question — no object grant widens or narrows whether you may see whether
	// YOU agreed to something. A principal with no human behind it is refused
	// rather than answered, since it has no decision of its own to read.
	"internal/modules/agents/runner:MyGrant": "the bound is the signature: it takes no user id, selects on the acting principal's own, and refuses a principal with no human behind it — there is no argument by which a caller could read another rep's decision",
	// The same read inside the caller's transaction, and bounded the same way
	// for the same reason: answering a grant mints the credential the answer
	// names, so the read that reports what committed has to join that
	// transaction rather than run after it.
	"internal/modules/agents/runner:MyGrantTx": "the bound is the signature: it takes no user id, selects on the acting principal's own, and refuses a principal with no human behind it — there is no argument by which a caller could read another rep's decision",
	// The nightly fan-out's enumeration, and the one call that reads across
	// reps. What bounds it is the CALLER rather than the payload, and the
	// rationale has to say so plainly: these rows carry passport ids, and a
	// passport id IS an in-process capability — AuthenticateAgentByID takes the
	// uuid alone and hands back that rep's identity. So the bound is not "it
	// returns nothing to act on". It is that nothing user-facing can invoke it:
	// the worker's scheduling pass calls it under the system principal, and no
	// route, tool or handler reaches it. The rep-facing read is MyGrant, which
	// takes no user id and can express nothing but the caller's own row. A
	// surface that ever needs this list needs a gate, not this waiver.
	"internal/modules/agents/runner:LiveGrantsFor":           "reached only by the worker's scheduling pass under the system principal — no route, tool or handler calls it. The rows carry passport ids, which ARE in-process capability handles, so what bounds this is that nothing user-facing can invoke it; the rep-facing read is MyGrant, which takes no user id",
	"internal/modules/agents/runner:RunningReviews":          "worker budget admission counts all active reservations across readers, returning no run or reader data",
	"internal/modules/agents/runner:FinishJob":               "agent-runner persistence driven by the worker loop under the system principal; admission happened at the tool gate that enqueued the run",
	"internal/modules/agents/runner:FailStuckRuns":           "worker sweep under the system principal: closes runs whose resume died mid-loop, which no human requested and none can reach by then. It only moves 'running' to 'failed', so there is no object an actor could be granted or denied",
	"internal/modules/contacts:BeginSiteRead":                "worker-loop status transition (queued→running), not a human principal; the human's authority was checked at StartSiteRead, and what bounds the write is the CAS itself — one dossier id, carried by the admitted job, updated only from the statuses a claim may take",
	"internal/modules/contacts:DeferSiteRead":                "worker-loop scheduling transition (running→deferred); the admitted durable job supplies the retry boundary, and the write reaches one dossier id under the same claim-guarded CAS as BeginSiteRead",
	"internal/modules/contacts:FinishSiteRead":               "worker-loop status transition (running→terminal), not a human principal; the human's authority was checked at StartSiteRead, and the write reaches one dossier id under the same claim-guarded CAS as BeginSiteRead",
	"internal/modules/contacts:UpdateSiteReadProgress":       "worker-loop progress hint on a still-running dossier, same seam as Begin/FinishSiteRead: no human principal, StartSiteRead held the gate, and the write is keyed on the claimed dossier's own id and its live lease",
	"internal/modules/contacts:UpdateSiteReadDraft":          "worker-loop grounded-draft update on a still-running dossier, same seam as progress: admission happened at start, and the versioned write is keyed on the claimed dossier's own id and its live lease",
	"internal/modules/contacts:RecordSiteReadLogo":           "worker-loop object reference parked on an UNBOUND dossier, same seam as UpdateSiteReadDraft: no human principal, StartOnboardingSiteRead held the gate, the write is keyed on the claimed dossier's own id — and it touches no record, because the record it is for does not exist until a confirmation binds it under the company gate",
	"internal/modules/contacts:DiscardSiteReadLogo":          "worker-loop clearing of RecordSiteReadLogo's own parked reference on a dossier that ended without a company; same seam and same admission as the write it undoes, it touches no record, and it names the orphaned object only while no company does",
	"internal/modules/approvals:Stage":                       "staging is invoked BY an admitted mutation (the 🟡 path of a gated store call); the staging row records that actor",
	"internal/modules/approvals:StageInTx":                   "transactional form of Stage used by an admitted compose orchestration; it records the same actor and differs only in commit ownership",
	"internal/modules/approvals:StageOrJoinPendingInTx":      "StageInTx's joining twin, admitted the same way and by the same callers; it adds only the join-or-supersede decision over proposals of one kind against one target, never record data",
	"internal/modules/approvals:StageUnlessDeclined":         "Stage with one added refusal — it declines to re-offer a proposal a human already rejected — so it is admitted exactly as Stage is, by the gated mutation that reached it; the extra read is of the offers this same proposal produced, never record data",
	"internal/modules/approvals:StageUnlessDeclinedTx":       "StageUnlessDeclined in a transaction the CALLER owns, admitted on exactly the same ground: it is the same body, reached by the same gated mutation, and the transaction is the only difference. The caller that needs it is the transcript reader, whose quotations and the record that it finished are one fact — staging them in transactions of their own is what let an erasure land between the two",
	"internal/modules/approvals:HasPendingFor":               "existence probe consumed by gated sibling flows (the sweep's duplicate check); returns no record data",
	"internal/modules/approvals:HasPendingKind":              "existence probe consumed by gated sibling flows (the sweep's duplicate check); returns no record data",
	"internal/modules/approvals:RejectedChangesFor":          "reads back the proposals a human already REFUSED, so the gated sibling flow that staged them can tell whether it is about to redo one; the payloads are that flow's own, never record data",
	"internal/modules/approvals:OffersForTx":                 "reads back the proposals of one kind a sibling flow staged against one target, waiting or refused, so that flow does not act around a question it already put to a human; the payloads are that flow's own, never record data",
	"internal/modules/approvals:RejectedChangesForTx":        "transactional form of RejectedChangesFor so the refusal check and the caller's write commit as one unit; same read, and the caller supplies only the commit boundary",
	"internal/modules/approvals:WithdrawInTx":                "retraction of an offer by the module that RAISED it, driven by a sweep with no human principal: the capture ledger ageing out a question nobody answered. It only ever takes a live offer AWAY (forced expiry, the supersession mechanism), so there is no authority to admit — nothing is created, decided, or disclosed, and a decided approval is left alone because what a human answered is not the caller's to take back",
	"internal/modules/deals:StageSemantic":                   "vocabulary lookup (stage → open/won/lost) consumed by gated flows; reads config, not records",
	"internal/modules/reporting:Calendar":                    "the installation's reporting zone and currency; reads no record, and every figure read in that frame is gated by the evaluation",
	"internal/modules/deals:InstallationToday":               "the installation's calendar date in its reporting zone; reads no record, and an import holds close dates to it as the gated deal writes do",
	"internal/modules/activities:ActiveActivityColumns":      "the activity twin of deals:ActiveDealColumns: it answers which cf_* columns are active and of what type, schema rather than a record, read by a composite page above its transaction. The list it feeds takes activity:read and the audience test before any value is read",
	"internal/modules/activities:ErasableActivityColumns":    "answers which cf_* columns exist on activity, schema rather than a record, for the noise sweep that runs under the system principal before each message's transaction. The redaction it feeds empties values and discloses none",
	"internal/modules/deals:ActiveDealColumns":               "the deal twin of contacts:ActiveContactColumns, on the same reasoning: it answers which cf_* columns the workspace has active and of what type — schema rather than a record — and exists because that catalog read cannot run inside the transaction UpdateDealTx is handed. The write it feeds takes deal:update before any value lands in those columns",
	"internal/modules/search:UpsertEmbedding":                "written by the outbox consumer under the system principal; reads happen through the gated search paths",
	"internal/modules/search:SeedBinding":                    "deployment-metadata marker (embed_store_binding is non-tenant, no workspace_id, no RLS) written once at boot under the system process, same posture as ai/callstore.go's EnsureConfig",
	"internal/modules/search:PopulatedIdentity":              "one-PK read of the non-tenant binding marker; the /readyz seam (Task 17) has no principal to gate on",
	"internal/modules/search:ReindexNeeded":                  "derived signal over the non-tenant marker plus a system-principal entity scan; consumed only by the compose ops surface, which is itself the gated entry point",
	"internal/modules/search:ClaimAndEnqueueReembedding":     "CAS on the non-tenant marker; the compose confirm endpoint (admin+ops write grant, ADR-0068 design §5.6-swap) is the gated entry point that calls it",
	"internal/modules/search:ReleaseReembedding":             "hands the non-tenant marker back at the end of a run, driven by the River jobs themselves, not a human principal",
	"internal/modules/search:PendingByWorkspace":             "fleet rollup read as the system principal (mirrors EmbedGen, embedgen.go:51-56); consumed only by the compose preview/status surface, which is the gated entry point",
	"internal/modules/search:TokenSumByWorkspace":            "fleet rollup read as the system principal, same posture as PendingByWorkspace — an aggregate SUM/COUNT, never row data",
	"internal/modules/search:EntitiesPending":                "totals PendingByWorkspace across the fleet; same system-principal posture, no row data",
	"internal/modules/search:Reembed":                        "the reindex pass's body, driven under the system principal, same posture as EmbedGen/PendingByWorkspace; the run's own enqueue (via ClaimAndEnqueueReembedding) is the gated entry point",
	"internal/modules/search:SweepWorkspaceEmbeddingDrift":   "periodic worker sweep (ADR-0069 §3a): heals identity-matched embedding gaps under the system principal, same posture as Reembed — no request, no human actor to gate",
	"internal/modules/customfields:ActiveColumns":            "called from inside a record store's own gated Get/List/Create/Update, whose object-level RBAC already ran; the column names/types it answers are workspace-visible schema (the same shape custom_field:read already exposes), not row data a second gate would need to narrow",
	"internal/modules/customfields:ActiveColumnsIn":          "ActiveColumns on the record store's own transaction, ungated for the same reason: the calling store's object-level RBAC already ran, and the column names and types it answers are workspace-visible schema, not row data",
	"internal/modules/customfields:FilterableColumns":        "the filter-side twin of ActiveColumns and ungated for the same reason: it answers which cf_* columns exist and of what type — workspace-visible schema, the same shape custom_field:read already exposes — never row data a second gate would narrow. It additionally answers retired columns, which is still schema: the values behind them are reached only through a record store's own gated read",
	"internal/modules/activities:UnlabeledCaptureMessages":   "classify-backlog read driven by the worker sweep under the workspace GUC, no human principal (ADR-0063); the rows were admitted at capture time and the labels route attention only",
	"internal/modules/activities:SetCaptureLabel":            "classify verdict write driven by the worker sweep under the workspace GUC; a CAS on capture_label IS NULL that touches nothing but the two label columns — attention routing, not a record mutation (§3.2)",
	"internal/modules/activities:MarkCaptureLabelDeclined":   "the classify sweep's own bookkeeping, driven by the worker under the workspace GUC with no human principal, same posture as SetCaptureLabel: it stamps when every rung declined to label the message and which classify prompt they declined, which removes it from that prompt's backlog; it states no verdict, discloses nothing and writes no other column",
	"internal/modules/activities:MarkCaptureLabelUnsure":     "the classify sweep's own bookkeeping, the same stamp and posture as MarkCaptureLabelDeclined: it records that the message's solo answer under this classify prompt fell below the confidence floor, on the version that was read; it states no verdict, discloses nothing and writes no other column",
	"internal/modules/activities:DelayCaptureLabel":          "the classify sweep's own bookkeeping, the same posture as MarkCaptureLabelDeclined: it records when a message whose labelling call failed is offered again, on the version that was read; it states no verdict, discloses nothing and writes no other column",
	"internal/modules/activities:HideCapturedNoiseTx":        "the ADR-0072 noise disposition's hide, driven by the verdict engine's system principal on the caller's transaction; its authority is the floored verdict that resolved the ledger row, and there is no human principal in a sweep for object-RBAC to admit — the write is idempotent, reversible, and touches only archived_at",
	"internal/modules/activities:RedactCapturedNoiseTx":      "the same disposition's delayed content redaction, driven by the same sweep once the undo window has closed; gating it on a human's permissions would mean a workspace whose reviewer lost access keeps the mail it decided to redact — the obligation outlives any one principal",
	"internal/modules/activities:ReconcileMessageIdentityTx": "worker-loop correction on the send dispatcher's own transaction, system principal, no human principal in the call: it rewrites the transport identity of a message this workspace ALREADY sent onto the one the provider stamped. It discloses nothing and creates nothing. It reaches exactly two rows: the send's own activity, which the delivery the caller holds names, and — only when the natural-key index says another row already holds the stamped identity — the provider's captured outbound echo of this same message, which it merges in. WHICH row that second one may be is constrained IN SQL rather than trusted from the provider's string, and that predicate is now the whole boundary: same source system, an email, outbound, connector-captured, and not created before the send it echoes. A collision matching none of that is refused, not absorbed. Gating any of it on the sender's seat would let a seat revoked between staging and transmit strand a sent message under an identity that exists nowhere on the wire",
	"internal/modules/contacts:SetChannelIdentityBlocked":    "reachability bookkeeping driven by the telegram ingest worker under the workspace-channel connector principal (compose/telegramingest.go builds that principal onto the context before it classifies the update, so this write has a named actor), never a human caller: the trigger is Telegram's own my_chat_member delivery, which the poller received through a resolved status='connected' connection. It writes no record data — only blocked_at on the one identity the delivery itself names, which is what bounds the write — and the flip is not silent: the audit row and contact.updated event it commits alongside are stamped from that same principal, so a reachability change is traceable to the delivery that caused it",
	"internal/modules/contacts:EnqueueIdentityConflict":      "the sink capture's ensure path hands routeExact's rival pair to (compose/capture.go's raiseIdentityConflict), under the same connector principal with no human in the call: recording that two independently-established keys name two DIFFERENT contacts writes no key onto either of them, so it can neither merge nor disclose — there is nothing for object-RBAC to admit, and the human authority sits on the queue's own disposition, not on recording that a disagreement exists. Reachability is honestly stated: a conflict needs a candidate carrying two different KINDS of exact key, and no shipped ensure path builds one — Telegram supplies a channel identity and nothing else, and the API create's address lane is refused before the ladder reads (contacts/creatededupe.go) — so today only the phone and channel lanes can speak, one at a time, and this entry point waits for a second key kind rather than serving traffic",
	"internal/modules/contacts:EnqueueDomainSplit":           "the company twin of EnqueueIdentityConflict above, admitted for the same reason and with the same reach. Capture's ensure asks the domain lane about a sender's own domain and its base; when those two are registered to two different companies it hands the pair to compose's raiseDomainSplit, under the connector principal with no human in the call. Recording that two domains name two DIFFERENT companies writes no domain onto either of them, so it can neither merge nor disclose — there is nothing for object-RBAC to admit, and the human authority sits on the queue's own disposition. It answers a boolean and never record data",
	"internal/modules/contacts:SignatureCandidates":          "enrich-backlog read driven by the worker sweep under the workspace GUC, no human principal (ADR-0063 §2.9); lists live contacts whose newest readable inbound mail is past their read watermark",
	"internal/modules/contacts:OlderSignatureSources":        "the same sweep's read of one candidate's older readable mail, under the workspace GUC with no human principal; it applies the candidate query's own mail tests and returns only IDs of sources the pass may already read",
	"internal/modules/contacts:CompanyNameCandidates":        "promotion-backlog read driven by the nightly sweep under the workspace GUC, no human principal (PO-F-2a); reads only provisionally-named companies and the signature evidence naming them",

	// comms: delivery machinery, not the message. StageTx runs in the caller's
	// transaction, beside an activity write that passed activity:create. That
	// check does not prove the delivery may send through the actor's mailbox.
	// So StageTx derives user_id from the principal on ctx (storekit.Actor) and
	// fails closed when none resolves to an app_user. The other methods are the
	// dispatcher's state-machine steps, run by the worker under the system
	// principal; they write transport diagnosis, not tenant data.
	"internal/modules/comms:StopBySenderTx":               "the SQL admits only a delivery whose own user_id is the signed-in sender and whose sender_kind is user, so another caller's id matches no row. The consent_transmit lease and the human-sender check in the activities path run before it",
	"internal/modules/comms:StillPending":                 "answers a boolean for one delivery id the dispatcher already holds under its lease: whether it is still pending. It returns no record and discloses nothing",
	"internal/modules/comms:StageTx":                      "derives user_id from the authenticated principal (storekit.Actor) and fails closed with no caller-suppliable override; the activity:create check on the shared transaction admits the send action itself, but the sending IDENTITY is enforced here, in the store, not inherited from that check",
	"internal/modules/comms:StageChannelTx":               "the channel-shaped twin of StageTx and the same posture: it derives user_id from the authenticated principal (stagingUser, shared with StageTx so neither can grow a caller-suppliable override) and runs inside the caller's already-gated activity transaction",
	"internal/modules/comms:StageControllerTx":            "the INSTALLATION sending in its own name, so there is no human identity to derive and no seat to check: the caller is a compose seam acting for the system principal, and what constrains the write instead is the registered template — an unregistered key, a placeholder that disagrees with the material, and an absent registry are all refused before any row is written. Admission for the underlying act happened where the timeline activity was logged, on the same transaction",
	"internal/modules/comms:RecordDirectedExecutionTx":    "stamps a delivery with the decision it goes out under, on the caller's transaction, immediately after that decision was checked and spent. The gate that matters already ran and could not be moved here: directing a send needs auth.RequireHuman AND communication_exception:create, and both are consent's to check because consent owns the instruction row — this module cannot see it. What this writes is a marker naming an instruction the same transaction just consumed, and the database refuses a marker naming anything else (the FK) or a second delivery naming one instruction (the unique index). A caller reaching this without an instruction to name writes nothing, because there is no id to write",
	"internal/modules/comms:ClearPayloadRef":              "retires spent one-time link material, called by the dispatcher under the system principal after the relay has taken the message or the delivery reached a terminal state. It only ever NULLs a reference — there is no read, no other column and nothing a caller could name — and gating it on a human would leave live credentials standing whenever a job, rather than a human, closed the send",
	"internal/modules/comms:ExpiredControllerPayloads":    "the read half of ClearPayloadRef's write, and the same posture: the payload sweep runs under the system principal on a cadence, so there is no human seat to check, and it returns delivery IDs only — no address, no body, no material. What it names is one-time link material past its own expiry, which is a fact about the clock rather than about any subject, and gating it on a human would leave live credentials standing exactly when a job rather than a human is the only thing looking",
	"internal/modules/comms:PayloadRefFor":                "reads the vault reference the sweep must destroy BEFORE clearing the column that names it — clearing first and failing would orphan the material with nothing left pointing at it. System principal on the same cadence as ExpiredControllerPayloads, one column by primary key, and the reference is an opaque vault handle rather than the secret: a caller holding it still needs the workspace-scoped vault to read anything",
	"internal/modules/comms:Load":                         "worker-loop step: the dispatcher claims the next attempt under the system principal (no human principal in a job); admission happened when the message was staged",
	"internal/modules/comms:RecordSent":                   "worker-loop terminal transition on the connector's own success receipt, system principal, same posture as Load",
	"internal/modules/comms:AdoptEchoIdentityTx":          "capture's seam, run inside the capture transaction of a seat's own mailbox: it only re-keys a delivery that seat itself sent, found by the seat, the provider and the provider's message id, onto the identity the provider stamped. The admission is the capture of that seat's own mail; the re-key is recorded under the send worker's system principal, as RecordSent's reconcile is",
	"internal/modules/comms:RecordBounce":                 "capture-loop write under the connector principal — no human is present when a mailbox pull reads a delivery report. Authorization is the three-way match the store itself enforces: the named message must be a row this store sent, owned by the capturing mailbox's user (the connector principal's own user_id), to the address the report says failed; a report failing any of the three writes nothing",
	"internal/modules/comms:RecordChatUndelivered":        "webhook write under the messaging connector principal: no human is present when Meta posts a delivery status. Authorization is the signature the edge verified per number plus the match the store enforces: the business account the status arrived for sent the named provider message, to the recipient the status names; a report failing any of them writes nothing",
	"internal/modules/comms:RecordSharedMailboxBounce":    "capture-loop write under the connector principal, the shared-mailbox arm of RecordBounce: no human is present when a mailbox pull reads a delivery report. A shared mailbox has no owning user, so the store matches the named message to that mailbox connection, or accepts controller mail as RecordBounce does, and still requires the address to be one the message reached; a report failing those checks writes nothing",
	"internal/modules/notices:Create":                     "the notice transport's writer for a producer holding no transaction of its own, reached from the automation engine's notify action and the vCard staging review under the system principal — there is no human request to gate, the recipient comes from the producing flow's own decoded configuration, and captured_by records the engine identity. The row's FK refuses a recipient who is not a live seat, and the read side is where a seat's scope binds",
	"internal/modules/notices:CreateTxNew":                "CreateTx that also reports whether the call wrote the notice, for the extension notice door, which counts who it newly told. The door has already checked the caller's own read on the record and each recipient's grant and row scope before it calls this, and the write is CreateTx's own.",
	"internal/modules/notices:CreateTx":                   "the same writer as Create, on a transaction the producing flow already holds so the notice commits with the change it announces — the approval fan-out, which writes it beside the mail job it stages, and the lead-SLA escalation, whose task and notice are one write or neither. Same posture and the same absent human: the recipient comes from the producing flow's own decoded configuration, captured_by records the engine identity, and the row's FK refuses a recipient who is not a live seat. It reads no preference and takes no account of one: a notice is recorded whatever its recipient chose, because a preference governs where a line is DELIVERED and never whether it exists. What narrows on the recipient's choice is downstream and elsewhere — the lane and badge reads compose inTheReadersLane, and the sending legs check their own delivery word",
	"internal/modules/notices:Retract":                    "taking back an announcement whose subject was settled, under the SYSTEM principal the approval-decided consumer binds — there is no human request to gate and no seat whose authority could bound it. It names no recipient: the dedupe key identifies one announcement across everyone told about it, and the producer composes that key from the subject's own id, so no argument can reach a line about anything else. It writes one column, narrows rather than widens — a line already taken back is left alone, which is what makes a redelivered verdict free — and returns a count rather than a record, so there is nothing for a row scope to withhold. What a seat then sees is decided where it already was: the lane reads compose inTheReadersLane, and the history the centre lists is deliberately wider",
	"internal/modules/notices:HandOverTx":                 "moving one announcement to the member a request now names, in the transaction of the owner change that moved the request. The caller has already checked, under that member's own authority, that they may decide it. The dedupe key names one announcement and the recipient is the request's stored decider, so no argument can reach a line about anything else. It takes back the other copies and writes or reopens only the new decider's line, and returns an id, never a record",
	"internal/modules/notices:RewordLiveTx":               "rewording a team request's live line in the transaction of the host's own team link save, which already passed that host's gate. The dedupe key names one announcement and the recipient is a member the link names, so no argument can reach a line about anything else. It writes words only, never who is told or whether they read it, and returns no record",
	"internal/modules/notices:SettleTx":                   "RewordLiveTx above for a website lead somebody has now, under the SYSTEM principal of the workflow that follows its owner. The dedupe key names one post's announcement and the recipient is read from a line that announcement already wrote, so no argument can reach a line about anything else. It writes words and marks the line read, which asks less of its reader, and answers only whether a line changed",
	"internal/modules/notices:AnswerTx":                   "SettleTx for the line of a reader who took the website lead themselves, under the same SYSTEM principal and by the same dedupe key. It marks their own line read and keeps its words",
	"internal/modules/notices:TellAgainTx":                "ReopenTx for one assignment of a website lead, dated so that each is told and mailed once. The recipient is the owner the record has now, under the same SYSTEM principal and after the same check of their own role",
	"internal/modules/notices:ReopenTx":                   "putting a website lead's announcement in front of its recipient again once its owner is cleared or it is given to them, under the same SYSTEM principal as SettleTx. The recipient is the new owner, or a member of the form's team whose own role was asked first, exactly as when the post arrived. The dedupe key names one post, it writes that recipient's line alone, and returns an id, never a record",
	"internal/modules/notices:ClaimApprovalBurst":         "the burst form of ClaimEmailAttempt below, on the same ground: the sending job runs under the SYSTEM principal with no human request to gate. The recipient is read from the notice the job already claimed, never taken from a caller, and the statement takes only that seat's own approval notices, so no argument can reach another colleague's line. It narrows delivery as the single claim does: a notice already attempted or read on screen is never taken",
	"internal/modules/notices:ClaimEmailAttempt":          "taking the one mail attempt a notice is allowed, under the SYSTEM principal the sending job binds — there is no human request to gate and no seat whose authority could bound it. The notice id is not a caller's to choose: the job that names it was staged in the transaction that wrote the notice, and the claim reads the recipient OUT of the row rather than taking one, so no argument can reach another colleague's line. It narrows delivery rather than widening it — a notice already attempted, already read on screen, or gone yields nothing at all — and what comes back is handed to no reader: it is rendered into a message addressed to the seat the row itself names, whose liveness the sender checks again before sending. captured_by records the sender's own identity",
	"internal/modules/notices:ReleaseEmailAttempts":       "freeing the claims of a send the relay never took, under the same system principal and on the same ground as ClaimEmailAttempt: no human asks for it, and it frees only claims whose stamps the sender itself wrote. It returns no record, so there is nothing for a row scope to withhold",
	"internal/modules/notices:EmailFailed":                "recording why that claimed attempt produced no message, under the same system principal and on the same ground: no human asks for it, the statement is predicated on the claim this sender already took, and it writes one column no seat's authority bounds. It returns no record — the answer is whether the claimed row was still there — so there is nothing for a row scope to withhold",
	"internal/modules/notices:DigestCandidates":           "the morning digest's enumeration, under the SYSTEM principal the hourly pass binds — there is no human request to gate and no seat whose authority could bound a question about who the installation owes a message to. It reads no record value: the claim table, the routing choices, and which KINDS of notice are waiting, which is routing metadata rather than anything a record says. It takes no caller input at all beyond the local day, so no argument can widen it, and what it answers is a list of recipient ids the pass narrows against identity's own seat roster and then serves one by one — each under that recipient's own principal",
	"internal/modules/notices:DigestStillDue":             "the same enumeration re-asked of ONE recipient in the instant before their claim is spent, on the same ground and under the same system principal: no human asks for it, and the recipient is not a caller's to choose — it is an id this pass just read out of the sweep above. It answers a single boolean, never a record, and it only ever NARROWS: a colleague who moved the class off the batch, or who has answered everything on screen since, is skipped",
	"internal/modules/notices:ClaimDigestRunTx":           "system or the recipient acting as themselves can claim a delivery slot; the guarded transaction writer returns only whether a claim was taken, with no record contents",
	"internal/modules/notices:ClaimDigestRun":             "taking the one morning a seat is allowed per local day, under the system principal the pass binds. There is no human request to gate: an hourly tick is not somebody's act, and the row it writes carries no record data — a recipient and a date. It cannot reach a colleague this pass did not already enumerate, it writes nothing a seat's authority could bound, and it returns no record at all, only whether this tick won the day. captured_by records the sender's own identity",
	"internal/modules/notices:DigestFailed":               "recording why that claimed morning produced no message, under the same system principal and on the same ground: no human asks for it, the statement is predicated on the claim this pass already took, and it writes one column — an operator-facing transport diagnosis, not tenant data. It returns no record; the answer is whether the claimed row was still there, so there is nothing for a row scope to withhold",
	"internal/modules/notices:DigestBody":                 "the CONTENT read, and the one entry point here that is NOT a system act: it refuses any principal but the recipient's own. The pass binds that seat's effective authority — grants, teams and seat type in one snapshot — before calling, and the store compares the bound human against the recipient parameter and answers the permission sentinel on any mismatch, so a digest cannot be read against the wrong colleague's scope by any argument. recipient_user_id = that same bound seat bounds the rows. It takes no object grant because a notice is not a record type a role grants: it is a line addressed to one contact, and holding that seat is the whole authority for reading what reached you. What the subjects may NAME is a further question the sending lane asks of auth.VisibleSubset under this same principal at render time — the stored reference is re-scoped rather than trusted",
	"internal/modules/notices:ListFor":                    "the personal notification centre read — the same read UnreadFor is, over the reader's whole history rather than the unread lane. It writes nothing; recipient_user_id = the authenticated caller, never a parameter, so another colleague's history cannot be expressed, and the same self-made stage-change filter only narrows the BADGE it answers beside them. The history itself is deliberately the wider of the two: a class this seat switched off is listed here and counted nowhere, because a preference governs delivery and not existence. A human or the agent on their own passport is admitted; a caller with neither behind it, such as automatic work carrying a user's id, is refused with the permission sentinel before any query",
	"internal/modules/notices:MarkAllRead":                "the recipient settling every notice they hold: one UPDATE scoped recipient_user_id = the authenticated caller, never a parameter, so no colleague's row is reachable by any argument and a stranger's lane is not merely hidden but unaddressable. A caller with no contact behind it gets the permission sentinel before any statement, the same rule MarkRead applies to settling one",
	"internal/modules/notices:UndoMarkAllRead":            "the recipient taking back their own MarkAllRead. The press is read from audit_log only where entity_id = the authenticated caller, so somebody else's press answers 404 as an unknown one does, and the UPDATE is scoped recipient_user_id = that same caller. A caller with no contact behind it gets the permission sentinel before any statement",
	"internal/modules/notices:UnreadFor":                  "the personal notices read. It writes nothing; recipient_user_id = the authenticated caller, never a parameter, bounds access, and the lane predicate — the self-made stage-change filter and the classes this same seat switched off — only narrows that set — and a caller with no human behind it is refused with the permission sentinel before any query, which the Worklist renders as a withheld lane",
	"internal/modules/notices:MarkRead":                   "the recipient settling their own notice: the statement is scoped recipient_user_id = the authenticated caller, so another colleague's notice reads as absent (404) and existence stays hidden; a caller with no contact behind it gets the permission sentinel before any query",
	"internal/modules/notices:MyNotificationPreferences":  "the seat's own notification settings read. user_id = the authenticated caller, never a parameter, so another colleague's settings cannot be expressed at all; a human or the agent on their own passport is admitted, and a caller with neither behind it is refused with the permission sentinel before any query. Changing a setting stays the human's own (SaveNotificationPreference)",
	"internal/modules/notices:SaveNotificationPreference": "the seat deciding how one class of notification reaches THEM. user_id = the authenticated caller, never a parameter; the same permission sentinel precedes any query for a caller with no contact behind it. It takes no object grant because there is no object: holding a seat is the whole authority needed to decide how often the product may interrupt you, the way their display language and their delivery settings are theirs",
	"internal/modules/comms:Park":                         "worker-loop terminal transition on an unretryable provider failure, system principal, same posture as Load",
	"internal/modules/comms:ParkTransmitted":              "the same terminal transition for a delivery the provider ALREADY accepted, system principal, same posture as Park: it keeps the provider's own message id on the row when the receipt write failed, so a message the recipient is holding is not recorded as unsent. It reads nothing back and discloses nothing",
	"internal/modules/comms:RecordFailure":                "worker-loop retry-bookkeeping transition on a transient provider failure, system principal, same posture as Load",
	"internal/modules/comms:RecordDeferral":               "worker-loop pacing transition, system principal, same posture as Load: it notes which rule is holding a delivery back and gives back the attempt that dispatch counted, because a deferral reached no provider. It discloses nothing and can only ever leave a pending delivery pending",
	"internal/modules/comms:MarkInFlight":                 "worker-loop at-most-once transition, system principal, same posture as Load: it stamps one timestamp on a pending delivery before the provider call so a crashed attempt is visible to the next one. It reads nothing back and discloses nothing",
	"internal/modules/comms:ClearInFlight":                "the retraction half of MarkInFlight, same posture: it nulls that timestamp once the provider gave a definite answer. Both are timestamps about this system's own transport attempt, not tenant data",
	"internal/modules/comms:MarkHandover":                 "worker-loop transition, same posture as MarkInFlight: it stamps one timestamp on a pending delivery before the provider call so a sender's cancel is refused from then on. It reads nothing back and discloses nothing",
	"internal/modules/comms:ClearHandover":                "the retraction half of MarkHandover, same posture: it nulls that timestamp once the provider's answer proves the message did not leave",
})

// storeEntryPointScope proves the gate's roots: every file that declares an
// entry point of this shape lives under one of them, or is ratified below.
//
// internal/platform/settings is here rather than in the exempt set because the
// gate CAN judge it and does: the settings store is a real governed write path
// (ADR-0090), and the `setting` table carries no RLS beneath it — so the
// object gate is the only control there, which is exactly what this gate
// exists to check. Ratifying it as "outside the gate's business" would have
// hidden the one store whose gate has no backstop.
//
// Both entry points are methods on *Store (Raw, SetRaw) so this gate sees them.
// The typed Get/Set helpers beside them are generic package functions, since Go
// forbids generic methods, and those do not match the shape this gate collects.
var storeEntryPointScope = gatekit.Scope{
	Roots:   []string{modulesDir, settingsStoreDir, composeTierDir},
	Subject: declaresStoreEntryPoint,
	Exempt:  entryPointsOutsideModules,
}

// settingsStoreDir is the platform tier this gate reaches into. It is one
// package, named explicitly rather than by widening to all of
// internal/platform: the rest of that tier owns no domain rows, and sweeping
// it in would mean waiving files this gate has not judged.
const settingsStoreDir = "internal/platform/settings"

const composeTierDir = "internal/compose"

// entryPointsOutsideModules ratifies the files that hold this entry-point shape
// outside the roots. Each says what the methods are; none says they are
// correctly gated, because this gate has not judged them. Bringing a tier under
// it is its own decision, taken with its own evidence.
//
// What remains is the blobstore drivers, which own no domain rows and answer to
// an interface rather than a caller. The compose tier is a root, so this gate
// judges it.
//
// The entries are the ratchet: a file that stops holding the shape is reported
// stale here, so the question cannot be forgotten.
var entryPointsOutsideModules = gatekit.Waive(map[string]string{
	"internal/platform/blobstore/memory.go": "memoryStore's Put/Get/Delete/Health — a blobstore.Store driver, matched only because the receiver type name ends in \"Store\". It moves opaque bytes under a caller-supplied key and holds no record and no workspace column, so there is no RBAC object for this gate's rule to name",
	"internal/platform/blobstore/s3.go":     "s3Store's Put/Get/Delete/Health — the same driver interface over S3, matched by the same receiver-name suffix; the admission that matters for a blob is taken by the module surface that mints its key, not by an object-storage client",
	"internal/platform/blobstore/fs.go":     "fsStore's Put/Get/Delete/DeletePrefix/Health — the same driver interface over a local directory, matched by the same receiver-name suffix, and ratified on the same terms as its two siblings: the admission that matters for a blob is taken by the module surface that mints its key. What is different here is worth naming rather than hiding behind the sameness — a key becomes a PATH, so fsStore.path refuses an absolute or traversing key outright (ErrInvalidKey). That is not this gate's object rule; it is the key prefix that carries tenant isolation, and a traversal would walk through it and serve a different object than the row named",
})

// declaresStoreEntryPoint reports whether the file holds an entry point of the
// shape this gate judges. Integration-tagged files are excluded for the same
// reason the walk excludes them: the obligation binds production stores, and a
// tagged file can never reach a shipped binary.
func declaresStoreEntryPoint(path string, file *ast.File) bool {
	if isIntegrationTagged(path) {
		return false
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && isStoreEntryPoint(fn) {
			return true
		}
	}
	return false
}

// isStoreEntryPoint is the three-part shape: exported, a pointer receiver on a
// *Store or *Service type, and a context.Context parameter.
//
// An events.Handler is entered by the bus rather than by a caller, whatever its
// receiver is called. isRelayHandler says what that costs, and what holds the
// handlers instead.
func isStoreEntryPoint(fn *ast.FuncDecl) bool {
	if fn.Recv == nil || len(fn.Recv.List) == 0 || !fn.Name.IsExported() || isRelayHandler(fn) {
		return false
	}
	star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	receiver, ok := star.X.(*ast.Ident)
	return ok && storeReceiver(receiver.Name) && takesContext(fn)
}

// gateFnInfo is what the gate needs to know about one function name in a
// package: whether any body under that name references auth, and every
// name it mentions (the transitive-resolution edges).
type gateFnInfo struct {
	auth  bool
	calls map[string]bool
}

// gatePkg is one package's function index, bucketed by the receiver each
// function is declared on. The "" bucket holds package-level functions,
// which every receiver in the package may call.
type gatePkg map[string]map[string]*gateFnInfo

// visibleTo returns the functions an entry point on recv can reach by name:
// its own receiver's methods, plus the package-level ones. A name held by
// both buckets is merged rather than shadowed — see the package comment on
// where this gate stays optimistic and why.
func (p gatePkg) visibleTo(recv string) map[string]*gateFnInfo {
	fns := make(map[string]*gateFnInfo, len(p[""])+len(p[recv]))
	maps.Copy(fns, p[""])
	for name, info := range p[recv] {
		if pkgLevel, both := fns[name]; both {
			fns[name] = mergeGateFnInfo(pkgLevel, info)
			continue
		}
		fns[name] = info
	}
	return fns
}

// mergeGateFnInfo unions two same-named functions the index cannot tell
// apart at a call site. It builds a THIRD value rather than mutating
// either: the buckets are shared across every entry point on the package,
// so folding one into the other would leak this receiver's edges into the
// next receiver's view.
func mergeGateFnInfo(a, b *gateFnInfo) *gateFnInfo {
	merged := &gateFnInfo{auth: a.auth || b.auth, calls: make(map[string]bool, len(a.calls)+len(b.calls))}
	for _, src := range []*gateFnInfo{a, b} {
		for name := range src.calls {
			merged.calls[name] = true
		}
	}
	return merged
}

// gateEntry is one exported *Store/*Service method — a store entry point
// the gate must prove reaches auth. recv carries the receiver type name so
// resolution is scoped to it.
type gateEntry struct{ dir, recv, name string }

// collectStoreEntryPoints returns, per package dir, the receiver-bucketed
// function index plus the list of exported *Store/*Service methods to check.
func collectStoreEntryPoints(t *testing.T) (map[string]gatePkg, []gateEntry) {
	t.Helper()
	var entries []gateEntry
	for _, src := range storeEntryPointScope.Files(t) {
		dir := filepath.ToSlash(filepath.Dir(src.Path))
		for _, decl := range src.File.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !isStoreEntryPoint(fn) {
				continue
			}
			entries = append(entries, gateEntry{dir, receiverName(fn), fn.Name.Name})
		}
	}
	return packageFunctionIndex(t), entries
}

// receiverName is the receiver's type name with any pointer stripped, or ""
// for a package-level function. Both spellings are collected because the
// index holds whole packages: a value-receiver type (Handlers) is a bucket
// this gate must keep separate just as much as a pointer one.
func receiverName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return ""
	}
	switch typ := fn.Recv.List[0].Type.(type) {
	case *ast.StarExpr:
		if ident, ok := typ.X.(*ast.Ident); ok {
			return ident.Name
		}
	case *ast.Ident:
		return typ.Name
	}
	return ""
}

// packageFunctionIndex indexes every function in every package under the
// scope's roots, bucketed by receiver. It reads WHOLE packages, not only the
// files that hold an entry point, because the auth call that gates a method
// routinely sits in a same-package helper in another file — indexing only the
// entry-point files would report those methods ungated.
//
// Two functions can still land in one bucket under the same name when build
// tags mean only one of them ever compiles, so the merge below stays.
func packageFunctionIndex(t *testing.T) map[string]gatePkg {
	t.Helper()
	pkgs := map[string]gatePkg{}
	for _, root := range storeEntryPointScope.Roots {
		err := gatekit.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
				isIntegrationTagged(path) {
				return err
			}
			path = filepath.ToSlash(path)
			dir := filepath.ToSlash(filepath.Dir(path))
			file, parseErr := gatekit.ParseFile(path, 0)
			if parseErr != nil {
				return parseErr
			}
			if pkgs[dir] == nil {
				pkgs[dir] = gatePkg{}
			}
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				recv := receiverName(fn)
				if pkgs[dir][recv] == nil {
					pkgs[dir][recv] = map[string]*gateFnInfo{}
				}
				info := pkgs[dir][recv][fn.Name.Name]
				if info == nil {
					info = &gateFnInfo{calls: map[string]bool{}}
					pkgs[dir][recv][fn.Name.Name] = info
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if sel, ok := n.(*ast.SelectorExpr); ok {
						if pkg, ok := sel.X.(*ast.Ident); ok && isAdmissionCall(pkg.Name, sel.Sel.Name) {
							info.auth = true
						}
						info.calls[sel.Sel.Name] = true
					}
					if id, ok := n.(*ast.Ident); ok {
						info.calls[id.Name] = true
					}
					return true
				})
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return pkgs
}

// isAdmissionCall says whether this package-qualified call refuses a caller.
//
// Nearly every one is a refusal in the auth package. The exception is a door
// opened by a bearer token, where there is no caller seat to ask about.
//
// The share link resolver asks whether the issuing seat still holds the object
// and action. A revoked seat's links die with it.
//
// Ratified one name at a time, because adding a name here can only make this
// gate more permissive. Leaving one out makes it stricter, and that failure is
// loud: the entry point reports ungated.
func isAdmissionCall(pkg, name string) bool {
	if pkg == "auth" {
		return isAuthDecision(name)
	}
	return delegatedAdmissions[pkg+"."+name] != ""
}

// gatekit:fixture the admissions asked outside the auth package, each with the
// authority it actually checks.
//
// delegatedAdmissions are calls that ask the object and action question about
// somebody other than the caller. Each entry names whose authority stands in,
// because a gate that admits on a third party's grant is the thing a reader
// gets wrong.
var delegatedAdmissions = map[string]string{
	"identity.IssuerStillHolds": "asks whether the seat that ISSUED a share link still holds the object and " +
		"action it covers, read now rather than when the link was made. The caller is an anonymous " +
		"bearer, so the issuer's standing is the only authority there is to check",
}

// isAuthDecision says whether this name in the auth package REFUSES a caller.
//
// The gate used to count any selector on the package, which meant auth.Actor —
// a read of who is calling — satisfied it, and so did every clause builder. A
// clause builder is not a gate: auth.ScopeClauseFor renders a row predicate for
// a caller already admitted, and a method that composes one while asking nobody
// whether the caller may be there at all is exactly the shape this test claims
// to catch. Two such reads were found the day this changed.
//
// The set is derived from the verb the function's name starts with. Require,
// Ensure, Admit and Hold are the package's refusal verbs, and a new one
// inherits the rule by being named like its neighbours.
//
// The census below proves the convention still describes the package.
//
// Lock is not among them. LockSubjectLive reads as a refusal and is classified
// below as not one, so counting the verb would contradict that entry.
func isAuthDecision(name string) bool {
	for _, verb := range authDecisionVerbs {
		if strings.HasPrefix(name, verb) {
			return true
		}
	}
	return authDecisionsByRatification[name] != ""
}

var authDecisionVerbs = []string{"Require", "Ensure", "Admit", "Hold"}

// gatekit:fixture The census sees a refusal even when a function only
// relays one. Each entry explains who makes the decision.
var authNotDecisions = map[string]string{
	"MasksAnyRowOf":            "answers a BOOLEAN about the caller's role and returns no error of its own. The refusal is the caller's: deals turns it into a parse error on a sort over a withheld column",
	"VisibleSubset":            "OMITS the rows the caller may not see rather than refusing, and answers an empty map for a caller holding no read at all. Its callers use the set to withhold a reference, which is a projection decision made above it",
	"WritableSubset":           "the write half of the same shape: an empty map for a caller with no update verb, and omission rather than refusal for the rest",
	"LockSubjectLive":          "takes a row lock and refuses a table outside the closed set or a row already archived. It never reads the principal: the authority probe is a separate call the caller makes first, and its own comment says so",
	"AttachRefusal":            "formats an existing denial as attach_authority. It checks no grant and passes a successful result through",
	"RefuseRow":                "relays a refusal the store already decided on a rule the record holds, and records it; it reads no grant and decides nothing",
	"ProjectCompanyPredicates": "answers a caller without relationship.read with EdgesRead false rather than an error, so its callers withhold the company section. It refuses nobody; the ErrPermissionDenied it reads is EdgeReadScope's, turned into that omission",
	"StampWritable":            "stamps a per-row boolean the CLIENT reads to decide what to offer. It removes no row and refuses no caller — its comment separates what the client is told from what the server enforces",
}

// gatekit:fixture the decisions whose names do not carry a refusal verb, each
// with the reason it refuses — expected data about the auth package, not costs
// this gate is paying.
//
// authDecisionsByRatification each say why they refuse: a name that reads
// like a query and behaves like a gate is the thing a reader gets wrong.
var authDecisionsByRatification = map[string]string{
	"EdgeReadAdmitted": "the relationship-edge admission itself: it answers whether this caller may read an edge, and the readers that compose a clause call it first",
	"EdgeReadScope":    "calls EdgeReadAdmitted before composing, so a caller it refuses gets an error rather than a predicate",
	"VisibleTo":        "per-record read admission — it answers about ONE row and its callers act on the refusal",
	"WritableBy":       "the write half of the same question",
	"Allows":           "Require read as a boolean, recording nothing: its callers withhold what the caller lacks, by the same decision Require refuses on",
	"OwnSeat":          "the reader's own seat, refusing a caller with no signed-in seat: its callers read a record keyed by it as the reader's own",
}

// TestTheAuthDecisionVerbsStillDescribeThePackage holds the convention the gate
// derives from. A refusal added under a SIXTH verb would be invisible to
// isAuthDecision, and the gate would go on passing — under-recognition, which
// reports PASS with nothing to notice.
func TestTheAuthDecisionVerbsStillDescribeThePackage(t *testing.T) {
	t.Parallel()
	decisions := 0
	err := gatekit.WalkDir(filepath.Join("internal", "platform", "auth"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, parseErr := gatekit.ParseFile(path, 0)
		if parseErr != nil {
			return parseErr
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !fn.Name.IsExported() {
				continue
			}
			if reason, named := authNotDecisions[fn.Name.Name]; named {
				if isAuthDecision(fn.Name.Name) {
					t.Errorf("auth.%s is named a non-decision (%s) but the classifier counts it: "+
						"one of the two is wrong, and the classifier is what the gate believes", fn.Name.Name, reason)
				}
				continue
			}
			if isAuthDecision(fn.Name.Name) {
				decisions++
				// A counted name that no longer refuses is the regression this
				// census exists for: it keeps every entry point reaching it
				// passing. Checked for the counted names too, which is the half
				// an earlier version of this test skipped.
				if !refusesSomehow(fn) {
					t.Errorf("auth.%s is counted as a gate but its body neither refuses nor delegates to something that does: "+
						"if it stopped refusing, every entry point that reaches it is now ungated and passing", fn.Name.Name)
				}
				continue
			}
			// A function that is NOT counted must not look like a refusal. The
			// tell is the sentinel: a gate returns a refusal, a clause builder
			// returns SQL.
			if returnsPermissionDenied(fn) {
				t.Errorf("auth.%s refuses a caller with ErrPermissionDenied but is not counted as a gate: "+
					"name it with one of %v, ratify it in authDecisionsByRatification with the reason it refuses, "+
					"or name it in authNotDecisions if the refusal is about the row rather than the caller",
					fn.Name.Name, authDecisionVerbs)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("reading the auth package: %v", err)
	}
	// A parser regression that read no declarations would report a clean
	// package. The floor is near the real count.
	if decisions < 25 {
		t.Fatalf("found only %d decisions in platform/auth — the walk has lost the package "+
			"and every entry point would now count as ungated", decisions)
	}
	for name := range authDecisionsByRatification {
		if !authPackageDeclares(t, name) {
			t.Errorf("authDecisionsByRatification names auth.%s, which the package no longer exports: "+
				"a stale entry silently keeps a renamed gate counted", name)
		}
	}
}

// refusesSomehow reports whether the body can refuse at all — by naming a
// refusal sentinel itself, or by calling something that does.
//
// Deliberately loose. Most gates in this package refuse through an unexported
// helper (ensureWriteAuthority, refuseBuyer, probeExistsLive) or by returning
// ErrNotFound so existence stays hidden, so a sentinel-only test would report
// two thirds of the package as broken. What it catches is the case that matters:
// a counted name whose body stopped being able to refuse anything.
func refusesSomehow(fn *ast.FuncDecl) bool {
	if returnsPermissionDenied(fn) {
		return true
	}
	refuses := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.SelectorExpr:
			switch node.Sel.Name {
			case "ErrNotFound", "ErrPermissionDenied", "ErrConflict":
				refuses = true
			}
		case *ast.Ident:
			// A call to a sibling gate, exported or not: the unexported
			// helpers are named for what they do to a caller.
			if isAuthDecision(node.Name) || strings.HasPrefix(node.Name, "ensure") ||
				strings.HasPrefix(node.Name, "refuse") || strings.HasPrefix(node.Name, "probe") {
				refuses = true
			}
		}
		return !refuses
	})
	return refuses
}

// returnsPermissionDenied reports whether the body ever names the refusal
// sentinel. It is the cheapest tell that a function decides rather than
// composes, and it is a heuristic in one direction only: a gate that refuses
// through a helper is missed, which is why the ratification map exists.
func returnsPermissionDenied(fn *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "ErrPermissionDenied" {
			found = true
		}
		return !found
	})
	return found
}

func authPackageDeclares(t *testing.T, name string) bool {
	t.Helper()
	declared := false
	err := gatekit.WalkDir(filepath.Join("internal", "platform", "auth"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, parseErr := gatekit.ParseFile(path, 0)
		if parseErr != nil {
			return parseErr
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == name {
				declared = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("reading the auth package: %v", err)
	}
	return declared
}

// reachesAuthGate resolves gatedness transitively over the calls a name can
// reach, matched by name within the view visibleTo built for one receiver;
// seen breaks recursion cycles.
func reachesAuthGate(fns map[string]*gateFnInfo, name string, seen map[string]bool) bool {
	if seen[name] {
		return false
	}
	seen[name] = true
	info, ok := fns[name]
	if !ok {
		return false
	}
	if info.auth {
		return true
	}
	for c := range info.calls {
		if _, ok := fns[c]; ok && reachesAuthGate(fns, c, seen) {
			return true
		}
	}
	return false
}

func TestEveryStoreEntryPointIsAuthGated(t *testing.T) {
	t.Parallel()
	defer ungatedEntryPoints.AssertAllMatched(t)
	defer entryPointsOutsideModules.AssertAllMatched(t)

	pkgs, entries := collectStoreEntryPoints(t)

	for _, e := range entries {
		if reachesAuthGate(pkgs[e.dir].visibleTo(e.recv), e.name, map[string]bool{}) {
			continue
		}
		key := e.dir + ":" + e.name
		if ungatedEntryPoints.Waived(t, key) {
			continue
		}
		t.Errorf("%s: exported %s reaches no auth gate (directly or via same-package helpers) — every store entry point is RBAC-gated, or the exception is ratified in ungatedEntryPoints", e.dir, e.name)
	}
}

// storeReceiver matches the store and service receivers by SUFFIX, not
// by exact name. A module whose store is called MirrorStore or RunStore
// is no less a store, and matching only the bare names left those
// outside this gate entirely — invisible coverage reads exactly like
// real coverage.
func storeReceiver(name string) bool {
	return strings.HasSuffix(name, "Store") || strings.HasSuffix(name, "Service")
}

// takesContext keeps the gate on ENTRY POINTS. A method that takes no
// context does no request work: option setters (WithClock, SetClock),
// accessors and constructors. Demanding an auth gate of them would grow a
// ratification list that says nothing about the real entry points.
func takesContext(fn *ast.FuncDecl) bool {
	for _, param := range fn.Type.Params.List {
		if sel, ok := param.Type.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "context" && sel.Sel.Name == "Context" {
				return true
			}
		}
	}
	return false
}
