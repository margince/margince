// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H2

package gates

// A message's audience says who may read its content. Every reader that serves
// subject, body, attachments, participants or anything derived from them owes
// the audience test, and the obligation is invisible in the code that forgets
// it: a reader that never composed the clause looks exactly like one that
// never needed to. This census asks every reader of the activity table which
// way it discharges the obligation, and makes an exemption a sentence somebody
// wrote rather than an omission nobody noticed.
//
// It shares its walk with the statutory-hold census next door
// (restrictedreaders_test.go): same call graph, same per-function granularity,
// same waiver discipline, a different pair of markers. Two copies of that
// machinery would drift, and a census that has stopped seeing half the tree
// reports PASS.
//
// The CORPUS is narrower than that census's, and deliberately so. The hold is
// an availability rule: a restricted row is out of every read, including a
// count and a timestamp. The audience is a CONTENT rule: it says who may read
// what the message says, and a reader taking `max(occurred_at)` off an
// activity owes it nothing. So the subject here is a reader whose activity SQL
// projects content — subject, body, raw, an attachment filename, an evidence
// snippet, a provider payload — and a reader that takes only markers is not in
// the corpus rather than waived out of it. Widening the corpus to every reader
// would have produced sixty-eight waivers, and a list that long is where a
// real finding hides.
//
// A file satisfies this gate by ONE of three means:
//
//   - it carries auth.ActivityContentClause (or a probe built on it), which IS
//     the audience test;
//   - it names the audience column itself, which is how the capture sink, the
//     recompute and the narrowing paths spell it;
//   - it is waived here, by name, with the cost of the exemption stated.
//
// ActivityDiscoverClause is deliberately NOT a discharge. Discovery is the
// weaker gate — it answers whether the caller may learn the activity exists —
// and a reader that serves content under it is precisely the defect this
// census exists to find.

