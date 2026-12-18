// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package events

// The events that name no record, and why each one is allowed to.
//
// Split from catalog.go rather than living beside the type map: the catalog
// answers "what is this event and where does it ride", and this answers a
// different question — "why does this one hand a consumer nothing to read
// back". Keeping them together made one file two subjects, and the second is
// the one a reviewer has to think hardest about.

// pipelineEventTypes are the events that may ride the bus WITHOUT a subject
// entity ref, because the thing they report names no record.
//
// Two families qualify, for the same reason. A capture pipeline step can be
// subject-less by nature — capture.skipped names NOTHING (an excluded personal
// message creates no row), yet the spec still requires it on the bus as the
// machine-checkable "personal mail is never ingested" proof (capture.md AC1.3,
// EVT-SEM-10). An AI task's state change names no record either: the occurrence
// it reports is operational state, and the row that will hold it does not exist
// until the projection this event feeds writes it — so there is nothing for a
// consumer to read back under its own scope, which is what an entity ref is
// for. These events carry no entity handle, but they DO keep the ledger trace
// link (audit_log OR system_log) so the outcome stays attributable — Validate
// enforces the trace, only the entity is relaxed.
var pipelineEventTypes = map[string]struct{}{
	// Attention belongs to one importing reader and cannot reach webhook subscribers.
	"activity.mail_attention_changed": {},
	// Spelling repairs are internal housekeeping, not identity-change subscriptions.
	"identifier.spelling_changed": {},
	// Staffing changes remain private to the readers of their parent records.
	"sdr_handoff.created":        {},
	"sdr_handoff.updated":        {},
	"record_assignment.created":  {},
	"record_assignment.updated":  {},
	"record_assignment.archived": {},
	// Held correspondence and its exception remain private to their authorized readers.
	"communication_instruction.updated": {},
	"scheduled_send.updated":            {},
	// Source policy and owner consent are private configuration, not webhook subjects.
	"chat_service.selected":          {},
	"chat_member_grant.disconnected": {},
	"chat_link.status_changed":       {},
	"capture_settings.updated":       {},
	"internal_mail_history.created":  {},
	"shared_mailbox.changed":         {},
	"channel_connection.changed":     {},
	// Reporting changes carry private configuration; they are not webhook subscriptions.
	"reporting.changed": {},
	// Host settings and invitation delivery state feed private UI recovery;
	// activity.captured/updated publish the resulting domain meeting.
	"booking_page.updated":       {},
	"meeting_invitation.updated": {},
	"meeting_proposal.updated":   {},
	// A legal entity's bank details and imprint are installation configuration
	// read through the legal_entity grant; the internal consumers re-read it.
	"legal_entity.created":      {},
	"legal_entity.updated":      {},
	"legal_entity.archived":     {},
	"legal_entity.restored":     {},
	"legal_entity.member_added": {},
	// Consent purpose configuration is read through consent_config.
	"consent_purpose.changed": {},
	// Collection-notice declarations are read through consent_config.
	"existing_customer_notice.created":   {},
	"existing_customer_notice.withdrawn": {},
	"capture.received":                   {},
	"capture.normalized":                 {},
	"capture.failed":                     {},
	"capture.skipped":                    {},
	"ai_task.state_changed":              {},
	// A Brief open names no record it could hand a consumer: the subject is the
	// READING, not the run, and the run is the reader's own queue. Entity-less
	// is also what keeps it off the subscribable set — see its schema in
	// api/internal-events.yaml.
	"brief.opened": {},
	// Allowance policy belongs to installation settings, not a readable domain
	// record. Only the internal recovery consumer needs its revision notice.
	"ai_budget.updated": {},
	// A suggestion is visible only to a reader who may see all of its
	// evidence, which no subscriber can be held to; the audit row carries it.
	"deal_suggestion.created":    {},
	"deal_suggestion.accepted":   {},
	"deal_suggestion.dismissed":  {},
	"deal_suggestion.superseded": {},
	// The same holds for a tag suggestion, whose evidence may be one owner's mail.
	"tag_suggestion.created":    {},
	"tag_suggestion.accepted":   {},
	"tag_suggestion.dismissed":  {},
	"tag_suggestion.superseded": {},
	// A website lead's notice names a lead who may be deleted for want of it.
	"lead_privacy_notice.created": {},
	"lead_privacy_notice.failed":  {},
}
