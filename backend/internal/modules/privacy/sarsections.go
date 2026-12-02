// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package privacy

// The Art. 15 gather list: WHICH tables hold data about a subject, and the
// query that reads each. Apart from sar.go, which is how the export RUNS —
// the permission gate, the transaction, the row scan. The split is by the
// question each answers, and this half is the compliance-critical one: adding
// or dropping a source here changes what the export owes the data subject.

import (
	"context"
	"strings"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/originalstore"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// sarSections is the Art. 15 gather list: the exact set of tables that hold
// data about the subject, each bound to the package field it populates. The
// query set is compliance-critical — adding or dropping a source changes what
// the export owes the data subject. It is assembled chapter by chapter, and the
// order the chapters concatenate in is the order the export runs them in.
func sarSections(ctx context.Context, pkg *SARPackage, contactID ids.ContactID, emails, ownEmails []string, leads, identities, authored, messages, external []ids.UUID) ([]sarSection, error) {
	sections := sarIdentitySections(pkg)
	retained, err := sarRetainedCopySections(ctx, pkg, identities, emails, leads)
	if err != nil {
		return nil, err
	}
	sections = append(sections, retained...)
	sections = append(sections, sarReportingSections(pkg, contactID, messages), sarQuestionSection(pkg, contactID, emails), sarBindingSection(pkg, contactID, emails))
	sections = append(sections, sarRecordSections(pkg, contactID, leads, messages)...)
	sections = append(sections, sarMessagingSections(pkg, contactID, emails, ownEmails, leads, messages)...)
	sections = append(sections, sarConsentSections(pkg, contactID, emails, leads)...)
	sections = append(sections, sarRequestSections(pkg, contactID)...)
	sections = append(sections, sarConsentLinkSections(pkg)...)
	sections = append(sections, sarCommunicationSections(pkg, emails, leads, identities)...)
	sections = append(append(sections, sarJudgementSections(pkg, contactID, authored)...), sarEvidenceSections(pkg, leads)...)
	return append(sections, sarProvenanceSections(pkg, contactID, external)...), nil
}

// sarIdentitySections gather how the subject is identified and where they are
// named: their own addresses, numbers and channel accounts, the conversations
// they were recorded as a party to, and the imported networks they appear in.
func sarIdentitySections(pkg *SARPackage) []sarSection {
	return []sarSection{
		// The three identifier sections export ARCHIVED rows alongside live
		// ones: Art. 15 owes what is HELD, and a retired address, number or
		// channel binding is still a record of how the subject was reached, and
		// of which account wrote as them. Each therefore carries archived_at.
		// Without it every identifier in the export reads as current, so the
		// subject cannot tell a retirement that happened from one that did not —
		// in the very package they would check it in.
		{&pkg.Emails, `SELECT email, email_type, is_primary, archived_at FROM contact_email WHERE contact_id = $1`, nil},
		// The number this row replaced is exported as the NUMBER, not as the
		// superseded_phone_id the column holds: a bare row id tells the subject
		// nothing, and the point of the export is what is known about them.
		//
		// The join is LEFT because the replaced row is deleted outright by
		// erasure while this one survives archived, and a subject whose old
		// number has already gone should still receive the row that replaced
		// it. A plain JOIN would also drop every number that replaced nothing,
		// which is most of them.
		//
		// prev.contact_id = p.contact_id is the tenant predicate this join cannot
		// do without. A merge re-homes only LIVE phone rows, so the survivor
		// can carry a live row still pointing at the merged-away contact's
		// ARCHIVED one — and without this clause the survivor's export hands
		// out a number belonging to somebody else. The pointer is left
		// unresolved in that case rather than followed.
		{&pkg.Phones, `SELECT p.phone, p.phone_type, p.archived_at, p.observed_at,
		          p.source, p.captured_by,
		          prev.phone AS replaced_phone, prev.observed_at AS replaced_observed_at
		   FROM contact_phone p
		   LEFT JOIN contact_phone prev
		          ON prev.id = p.superseded_phone_id AND prev.contact_id = p.contact_id
		  WHERE p.contact_id = $1`, nil},
		{&pkg.ChannelIdentities, `SELECT provider, channel_user_id, username, blocked_at, source, created_at, archived_at
		   FROM contact_channel_identity WHERE contact_id = $1`, nil},
		// THREE identities, because a participant row holds the subject three
		// ways and Art. 15 owes what is HELD: by contact_id, by the address a
		// message carried, and by the ACCOUNT a chat roster named them with —
		// the third human in a group, who has a provider account and no
		// address anywhere. Two arms where the erasure has three would say the
		// installation holds nothing about a conversation it holds a row about
		// and erases on request.
		//
		// The account is paired with the transport off the activity already
		// joined here, for the reason every other reader of that column pairs
		// it: an account id is only the subject's against the provider that
		// issued it.
		{&pkg.InteractionParticipation, `SELECT ap.activity_id, ap.role, ap.address, ap.channel_user_id,
		       ap.display_name, ap.created_at, a.kind, a.occurred_at, a.direction
		   FROM activity_participant ap
		   JOIN activity a ON a.id = ap.activity_id
		  WHERE ap.contact_id = $1
		     OR (ap.address IS NOT NULL AND ap.address IN (
		         SELECT lower(email) FROM contact_email WHERE contact_id = $1))
		     OR (ap.channel_user_id IS NOT NULL AND (a.channel_provider, ap.channel_user_id) IN (
		         SELECT provider, channel_user_id FROM contact_channel_identity WHERE contact_id = $1))`, nil},
		// The same reach erasure uses: matched, or carrying their address, or
		// bearing their name at an employer they actually work for. Art. 15
		// owes what is HELD, and an unmatched ghost holds their name and
		// employer just as surely as a confirmed one does.
		{&pkg.LinkedInConnections, `SELECT full_name, position, company_name, connected_on,
		       email, profile_url, match_status, source, synced_at
		   FROM linkedin_connection g
		  WHERE g.matched_contact_id = $1
		     -- lower() on BOTH sides. contact_email stores the address folded,
		     -- an imported LinkedIn export does not, and comparing the two raw
		     -- silently drops every connection whose address carries a capital
		     -- — from the one package that is meant to say what is held.
		     OR (g.email IS NOT NULL AND lower(g.email) IN (
		         SELECT lower(email) FROM contact_email WHERE contact_id = $1))
		     -- The profile URL is an identifier the subject is reachable by,
		     -- and it is held about them whether or not the matcher ever
		     -- linked the row. A package that omitted it would answer "what do
		     -- you hold about me" with less than is held.
		     OR (g.profile_url IS NOT NULL AND g.profile_url IN (
		         SELECT handle FROM contact_social
		          WHERE contact_id = $1 AND platform = 'linkedin'))
		     OR (g.normalized_company IS NOT NULL
		         AND g.normalized_name = (SELECT lower(f_unaccent(full_name)) FROM contact WHERE id = $1)
		         AND EXISTS (
		             SELECT 1 FROM relationship r
		              WHERE r.contact_id = $1 AND r.kind = 'employment'
		                AND r.archived_at IS NULL
		                AND r.company_id = g.matched_company_id))`, nil},
	}
}

// sarRecordSections gather the business records the subject appears in: who
// they are connected to, the deals they hold a stake in, the leads they came
// from, and their timeline with the files hanging off it.
//
// The leads are subjectReach's, so the section lists every lead whose history
// the retained copies export.
func sarRecordSections(pkg *SARPackage, contactID ids.ContactID, leads, messages []ids.UUID) []sarSection {
	return []sarSection{
		{&pkg.Relationships, `SELECT kind, company_id, deal_id, role, started_at, ended_at
		   FROM relationship WHERE contact_id = $1 AND archived_at IS NULL`, nil},
		{&pkg.Deals, `SELECT d.id, d.name, d.status, d.amount_minor, d.currency
		   FROM deal d WHERE d.id IN (` + subjectLiveDealIDsSQL + `)`, nil},
		sarLegalReviewSection(pkg),
		{
			&pkg.Leads, `SELECT l.id, l.full_name, l.email, l.title, l.company_name, l.status, l.created_at
		   FROM lead l
		   WHERE l.id = ANY($2::uuid[])
		      OR l.id IN (SELECT converted_from_lead_id FROM contact WHERE id = $1 AND converted_from_lead_id IS NOT NULL)`,
			[]any{contactID.UUID, leads},
		},
		// Art. 15 reaches a record the statutory floor is HOLDING about this
		// subject, and does so deliberately: the restriction bars further
		// PROCESSING of the record, not the subject's own access to what is
		// held about them (A165/ADR-0114 — the subject's Art. 15 access is
		// named among what does not change). Every other reader in this tree
		// excludes `restricted_at IS NOT NULL`; this is the one that must not,
		// and saying so here is what keeps the omission a decision rather than
		// an oversight the next reader "fixes".
		//
		// The AUDIENCE is a different obligation from the statutory hold above,
		// and it goes the other way. A restriction bars processing of a record
		// the workspace holds ABOUT the subject, and Art. 15 pierces it. A
		// limited audience says the message's content belongs to the mailbox
		// that captured it and to the humans on it — the mailbox owner's own
		// correspondence, quoted third parties included. Handing that text to
		// whoever operates the SAR would disclose a colleague's private mail to
		// a contact the message's audience excludes, in a package the subject
		// then holds a copy of. So a limited message is DISCLOSED, with the
		// fields that prove it exists — id, kind, when, where it came from, and
		// which mailboxes hold it — and its subject and body are withheld
		// pending a release by one of those mailbox owners.
		{&pkg.Activities, `SELECT a.id, a.kind, a.occurred_at, a.source_system,
		       ` + sarContentDisclosed + ` AS content_disclosed,
		       CASE WHEN ` + sarContentDisclosed + ` THEN a.subject END AS subject,
		       CASE WHEN ` + sarContentDisclosed + ` THEN a.body END AS body,
		       CASE WHEN ` + sarContentDisclosed + ` THEN a.meeting_notes END AS meeting_notes,
		       CASE WHEN ` + sarContentDisclosed + ` THEN NULL
		            ELSE substring(a.captured_by from '([0-9a-f-]{36})$')
		       END AS withheld_from_mailbox_of
		   FROM activity a WHERE a.id = ANY($1)`, []any{messages}},
		// A filename is content: `Aufhebungsvertrag_Mueller.pdf` states what the
		// message is about. An attachment of a limited message is therefore
		// listed by id and size with its name withheld, under the same rule as
		// the body above. Lead files follow the Leads section's list, which is
		// also the set whose files erasure deletes.
		{&pkg.Attachments, `SELECT at.id, at.entity_type, at.entity_id,
		      at.content_type, at.byte_size, at.created_at,
		      CASE WHEN at.entity_type <> 'activity' THEN at.filename
		           WHEN EXISTS (SELECT 1 FROM activity a
		                         WHERE a.id = at.entity_id AND ` + sarContentDisclosed + `)
		           THEN at.filename
		      END AS filename
		   FROM attachment at
		   WHERE (at.entity_type = 'contact' AND at.entity_id = $1)
		      OR (at.entity_type = 'lead' AND at.entity_id = ANY($3::uuid[]))
		      OR (at.entity_type = 'activity' AND at.entity_id = ANY($2))`, []any{contactID.UUID, messages, leads}},
	}
}

// sarContentDisclosed is the export's one rule for whether an activity's (alias
// `a`) own content travels: only workspace-audience mail.
var sarContentDisclosed = `` + auth.WorkspaceAudienceSQL("a") + ``

// sarRawCaptureLink correlates one raw_capture row to the activities read from
// it. The clause below asks it four times, twice to decide disclosure and twice
// to withhold the payload on the same answer.
//
// Held by: TestTheStoredOriginalIsCorrelatedOnce
// (backend/gates/storedoriginal_test.go).
var sarRawCaptureLink = storekit.StoredOriginalSQL("a", "rc")

// sarConsentSections gather the per-purpose consent state and the proof log
// behind it — what the subject agreed to, and every change of mind on record.
func sarConsentSections(pkg *SARPackage, contactID ids.ContactID, emails []string, leads []ids.UUID) []sarSection {
	return []sarSection{
		{&pkg.Consent, `SELECT cp.key AS purpose, pc.state, pc.lawful_basis, pc.policy_version, pc.captured_at
		   FROM contact_consent pc JOIN consent_purpose cp ON cp.id = pc.purpose_id
		   WHERE pc.contact_id = $1`, nil},
		// The proof row in full, not a summary of it.
		//
		// Four of these columns ARE the Art. 7(1) demonstrability: the exact
		// wording the subject was shown and its version, when the double
		// opt-in round trip completed, and what made the grant confirmable
		// without one. Exporting the state and the date while withholding them
		// answers "what did you decide" and not "what did I agree to", which is
		// the question a subject access request is actually asking.
		//
		// captured_by names who recorded it — a contact, an agent, or the
		// system. confirm_ip and confirm_user_agent are deliberately absent:
		// they are the subject's own network fingerprint, held to defend the
		// grant, and handing them back in an export widens where they exist
		// without telling the subject anything they do not know.
		{&pkg.ConsentEvents, `SELECT cp.key AS purpose, ce.new_state, ce.source, ce.captured_at,
		          ce.lawful_basis, ce.policy_text, ce.policy_version,
		          ce.double_opt_in_confirmed_at, ce.issuance_trigger, ce.captured_by
		   FROM consent_event ce JOIN consent_purpose cp ON cp.id = ce.purpose_id
		   WHERE ce.contact_id = $1`, nil},
		// What made business correspondence lawful: the inbound message, the
		// inquiry, the open deal or the exchange somebody recorded by hand.
		// Absent from the export until now, which meant a subject could be told
		// their consent state and not the basis a message to them actually
		// stood on.
		// source_entity_id is withheld deliberately: those ids point at activity
		// and deal rows whose own audience gating lives in the record sections
		// above, and handing over a bare id would route around it. The TYPE
		// still answers what kind of thing the basis was.
		//
		// `note` is withheld for a different reason, and it is a judgement
		// rather than a rule. It is free text a rep types to describe an
		// in-person exchange, and nothing tells them it will be shown to the
		// contact it is about — so it can name a third party or repeat what
		// somebody said. The kind and the date answer "an in-person exchange on
		// this date was the basis", which is what Art. 15 asks. Export the note
		// only alongside telling reps, at the surface where they type it, that
		// the subject can read it.
		// created_at AS captured_at: the table records when the row was written
		// as created_at and carries no captured_at, so the unaliased name was a
		// 42703 that took the WHOLE export down — every section assembles in one
		// pass, so one bad column means the subject gets nothing rather than a
		// short answer. Aliased rather than renamed in the output because every
		// other section here reports "when we wrote it down" as captured_at, and
		// the export is read by the subject, not by us.
		sarQualifyingEventSection(pkg, contactID, emails, leads),
		{&pkg.ConfirmSubmissions, `SELECT kind, field, proposed_value, submitted_at, resolution, resolved_at
		   FROM contact_confirm_submission
		   WHERE contact_id = $1`, nil},
		// THE SUBJECT'S OWN REQUESTS, and what became of them.
		//
		// A controller holding the record of somebody's erasure request holds
		// something about them, so Art. 15 reaches it. Withholding it meant a
		// subject who asked to be erased and was refused could not see that the
		// refusal existed, which is the one thing they need to appeal it.
		//
		// assignee_id is withheld: which colleague was given the work is a fact
		// about the workspace, not about the subject, and a bare id would name
		// a seat the subject has no way to resolve and no business resolving.
		// THE LINKS THAT CAN STOP OUR MAIL, minted for this subject.
		//
		// token_hash is withheld and that is not a judgement call: the row holds
		// a hash precisely so the plaintext exists only in the mail that carried
		// it, and exporting the hash would hand back a value that proves
		// nothing to the subject and narrows the search for anybody else.
		//
		// What the export answers is the question somebody actually asks after
		// finding an old message: does the link in it still work, what would it
		// stop, and has anybody used it.
		{&pkg.WithdrawalCredentials, `SELECT address, scope, issued_at, expires_at,
		          last_used_at, revoked_at, revoked_reason
		   FROM withdrawal_credential
		   WHERE contact_id = $1`, nil},
	}
}

// sarProvenanceSections gather where the held data CAME FROM: the raw provider
// payloads the subject was captured out of, and the per-field record of who
// captured what from where.
func sarProvenanceSections(pkg *SARPackage, contactID ids.ContactID, external []ids.UUID) []sarSection {
	rawArgs, externalIDs := sarOriginalArgs(contactID, external)
	return []sarSection{
		// Why the installation holds this contact at all: what they did, or
		// what was done to obtain them. Art. 15(1)(g) asks for the source of
		// the data, and this is the record that answers it in the subject's
		// own terms rather than as an internal surface name.
		//
		// source_entity_id is withheld for the reason the qualifying events
		// withhold theirs: it points at rows whose own audience gating lives
		// in the record sections, and a bare id would route around it.
		{&pkg.AcquisitionEvidence, `SELECT kind, source_entity_type,
		          occurred_at, captured_at
		   FROM contact_acquisition_evidence
		   WHERE contact_id = $1`, nil},
		// What the installation owed this contact for that acquisition, and
		// whether it discharged it. Art. 15 asks what we hold about them; a
		// record saying we were obliged to write to them and did not is
		// squarely that.
		//
		// acquisition_id is withheld for the reason source_entity_id above is:
		// it points at a row exported in its own section, and a bare id would
		// invite a reader to join across sections rather than read either.
		{&pkg.NoticeCases, `SELECT rule, state, due_at, allowed_routes, source_kind,
		          attempts, completed_at, blocked_reason, created_at, source_obtained_at, source_review_note
		   FROM privacy_notice_case
		   WHERE contact_id = $1`, nil},
		// Reached two ways, like the erasure purge this mirrors (erasure.go's
		// purgeDerivedTraces): by email, ILIKE against the stored address, and
		// by channel identity, a typed JSONB path equality rather than a
		// substring match — a Telegram-only subject carries no email at all,
		// so the email arm alone would silently omit their entire channel
		// history from the export, and their sender id is a bare digit run
		// that a substring match would also match against other rows' message
		// ids, timestamps and other contacts's ids. The two payload shapes
		// matched (message.from.id, my_chat_member.chat.id) are the same two
		// capture/telegram's Normalize and ParseMembership read the customer's
		// id from — both update kinds land in raw_capture. The membership arm
		// reads the chat and not new_chat_member.user, which is the BOT
		// (capture/telegram/membership.go): keyed on that, a subject who only
		// ever blocked the bot would be handed an export missing the one
		// record the installation holds about them.
		//
		// The payload of a LIMITED message is withheld, and this is where the
		// withholding has to bite hardest: it is the provider original, so it
		// carries the message's full text and every header regardless of what
		// the activity row above discloses. Matching is by substring anywhere in
		// the payload, so a subject merely quoted in a colleague's held thread
		// matches it — and the export would then hand over that whole thread.
		// The row is still LISTED, because Art. 15 owes the fact that a raw
		// original is held, and its content waits for a release.
		//
		// The test is a POSITIVE match on an open activity, never the absence of
		// a limited one. A raw_capture row can outlive its activity — the sink
		// stores the original before the activity exists, an erasure can destroy
		// the activity and leave the original for its own retention rule, and a
		// (source_system, source_id) pair need not join at all. Under a
		// `NOT EXISTS (… audience <> 'workspace')` test every one of those cases
		// reads exactly like permission, so the payload of a message with no
		// surviving row to speak for it would be disclosed in full. Absence is
		// not consent: an original nothing vouches for stays withheld.
		//
		// The correlation is activity.raw_capture_id, the column the activity
		// writer stamps with the original it was read from.
		//
		// It replaces a (source_system, source_id) join that was exact for MAIL
		// and only for mail. capture/sinkraw.go stores an email's original
		// under rec.NaturalKey.SourceID — the same key the activity carries —
		// so the two always correlated. Telegram never did:
		// capture.InsertRawCaptureTx stores `bot:update_id`, the provider's
		// REDELIVERY key, while the activity's natural key is
		// `bot:chat_id:message_id`. Two different things, documented as two
		// different things, and so a Telegram original was withheld here
		// whatever its activity said — every open chat in the workspace,
		// falsely, on a surface whose whole job is to hand the subject what is
		// held about them.
		//
		// The key arm stays for rows written before the column existed, where
		// it is still the only answer available and still exact for the mail it
		// was exact for. It is read only when raw_capture_id IS NULL, so a
		// linked row cannot be judged by a key that means something else.
		//
		// EVERY linked activity must be open, not merely one. The payload is
		// the provider original: it carries the full text and every header
		// regardless of what any one activity row discloses, so an original
		// that produced both an open message and a held one is an original
		// whose content the held one has not released. The positive EXISTS
		// stays beside that — absence is not consent, and an original with no
		// surviving activity to speak for it reads as permission under a bare
		// NOT EXISTS.
		{&pkg.RawCapture, `SELECT rc.source_system, rc.source_id, rc.received_at,
		       (EXISTS (SELECT 1 FROM activity a
		                 WHERE ` + sarRawCaptureLink + ` AND ` + sarContentDisclosed + `)
		        AND NOT EXISTS (SELECT 1 FROM activity a
		                         WHERE ` + sarRawCaptureLink + ` AND NOT ` + sarContentDisclosed + `)
		       ) AS content_disclosed,
		       CASE WHEN EXISTS (SELECT 1 FROM activity a
		                          WHERE ` + sarRawCaptureLink + ` AND ` + sarContentDisclosed + `)
		             AND NOT EXISTS (SELECT 1 FROM activity a
		                              WHERE ` + sarRawCaptureLink + ` AND NOT ` + sarContentDisclosed + `)
		            THEN ` + originalstore.SQL("rc") + ` END AS payload
		   FROM raw_capture rc
		   WHERE EXISTS (SELECT 1 FROM contact_email pe WHERE pe.contact_id = $1
		                 AND ` + rawEmailMatchSQL("rc.payload", "pe.email") + `)
 OR EXISTS (SELECT 1 FROM contact_channel_identity pci WHERE pci.contact_id = $1
 AND ` + rawChannelMatchSQL("rc.payload", "rc.source_system", "pci.provider", "pci.channel_user_id") + `)
 OR rc.id = ANY(` + externalIDs + `) OR rc.id IN (` + linkedOriginalsSQL("contact_id", "$1", false) + `)`, rawArgs},
		{&pkg.FieldOrigins, `SELECT fp.field_name, fp.source, fp.captured_by, fp.captured_at, fp.confidence, fp.evidence_ref
		   FROM field_provenance fp
		   WHERE fp.object_type = 'contact' AND fp.object_id = $1 AND fp.value IS NULL`, nil},
		// The STORED value, not the one the 360 renders. contact360's
		// readProfileFields overlays whatever verdict a human recorded, because
		// a page showing the machine's claim as fact would be showing a claim
		// its reader already overrode. An export is the other obligation: it
		// owes the subject what this installation HOLDS, and it holds both the
		// enriched value and the correction — which travels beside it in
		// Corrections below, as its own section. Merging them here would hand
		// the subject one value and conceal that the override exists at all.
		// observed_at and the superseded_* trio are exported beside the value
		// they belong to. They are held personal data in their own right: the
		// superseded value is a second thing this installation says about the
		// subject — often the one a colleague typed — and observed_at is the
		// date the record believes the subject stated it. Exporting the current
		// value alone would tell the subject their title is X while the row
		// also holds that it used to say Y until a message dated Z replaced it,
		// which is precisely the sort of held-but-unstated fact Art. 15 owes.
		// signature_support travels too: it holds the lines each mail quoted.
		{&pkg.EnrichedFields, `SELECT ppf.field, ppf.value, ppf.value_key, ppf.evidence_snippet, ppf.source_ref,
		          ppf.confidence, ppf.source, ppf.captured_by, ppf.updated_at,
		          ppf.observed_at, ppf.superseded_value, ppf.superseded_captured_by,
		          ppf.superseded_observed_at, ppf.signature_support
		   FROM contact_profile_field ppf
		   WHERE ppf.contact_id = $1`, nil},
		// claim_key is exported as it stands: it is a hash of the claim's
		// path, so it names WHICH claim was decided without carrying the
		// asserted value, which the ledger never stores in the first place.
		{&pkg.Corrections, `SELECT af.claim_kind, af.claim_key, af.verdict, af.corrected_value, af.note,
		          af.captured_by, af.created_at, af.updated_at
		   FROM ai_feedback af
		   WHERE af.subject_type = 'contact' AND af.subject_id = $1`, nil},
		// validation_status is deliberately absent: no writer populates that
		// column, and the per-value validation the provider reports lives
		// INSIDE value_json, which this exports whole. A column exported as
		// null on every row would tell the subject their address was never
		// validated, which is not what the platform knows.
		// Every time this contact was handed on as a prospect, and what was
		// decided. The reason's LABEL travels rather than its id, because an
		// export naming a uuid tells the subject nothing about why they were
		// refused — which is the whole of what this section is for.
		{&pkg.Handoffs, `SELECT h.status, h.submitted_at, h.decided_at, h.note,
		          r.label AS reason, h.deal_id IS NOT NULL AS became_a_deal
		   FROM sdr_handoff h
		   LEFT JOIN sdr_handoff_reason r ON r.id = h.reason_id
		   WHERE h.contact_id = $1
		      OR h.lead_id IN (SELECT id FROM lead WHERE promoted_contact_id = $1)`, nil},
		// And how each handoff got there. The actor is exported as recorded: it
		// names the SEAT that decided, which is a fact about this installation's
		// handling of the subject rather than about a third party.
		{&pkg.HandoffHistory, `SELECT e.to_status, e.occurred_at, e.note, e.actor,
		          r.label AS reason
		   FROM sdr_handoff_event e
		   JOIN sdr_handoff h ON h.id = e.handoff_id
		   LEFT JOIN sdr_handoff_reason r ON r.id = e.reason_id
		   WHERE h.contact_id = $1
		      OR h.lead_id IN (SELECT id FROM lead WHERE promoted_contact_id = $1)`, nil},
		{&pkg.ListMemberships, `SELECT l.name AS list, m.added_by, m.created_at, m.note
		   FROM list_member m JOIN list l ON l.id = m.list_id
		   WHERE (m.entity_type = 'contact' AND m.entity_id = $1)
		      OR (m.entity_type = 'lead' AND m.entity_id IN (SELECT id FROM lead WHERE promoted_contact_id = $1))`, nil},
		{&pkg.ListMembershipHistory, `SELECT l.name AS list, e.action, e.reason, e.actor, e.note, e.member_note, e.occurred_at
		   FROM list_member_event e JOIN list l ON l.id = e.list_id
		   WHERE (e.entity_type = 'contact' AND e.entity_id = $1)
		      OR (e.entity_type = 'lead' AND e.entity_id IN (SELECT id FROM lead WHERE promoted_contact_id = $1))`, nil},
		{&pkg.LiveListMemberships, `SELECT l.name AS list, m.member_since
		   FROM list_live_member m JOIN list l ON l.id = m.list_id
		   WHERE (m.entity_type = 'contact' AND m.entity_id = $1)
		      OR (m.entity_type = 'lead' AND m.entity_id IN (SELECT id FROM lead WHERE promoted_contact_id = $1))`, nil},
		{&pkg.ProviderClaims, `SELECT ppc.provider, ppc.claim_key, ppc.value_json, ppc.confidence,
		          ppc.source, ppc.captured_by, ppc.retrieved_at
		   FROM contact_provider_claim ppc
		   WHERE ppc.contact_id = $1`, nil},
		{&pkg.ProviderAppliedFields, `SELECT paf.provider, paf.target_table, paf.target_field,
		          paf.applied_value, paf.captured_by, paf.applied_at
		   FROM provider_applied_field paf
		   WHERE paf.contact_id = $1`, nil},
		// The run history carries no credential and no vault reference: the
		// closed safe status code is a product reason, never a provider body.
		{&pkg.ProviderRuns, `SELECT pr.provider, pr.trigger, pr.state, pr.skip_reason,
		          pr.requested_categories, pr.claims_unwritten, pr.last_safe_status_code,
		          pr.submitted_at, pr.completed_at, pr.created_at
		   FROM provider_run pr
		   WHERE pr.contact_id = $1`, nil},
	}
}

func sarQualifyingEventSection(pkg *SARPackage, contactID ids.ContactID, emails []string, leads []ids.UUID) sarSection {
	args := []any{contactID.UUID, leads, lowercased(emails)}
	bind := strings.Split(storekit.Placeholders(args), ",")
	return sarSection{&pkg.ConsentQualifyingEvents, `SELECT kind, occurred_at, source_entity_type, created_at AS captured_at
	 FROM consent_qualifying_event WHERE contact_id = ` + bind[0] + ` OR lead_id = ANY(` + bind[1] + `) OR ` + recordedRequestAddressScope(bind[2]), args}
}
