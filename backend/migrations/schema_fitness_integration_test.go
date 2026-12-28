// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package migrations_test

// Catalog-derived fitness functions over the migrated schema: the RLS
// coverage, composite-tenant-FK, and row-scoped-FK-visibility invariants
// are each derived from the DATABASE, not from a hand-maintained list —
// a new table or FK is enrolled the moment the migration creates it.
// Shares dsns/connect/resetSchema/migrateAll with
// schema_integration_test.go.

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// TestSchema_amountMinorBaseHasOneWriter is the fitness function for the
// formula-field boundary invariant (RD-AC-6, 0065): deal.amount_minor_base
// carries a deal's money in the installation base currency, and exactly one
// place in the tree decides what goes in it.
//
// It USED to assert the column was GENERATED, which bought that guarantee for
// free — no write path can set a generated column, so there was nothing to
// police. That mechanism could not survive the arithmetic being right. The
// conversion needs BOTH currencies' minor-unit scales, one of which lives in
// currency_minor_digits and the other behind the installation's base-currency
// setting, and a generated expression may read neither: it sees only the row it
// belongs to. Kept generated, the column was round(amount_minor *
// fx_rate_to_base) — a hundredth of the truth for a zero-decimal currency
// against a two-decimal base, stored, and repeated by every reader.
//
// So the column is plain now, and the guarantee is asserted rather than
// structural. The census below walks the tree for writes of the column and
// fails when one appears outside the freeze writer, which converts through
// deals.ConvertToBase rather than spelling the arithmetic a second time.
func TestSchema_amountMinorBaseHasOneWriter(t *testing.T) {
	t.Parallel()
	ownerDSN, _ := dsns(t)
	owner := connect(t, ownerDSN)
	headSchema(t, owner)
	ctx := context.Background()

	// The column is plain. Asserted rather than assumed: a later migration that
	// re-added the generated clause would be restoring the wrong arithmetic,
	// and it would do so silently — the tests below still pass over a generated
	// column, because they read what the tree WRITES, not what it stores.
	var isGenerated string
	if err := owner.QueryRow(
		ctx, `
		SELECT is_generated
		FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'deal' AND column_name = 'amount_minor_base'`,
	).Scan(&isGenerated); err != nil {
		t.Fatalf("querying deal.amount_minor_base from information_schema: %v", err)
	}
	if isGenerated != "NEVER" {
		t.Errorf("deal.amount_minor_base has is_generated=%q, want NEVER — a generated "+
			"expression cannot reach either minor-unit scale, so restoring one restores "+
			"the hundredfold error it was removed to fix", isGenerated)
	}

	// ONE writer. The census is over the tree rather than a list, so a second
	// writer added later fails here instead of being remembered about.
	//
	// A test file may name the column freely: it arranges and it asserts, and
	// neither is a production write path.
	const theWriter = "internal/modules/deals/basecurrencyfreezewrite.go"
	var offenders []string
	var judged int
	root := ".."
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for line := range strings.SplitSeq(string(body), "\n") {
			// A READ is fine and there are many: every rollup sums this column.
			// What must be unique is a WRITE, which in this tree is a storekit
			// patch naming the column constant.
			if !strings.Contains(line, "baseAmountColumn") {
				continue
			}
			judged++
			rel := strings.TrimPrefix(filepath.ToSlash(path), "../")
			if rel == theWriter || strings.Contains(line, "baseAmountColumn =") {
				continue
			}
			offenders = append(offenders, rel+": "+strings.TrimSpace(line))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the tree for writers of amount_minor_base: %v", err)
	}
	// A census that judged nothing certifies nothing: the writer names the
	// column and so does its constant, so a zero here means the scan is reading
	// a tree shape that is gone.
	if judged == 0 {
		t.Fatal("no reference to the base-amount column constant was found at all, " +
			"so this census is reading a tree shape that no longer exists")
	}
	if len(offenders) > 0 {
		t.Errorf("deal.amount_minor_base is written outside %s:\n  %s\n\n"+
			"Two writers of one converted figure agree until they do not, and the one that "+
			"drifts is a money total nobody can reproduce.",
			theWriter, strings.Join(offenders, "\n  "))
	}
}

// TestSchema_companyOpenPipelineRollupIsSecurityInvoker closes the
// RD-AC-N-1 half of the same boundary proof: the cross-record roll-up MUST run
// with the CALLER's own privileges, never the definer's — one created or
// redefined the other way would silently hand every workspace's pipeline total
// to every other workspace.
//
// It asks pg_proc now rather than pg_class.reloptions, because the rollup is a
// FUNCTION taking its as-of date (a view cannot take a parameter). The
// invariant is unchanged; where Postgres records it moved. Asked of the
// catalogue rather than of the migration text, so a later CREATE OR REPLACE
// that quietly drops the property is caught by what the database ended up
// with — which is the failure this test exists for.
func TestSchema_companyOpenPipelineRollupIsSecurityInvoker(t *testing.T) {
	t.Parallel()
	ownerDSN, _ := dsns(t)
	owner := connect(t, ownerDSN)
	headSchema(t, owner)
	ctx := context.Background()

	var definerRights bool
	if err := owner.QueryRow(
		ctx, `
		SELECT prosecdef FROM pg_proc
		WHERE proname = 'company_open_pipeline_rollup'
		  AND pronamespace = 'public'::regnamespace`,
	).Scan(&definerRights); err != nil {
		t.Fatalf("querying pg_proc.prosecdef for company_open_pipeline_rollup: %v — a rollup "+
			"the catalogue does not carry is one this proof cannot make at all", err)
	}
	if definerRights {
		t.Error("company_open_pipeline_rollup runs with DEFINER rights: it reads deals across " +
			"records, so the caller's own privileges are the only thing standing between one " +
			"workspace's pipeline total and every other workspace")
	}
}