import (
	"go/ast"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// audienceScopeMarkers are the shared gates that carry the audience test.
// Each entry is a claim that THAT function composes the audience arm, which is
// why the list is stated rather than derived: ActivityContentClause composes it
// directly, and the Ensure* probes reach it through
// EnsureActivityContentVisible.
var audienceScopeMarkers = []string{
	"ActivityContentAmong", "ActivityContentForIDs", "ContentReadableInSnapshot", "CountReadableActivities", "BookedMeetingFilter",
	"ActivityContentClause", "ActivityHiddenContentClause", "ActivityMessageContentClause", "ActivityAudienceArm", "AudienceWorkspaceOnly", "WorkspaceAudienceSQL", "AutomaticMailContent",
	// WorkspaceAudienceSQL for an activity and for every message a task can quote.
	"WordsWorkspaceOnly",
	// WorkspaceAudienceSQL plus the restricted-message test, for a system pass.
	"VisibleToAllSQL",
	// Gates a statement's activities once; TestEveryContentGateRendersItsMarkOnce
	// in platform/auth holds that it renders the content gate.
	"ContentReadableActivitiesSQL",
	// The same gate asked of a page of ids in its own statement;
	// TestTheSharedCheckAnswersWhatEachGateAnswers compares it with the clause.
	"ActivityContentSubset", "ActivityAccessOf",
	// Either of the two above or the clause itself, one hop below attachEvidence.
	"suggestionVisibleOnce",
	// Gates mails and their threads through ContentReadableActivitiesSQL;
	// TestAMailThreadSetCarriesOneContentGate in activities holds it.
	"MailThreadReadableSQL",
	"EnsureActivityContentVisible", "EnsureActivityContentVisibleLive",
	"EnsureActivityWritable",
	// The documents library reaches the clause two hops down —
	// visibleParentClause assembles the parent-kind arms and delegates the
	// activity one to activityParentClause, which composes it. The walk follows
	// one hop, so the wrapper is named here rather than the walk widened: a
	// second hop everywhere would start admitting readers whose gate is three
	// unrelated frames away, which is the file-scope looseness both censuses
	// were tightened away from.
	"visibleParentClause",
	// The owed-reply and settlement passes' audience test (activities/owedaudience.go):
	// WorkspaceAudienceSQL, or participants mail private for a routine reason.
	"judgeableAudienceSQL", "JudgeableAudienceTx", "ShareableAudience", "ShareableAudienceTx",
}

// audienceLiteralMarkers are the inline spellings that COMPARE the column, not
// merely mention it. A reader satisfies the census by testing the audience —
// `audience = 'workspace'`, `a.audience <> 'workspace'`, `audience IN (…)`, or
// stamping it on a write — and a query that projects `a.audience` beside an
// ungated body enforces nothing.
//
// The earlier spelling was a bare `\baudience\b`, which a SQL comment
// satisfied: the census would have read this file's own explanatory comments as
// enforcement. Comments are stripped before matching (matchesAny is fed through
// withoutComments for this dimension) and the word alone no longer counts, so
// the two ways to pass a census without doing anything are both closed.
var audienceLiteralMarkers = []*regexp.Regexp{
	// `IS` is deliberately absent. `audience IS NOT NULL` is a predicate that
	// constrains nothing — the column is NOT NULL — so admitting it would let a
	// reader satisfy the census with a test every row passes. Only a
	// comparison against a VALUE counts.
	regexp.MustCompile(`(?i)\baudience\b\s*(=|<>|!=|\bIN\b)`),
	// The write side: a sink or a recompute naming the column in what it SETS
	// or INSERTS is deciding the audience rather than reading past it.
	regexp.MustCompile(`(?i)(SET|,)\s*audience\s*=`),
	regexp.MustCompile(`(?i)INSERT\s+INTO\s+activity\s*\([^)]*\baudience\b`),
}

// audienceReadersAdmitted ratifies the readers that serve activity rows
// without the audience test and may. Keyed by FILE AND FUNCTION, so a waiver
// covers one reader and not every reader added to that file afterwards.
const heldMailMaintenanceReader = "system-only maintenance reads bounded original headers to restore provider arrival evidence on capture_import, including held rows. No content or row is returned to a reader, and no activity is changed. Filtering by a viewer would leave privacy-notice history dependent on that viewer; the cost is internal parsing of restricted mail headers inside the batch transaction."

// mailCopyGroupReader is why the mailbox-copy grouping composes no gate of its
// own: it lives in a shared port, which may not import platform/auth.
const mailCopyGroupReader = "renders a FROM over the caller's candidates and reads only rows that pass them. Every caller puts the content gate in candidates: activities.SeatCopyFrom (listActivitiesFilter's discover and audience clauses, with the audience arm as contentArm), search searchBranch.rowSource (branchScope's auth.ActivityContentClause) and search anchorTimelineSQL (auth.ActivityContentClause). Copies join only when contentArm admits each. The cost: a new caller that passes ungated candidates is not caught here, so each caller composes the gate in its own function, where this census checks it"

const credentialRepairReader = "the credential repair, which reads every mail because a password stored in a members-only thread is stored in clear just the same. An audience test here would leave the credential in the rows the repair exists to reach, and no principal is served: the task runs as the system and returns no row to a caller. Statutory holds ARE refused, by the restricted_at predicate in the same statement"

// qualifyTaskTextReader is the system repair that stamps display metadata on
// qualify tasks. It returns no row to any reader and changes no visible text.
const qualifyTaskTextReader = "a system data task adds display metadata to qualify tasks; it shows no row to anyone and leaves the subject unchanged"

var audienceReadersAdmitted = gatekit.Waive(map[string]string{
	"internal/modules/activities/taskcomparison.go:readTieTx":                      "The settlement worker compares the already matched tasks to the delivery under system authority. No activity content goes to a reader.",
	"internal/shared/kernel/threadverdict/standinfunctions.go:StandInFunctionsSQL": "renders the migration that defines standin_for and activity_standins. They return a colleague id and no content, and every visibility gate that calls them composes its own audience test",
	"internal/compose/proposalstage/proposalstage.go:proposalNamedFile":            "reads one outbound mail's attachments through dealscout.WorkspaceEvidence, which composes auth.WorkspaceAudienceSQL, so only a mail the whole workspace may read can announce a proposal. The gate sees the audience test only when it is spelled in the statement.",
	"internal/compose/proposalstage/proposalstage.go:proposalFirstFile":            "the same read for a mail the model's reading named, through dealscout.WorkspaceEvidence; only the attachment's id and file name leave it.",
	"internal/modules/capture/chatclarify.go:ClaimClarifyBatchTx":                  "Reads a colleague's own held forwards, which no one else may read (audience participants, no contact, no link), to quote the first one back to that same colleague in the question about the batch, in the chat they forwarded it to. It returns nothing to a user and to no other reader.",
	"internal/modules/capture/chatasker.go:followUpsOwedTx":                        "Reads a colleague's own held forwards, which no one else may read (audience participants, no contact, no link), to quote an excerpt of each back to that same colleague in the chat they forwarded it to. It returns nothing to a user and to no other reader.",
	"internal/modules/contacts/promisekept.go:lockKeptPromise":                     "System-only decision on one claim. It reads a linked task only for its assignee and returns nothing to a user. The evidence is found afterwards under the owner's own scope.",

	"internal/modules/activities/searchtextrepair.go:RebuildSearchTextTx": "System-only data task reads each stored mail body to find where its sender's text ends. No row is returned to a caller, and a members-only mail is searched by its members, so its value is rebuilt too. Held rows are excluded.",

	"internal/modules/activities/ownendreread.go:RereadOwnEndTx": "System-only data task reads each stored mail body that holds a Vietnamese header line to find again where its sender's text ends. No row is returned to a caller, and a members-only mail is searched by its members, so its end is stored too. Held rows are excluded.",

	"internal/modules/activities/legacysystemtext.go:LegacySystemTasksTx": "System-only bounded repair reads native task text to recover its catalog descriptor. No row is returned to a user; archived and held rows are excluded.",

	"internal/shared/ports/connector/mailcopygroup.go:MailCopyGroupBoundedFrom":      mailCopyGroupReader,
	"internal/compose/credentialrepair/credentialrepair.go:estimateMaskableMailText": credentialRepairReader,
	"internal/compose/credentialrepair/credentialrepair.go:maskMailTextBatch":        credentialRepairReader,
	"internal/modules/activities/credentialrepair.go:MaskStoredMailTextTx":           credentialRepairReader,
	"internal/modules/activities/qualifytasktext.go:DescribeQualifyTaskTextTx":       qualifyTaskTextReader,
	"internal/modules/activities/qualifytasktext.go:CountQualifyTasksWithoutText":    qualifyTaskTextReader,

	"internal/modules/activities/messageidentity.go:mailEchoOfTx":    "Reconciles a transport-authorized sent row with its exact provider-proven capture, including a held copy from another mailbox. The query returns only the duplicate id inside the send transaction. Requiring the audience being reconciled would leave the proved duplicate; content is not returned. Provider account identity or a complete, unmasked identical filed copy is required, and partial copies are refused.",
	"internal/modules/activities/mailcopies.go:CountMailCopies":      "System-only repair compares proven message identities across audiences. It preserves holds and attachment authority, skips unsafe references and discloses no content to users.",
	"internal/modules/activities/mailcopies.go:MailCopiesTx":         "System-only repair compares proven message identities across audiences. It preserves holds and attachment authority, skips unsafe references and discloses no content to users.",
	"internal/modules/activities/mailcopies.go:Store.FoldMailCopyTx": "System-only repair compares proven message identities across audiences. It preserves holds and attachment authority, skips unsafe references and discloses no content to users.",
	"internal/modules/privacy/retentionselectors.go:floorShields":    "reads no row: it asks whether the retention selector STRING for a scope composes the correspondence floor predicate, so the privacy page can say the floor keeps that mail. The SQL in the map is the evaluator's, matched as text and never run here",
	"internal/modules/search/embedgen.go:EmbedGen.HandleEvent":       "the activity entry in embedText appends activityIndexable, the same workspace-audience, restriction and erased-evidence predicate used by rebuild and the locked embedding writer. The static string census cannot expand this function call in the map value",
	"internal/modules/search/embedgen.go:Store.healEntity":           "the repair reader uses the same embedText activity query and activityIndexable predicate as event indexing. It admits only workspace-audience, unrestricted content with retained evidence; the static string census cannot expand the query's function call",

	"internal/compose/tagscout.go:tagScoutSQL":                                           "the tag scout matches a suggestible tag's phrases against captured subjects and bodies as the system principal, across every audience on purpose: a suggestion from mail only its owner may read is shown to that owner. Nothing it reads leaves the pass but activity ids, which become evidence rows; every reader of a suggestion passes auth.ActivityContentClause on EACH cited activity (collections visibleTagSuggestionsQuery), so a suggestion is invisible to anybody who could not open its evidence",
	"internal/modules/capture/replaymaskedproof.go:eitherSideMaskedTx":                   "part of replayClaimIsProvenTx: it decides which replay proof applies by asking whether the incumbent's subject or body holds the mask marker. Only a boolean leaves the query, never stored content, and applying an audience would hide the marker on a held incumbent and send a masked replay down the equality path that masking defeats. TestMaskedTextIsNoProofThatTwoMailboxesHoldOneMessage covers it",
	"internal/modules/capture/mailrevision.go:mailRevisionSQL":                           "hashes one held message inside the confidentiality claim and commit. The hash never leaves the worker and can only veto clearance",
	"internal/modules/capture/logoheldthreads.go:logoThreadMessagesTx":                   "decides, inside the capture module, whether a verdict already reached may open one seat's thread; only that seat's imports are read and no content leaves the pass. The audience is what it is about to derive, so composing it would keep every candidate held. TestTheLogoTaskOpensThreadsALogoAloneHeldAndRunsOnce covers the holds",
	"internal/modules/capture/threadjoin.go:heldNeighbourKeysTx":                         "compares subjects only among messages this seat holds or sent, to keep different conversations apart. Only thread keys leave the query. An audience filter could hide a held conversation and let another topic merge into it. TestAReplyCannotBridgeSeparateTopics covers the boundary; TestAParentTheSeatDoesNotHoldDecidesNothing covers mailbox ownership",
	"internal/modules/capture/threadboundary.go:Sink.heldParentTx":                       "places a new reply in its parent's conversation, or in one of its own when the topics differ. Only the parent's thread key and a topic boolean leave the query, never stored content, and only for a parent this seat holds or sent. Composing the audience would let a held parent's reply escape its conversation. TestAParentTheSeatDoesNotHoldDecidesNothing covers the seat bound",
	"internal/modules/capture/importrow.go:replayContentMatchesTx":                       "establishes whether a replay may acquire an import grant by comparing the content and attachment checksums already delivered to that seat; applying the audience it establishes would reject legitimate second-mailbox imports. Only a boolean leaves the query, never stored content. The cost is an internal comparison against a held message; TestAForgedMessageIDBuysNoAccessToAColleaguesHeldMail covers forged message identities and the legitimate second-mailbox case",
	"internal/compose/assurancebundletask.go:taskStillOpenTx":                            "the nightly assurance pass holding the task it is about to file findings onto, as the system principal. It reads two columns — is_done and archived_at — and what survives the transaction is one boolean: whether this is still a row a rep would open. No subject, no body, no participant and no text of any kind reaches a caller, and the task is one this same pass minted. It composes no audience because the answer decides whether the SWEEP may write, not whether a reader may see: gating it would leave a limited deal's findings filed onto a task somebody had already answered, which is the defect it exists to close. The cost is nil; nothing it reads is returned",
	"internal/modules/activities/capturenoise.go:Store.RedactCapturedNoiseTx":            "the noise redaction reads subject, body and raw to answer ONE question — is there content left to destroy — and its only effect is to null them. A gate here would exempt limited mail from destruction, which is the opposite of what the audience protects: it would leave a colleague's held message stored forever because nobody may read it. The cost is nil; no column it reads reaches a caller",
	"internal/modules/privacy/retentionselectors.go:authorableKeys":                      "reads the selector map's keys, to list the scopes an admin may author and to parse a scope a human typed. It runs no selector and reaches no rows",
	"internal/modules/deals/stageevidence.go:withholdQuotationOfGoneText":                "the stage-evidence writer asks whether the activity a quotation came from still has its text, so a quotation of erased, emptied or restricted mail is not stored. Only one boolean leaves the query, and it only ever REMOVES the snippet. Gating it on the audience would let a writer acting for someone outside a limited message's audience store the quotation of erased text. The cost is nil; no column it reads reaches a caller",
	"internal/modules/privacy/sarjudgements.go:subjectHasMessage":                        "answers only whether the subject has a mail, and whether one comes from a given source system, as one boolean for the public notice page. No content leaves the query. Gating it on the audience would make the page say a subject has no correspondence because the only mail is limited, which Art. 15 owes them.",
	"internal/compose/datatask_membersonlymail.go:holdMembersOnlyMailBatch":              "the members-only repair must see workspace-audience rows, because those are the ones it narrows; it reads them as the system principal. Only activity ids and the parsed party addresses reach Go, and the only write is activities.HoldMembersOnlyTx narrowing the row to its participants. No content leaves the transaction",
	"internal/compose/datatask_membersonlymail.go:countUnknownPartiesBatch":              "pages the open mail the members-only repair cannot judge, so the step reports how many there are. Only activity ids leave the query, to advance the cursor; nothing is written",
	"internal/compose/datatask_membersonlymail.go:estimateMembersOnlyMail":               "counts the rows each members-only step would look at, for the operator's estimate. Only a count leaves the query",
	"internal/compose/datatask_mailbodyrestore.go:restoreMailBodiesBatch":                "the restore step reads each short legacy mail's body and its linked original as the system principal, across every audience on purpose: a held message's text is restored for the readers it already has. The restored body is written back to the same row; no content leaves the transaction",
	"internal/compose/datatask_mailbodyrestore.go:estimateRecoverableMailBodies":         "counts the rows the restore step would look at, for the operator's estimate. Only a count leaves the query",
	"internal/compose/datatask_mailtextredecode.go:redecodeMailTextBatch":                "the redecode step reads each stored mail's text and its linked original as the system principal, across the installation, to rewrite the pair a parser wrote without the charset. No reader is asked, and the writer it hands each row to keeps the audience the row already had.",
	"internal/compose/datatask_mailtextredecode.go:estimateRedecodableMailText":          "counts the rows the redecode step would look at, for the operator's estimate. Only a count leaves the query, and the step that reads them is waived above.",
	"internal/modules/activities/mailbodyrestore.go:mailTextIsTheirsSQL":                 "the clause the restoration writer adds to its own update, asking whether a member ever edited the text it is about to replace. It selects nothing for a reader: it only refuses the write.",
	"internal/modules/contacts/signaturerepair.go:SignatureFieldSourcesTx":               "the signature repair reads, as the system principal, the body each signature field was read from, across every audience on purpose: a field read off limited mail is judged by the same window as any other. The body never leaves the batch; what survives is which field ids are taken back",
	"internal/compose/datatask_calendardescriptions.go:renderCalendarDescriptionsBatch":  "the render step reads each calendar meeting body that holds a bracket as the system principal, across every audience on purpose: a meeting only its attendees may read is rendered for those same readers. The rendered body is written back to the same row; no content leaves the transaction",
	"internal/compose/datatask_calendardescriptions.go:estimateCalendarHTMLDescriptions": "counts the rows the render step would look at, for the operator's estimate. Only a count leaves the query",
	"internal/modules/activities/meetingbodyrender.go:RenderMeetingBodyTx":               "the render writer reads the subject and language of the row it rewrites, under its lock, to detect the language as capture does and to record what changed. The row's audience is untouched, and nothing it reads reaches a caller",
	"internal/modules/activities/requestremainder.go:groundedRemainderTx":                "the settlement writer reads the request's own body, after the hold check locked it, only to ask whether the model's remaining text quotes it. The answer keeps or drops that text; no body reaches a caller, and the reminder keeps its own audience",
	"internal/modules/activities/mailbodyrestore.go:RestoreMailBodyTx":                   "the restoration writer reads the row it rewrites, under its lock, to record what changed. The row's audience is untouched, and nothing it reads reaches a caller but the thread key",
	"internal/modules/activities/chatedit.go:writeProviderEdit":                          "the edit writer reads the reply verdict of the row it rewrites, under its lock and after EnsureActivityVisible passed, to record whether the edit cleared it. The row's audience is untouched, and only that boolean leaves the query",
	"internal/modules/capture/sinkchatchange.go:DropUnlinkedRawTx":                       "asks whether any message holds a raw row as its stored original, so the row a report arrived in is deleted only when none does. Only a boolean leaves the query, and applying an audience would let a message nobody here may read look absent and lose its original",
	"internal/modules/activities/mailbodyrestore.go:restoredOwnEnd":                      "the restoration writer reads the subject of the row it rewrites, under its lock, to derive where the restored body's own text ends. Only that count leaves it, and it is stored on the same row",
	"internal/modules/activities/assertedtakeover.go:takenOverOwnEnd":                    "the take-over reads the live row it rewrites, under its lock, to derive where the text it leaves ends. Only that count leaves it, and it is stored on the same row",
	"internal/modules/privacy/retentionselectors.go:RetentionService.evaluatePolicy":     "the selectors, executed: they name which activities a policy DESTROYS, and the content columns in them are tests for whether there is content left to destroy (`a.body IS NOT NULL`), never a projection: the query returns ids handed to the destruction executors. Gating them on the audience would exempt limited mail from retention — a colleague's held message kept forever because nobody may read it, which is the opposite of what the audience protects",
	"internal/modules/privacy/erasure_manualreview.go:Eraser.flagManualSubjectMentions":  "the Art. 17 erasure looks for unlinked notes that may still name the erased contact, as the system principal. Only note ids leave the query, and they become privacy-review notices for operators who may read every record; no subject or body text leaves it. Gating it on an audience would leave a limited note that names the subject unreviewed",
	"internal/modules/privacy/notementionlocks.go:lockNoteMentions":                      "locks the unlinked notes the erasure rewrites, before it rewrites them. Only ids leave the query, and the erasure must reach every note that names the subject whoever may read it, because the duty to erase does not depend on the audience",
	"internal/modules/privacy/erasure_restrict.go:stampLegacyHandelsbriefe":              "the statutory-hold stamper, which gives a pre-stamp row the retention class it would have earned and NULLs the content the hold does not cover. It writes; the content columns it names are the ones it destroys. A row is stamped or not by what the law says about it, never by who may read it",
	"internal/modules/capture/pendingclaim.go:PendingStore.ClaimDue":                     "the ledger claim joins activity to build the verdict prompt for ONE pending sender, inside the capture module, on behalf of the mailbox that captured the mail. The audience is not yet decided for these rows — the verdict is what decides it — so composing it would be circular: no thread would ever be judged, and every first-time sender would stay pending forever. The cost is that the sender-verdict model reads the message text of a not-yet-judged message, which is why capture_counterparty_verdict declares no_payload and uses the configured routing profile",
	"internal/modules/capture/chatburst.go:claimBurstTx":                                 "the claim of a chat burst question reads the burst's messages to build the confidentiality prompt, for the seat that captured them. Composing the audience here would be circular, as for ClaimDue above: this verdict decides the audience. It reads at most 40 messages of one burst, each capped at 600 characters and the transcript at 8000, and skips archived and restricted rows",
	"internal/modules/capture/threadverdict.go:ThreadVerdictStore.ClaimDue":              "the thread ledger's claim joins activity to build the confidentiality prompt for ONE thread, inside the capture module, on behalf of the mailbox that captured the mail. Composing the audience here would be circular in the strongest form: this verdict IS what decides the audience, so a gate would hold every thread forever and the classified posture would never open anything — the exact failure the engine exists to prevent. The same obligation as the sender ledger's ClaimDue above, and the same answer: the cost is that the model reads the text of a not-yet-judged thread, which is why capture_confidentiality_verdict declares no_payload and uses the configured routing profile. It reads only the FIRST message of the thread, capped at the same 300/1200 characters the sender verdict uses, and lists that message's stored documents, whose excerpts the engine caps at 1500 characters each",
	"internal/modules/contacts/enrichcandidates.go:Store.selectSignatureCandidates":      "the signature pass DOES compose an audience test; it is simply not spelled in this statement. SignatureSourceEligible carries it and the query concatenates the fragment, so a census reading source text sees none. What it composes is STRICTER than a bare audience arm: a workspace-visible contact admits only workspace mail, and an owner-scoped one admits their own participants mail solely when the owner was on the message — delivered to their mailbox or stamped a participant — and only while no record_grant widens who reads the fields those mails become. The cost is precisely that this census cannot see the test it composes, so an edit to the fragment is caught by TestSignatureEligibilityHasOneSpelling (no second spelling may appear) and by TestApplySignatureFieldsLandOwnerScopedMailTheCandidateQueryOffers (the apply asks the same question) rather than here",
	"internal/modules/contacts/enrichcandidates.go:Store.ReadableSignatureBody":          "the just-in-time body read composes the same signatureSourceSQL fragment as SignatureCandidates, so SignatureSourceEligible carries its audience test and TestSignatureEligibilityHasOneSpelling holds it",
	"internal/modules/capture/correspondencegate.go:outboundToTx":                        "the T1 correspondence gate asks whether THIS WORKSPACE has written to an address, and reads the subject and body of the attested outbound mail to answer it — its two callers scan the text for a decline and then drop it, so what survives is one boolean about the address, or the instant it became true, which only the stranger-mark repair reads. It is deliberately not per-mailbox: the question is the workspace's intent toward a counterparty, and the answer must be the same whichever seat is syncing when the address next appears, or the same address mints a record for one colleague and not another. The COST is real and stated rather than argued away: mailbox B's sink reads text from mailbox A's limited outbound, and A's limit is observable in B's result as a record that does or does not get created. Nothing of A's text reaches B — no subject, no body, no id — and the boolean would read the same for any decline-free outbound. Narrowing it to the acting mailbox is a product decision about what corresponded MEANS, not a fix to apply inside a waiver",
})

// activityContentColumn matches a projection of an activity's own content. The
// alternation is the columns activity and its attachment/raw siblings hold text
// in, and it is matched against the SQL that also reads the activity table, so
// a `body` belonging to some other table's query in the same function is not by
// itself enough — the function has to be reading activity too.
//
// It over-recognises rather than under-recognises: `payload` and `filename`
// belong to raw_capture and attachment, and a function joining those to
// activity is exactly a content reader. Over-recognition costs a waiver with a
// sentence; under-recognition costs a census that reports PASS over a leak.
var activityContentColumn = regexp.MustCompile(`(?i)\b(subject|body|raw|filename|evidence_snippet|payload)\b`)

// audienceReaderScope selects the files this census judges: non-test,
// non-generated, under internal/, reading the activity table and projecting
// content from it.
var audienceReaderScope = gatekit.Scope{
	Roots:   []string{"internal"},
	Subject: readsActivityContent,
	Exempt:  gatekit.Waive(map[string]string{}),
}

// readsActivityContent selects a file that reads the activity table and
// projects content from it.
//
// The two tests are per FILE, not per literal, and that is the difference
// between a census and a sieve: this tree assembles one query out of several
// string constants — a package-level fragment holding the WHERE, a caller
// holding the SELECT — so a reader whose `FROM activity` and whose `subject`
// live in different literals is one a same-literal test would never select at
// all, and never selecting it reports PASS over a content leak.
//
// Widening to the file over-selects instead, which is the safe direction: a
// marker-only reader in a file that also holds a content query is examined,
// and either it composes the audience or somebody writes a sentence about why
// it need not. Comments are stripped from both halves, so a query is never
// pulled into the corpus by a comment that merely mentions `subject` or
// `payload`, and never certified by one that mentions `audience`.
func readsActivityContent(path string, file *ast.File) bool {
	if !gatekit.FileReadsTable(path, file, activityReadLiteral) {
		return false
	}
	for _, read := range gatekit.TableReads(file, activityReadLiteral) {
		if activityContentColumn.MatchString(withoutComments(read.SQL)) {
			return true
		}
	}
	return fileProjectsActivityContent(file)
}

// fileProjectsActivityContent answers whether ANY string literal in the file
// projects a content column, wherever the `FROM activity` that pairs with it
// happens to live.
func fileProjectsActivityContent(file *ast.File) bool {
	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		if found {
			return false
		}
		expr, isExpr := node.(ast.Expr)
		if !isExpr {
			return true
		}
		text, isText := gatekit.LiteralText(expr)
		if isText && activityContentColumn.MatchString(withoutComments(text)) {
			found = true
			return false
		}
		return true
	})
	return found
}

var audienceDimension = activityDimension{
	scopeMarkers:   audienceScopeMarkers,
	literalMarkers: audienceLiteralMarkers,
	subject:        activityContentColumn,
}

func TestEveryReaderOfTheActivityTableComposesTheAudience(t *testing.T) {
	t.Parallel()
	defer audienceReadersAdmitted.AssertAllMatched(t)
	subjects := audienceReaderScope.Files(t)
	graphs := map[string]map[string]*graphFunc{}
	bindings := map[string]map[string]map[string]bool{}
	for _, src := range subjects {
		dir := path.Dir(src.Path)
		if _, done := graphs[dir]; !done {
			graphs[dir] = packageCallGraph(t, dir)
			bindings[dir] = packageBindingNames(parsePackageFiles(t, dir))
		}
		for _, offender := range unguardedActivityReaders(graphs[dir], bindings[dir], src.File, audienceDimension) {
			if audienceReadersAdmitted.Waived(t, src.Path+":"+strings.SplitN(offender, ":", 2)[0]) {
				continue
			}
			t.Errorf("%s: %s reads the activity table and composes no audience test — compose auth.ActivityContentClause, name the audience column, or ratify the reader in audienceReadersAdmitted with the cost stated", src.Path, offender)
		}
	}
}