// rowScopedFKDecisions is the classification: one entry per FK column
// naming a row-scoped business record. Values are prose for the reader;
// the map's completeness is the invariant.
var rowScopedFKDecisions = gatekit.Waive(map[string]string{
	"chat_root.activity_id":                "internal checkpoint: CompleteRootTx binds only a filed recap under the link filing context; recap reads go through the activity content and record gates, and no public root API accepts an activity key",
	"lawful_basis_confirmation.contact_id": "client-supplied and gated: confirmOneTx calls requireSubjectVisible, which requires the contact or lead read grant and auth.EnsureVisible before selecting or inserting the subject key",
	"lawful_basis_confirmation.lead_id":    "client-supplied and gated: confirmOneTx calls requireSubjectVisible, which requires the contact or lead read grant and auth.EnsureVisible before selecting or inserting the subject key",
	"chat_link.company_id":                 "gated: chatlinks.insertLink holds the company writable and live; company merge moves through the owner carrier while both accounts are admitted",
	"chat_link.deal_id":                    "gated: auth.HoldWritableLive in chatlinks.insertLink — the member must be able to edit the deal a channel is linked to, since the channel then shows the deal to its members",
	"chat_link.project_id":                 "gated: auth.HoldWritableLive on a linked project, or auth.Require(project, update) plus auth.EnsureWritableLive when a deal brings its project along (chatlinks.linkedRecords); AdoptProject copies only the project the deal already names",
	"company_offered_value.company_id":     "child row: what a feed offered for a company, written by contacts.RecordOfferedValues from an extension landing under the service member's own update right on the company and auth.EnsureWritableLive, never from a request body, and read only through contacts.ListOfferedValues, which gates the company with auth.EnsureReadable and answers 404 for an archived one. ON DELETE CASCADE, and the erasure path deletes a row by statement",
	// Client-supplied references — visibility-gated at the store:
	"activity_link_suggestion.activity_id": "gated: auth.EnsureActivityWritable in the write that records a suggestion, and the read joins the activity under auth.ActivityContentClause, so a caller sees a suggestion only for an activity whose content they may read",
	"contact.created_from_activity_id":     "gated: refuseUnreadableSource (the activity read grant, then auth.EnsureActivityContentVisibleLive) at CreateContact and CreateContactTx, so a caller cannot name a record they may not read",
	"site_read.company_id":                 "gated: auth.EnsureVisible in StartSiteRead (the one human entry point); Begin/Finish only re-address a row Start created, and GetSiteRead re-checks EnsureVisible on every read",
	"deal.company_id":                      "gated: auth.EnsureLinkTarget in CreateDeal/UpdateDeal (H1)",
	"project.company_id":                   "gated: auth.EnsureLinkTarget in CreateProject/UpdateProject (H1) — the anchor company is client-supplied, so naming it is a read of it",
	"deal.partner_company_id":              "gated: auth.EnsureLinkTarget in UpdateDeal (H1)",
	"commission_entry.deal_id":             "gated: auth.EnsureLinkTarget in accrueTx — an entry priced against a deal the caller cannot open would be unreadable the moment it was written",
	"commission_entry.partner_company_id":  "gated: auth.EnsureLinkTarget in accrueTx — naming the partner an entry pays is a read of that company",
	"company.parent_company_id":            "gated: auth.EnsureLinkTarget in Create/UpdateCompany (H1)",
	"activity_link.contact_id":             "gated: auth.EnsureLinkTarget in LogActivity",
	"activity_link.company_id":             "gated: auth.EnsureLinkTarget in LogActivity",
	"activity_link.deal_id":                "gated: auth.EnsureLinkTarget in LogActivity",
	"activity_link.lead_id":                "gated: auth.EnsureLinkTarget in LogActivity",
	"activity_link.project_id":             "gated: auth.EnsureLinkTarget in LogActivity — the link target is probed by its wire entity_type, so project rides the same gate as its siblings",
	"record_grant.contact_id":              "gated: auth.EnsureLinkTarget and auth.EnsureCanGrant in the grant upsert, on the record_type and record_id the column is generated from",
	"record_grant.company_id":              "gated: auth.EnsureLinkTarget and auth.EnsureCanGrant in the grant upsert, on the record_type and record_id the column is generated from",
	"record_grant.deal_id":                 "gated: auth.EnsureLinkTarget and auth.EnsureCanGrant in the grant upsert, on the record_type and record_id the column is generated from",
	"record_grant.lead_id":                 "gated: auth.EnsureLinkTarget and auth.EnsureCanGrant in the grant upsert, on the record_type and record_id the column is generated from",
	"record_grant.project_id":              "gated: auth.EnsureLinkTarget and auth.EnsureCanGrant in the grant upsert, on the record_type and record_id the column is generated from",
	"deal.project_id":                      "gated: auth.EnsureLinkTarget in CreateDeal/UpdateDeal (H1) — the anchor project is client-supplied, so naming it is a read of it",
	"deal_document_hide.deal_id":           "gated: auth.EnsureWritable(deal) in activities.setDealDocumentHidden — the deal is the route's own {id}, and hiding a file from its Files area changes what that deal lists, so the caller must be able to change the deal, not merely see it; the attachment half is then checked against THIS caller's view of the area, so a miss of either reads as not-found",
	"deal_room.deal_id":                    "gated: auth.EnsureWritableLive in createRoomTx — STRONGER than the EnsureLinkTarget its siblings take, deliberately. The deal a room is opened on is client-supplied, so naming it is a read of it; but opening a room also starts showing that deal to an outside party, which visibility alone does not authorize. A room on a deal the caller could merely see would publish that deal's existence, and its editorial text, to buyers",
	"deal_stage_evidence.deal_id":          "gated: the deal an observation is hung on is caller-supplied on every door, and all three take a row-scope probe on it before touching the ledger — auth.EnsureWritableLive in RecordStageEvidence and RefuteStageEvidence, auth.EnsureVisibleLive in ListStageEvidence. WRITABLE rather than visible on the two write paths, because a manual grant widens visibility at either access level and evidence is what a stage move later rests on: a read share must not be able to hang a claim on somebody else's deal, nor strike out one already there. The deterministic writer has no door of its own — it goes through RecordStageEvidence and inherits that probe",
	"record_assignment.company_id":         "gated: auth.Require(company, read) + auth.EnsureVisible in ensureParentReadable, and auth.Require(company, update) + auth.HoldWritableLive in ensureParentWritable — staffing a record is exactly the authority to edit it, so the write side takes the stronger of the two",
	"record_assignment.deal_id":            "gated: the same pair in ensureParentReadable and ensureParentWritable, on deal",
	"record_assignment.project_id":         "gated: the same pair in ensureParentReadable and ensureParentWritable, on project",
	"contract.company_id":                  "gated: auth.EnsureLinkTarget in createContractTx (H1) — the counterparty is client-supplied, so naming it is a read of it",
	"project_health_assessment.project_id": "gated: auth.Require plus auth.HoldWritableLive on the project in RecordHealthTx, CorrectHealth, RecordAIHealthTx and UndoAIHealth, and auth.Require plus auth.EnsureVisible in ListHealth — the project comes from the ROUTE and every path probes it before a row is written or served",
	// The deal and project links carry a SECOND obligation the sibling columns
	// above do not, and it is the reason this table's gate is not just a copy.
	// A contract's row visibility is INHERITED from its deal (falling back to
	// its company), so a deal belonging to another company would publish
	// this agreement to everyone who can see that deal. Two independent "can
	// you see it" probes cannot catch that — only asking whether the two name
	// the same company can, which is what ensureLinksShareCompany adds on
	// top of the visibility gate, on create and on every patch that moves a link.
	//
	// That inheritance runs in the other direction too, and these entries are
	// deliberately not where that half lives: seeing an agreement through its
	// anchor is one question, changing one is another. Every mutating contract
	// path goes through writableContract, which takes auth.EnsureWritable on
	// this same anchor — so a `read` share of the deal opens the agreement and
	// stops there (#1373). What is classified here stays the REFERENCE, which
	// is what a foreign key is.
	"contract.deal_id":                    "gated: auth.EnsureLinkTarget via ensureLinksVisible in createContractTx AND UpdateContract, plus ensureLinksShareCompany (ADR-0109 §8)",
	"contract.project_id":                 "gated: the same pair as contract.deal_id — ensureLinksVisible then ensureLinksShareCompany, on create and on patch",
	"lead.project_id":                     "gated: auth.EnsureLinkTarget in CreateLead/UpdateLead (H1)",
	"lead.company_id":                     "gated: auth.EnsureLinkTarget in LinkLeadCompany, the one writer that names a company; UpdateLead only clears it",
	"lead.partner_company_id":             "gated: auth.EnsureReferenceTarget in setLeadPartner, the one writer that names a partner; a company merge repoints it to the survivor",
	"suggestion_dismissal.company_id":     "gated: auth.EnsureVisible in company360.Service.DismissSuggestion, inside the same transaction as the insert — dismissing advice about an account the caller cannot read would confirm it exists",
	"generated_summary.company_id":        "gated: a company summary is written only after its service ran the caller's OWN gated read of the company. companybrief.Service.Get runs company360 Assemble, whose GetCompanyTx does auth.Require + auth.EnsureVisible; companydossier's two services run the caller's sidecar reads, and contacts.ListCompanyProfileFields opens with auth.Require + ensureCompanyReadable. The row is keyed on that same caller",
	"task_explanation.activity_id":        "gated: taskexplain.Service.Get reads the task through activities.Store.GetActivity, whose auth gates refuse a task the caller cannot read, before it consults or writes the cache. The row is keyed on that same caller",
	"generated_summary.deal_id":           "gated: the card is written only after dealstatus.Service.gather calls deals.Store.GetDeal, whose auth.Require + auth.EnsureVisible refuse a deal the caller cannot read, and that gather runs BEFORE the cache is consulted so the served-from-cache path carries the same gate. The row is keyed on that same caller",
	"deal_advice.deal_id":                 "gated: Home shows the sentence only after its read applies the reader's own deal grant and row scope, joins the row written for that reader (h.owner_id = reader) and checks that the reader may open every mail the model saw (deals standingstore + dealstatus storedread); the rewrite job reads the deal through that same reader's seat",
	"generated_summary.contact_id":        "gated: the brief is written only after contactbrief.Service.Get runs the caller's own contact360 Assemble, whose GetContactTx does auth.Require + auth.EnsureVisible, and the row is keyed on that same caller",
	"deal_move_dismissal.deal_id":         "gated: auth.RequireHuman + auth.Require + auth.EnsureVisible in dealstatus.Service.setAside, inside the same transaction as the write — setting aside a move on a deal the caller cannot read would confirm it exists",
	"contact_moment_dismissal.contact_id": "gated: auth.RequireHuman + auth.Require + auth.EnsureVisibleLive in contact360.Service.DismissMoment, inside the same transaction as the insert — dismissing a card about a contact the caller cannot read would confirm they exist",
	"consent_qualifying_event.lead_id":    "gated: recordQualifyingSubjectTx holds auth.HoldWritableLive on the lead, and retraction holds the same gate before changing its child row. ON DELETE RESTRICT",
	"consent_qualifying_event.contact_id": "gated: the event is recorded only on a path that already holds the contact — a captured inbound activity, an inquiry, or a named human typing an exchange on the record's own surface, each of which took the contact read before it could name them",
	"lead_manual_signal.lead_id":          "gated: auth.EnsureVisibleLive on the lead runs in the SAME transaction as the insert (contacts/leadmanualsignal.go) — recording a judgement signal against a lead the caller cannot read would confirm it exists",
	// conversation_claim's writer LANDED (contacts/conversationclaim.go,
	// RecordConversationClaim), so the first two entries below now state the
	// gates it actually takes rather than the ones it owed. The third is still
	// a promise: nothing writes task_activity_id.
	"conversation_claim.contact_id":                    "gated: RecordConversationClaim opens with auth.RequireHuman + auth.Require(contact, update), then auth.EnsureWritableLive on the contact inside the write's own transaction — a claim may only be recorded against a contact the caller could already change",
	"activity_commitment_admission.renewed_by":         "gated: commitment admission locks and checks the renewing message with EnsureActivityContentVisibleLive before recording its identity; reads apply CommitmentEvidenceClause",
	"activity_commitment_admission.source_activity_id": "gated: RecordCommitmentAdmissionTx requires activity update and EnsureActivityContentVisibleLive in the same transaction; reads are attached only to visible source content",
	"conversation_claim.source_activity_id":            "gated: the same writer takes auth.EnsureActivityContentVisibleLive on the cited activity in that transaction, so a claim can never quote a message the caller may not open — and LIVE rather than merely visible, because a claim must not outlive its evidence",
	// Held by backend/gates/pendingwriter_test.go, which fails when a column
	// classified PENDING WRITER gains one — the entry becoming false is
	// otherwise silent, and five of the seven this file once carried went
	// stale exactly that way.
	"conversation_claim.task_activity_id": "PENDING WRITER: the column has no writer. The task an extracted commitment creates is written through the tasks substrate's own gated path, and this entry is replaced with that gate when the routing edge lands",
	// Owned child rows: the row is an attribute of its visible parent,
	// written only through the parent's own gated paths.
	"company_address_country.company_id": "child row: the address-country check for a company's own address, written only by the address_country_check sweep (contacts/addresscountrycheck.go) for the id its due read selected after auth.Require, and deleted by the trigger on the company's address columns. No caller names the company it keys on",
	"contact_address_country.contact_id": "child row: the address-country check for a contact's own address, written only by the address_country_check sweep (contacts/addresscountrycheck.go) for the id its due read selected after auth.Require, and deleted by the trigger on the contact's address columns. No caller names the contact it keys on",
	"company_geocode_state.company_id": "child row: the sidecar for a company's own coordinate lookup, and no caller ever names the company it keys on. " +
		"The row is created by enqueueGeocode inside UpdateCompany's transaction, for the id that write was already addressing (contacts/company.go), " +
		"and touched afterwards only by AddressForGeocode and recordGeocodeAfter (contacts/geocode.go). " +
		"WHAT THIS EXCEPTION RESTS ON IS CURRENTLY NON-EXECUTING, and that is the honest statement of its cost: all three of those statements filter " +
		"company.workspace_id, a column core 1787047322 dropped three days before geocode.go shipped, so every one fails with SQLSTATE 42703 (#2173). " +
		"No read reaches this FK today because no read on this path runs at all. When #2173 is fixed the ADR-0091-consistent repair DELETES that predicate " +
		"rather than restoring the column, at which point this reason is void and nothing here would fail — gatekit checks the key, never the rationale — so " +
		"#2173 carries a note to revisit this entry, and it must be re-derived against whatever replaces the predicate rather than carried over.",
	// The send-basis pair (core 1788407500). Nothing INSERTS either table yet —
	// the schema landed ahead of the code that records a basis — so no caller
	// supplies these references at all. Every statement that names them today
	// is privacy's, and each is keyed on the subject its own operation is
	// already addressing and has already authorized:
	//
	//	erasure_consent.go / retentionactions.go   DELETE … WHERE contact_id = $1
	//	erasure_leadtwins.go                       DELETE … WHERE lead_id IN (the leads that statement just wiped)
	//	sarsections.go                             SELECT … WHERE contact_id = $1 OR lead_id = ANY($2)
	//
	// So the column is never a caller's way of naming a record: it is the
	// subject the erasure, retention action or subject-access request is about.
	"communication_basis.contact_id":         "server-derived: the subject the engine concluded a ground for (consent.recordBasis), resolved from the recipient address rather than named by a caller, plus privacy's subject-addressed erasure and retention statements",
	"communication_basis.lead_id":            "server-derived: same, resolved by the engine's lead arm, plus the leads erasure_leadtwins wipes",
	"communication_basis.source_activity_id": "server-derived: the anchor the send already carries, and the send path put it through auth.EnsureLinkTarget before the consent gate ever saw it (activities.SendOrigin.resolve) — no caller names it here",
	"communication_suppression.contact_id":   "server-derived: same subject-addressed privacy statements as communication_basis.contact_id, plus the SAR read of the subject's own rows",
	"communication_suppression.lead_id":      "server-derived: same, keyed on the subject's lead twins",
	"communication_override.contact_id":      "server-derived: no door takes a caller's contact id to write this column. The merge carry (CarryOverridesTx) resolves the subject from the merge it is already inside, and privacy's subject-addressed erasure, retention and SAR statements key on the subject their own operation is about",
	"communication_override.lead_id":         "server-derived only: no caller supplies this column. It is written by the merge carry keyed on the survivor's lead twin and by privacy's lead-twin erasure and retention statements — the same shape as communication_suppression.lead_id",
	"contact_acquisition_evidence.contact_id": "child row: why one contact exists, written by recordAcquisition " +
		"inside createContact's own transaction for the contact that transaction just created (contacts/acquisition.go, " +
		"reached from contacts/resolvecreate.go) — so the id is never a caller's reference to a record. Merge re-points " +
		"it to the surviving contact inside the merge's own gated path (contacts/mergerelink.go), and the only other " +
		"statements are privacy's subject-addressed ones: erasure and the retention action delete WHERE contact_id, " +
		"and the subject-access read selects the subject's own rows",
	"activity_link.activity_id": "child row: written only inside LogActivity for the new activity",
	// A meeting's own status transitions (core 1788616400). Both writers pass
	// through recordMeetingTransition's single chokepoint (activities/meetinghistory.go),
	// held by TestEveryMeetingStatusWriterRecordsHistory — LogActivity for the
	// activity id that same transaction just created, and UpdateActivity for the
	// id auth.EnsureActivityWritableIn already admitted earlier in that same
	// transaction. Neither path takes the id from anywhere else.
	"activity_meeting_history.activity_id": "child row: written only through recordMeetingTransition, from an activity id its own transaction already created (LogActivity) or already admitted via auth.EnsureActivityWritableIn (UpdateActivity)",
	"lead_score_history.lead_id":           "child row: one point in a lead's own score series, appended only from inside the lead's gated write paths — CreateLead/CreateLeadTx (lead:create), UpdateLead (lead:update) and RecomputeLeadScore (lead:update), each of which has already admitted the caller before the append runs in its transaction",
	// comms_outbound is delivery machinery for one activity, not a
	// standalone record (comms/doc.go): StageTx writes only inside the
	// caller's own transaction, alongside the activity write it reports on
	// (comms/store.go's StageInput doc). comms.Store carries no RBAC gate of
	// its own (see the internal/modules/comms waivers in rbacgate_test.go)
	// because the send action is admitted at that shared-transaction
	// activity write, not inside comms. Both send transports stage through
	// that one path and pass the activity id they just created, never an
	// externally-supplied reference.
	"comms_outbound.activity_id":              "child row: written only inside the caller's own transaction, alongside the activity write it reports on",
	"comms_outbound.sent_by_hand_activity_id": "server-derived: the capture sink supplies the attested mailbox copy in its capture transaction; EmailStatesFor checks content readability before returning that copy",
	"comms_outbound.answers_activity_id":      "the reply's anchor, which SendOrigin already resolved under the sender's row scope before the send was staged; nothing reads it back to a caller",
	// A scheduled send names the conversation its reply will join, and that
	// reference is CLIENT-SUPPLIED — the rep picks the thread. It is gated at
	// the same moment an immediate reply's anchor is, by the same code:
	// scheduleSend runs the whole of prepareSend before it freezes anything,
	// and prepareSend resolves the origin through SendOrigin.resolve. A rep who
	// cannot read the thread cannot schedule a reply to it, and learns that at
	// the keyboard rather than at fire.
	"scheduled_send.anchor_activity_id": "gated: SendOrigin.resolve inside prepareSend, which scheduleSend runs in full before writing the row — the same gate an immediate reply passes",
	// The activity the fire PRODUCED, written by releaseInTx from the id
	// sendPreparedTx just created in that same transaction. Never an
	// externally-supplied reference: no caller can name it, because it does not
	// exist until the send commits.
	"scheduled_send.activity_id":           "child row: written only inside the fire transaction, from the activity id that transaction just created",
	"consent_event.contact_id":             "child row: written through the contact's own gated paths",
	"company_domain.company_id":            "child row: written through the company's own gated paths",
	"company_relationship_type.company_id": "child row: written through the company's own gated paths (the patch that sets relationship types, and the partner upsert)",
	// The disposition NAMES the company its own verdict created, in the
	// same transaction that created it. There is no client-supplied reference
	// to gate: nothing outside the triage resolve ever writes this column, and
	// no human surface reads the row.
	"company_domain_disposition.company_id":           "server-derived: set only by ResolveDomainTriage, to the company that same transaction created or adopted through the gated dedupe chokepoint",
	"company_domain_disposition.candidate_company_id": "server-derived: set only by withholdForNearDuplicate, to the rival the dedupe chokepoint ranked; the read that offers it keeps only companies inside the reader's company scope",
	"contact_email.contact_id":                        "child row: written through the contact's own gated paths",
	"contact_phone.contact_id":                        "child row: written through the contact's own gated paths",
	// The licensed-data-provider platform (ADR-0101). A run names the subject
	// it spends credits on, so admitting one IS a read of that contact: QueueRun
	// takes auth.EnsureVisible inside the queueing transaction, before any
	// fence, price or reservation. Without it a rep could name any contact id
	// and buy data on a record outside their scope.
	"provider_run.contact_id": "gated: auth.EnsureVisible in QueueRun, inside the transaction that inserts the run — the object grant alone answers \"may this role read contacts\", never \"may this caller see THIS contact\"",
	// The claim is a child of the run: it is written only by the domain's
	// claim sink, from the run's own contact_id, and never from a request body.
	"provider_employment_resolution.contact_id": "owned evidence: ApplyEmploymentImport holds the writable live contact before reconciliation; preview gates contact visibility",
	"provider_employment_resolution.company_id": "resolved target: automatic and manual company resolution gates visibility before linking; preview re-probes company visibility and outcome replacement bounds the prior reference",
	"contact_provider_claim.contact_id":         "child row: written by the claim hand-off from the run's own subject, which QueueRun already gated; the fence is re-run immediately before every write (PI-AC-7)",
	// The record of WHICH field a run filled, beside the claim that bought it.
	// SCHEMA ONLY so far — nothing in the tree writes this table yet — so this
	// entry is the obligation rather than a record of one already met: the
	// subject a writer may name is the run's own, which QueueRun gated before
	// the run existed, and a writer that named a contact of its own instead
	// would need its own gate and its own entry.
	"provider_applied_field.contact_id": "child row: written by ApplyProviderClaims (contacts/providerclaimapply.go) from the run's own subject, which QueueRun already gated; the writer re-takes the check itself — auth.HoldWritableLive on the contact, inside the hand-off transaction — so every fill that puts provider PII on a shareable record is gated where it is written rather than two packages back",
	// telegram-oa design §6.4: the channel-aware ensure contract creates the
	// Contact (owner_id NULL) and this identity satellite in the same
	// transaction, from the inbound message's own channel principal —
	// never from a client-supplied contact_id.
	"contact_channel_identity.contact_id":   "child row: written through the channel-aware ensure path alongside the contact it resolves or creates",
	"contact_consent.contact_id":            "child row: written through the contact's own gated paths",
	"contact_consent.lead_id":               "gated: auth.EnsureVisible on the lead subject in consent Record (E12.20)",
	"consent_event.lead_id":                 "gated: auth.EnsureVisible on the lead subject in consent Record (E12.20); proof rows append only inside that path",
	"consent_doi_token.contact_id":          "child row: minted and consumed only inside RecordConsent's gated path",
	"preference_token.contact_id":           "gated: auth.EnsureVisible on the recipient in PreferenceTokenForEmail — the id is server-derived from the send path's workspace-predicated email→contact resolve, and the minted token is a bearer credential over that contact, so the mint carries the same row-scope probe the sibling read does; the public surface reads the row as the token→tenant resolver before any principal exists",
	"confirm_token.lead_id":                 "server-derived only: the sole writer is consent's IssueLeadPrivacyNotice, which takes the lead id from the capture it runs beside and probes it with auth.Require plus auth.EnsureVisibleLive before it mints. No request body names it, and the table admits only the privacy-notice kind for a lead. The public surface reads the row as the token resolver before any principal exists",
	"lead_privacy_notice.lead_id":           "server-derived only: written by IssueLeadPrivacyNotice from the lead the accepted website-lead capture just landed, after the same visibility probe, and read back only by the bounce path by delivery id. No caller supplies it, and ON DELETE SET NULL leaves the row naming nobody once the lead is deleted",
	"confirm_token.contact_id":              "gated: auth.HoldWritableLive on the subject inside IssueConfirmToken's mint transaction — a WRITE probe rather than the sibling's read probe, because what this mints is a link that DISPLAYS the record, so the question is whether the caller may act on that contact and not merely see them. The id is client-supplied and that probe is what confines it. The address the link is delivered to is derived from the contact's own live contact_email rows rather than taken from the caller, so the mailbox a later consent claim rests on cannot be named by whoever asked for the link. The public surface reads the row as the token resolver before any principal exists",
	"contact_confirm_submission.contact_id": "not client-supplied: the child row takes its contact from the ConfirmRef that spending the token returned, never from the request body, and SubmitConfirmation holds the subject live before staging anything. A bearer-token caller can reach no other contact's id through this path",
	// Server-derived pointers: stamped from an operation's outcome,
	// never accepted from the request body.
	"lead.promoted_contact_id": "server-derived: stamped by PromoteLead",
	"lead.from_contact_id":     "gated: CreateLead reads the contact through GetContact (contact:read and its row scope) before the insert, and a contact the caller cannot see is refused 422 on contact_id; CreateLeadTx refuses contact_id outright",
	"lead.qualified_deal_id":   "server-derived: stamped by QualifyLead with the id of the deal the same transaction just created through deals.CreateDealTx, under the caller's own deal:create grant — never a request-supplied reference",
	"contact.merged_into_id":   "server-derived: stamped by MergeContact",
	"company.merged_into_id":   "server-derived: stamped by MergeCompany",
	// The same shape as its two siblings above, through the same writer
	// (recordmerge.ArchiveMergedAway) and the same admission (recordmerge.Pair).
	// The survivor id arrives from the caller. It is stamped only after
	// auth.EnsureWritable admits the loser and auth.WritableBy the survivor.
	// A record at either end that the caller cannot write answers before the
	// pointer is set.
	"lead.merged_into_id":               "gated then stamped: MergeLead puts BOTH leads through recordmerge.Pair's row-scope writability probes before ArchiveMergedAway writes the pointer",
	"deal.merged_into_id":               "gated then stamped: MergeDeal puts BOTH deals through recordmerge.Pair's row-scope writability probes before ArchiveMergedAway writes the pointer",
	"contact.converted_from_lead_id":    "server-derived: stamped by PromoteLead",
	"deal_stage_history.deal_id":        "server-derived: appended by CreateDeal/AdvanceDeal",
	"project_phase_history.project_id":  "server-derived: appended by CreateProject/AdvanceProjectPhase from the project row they just wrote or advanced, never from a request body",
	"brief_item.deal_id":                "server-derived: written only by the brief ranker from its own row-scoped candidate query, never from a request body",
	"sales_initiative_baseline.deal_id": "server-derived: frozen by initiatives.Store.Launch from the membership the same transaction resolved under the caller's deal grant and row scope (visibleRecords and the rule engine), never from a request body",
	// The capture disposition ledger (CAP-DDL-8): capture writes the row in
	// the same transaction as the activity it just created, from that
	// activity's own id — a connector principal supplies message bytes, never
	// a record reference.
	"capture_pending_counterparty.activity_id": "server-derived: stamped by the capture Sink from the activity it just wrote",
	// The attribution ladder's candidate ledger: both ends are the ladder's
	// own reads — the activity capture just wrote, and a project the rung read
	// under the caller's project grant and row scope (readableProjectScope +
	// the finder's ScopeClauseFor), never a request body.
	// Client-supplied edge endpoints — every one probed at the store:
	"relationship.contact_id":                 "gated: auth.EnsureLinkTarget in CreateRelationship (H1)",
	"relationship.counterparty_contact_id":    "gated: auth.EnsureLinkTarget in CreateRelationship (H1) — the far end of the one contact↔contact kind (worksWithKind), the same probe every other client-supplied endpoint on this row takes",
	"relationship.counterparty_company_id":    "gated: auth.EnsureLinkTarget in CreateRelationship (H1)",
	"relationship.company_id":                 "gated: auth.EnsureLinkTarget in CreateRelationship (H1)",
	"relationship.deal_id":                    "gated: auth.EnsureLinkTarget in CreateRelationship (H1)",
	"relationship.project_id":                 "gated: auth.EnsureLinkTarget on the project anchor in CreateRelationship (H1)",
	"partner.company_id":                      "gated: auth.EnsureLinkTarget in UpsertPartner (H1)",
	"company_profile_field_legacy.company_id": "server-derived: the coldstart accept executor resolves the company from the staged source URL, never from a request body",
	"company_fact_legacy.company_id":          "child rows written only through the deepread accept effect, whose approval was staged from a visibility-checked read",
	"company_fact_revision.company_id":        "internal counter, never named by a caller: written by the company_fact trigger for the company whose fact row changed and by the company merge for its survivor (contacts/mergerelink_company.go settleFactRevisions), and read only by the technical lookup and its Undo (contacts/technicalrestore.go), after the company's own write or visibility gate. No read returns it to a client",
	"offer.deal_id":                           "gated: auth.EnsureLinkTarget in CreateOffer; every later offer read/write re-probes the deal (H1)",
	"deal_line_item.deal_id":                  "gated: every line write takes the deal from the path, locks it and asks auth.EnsureWritable in deals.openDealLines before the insert; the body never names a deal",
	"deal_product.deal_id":                    "gated: auth.EnsureWritableLive on the deal in deals.Store.ReplaceDealProducts, the one caller-supplied door; syncDealProductsFromOffer runs inside the offer accept, whose deal the accept already probed",
	"offer.buyer_company_id":                  "gated: auth.EnsureLinkTarget in CreateOffer/UpdateOffer (H1)",
	"signal.resolved_company_id":              "gated: the resolver attributes only to a caller-visible company (visibleCandidates → auth.EnsureLinkTarget)",
	"signal.resolved_contact_id":              "gated: consentedContact links only a caller-visible contact (auth.EnsureLinkTarget); else company-level",
	"signal_resolution.matched_company_id":    "child row: written only through Resolve's gated attribution — the company already passed auth.EnsureLinkTarget",
	"contact_social.contact_id":               "child row: written only through the contact store — CreateContact mints the parent row itself, UpdateContact passes auth.EnsureVisible first",
	// The dedupe review queue (DH-DDL-1): pair ids are server-derived —
	// recordDedupeCandidate is their only writer, and both ids come from the writing
	// path's own match query, never from a request body. Which query varies more than
	// a single phrase can carry: the fuzzy tier for a near match, an exact identity
	// lane at confidence 1.0 for a shared phone or a lane conflict. What every path
	// shares is that the ids are ones it resolved itself, and that is the invariant
	// this waiver rests on — not a transaction boundary, which the identity-conflict
	// writer deliberately does not share with its caller.
	//
	// The disposition endpoints accept only a winner_id already equal to one of the
	// stored pair ids, both of which the read below has just gated.
	//
	// The detector applies NO row-scope predicate — no auth.ScopeClauseFor, no owner
	// term — so it does pair a caller's record with one they cannot see. That is
	// deliberate: a duplicate you cannot see is still a duplicate, and scoping the
	// detector would blind it to exactly the pairs worth catching. What keeps such a
	// pair from being DISCLOSED is the queue read, which requires BOTH sides to pass
	// the caller's row scope (dedupeVisibilityClause, and EnsureVisible per side in
	// GetDedupeCandidate). All six entries rest on that read, held by
	// TestDedupeQueueHidesPairsOutsideTheCallersRowScope and, per entity type and
	// per side, TestDedupeQueueHidesAPairTheCallerCanOnlyHalfSee.
	"dedupe_candidate.left_contact_id":  "server-derived: stamped by recordDedupeCandidate from the writing path's own match query",
	"dedupe_candidate.right_contact_id": "server-derived: stamped by recordDedupeCandidate from the writing path's own match query",
	"dedupe_candidate.left_company_id":  "server-derived: stamped by recordDedupeCandidate from the writing path's own match query",
	"dedupe_candidate.right_company_id": "server-derived: stamped by recordDedupeCandidate from the writing path's own match query",
	"dedupe_candidate.left_lead_id":     "server-derived: stamped by recordDedupeCandidate from fuzzyLead's own match query",
	"dedupe_candidate.right_lead_id":    "server-derived: stamped by recordDedupeCandidate from fuzzyLead's own match query",
	// Two writers, two different things holding them, so both are named: the
	// enrich pass has no caller to scope against, and the research accept has
	// one. This census is keyed by COLUMN, so it cannot notice a second writer
	// of an already-waived column — the text is the only control, and a waiver
	// naming one writer would read as covering both.
	"contact_profile_field_legacy.contact_id": "server-derived for the enrich pass — it resolves the contact from its own connector-activity query (PO-DDL-12) as the system principal, so what holds it is the absence of a caller; gated for SaveResearchClaims, whose contact id IS the request path's — auth.EnsureWritableLive inside the write's own transaction",
	"capture_auto_enrich_state.company_id":    "server-derived: the auto-enrich sweep keys the cursor on a company id its own ListDueCompanies read produced (CAP-PARAM-7), never from a request body — a background pass with no caller to scope against",
	// The signature pass's read cursor (PO-F-2a): both ids come from the
	// pass's own SignatureCandidates query — the contact it just read for and
	// the activity whose body it just read — never from a request body.
	"contact_signature_enrich_state.contact_id":        "server-derived: stamped by the enrich pass from its own candidate query, as the system principal — no caller, so no scope clause to apply",
	"contact_signature_enrich_state.activity_id":       "server-derived: stamped by the enrich pass from the activity that candidate query returned",
	"contact_signature_enrich_state.retry_activity_id": "server-derived: stamped by the enrich pass from the activity that candidate query returned, when the pass rejected its read",
	"capture_sync_state.last_failed_media_activity_id": "server-derived: the capture stamps the message it filed in the same transaction, and no request carries the id. hideUnseenFailedMedia drops the link for a reader who may not see that message. ON DELETE SET NULL, so an erased message unlinks",
	// The interaction participants (ACT-DDL-3): neither id is ever carried on
	// a request body. Capture mints the activity in the same transaction and
	// resolves the counterparty through the ensure chokepoint's own lookup — which
	// carries no scope clause either, and does not need one: capture runs without a
	// caller to scope against, and the read side is what gates disclosure. A manual
	// activity takes its contact from a link the activities
	// store already put through auth.EnsureLinkTarget. Reads inherit the
	// activity's own visibility (the link walk), so a participant row never
	// discloses an activity its reader could not already open.
	"activity_participant.activity_id": "child row: written only beside the activity itself, inside the transaction that mints it",
	// The external identities one message answers to, and the row a second
	// provider's copy of it resolves to.
	"activity_mail_reference.activity_id": "gated: the WRITE is a child row stored beside the email a capture just landed or took over, on the id the capture itself resolved, inside that capture's transaction. The READ (activities.MailNeighboursTx) answers activity ids only to capture's thread join, which acts on a neighbour solely when the capturing seat holds it (its own capture_import row) and only ever rewrites thread keys; no id, subject or content reaches a caller. ON DELETE CASCADE, plus an explicit purge on the erasure path beside activity_identity, because erasure archives rather than deletes",
	"activity_identity.activity_id":       "gated: the WRITE is a child row, claimed only beside the activity it names inside the transaction that mints it, on an id the store generated rather than one a caller supplied. The READ is where disclosure would live — resolving an identity tells a caller which activity already holds their message — and it goes through readActivity, whose own row-scope gate answers ErrNotFound for a row outside the caller's scope; that miss falls through to an ordinary create, so an out-of-scope incumbent is never named. ON DELETE CASCADE, plus an explicit purge on the erasure path, because erasure archives rather than deletes and an identity outliving its content would resolve a later arrival onto an emptied row",
	"activity_participant.contact_id":     "server-derived: the counterparty the ensure chokepoint resolved, or a link the activities store already gated",
	// The named audience of a limited activity. Written only by the audience
	// endpoint, which has put the activity through the content gate first.
	"activity_audience_member.activity_id":       "child row: written only by the audience endpoint, beside the audience column it qualifies, after auth.EnsureActivityContentVisible",
	"activity_reply_verdict_history.activity_id": "gated: both writers reach the row through the activity's own doors. The human correction takes auth.EnsureActivityWritable on this id before it appends (activities.CorrectReplyVerdict), so a seat cannot rewrite the reading of a message they may not change; the classifier path runs under auth.Require(activity, update) on the row it is already processing and names no id a caller supplied. ON DELETE CASCADE because the history is a reading OF the message — losing the message must lose what was read from it, which is the same ground activity.owed_verdict sits on",

	"capture_thread_verdict.first_activity_id": "provenance, not a reach: the message that opened this thread for this seat, so a verdict can be traced to what it was asked about. NOTHING writes it yet — the classifier that records verdicts is a later change, and this column lands with the ledger it belongs to rather than being added under it. The obligation on that writer is the one stated here: the activity must be the one whose capture opened the thread — the ledger is keyed on (thread_key, user_id), and every decision it drives is asked of those two. ON DELETE SET NULL because losing the activity must not lose the verdict, which would re-open a thread a classifier already held",
	"capture_chat_notice.activity_id":          "server-derived pointer: capture.noteNoticeTx writes the forward a member's own message was about, and never an id a client named. Only the sweep reads it, and it names the contact the forward is filed on under that member's own read gate (chatclarify.contactNames)",
	"capture_import.activity_id":               "child row: written only by the capture sink, for the activity that same sink just landed or replayed, after mailboxWasARecipientTx, which requires one of the seat's own EXACT addresses on the message — a message's natural key is the sender-supplied Message-ID, so hitting an incumbent must grant the syncing seat nothing they cannot evidence",
	// The interaction projection (CG-DDL-1) holds no fact of its own: every
	// row is folded from activity_participant rows by the consumer, and no
	// request body ever names a contact here. Reads of it carry the contact
	// predicate, so an edge never discloses a contact the caller cannot open.
	"graph_interaction_edge.contact_id":       "derived projection: folded from participant rows by the graph-edge consumer, never written from a request",
	"activity_participant_replay.activity_id": "job bookkeeping: written by the system-principal replay pass sweeping every activity in the workspace, never from a request. The row records THAT an original was re-read and what the parse found — it returns no record to any caller and discloses nothing about the activity it names",
	// The same shape as the replay marker above, asking the other question: not
	// whether an original was parsed, but whether its attendees were resolved
	// under the current rule. It needs a marker of its own because the replay's
	// records a completed PARSE, and every meeting this pass must re-read
	// already carries one.
	"activity_meeting_attendee_repair.activity_id": "job bookkeeping: written by the system-principal attendee repair sweeping every captured meeting in the workspace, never from a request. The row records THAT a meeting's attendees were re-resolved and what the parse found — it returns no record to any caller and discloses nothing about the meeting it names",
	// The same shape again, for the pass that closes meetings the calendar had
	// already called off when they were captured. Its marker records a completed
	// JUDGEMENT rather than a completed parse, which is why it is a table of its
	// own rather than a column on the repair above: the two ask different
	// questions about the same row, and one marker could not say which had run.
	"activity_meeting_rsvp_backfill.activity_id":    "job bookkeeping: written by the system-principal rsvp backfill sweeping every captured meeting in the workspace, never from a request. The row records THAT a meeting's stored original was re-read for its RSVP and what that said — it returns no record to any caller and discloses nothing about the meeting it names",
	"activity_own_sent_mail_repair.activity_id":     "job bookkeeping: written by the system-principal own-sent-mail repair sweeping every captured received email in the workspace, never from a request. The row records THAT an email's stored original was re-read and what that said, returns no record to any caller and discloses nothing about the email it names",
	"activity_calendar_method_backfill.activity_id": "job bookkeeping: written by the system-principal calendar-method backfill sweeping legacy mail in the workspace, never from a request. The row records THAT a message's stored original was re-read for its calendar method — it returns no record to any caller and discloses nothing about the message it names",
	// The LinkedIn ghost's match arms (CG-DDL-2). A ghost is not a record and
	// carries no client-supplied reference: the matcher resolves both ids from
	// its own row-scoped lookups, and a human confirming a suggestion
	// addresses the ghost row rather than naming a contact.
	"linkedin_connection.matched_contact_id": "server-derived: resolved by the ghost matcher's own row-scoped lookup, never from a request body",
	"linkedin_connection.matched_company_id": "server-derived: resolved by the ghost matcher's own row-scoped lookup, never from a request body",
	// Cursor state, not a reference a reader follows: the account a producer
	// pass resolved for a conversation, compared for equality to decide whether
	// that conversation is owed a fresh reading. Resolved by the producer's own
	// three-arm walk inside a workspace transaction, never from a request body.
	"signal_thread_scan.resolved_company_id": "server-derived: the account the signal producer's own account walk resolved, never from a request body",
	// The finance mirror (FIN-DDL-2..4). Exactly ONE of these three is
	// client-supplied: the customer LINK is a human's mapping decision, so the
	// company it names is gated by auth.EnsureLinkTarget at the write, exactly
	// like an activity link. The invoice and payment rows never carry a
	// client-named company — the connector writes them, and it resolves the
	// company by reading the link that human already made, so a mirrored
	// row can only land on a company somebody deliberately mapped.
	// The transcript a reading was made of. Client-supplied — it is the routed
	// id of the activity the rep pressed "read for next steps" on — and gated
	// on the way in: StartTranscriptReadQueued resolves it through the module's
	// own readActivity, which composes auth.ActivityContentClause, so a
	// transcript the caller cannot see answers ErrNotFound before any row is
	// written. Every later read of the run record (GetTranscriptRead,
	// LatestTranscriptRead, ReadTranscript) re-probes the same way rather than
	// trusting the stored pointer.
	"meeting_invitation.activity_id": "server-derived: insertInvitation uses the activity just created by LogActivityTx in the same transaction; host reads and changes pass readActivity, while public readers require the hashed guest capability",
	"meeting_proposal.activity_id":   "server-derived: CreateProposal uses its newly created note in the same transaction; host replay reads pass readActivity and anonymous reads require the expiring recipient capability",
	"transcript_read.activity_id":    "client-supplied and gated: every path resolves the activity through readActivity's ActivityContentClause walk, so an unseeable transcript is ErrNotFound rather than a readable run record",
	// The technical lookup's per-lane ledger. The company is client-supplied —
	// it is the record the reader pressed "Nachschauen" on — and every entry
	// point puts it through the gate first: RecordTechnicalLane calls
	// auth.EnsureWritableLive before it writes a lane row, and both readers
	// (TechnicalDomain, TechnicalLaneState) call auth.EnsureVisible before they
	// return one. A company the caller cannot see answers ErrNotFound rather
	// than disclosing that a lookup ever ran on it.
	// A company's VAT standing. Client-supplied — it is the company the
	// reader pressed "check" on — and gated on both sides: RecordVatCheck
	// puts it through ensureCompanyWritable (auth.EnsureWritableLive) before it
	// writes, and VatCheckFor through auth.EnsureVisible before it returns one.
	// A company the caller cannot see answers ErrNotFound rather than
	// disclosing that its number was ever checked, or whose it is.
	"company_vat_check.company_id":       "client-supplied and gated: the write goes through auth.EnsureWritableLive and the read through auth.EnsureVisible, so a company the caller cannot see is ErrNotFound rather than a readable VAT receipt",
	"company_technical_state.company_id": "client-supplied and gated: the write goes through auth.EnsureWritableLive and both reads through auth.EnsureVisible, so a company the caller cannot see is ErrNotFound rather than a readable lane ledger",
	// The retention floor's evidence (A165). Both columns are
	// SERVER-DERIVED and neither has a writer yet — the table shipped ahead of
	// the pass that fills it (#1557). activity_id is the record being held, and
	// the row exists only because that record qualified; deal_id is the
	// transaction that qualified it, resolved from the deal the activity is
	// already linked to rather than from anything a caller sends. When the
	// writer lands it must derive both from rows the actor could already see —
	// this entry is the obligation, not a record of one already met.
	"activity_retention_evidence.activity_id": "server-derived: every writer names the activity it is already writing — the deal stamp sweeps the activities linked to the concluding deal, the project stamp takes the one whose link it just wrote, and the erasure's legacy arm takes the rows it already selected. None of the three reads an activity id off a request body",
	"activity_retention_evidence.deal_id":     "server-derived: the qualifying deal is the one whose own conclusion triggered the stamp, never supplied. ON DELETE SET NULL beside a frozen deal_name, so the evidence still answers after the deal is gone",
	"activity_retention_evidence.project_id":  "server-derived: the qualifying project is the one whose link the same transaction just wrote, and that link's target went through auth.EnsureLinkTarget before it landed — so the reference is a read the writer already gated. ON DELETE SET NULL beside a frozen project_name, on the same terms as the deal pair beside it",
	"finance_customer_link.company_id":        "client-supplied and gated: LinkCustomer puts the named company through auth.EnsureWritableLive in the transaction that writes the link, so a company the caller may not write is refused before any money can land on it. The company merge (sweepreach.Relink) is the one other writer: it moves the link from the retired company to the survivor the merge already admitted, with its invoices and payments in the same transaction",
	"finance_invoice.company_id":              "server-derived: the sync pass copies the company from the customer link it read in the same transaction, never from a request or the provider, and finance_invoice_customer_link_fk refuses a row whose company is not its link's",
	"finance_payment.company_id":              "server-derived: the sync pass copies the company from the customer link it read in the same transaction, never from a request or the provider, and finance_payment_customer_link_fk refuses a row whose company is not its link's",
	// One reader's account scan. The company is client-supplied — it is the
	// record the reader opened — and the row is keyed to the reader's own user
	// id, so a scan can never answer anybody but the contact who asked for it.
	"company_scan.company_id": "client-supplied and gated: every entry point takes auth.RequireHuman and then reaches the company through Service.load, which runs auth.EnsureVisible inside the same transaction as the read of the scan row, so a company the caller cannot open is ErrNotFound rather than a readable scan. Ensure additionally assembles the account first — the composite read refuses before any row is consulted — and the worker re-assembles under the viewer's own principal (WorkerContext), never the job runner's",
	// One closing's review. The note IS the review, and the frozen row points
	// at it — so the two columns are decided on different grounds and are
	// classified separately here.
	"activity_review_response.activity_id":                   "server-derived: the review's note is minted by this very transaction. WriteOutcomeReviewTx calls LogActivityTx first and then names the id it just got back, so there is no activity id on this path for a caller to supply or to point elsewhere. UNIQUE and ON DELETE CASCADE, because the note is what the review is rather than something it refers to: erasing the note takes the frozen answers with it",
	"activity_review_response.deal_id":                       "caller-supplied — the deal whose page the review was filed from — and probed by the auth.EnsureLinkTarget that insertActivityLinks takes on the note's own deal link, written by the LogActivityTx call above this INSERT and so inside the same transaction. What that probe is worth here is its EXISTENCE and LIVENESS halves: deal is an identity table (auth.tableclass), so ScopeClauseFor renders no owner predicate for it and the probe cannot refuse on row scope — every seat that may read deals may reach every one, which is the product decision that stops two teams working one account. A deal that does not exist, or one already archived, answers apperrors.ErrNotFound and the review never commits, and the FOR SHARE holds it so an archive cannot commit between the probe and this row. AUTHORITY over the act is activity.create, taken twice: ensureReviewAuthority before anything is read and LogActivityTx again on the note, which is the right question because a review IS a note somebody wrote. TestReadingADealIsNotAuthorityToReviewIt (compose/integration) holds that a seat which may read every deal and write no note is refused. The composite FK beside it (deal_id, closing_occurrence_id) then refuses a closing belonging to a different deal",
	"activity_reader_state.activity_id":                      "gated: every disposition write goes through Store.judgeMessage, which puts the id through auth.EnsureActivityContentVisibleLive — the row-scoped CONTENT read, inside the same transaction as the write — before the reader-state row lands. A message the caller cannot read answers apperrors.ErrNotFound, the same as one that does not exist, so a rep cannot set aside — and thereby learn about — correspondence they may not read",
	"meeting_readiness.activity_id":                          "gated: both readiness writes go through Store.changeReadiness, which probes the caller-supplied id with auth.EnsureActivityContentVisibleLive in the write's transaction. The probe runs before the meeting is locked or the row lands. A meeting the caller cannot read answers apperrors.ErrNotFound, like one that does not exist. The read side, MeetingPreparations, reads through auth.ActivityContentClause and binds to the caller's own attendee id. ON DELETE CASCADE takes the row with the meeting",
	"relationship_nudge_dismissal.contact_id":                "gated: both writes put the contact through auth.EnsureVisible inside the same transaction, then take the contact lock, before the dismissal row lands. A contact the caller cannot open answers apperrors.ErrNotFound like one that does not exist, so a rep cannot set aside — and thereby learn about — somebody they may not read. The read side is bound to the caller's own reader_id, so a row cannot disclose a contact to anybody but the contact who wrote it",
	"intro_request.contact_id":                               "gated: Store.Create puts the contact through auth.EnsureVisibleLive before the insert, so an ask cannot name a contact its requester could not open",
	"intro_request.through_contact_id":                       "gated: the intermediary is caller-supplied like the contact, and Store.Create puts it through the same auth.EnsureVisibleLive — without it a rep could learn a contact exists by routing an ask through them and reading which error came back",
	"sdr_handoff.lead_id":                                    "gated: caller-supplied, and Store.SubmitHandoff puts it through auth.EnsureLinkTarget before the insert. auth.Require answers whether the role may hand prospects on at all, which is a different question from whether this seat may hand on THIS one — without the probe a seat could name a lead outside its scope and learn from the outcome that the id exists",
	"sdr_handoff.contact_id":                                 "gated: the other half of the one-subject constraint, caller-supplied and probed on the same terms as lead_id in the same transaction",
	"sdr_handoff.company_id":                                 "gated: the company the handoff is filed under, caller-supplied and probed beside the subject — a handoff filed against an account its own author cannot open would name one in every later read of that company",
	"sdr_handoff.deal_id":                                    "gated: what an acceptance links, caller-supplied on the decision and put through auth.EnsureLinkTarget in Store.DecideHandoff before the UPDATE. It is the anchor the held-meeting conversion reads, so an ungated one would let that conversion read a deal through a link its author had no scope for",
	"data_subject_request.contact_id":                        "server-derived: openRightsCaseTx is reachable only from inside SubmitConfirmation, after spendConfirmTokenTx consumed the link, and it names the contact that link ALREADY resolved to — subjectOfConfirmTokenTx read it from the token row, never from the request body. The caller is the anonymous public confirm edge running as system:public_confirm, which holds no contact grant and must not: a bearer token proving a mailbox is the authority to say what you are asking for, and nothing more. There is no caller scope for a target probe to test, and a probe would refuse every legitimate submission. ON DELETE SET NULL, so an erasure leaves the case standing as evidence the erasure was performed",
	"withdrawal_credential.contact_id":                       "server-derived on the door that mints one per send, and gated on the door that lets a caller name one. ensureWithdrawalCredentialForSendTx takes auth.Require(contact, read) then auth.EnsureVisibleLive — VISIBLE, matching the sibling mint PreferenceTokenForEmail on the same path, because the send names no id at all: WithdrawalTokenForEmail resolves the subject from the ADDRESS the message is going to through bindWithdrawalSubject, and leaves the credential unbound when two live records hold that address rather than picking one. Requiring write authority there refused the mint while the message went out regardless, stripping the opt-out instead of protecting anybody. EnsureWithdrawalCredentialTx, the door a CALLER reaches with an id in hand, keeps auth.Require(contact, update) and auth.EnsureWritableLive: contact is shareable, and a read share is not authority to mint somebody else's opt-out. Both then take auth.LockSubjectLive before the insert, which is the load-bearing half — it refuses an anonymized tombstone, the row an erasure race leaves behind. ON DELETE SET NULL, so erasing the contact leaves the link dead rather than dangling",
	"withdrawal_credential.lead_id":                          "server-derived only. No caller names a lead here: the sole writer of this column is bindWithdrawalSubject, which resolves it from the address the send is addressed to, and only after the contact lookup found nobody. An ambiguous address binds neither, so a lead id lands on a credential only when exactly one live lead holds that address. ON DELETE SET NULL, matching contact_id beside it",
	"privacy_notice_case.contact_id":                         "server-derived: the case is opened by the contact.created consumer, in the transaction that created the acquisition it is owed for, and the contact is the one the EVENT names — never an id off a request body. The acquisitions the duty is computed from are read from that same contact's own rows, so there is nothing here a caller could point elsewhere",
	"assurance_task_item.task_activity_id":                   "server-derived: the nightly pass mints the task through the ordinary activity door and then names the one it just created — the module owns no activity and reaches for none, which is why BundleInput carries the id rather than resolving one. No production caller yet; when the pass lands it must keep minting rather than accepting an id, and this entry is that obligation",
	"assurance_exception.task_activity_id":                   "server-derived: LinkEpisodeTask stores the task the review delivery just minted or adopted through the activities door, under the system principal; no request carries it. ON DELETE SET NULL, so an erased task unlinks and the next pass delivers again",
	"assurance_task_item.subject_deal_id":                    "server-derived: BundleExceptionTx copies the subject off the assurance_exception row it bundles, in the same INSERT ... SELECT, and BundleInput carries no subject for a caller to name. A trigger fills this key from that pair. ON DELETE CASCADE, so a deal that goes takes its task items with it",
	"attachment.owner_contact_id":                            "gated on the pair this trigger copies: attachment upload locks and checks the readable, writable owner; capture derives the activity from the row it just wrote. ON DELETE CASCADE",
	"attachment.owner_company_id":                            "gated on the pair this trigger copies: attachment upload locks and checks the readable, writable owner; capture derives the activity from the row it just wrote. ON DELETE CASCADE",
	"attachment.owner_deal_id":                               "gated on the pair this trigger copies: attachment upload locks and checks the readable, writable owner; capture derives the activity from the row it just wrote. ON DELETE CASCADE",
	"attachment.owner_lead_id":                               "gated on the pair this trigger copies: attachment upload locks and checks the readable, writable owner; capture derives the activity from the row it just wrote. ON DELETE CASCADE",
	"attachment.owner_project_id":                            "gated on the pair this trigger copies: attachment upload locks and checks the readable, writable owner; capture derives the activity from the row it just wrote. ON DELETE CASCADE",
	"attachment.owner_activity_id":                           "gated on the pair this trigger copies: attachment upload locks and checks the readable, writable owner; capture derives the activity from the row it just wrote. ON DELETE CASCADE",
	"signal.entity_deal_id":                                  "gated on the pair this key is filled from: a trigger copies it off entity_type and entity_id, which CreateSignal checks with auth.EnsureReferenceTarget and the derived and resolver writers set from a record they already read. ON DELETE CASCADE, so a record that goes takes its signals with it",
	"signal.entity_company_id":                               "gated on the pair this key is filled from: a trigger copies it off entity_type and entity_id, which CreateSignal checks with auth.EnsureReferenceTarget and the derived and resolver writers set from a record they already read. ON DELETE CASCADE, so a record that goes takes its signals with it",
	"signal.entity_contact_id":                               "gated on the pair this key is filled from: a trigger copies it off entity_type and entity_id, which CreateSignal checks with auth.EnsureReferenceTarget and the derived and resolver writers set from a record they already read. ON DELETE CASCADE, so a record that goes takes its signals with it",
	"signal.entity_project_id":                               "gated on the pair this key is filled from: a trigger copies it off entity_type and entity_id, which CreateSignal checks with auth.EnsureReferenceTarget and the derived and resolver writers set from a record they already read. ON DELETE CASCADE, so a record that goes takes its signals with it",
	"weekly_plan_commitment.linked_deal_id":                  "gated on the pair this key is filled from: a trigger copies it off linked_record_type and linked_record_id, which weeklyplan.ensureLinkVisible checks with auth.EnsureVisibleLive. ON DELETE SET NULL, and the trigger then clears the link while the commitment stays",
	"weekly_plan_commitment.linked_lead_id":                  "gated on the pair this key is filled from: a trigger copies it off linked_record_type and linked_record_id, which weeklyplan.ensureLinkVisible checks with auth.EnsureVisibleLive. ON DELETE SET NULL, and the trigger then clears the link while the commitment stays",
	"weekly_plan_commitment.linked_contact_id":               "gated on the pair this key is filled from: a trigger copies it off linked_record_type and linked_record_id, which weeklyplan.ensureLinkVisible checks with auth.EnsureVisibleLive. ON DELETE SET NULL, and the trigger then clears the link while the commitment stays",
	"weekly_plan_commitment.linked_company_id":               "gated on the pair this key is filled from: a trigger copies it off linked_record_type and linked_record_id, which weeklyplan.ensureLinkVisible checks with auth.EnsureVisibleLive. ON DELETE SET NULL, and the trigger then clears the link while the commitment stays",
	"weekly_plan_commitment.linked_project_id":               "gated on the pair this key is filled from: a trigger copies it off linked_record_type and linked_record_id, which weeklyplan.ensureLinkVisible checks with auth.EnsureVisibleLive. ON DELETE SET NULL, and the trigger then clears the link while the commitment stays",
	"user_record_view.entity_company_id":                     "gated on the pair this key is filled from: a trigger copies it off the pair company360.RecordVisit writes, and every caller of RecordVisit asks auth.EnsureVisible or EnsureVisibleLive first. ON DELETE CASCADE, so a record that goes takes its last-seen marks with it",
	"user_record_view.entity_contact_id":                     "gated on the pair this key is filled from: a trigger copies it off the pair company360.RecordVisit writes, and every caller of RecordVisit asks auth.EnsureVisible or EnsureVisibleLive first. ON DELETE CASCADE, so a record that goes takes its last-seen marks with it",
	"capture_party_source.activity_id":                       "server-derived child: capture records the activity its sink just wrote or resolved; historical restoration requires the system principal and checks that activity's connector provider and owner stamp. Readers use the source only with that same activity's availability and live owner authority; subject exports require activity visibility. ON DELETE CASCADE",
	"capture_party_source_replay.activity_id":                "server-derived maintenance ledger: the sink marks the activity it just processed, or the system-only historical repair marks an activity selected from stored originals. No client supplies this reference and no reader serves ledger rows; ON DELETE CASCADE",
	"activity.source_activity_id":                            "server-derived: the transcript accept path names the meeting whose reading produced the proposal, off the staged payload's own ActivityID rather than off a request body — the rep decides an approval, they do not supply an id. Reading it is a separate act under the caller's own scope: the task carries the reference, and opening the meeting goes through the ordinary activity read, which answers 404 to a reader who may not see it. ON DELETE SET NULL, so erasing the meeting leaves the work standing",
	"company_profile_field_legacy.source_activity_id":        "server-derived: the transcript reading names the transcript it is already reading, never a request body. The read returns the id only to a reader who passes auth.ActivityContentClause on that transcript, and ON DELETE CASCADE takes the field with its transcript",
	"field_provenance.source_activity_id":                    "server-derived: the transcript reading names the transcript it is already reading, never a request body. The read returns the id only to a reader who passes auth.ActivityContentClause on that transcript, and ON DELETE CASCADE takes the field with its transcript",
	"intro_request.source_activity_id":                       "server-derived: the reply consumer names the activity it is already processing, and a human marking the handshake names one from the timeline they are already reading. ON DELETE SET NULL, so the ask still answers after the message is gone",
	"deal_correction.deal_id":                                "server-derived: the row names the deal the sweep is correcting inside that correction's own transaction, off the candidate it is already holding — no id reaches it from a request body, and the nightly pass runs under the workspace's system principal with no caller scope for a target probe to test. The one path where a HUMAN names one is the Undo, and it does not name a deal at all: RevertCorrection takes a correction id, reads the deal out of that row, and then takes auth.EnsureWritable on it before touching anything — a stronger question than visibility, because taking a machine's change back is changing the record. ON DELETE CASCADE, so erasing a deal takes its correction history with it",
	"deal_correction.note_activity_id":                       "server-derived: deals.linkCorrectionNote stamps the History note that reports a Margince change, in the transaction that wrote both, so no id reaches it from a request body. The one reader that takes a note id is DealChanges, which asks deal read and auth.EnsureVisible on the deal before it narrows that deal's own corrections by the id. ON DELETE SET NULL, so an erased note leaves the change and its header Undo standing",
	"activity_reminder_delivery.activity_id":                 "caller-supplied in the path, but a claim is written only for a row the caller's own reminder_due list returns: ClaimReminderDelivery reads the row through ListActivities, narrowed to that id, so every gate the list applies (row scope, content, the Worklist's queue and window) applies to the claim. Any other id writes nothing and answers claimed=false, the same answer a claimed reminder gets, so the response tells a probe nothing about a row it cannot see. ON DELETE CASCADE, so the claim leaves with its task",
	"activity_request_settlement.request_activity_id":        "server-derived, and an OWNED CHILD of the row it names. The settlement pass writes it over a request the pass itself selected — RepliedRequests reads the waiting queue's own predicates under the workspace's system principal — so no id reaches this column from a request body and there is no caller scope for a target probe to test. One row per request, keyed on it, meaningless without it. Authority is taken over the ACT instead: auth.Require(activity, update) on SettleRequest, plus a re-test inside the write transaction that the request is still live, unrestricted and workspace-audience, because the model call happens between the read and the write and a narrowing can land in that gap. ON DELETE CASCADE, so erasing the message takes the judgement about it with it",
	"activity_request_settlement.judged_through_activity_id": "server-derived, from the same read that produced the row: the pass selects the newest outbound message on the request's own thread and records which reply it judged through, so a later one can re-arm the question. No id reaches it from a caller, and it names a message this workspace SENT. ON DELETE CASCADE, matching the request column beside it",
	"close_date_run_member.deal_id":                          "server-derived, and the same shape as the ledger above: the row is written by startRun's INSERT ... SELECT over the deals the pass itself just selected, in that pass's own transaction. No id reaches it from a request body — there is no request, the nightly sweep runs under the workspace's system principal, so there is no caller scope for a target probe to test. The membership exists to record WHICH deals a pass was going to check, which is the fact that made the old sweep's silent under-coverage invisible; narrowing it to one seat's rows would leave every other rep unassessed while the run reported it had covered its set. Authority is taken over the act instead: auth.Require(deal, update) on the freeze and on every settle, because deciding to correct a deal is a write about that deal. ON DELETE CASCADE, so erasing a deal takes its ledger rows with it",
	"deal_risk_verdict.deal_id":                              "server-derived: deals.RecordRiskDay writes the ids attention.Service.MaterialAtRisk just judged, in the day's first pass's own transaction, and refuses every principal but the system (auth.RequireSystem) — so no id reaches it from a request body and there is no caller scope for a target probe to test. The pass reads the whole at-risk pipeline on purpose: the material bar is that pipeline's median, and every human seat reads every deal. The only reader, deals.SameDayNextSteps, joins back to the deal under auth.Require(deal, read) and the deal scope clause. ON DELETE CASCADE, so a deal that goes takes its verdicts with it",
	"deal_suggestion.company_id":                             "server-derived: deals.RecordSuggestionTx writes the company the deal_scout pass selected, and refuses every principal but the system (auth.RequireSystem), so no id reaches it from a request body and there is no caller scope for a target probe to test. Every reader composes deals' suggestion visibility clause, which admits a row only to a reader who may see the company AND every piece of its evidence. ON DELETE CASCADE, so a company that goes takes its suggestions with it",
	"legal_review.deal_id":                                   "caller-supplied — the deal in the request path — and gated: RequestLegalReview takes auth.Require(deal, update) and puts the deal through auth.EnsureWritableLive inside the transaction that writes the row, so a deal the caller may not change is refused before the review exists. ON DELETE CASCADE, so a deal that goes takes its reviews with it",
	"deal_suggestion.accepted_deal_id":                       "server-derived: AcceptSuggestion sets it to the deal the same transaction just opened through CreateDealTx, the gated create path; no caller names it. ON DELETE SET NULL, so erasing the deal leaves the decision on record",
	"tag_suggestion.contact_id":                              "server-derived: collections.RecordTagSuggestionTx writes the contact the tag_scout pass selected and refuses every principal but the system (auth.RequireSystem), so no id reaches it from a request body. Every reader starts from collections' visible-suggestions read, which joins the contact under the reader's row scope and object grant and admits the suggestion only when every cited activity passes the content gate. ON DELETE CASCADE, so an erased contact takes its suggestions with it",
	"tag_suggestion.company_id":                              "server-derived, on the terms tag_suggestion.contact_id states: written by the system-only scout writer and served only through the company's row scope and every cited activity's content gate. ON DELETE CASCADE",
	"tag_suggestion_evidence.activity_id":                    "child row: the evidence of a tag suggestion, written with it by collections.RecordTagSuggestionTx under the system principal over an activity the scout read, never from a request body. Readers reach it only through a suggestion that passed auth.ActivityContentClause on this very activity. ON DELETE CASCADE, and the suggestion's evidence_count then hides the suggestion",
	"tag_interest_read.activity_id":                          "server-derived ledger: collections.RecordTagInterestAnswersTx writes the tag suggestion pass's answer for an activity it selected, under the system principal (auth.RequireSystem), never from a request body, and only while the activity is live and its text still matches the digest read. No reader serves it to a caller; the pass reads it to skip items already read and to replay the stored answers into suggestions, which collections shows only to a reader of every cited activity. Erasure empties the activity in place, so privacy deletes the row by statement; ON DELETE CASCADE covers a hard delete",
	"deal_suggestion_evidence.activity_id":                   "child row: the evidence of a suggestion, written with it by deals.RecordSuggestionTx under the system principal over an activity the scout read, never from a request body. Readers reach it only through a suggestion that passed the visibility clause, which applies auth.ActivityContentClause to this very activity. ON DELETE SET NULL, and an evidence row that names no activity then hides the suggestion rather than showing it more widely, because the visibility clause needs every cited record to resolve",
})

// TestFK_rowScopedTargetsHaveVisibilityDecision derives the H1 obligation
// from the schema: an FK argument that names a row-scoped business record
// (contact/company/deal/lead/activity) is a READ of that record, so
// every such column must carry an explicit decision — client-supplied
// references are gated by a target-visibility probe (auth.EnsureLinkTarget
// or the activity link walk), server-derived pointers and owned child rows
// are named as such (in rowScopedFKDecisions). A new FK to a row-scoped
// table that nobody classified fails here, so the decision cannot be
// skipped silently.
func TestFK_rowScopedTargetsHaveVisibilityDecision(t *testing.T) {
	t.Parallel()
	defer rowScopedFKDecisions.AssertAllMatched(t)

	ownerDSN, _ := dsns(t)
	owner := connect(t, ownerDSN)
	headSchema(t, owner)
	ctx := context.Background()

	rows, err := owner.Query(ctx, `
		SELECT c.conrelid::regclass::text AS src_table, a.attname AS src_col,
		       c.confrelid::regclass::text AS target_table
		FROM pg_constraint c
		JOIN unnest(c.conkey) WITH ORDINALITY AS k(attnum, ord) ON true
		JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum
		WHERE c.contype = 'f'
		  AND c.confrelid::regclass::text IN ('contact','company','deal','lead','activity','project')
		  AND a.attname <> 'workspace_id'
		ORDER BY 1, 2`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	for rows.Next() {
		var srcTable, srcCol, target string
		if err := rows.Scan(&srcTable, &srcCol, &target); err != nil {
			t.Fatal(err)
		}
		key := srcTable + "." + srcCol
		if !rowScopedFKDecisions.Waived(t, key) {
			t.Errorf("FK %s -> %s has no visibility decision: a reference to a row-scoped record is a read of it — gate it (auth.EnsureLinkTarget) or classify it here", key, target)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

// Every shipped language is a row of the language table, so a captured message
// may record it. A fourth language added to textlang.Shipped fails here until the
// table is seeded with it.
func TestSchema_theLanguageTableHoldsEveryShippedLanguage(t *testing.T) {
	t.Parallel()
	owner, _ := dsns(t)
	conn := connect(t, owner)
	resetSchema(t, conn)
	migrateAll(t, conn)

	for _, lang := range textlang.Shipped {
		var source string
		if err := conn.QueryRow(context.Background(),
			`SELECT source FROM language WHERE code = $1`, string(lang)).Scan(&source); err != nil || source != "core" {
			t.Errorf("the product ships %q and the language table holds it as %q (%v): a message in that "+
				"language cannot record what it is written in", lang, source, err)
		}
	}
}
