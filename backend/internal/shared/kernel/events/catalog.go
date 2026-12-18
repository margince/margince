// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package events

import (
	"fmt"
	"sort"
	"strings"
)

// catalog is the enumerable V1 event catalog: each type's home stream entity
// and current payload schema version. Every subscribable type is listed here,
// and a type absent from it cannot be emitted. One forecast type
// (forecast.period_closed) is not here yet; it lands with the forecasting work
// that produces it.
//
// Types whose entity segment is not itself a stream ride their family's
// stream (events.md §1 routing rule): consent.*/retention.* are
// contact-lifecycle events, offer.*/pipeline.*/stage.* belong to the
// deal family, each declares its stream home here, and no catalog type
// may imply a stream §4.1 does not define.
var catalog = map[string]struct {
	stream  string
	version int
}{
	"identifier.spelling_changed":       {identityStreamEntity, 1},
	"sdr_handoff.created":               {leadStreamEntity, 1},
	"sdr_handoff.updated":               {leadStreamEntity, 1},
	"record_assignment.created":         {identityStreamEntity, 1},
	"record_assignment.updated":         {identityStreamEntity, 1},
	"record_assignment.archived":        {identityStreamEntity, 1},
	"communication_instruction.updated": {activityStreamEntity, 1},
	"scheduled_send.updated":            {activityStreamEntity, 1},
	"internal_mail_history.created":     {captureStreamEntity, 1},
	"chat_service.selected":             {captureStreamEntity, 1},
	"chat_member_grant.disconnected":    {captureStreamEntity, 1},
	"chat_link.status_changed":          {captureStreamEntity, 1},
	"capture_settings.updated":          {captureStreamEntity, 1},
	"shared_mailbox.changed":            {captureStreamEntity, 1},
	"channel_connection.changed":        {captureStreamEntity, 1},
	"contact.created":                   {contactStreamEntity, 1},
	"contact.updated":                   {contactStreamEntity, 1},
	"contact.archived":                  {contactStreamEntity, 1},
	"contact.merged":                    {contactStreamEntity, 1},
	"contact.restored":                  {contactStreamEntity, 1},
	"consent_purpose.changed":           {identityStreamEntity, 1},
	"consent.changed":                   {contactStreamEntity, 1},
	// Somebody recorded that we may not write to a subject. Its own type rather
	// than a consent.changed, because a suppression is not the absence of
	// consent: it outranks a grant and a later re-grant does not erase it, so a
	// consumer folding the two would resume mail the subject asked us to stop.
	"consent.suppressed": {contactStreamEntity, 1},
	// A stop taken back by somebody who outranked the level that set it. Its own
	// type because a consumer that saw only the suppression would keep treating
	// the subject as stopped forever, which is the state this event exists to
	// end.
	"consent.suppression_lifted": {contactStreamEntity, 1},
	// A rep recorded a standing vouch that one category's machine-level refusal
	// may be overruled for this contact. Its own type rather than a
	// consent.changed for the same reason consent.suppressed is: an override is
	// not consent, it does not expire on its own, and a consumer folding it into
	// a generic change would have no way to tell "may now write" from "may no
	// longer write", the two states this catalog most needs kept apart.
	"consent.override_recorded": {contactStreamEntity, 1},
	// A standing override taken back by somebody who outranked the level that
	// recorded it. Its own type for the same reason consent.suppression_lifted
	// is: a consumer that saw only override_recorded would keep treating the
	// category as vouched for forever, which is the state this event ends.
	"consent.override_lifted": {contactStreamEntity, 1},
	// What a contact promised, asked or decided, and a human's correction of
	// it. Both ride the CONTACT stream: a subscriber reacting to what somebody
	// said wants the contact, and the claim id rides the payload for the reader
	// that needs the row. A correction is published where a moment dismissal is
	// not, because a correction is shared truth and a dismissal is one screen.
	"conversation_claim.captured": {contactStreamEntity, 1},
	"conversation_claim.changed":  {contactStreamEntity, 1},
	// A member recording or correcting their own LinkedIn authorization. It
	// rides the contact stream because the thing it governs is whose network
	// gets read, and consent to read a professional network is the same class
	// of fact as consent.changed beside it.
	// The sender's own sign-off. It rides the contact stream because what it
	// governs is how a member is represented on every message they send, which
	// is a fact about that contact rather than about any one mail.
	"email_signature.changed": {contactStreamEntity, 1},
	// The language a member reads their interface in, the name colleagues see
	// them by, and the name they are greeted by. All ride the contact stream for
	// the same reason the sign-off does: they are facts about that contact, not
	// about the installation, which names its own language in a setting and
	// publishes nothing per reader.
	"user_locale.changed":        {contactStreamEntity, 1},
	"user_timezone.changed":      {contactStreamEntity, 1},
	"user_display_name.changed":  {contactStreamEntity, 1},
	"user_greeting_name.changed": {contactStreamEntity, 1},
	// What a member wants DELIVERED rides the identity stream rather than the
	// contact one its neighbour above uses. A display language is something a
	// subscriber rendering for this contact needs; what lands in their inbox is
	// nobody else's business, and the stream is the first place that is said.
	"user_delivery.changed":    {identityStreamEntity, 1},
	"linkedin_account.changed": {contactStreamEntity, 1},
	// One import act, not one row: an export is thousands of rows and a
	// per-row event would bury every other event in the stream, while the
	// auditable fact is that a member imported their network at all.
	"linkedin_network.imported": {contactStreamEntity, 1},
	// One decision on one connection. It rides the contact stream because the
	// decision is ABOUT a contact, and it names neither the contact nor the
	// connection, because a ghost's identity must not travel through the bus.
	"linkedin_match.decided": {contactStreamEntity, 1},
	"retention.applied":      {contactStreamEntity, 1},
	// A statutory obligation withheld, released or pinned one activity
	// (ADR-0114). It rides the contact stream beside retention.applied.
	// it is the erasure's other outcome, published from the same transaction,
	// and a subscriber tracking one has to see the other. Its own type rather
	// than a fourth retention.applied action, because `restrict` obliges the
	// subscriber to drop a record that still exists, an obligation no
	// existing action carries, so it must not reach a subscriber that never
	// opted into it.
	"retention.restricted": {contactStreamEntity, 1},

	"company.created":  {companyStreamEntity, 1},
	"company.updated":  {companyStreamEntity, 1},
	"company.archived": {companyStreamEntity, 1},
	"company.merged":   {companyStreamEntity, 1},
	"company.restored": {companyStreamEntity, 1},

	"deal.created":       {dealStreamEntity, 1},
	"pipeline.created":   {dealStreamEntity, 1},
	"pipeline.updated":   {dealStreamEntity, 1},
	"pipeline.archived":  {dealStreamEntity, 1},
	"stage.created":      {dealStreamEntity, 1},
	"stage.updated":      {dealStreamEntity, 1},
	"stage.archived":     {dealStreamEntity, 1},
	"deal.updated":       {dealStreamEntity, 1},
	"deal.stage_changed": {dealStreamEntity, 1},
	"deal.owner_changed": {dealStreamEntity, 1},
	"deal.archived":      {dealStreamEntity, 1},
	"deal.restored":      {dealStreamEntity, 1},
	"deal.merged":        {dealStreamEntity, 1},
	// The project rides the deal family stream: it is the body of work the
	// deals hang off, and a consumer interested in one is interested in both.
	"project.created":         {dealStreamEntity, 1},
	"project.updated":         {dealStreamEntity, 1},
	"project.phase_changed":   {dealStreamEntity, 1},
	"project.health_assessed": {dealStreamEntity, 1},
	"project.archived":        {dealStreamEntity, 1},
	// A commission entry rides the deal family stream for the same reason a
	// contract does: it is what a WON deal produced, and a consumer following
	// the commercial arc of one deal wants the money that came out of it on
	// the same stream as the win that caused it.
	"commission.accrued": {dealStreamEntity, 1},
	"commission.decided": {dealStreamEntity, 1},
	// A contract rides the deal family stream too: it is what a won deal
	// points at, and a consumer following the commercial arc wants both.
	"contract.created":        {dealStreamEntity, 1},
	"contract.updated":        {dealStreamEntity, 1},
	"contract.status_changed": {dealStreamEntity, 1},
	"contract.archived":       {dealStreamEntity, 1},
	"offer.created":           {dealStreamEntity, 1},
	"offer.updated":           {dealStreamEntity, 1},
	"offer.sent":              {dealStreamEntity, 1},
	"offer.accepted":          {dealStreamEntity, 1},
	"offer.rejected":          {dealStreamEntity, 1},
	"offer.superseded":        {dealStreamEntity, 1},
	// A Deal Room rides the deal family stream for the same reason a contract
	// does: it is the buyer-facing face of one deal, and a consumer following
	// that deal's arc wants what the buyer was shown alongside what changed.
	"deal_room.opened":   {dealStreamEntity, 1},
	"deal_room.updated":  {dealStreamEntity, 1},
	"deal_room.paused":   {dealStreamEntity, 1},
	"deal_room.resumed":  {dealStreamEntity, 1},
	"deal_room.closed":   {dealStreamEntity, 1},
	"deal_room.archived": {dealStreamEntity, 1},
	// Access changes ride the same stream: who may read a deal's material is part
	// of that deal's arc, and a consumer following it wants both.
	"deal_room.participant_invited":             {dealStreamEntity, 1},
	"deal_room.participant_revoked":             {dealStreamEntity, 1},
	"deal_room.participant_credential_reissued": {dealStreamEntity, 1},
	// Editorial content (documents, wording) reaches a buyer through
	// deal_room.published and is not announced separately. The conversation is live on both sides and never waits for a publish, so
	// each act announces itself: a comment (on a document or the room), the
	// seller resolving a thread, and a buyer's decision on a document version.
	"deal_room.comment_posted":    {dealStreamEntity, 1},
	"deal_room.thread_resolved":   {dealStreamEntity, 1},
	"deal_room.decision_recorded": {dealStreamEntity, 1},

	"lead.created":      {leadStreamEntity, 1},
	"lead.updated":      {leadStreamEntity, 1},
	"lead.promoted":     {leadStreamEntity, 1},
	"lead.demoted":      {leadStreamEntity, 1},
	"lead.merged":       {leadStreamEntity, 1},
	"lead.sla_breached": {leadStreamEntity, 1},
	"lead.disqualified": {leadStreamEntity, 1},
	// The disqualification reasons ride the lead stream, because a disqualified
	// lead carries one. A subscriber reporting on them re-reads the catalog on
	// a change, as pipeline.created serves for pipelines.
	"lead_disqualify_reason.changed": {leadStreamEntity, 1},

	// A list groups customer records of one type, so its lifecycle and its
	// Shortlist membership ride the contact stream, the customer-record
	// family's home; a consumer re-reads the member through its own gates.
	"list.created":        {contactStreamEntity, 1},
	"list.updated":        {contactStreamEntity, 1},
	"list.archived":       {contactStreamEntity, 1},
	"list.restored":       {contactStreamEntity, 1},
	"list.member_added":   {contactStreamEntity, 1},
	"list.member_removed": {contactStreamEntity, 1},
	"list.evaluated":      {contactStreamEntity, 1},
	// A typed link was made or removed. Its subject is the record it starts on,
	// a deal, company or contact. It rides the contact stream as list events do.
	"record_link.changed": {contactStreamEntity, 1},

	"reporting.changed":    {identityStreamEntity, 1},
	"booking_page.updated": {identityStreamEntity, 1},
	// The legal entities the installation trades as, on the identity stream
	// because an entity is installation configuration a user is assigned to.
	"legal_entity.created":      {identityStreamEntity, 1},
	"legal_entity.updated":      {identityStreamEntity, 1},
	"legal_entity.archived":     {identityStreamEntity, 1},
	"legal_entity.restored":     {identityStreamEntity, 1},
	"legal_entity.member_added": {identityStreamEntity, 1},
	// A collection-notice declaration is consent configuration an admin
	// keeps, on the identity stream beside the entity it names.
	"existing_customer_notice.created":   {identityStreamEntity, 1},
	"existing_customer_notice.withdrawn": {identityStreamEntity, 1},
	"meeting_proposal.updated":           {activityStreamEntity, 1},
	"meeting_invitation.updated":         {activityStreamEntity, 1},
	"activity.captured":                  {activityStreamEntity, 1},
	"activity.updated":                   {activityStreamEntity, 1},
	"activity.mail_attention_changed":    {activityStreamEntity, 1},
	"activity.archived":                  {activityStreamEntity, 1},
	// A file's own kind is not a stream §4.1 defines, so the attachment family
	// rides the activity stream, the table belongs to the activities module,
	// and a file that arrives with captured mail is already filed on an
	// activity. The parent a file hangs off travels in the payload, which is
	// what a subscriber routes on.
	"attachment.created":  {activityStreamEntity, 1},
	"attachment.updated":  {activityStreamEntity, 1},
	"attachment.archived": {activityStreamEntity, 1},
	"attachment.restored": {activityStreamEntity, 1},
	// Somebody decided what to do about a waiting message and the Worklist
	// stopped offering it. `disposition_recorded` rather than `disposition_set`
	// because the catalog's verbs are past tense, and a compound one puts the
	// object first, the shape `password_link_issued` already takes.
	//
	// Its own type rather than an activity.updated: the
	// message did not change, only what one contact (or the workspace) decided
	// about it, and a consumer counting edits to correspondence must not read a
	// rep clearing their queue as the customer's mail being rewritten.
	"activity.disposition_recorded": {activityStreamEntity, 1},
	// One reader marked a waiting message done. A type of its own because
	// disposition_recorded's enum is closed at v1, and a new value would break
	// subscribers that validate it.
	"activity.marked_handled": {activityStreamEntity, 1},
	// One reader answered a calendar invitation that came by email. Its own
	// type because the answer went to the organizer, not into the message.
	"activity.invitation_answered": {activityStreamEntity, 1},
	// An extension proposed a record a message may belong to, or a reader decided
	// one. Its own type because activity.updated carries a closed set of changed
	// fields, and a proposal changes none of the message.
	"activity.link_suggestion_changed": {activityStreamEntity, 1},
	// One attendee said they are ready for a meeting, or took it back. Its
	// own type because it is one attendee's state, not a change to the meeting.
	"activity.readiness_recorded": {activityStreamEntity, 1},
	// A rep set a lapsed CONTACT aside so their own decay lane stops raising
	// them, or put them back. The entity is the contact, which is what the
	// judgement is about, the relationship's silence is a fact about them
	// rather than about any one message.
	"relationship_nudge.decided": {contactStreamEntity, 1},
	// §5.11: a thread-matched inbound is an activity-family fact, emitted
	// by capture alongside activity.captured (EVT-SEM-14, idempotent per
	// reply; a duplicate inbound for the same reply does not re-emit).
	"engagement.reply": {activityStreamEntity, 1},

	// A returned send is a fact about the sent activity, so it rides the
	// activity stream the send's own events ride.
	"comms.delivery_bounced": {activityStreamEntity, 1},

	// A notice is addressed to one contact, so its lifecycle rides the
	// identity family's stream: created is the delivery on this transport,
	// read is the recipient settling it.
	"notice.created": {identityStreamEntity, 1},
	"notice.read":    {identityStreamEntity, 1},

	// How a seat wants their notices to reach them is a fact about the seat, so
	// it rides the stream those notices ride, and only they are its subject.
	"notification.preference_changed": {identityStreamEntity, 1},
	"approval.preference_changed":     {identityStreamEntity, 1},

	// A weekly plan belongs to one rep, so its changes ride the same identity
	// stream a notice does. help_requested is its own type rather than another
	// updated: it is the one change somebody else is meant to act on, and an
	// automation notifying a lead subscribes to that and not to every tick of
	// a checkbox.
	"weekly_plan.updated":        {identityStreamEntity, 1},
	"weekly_plan.help_requested": {identityStreamEntity, 1},

	// A sales initiative is a commercial decision about a population, not a
	// record of its own stream. It rides the identity stream as a report
	// definition does.
	"sales_initiative.updated": {identityStreamEntity, 1},

	// A call rides the identity stream because its entity is the AUTHOR. A
	// forecast is about a pipeline, but a CALL is an assertion by a contact and
	// is attributable to them, a consumer asking "who said this number" is
	// asking about a user, not about a deal.
	"forecast.created":            {identityStreamEntity, 1},
	"forecast.exception_resolved": {identityStreamEntity, 1},
	"forecast.assurance_created":  {identityStreamEntity, 1},
	"forecast.snapshot_created":   {identityStreamEntity, 1},
	// A share is attributable to whoever issued it, and the issuer's standing
	// is what keeps it serving, so both halves ride the identity stream.
	"forecast.share_issued":  {identityStreamEntity, 1},
	"forecast.share_revoked": {identityStreamEntity, 1},

	// An introduction request is about a CONTACT, who can open a door to
	// them, and what came of asking, so it rides the contact stream a
	// consumer ranking that contact's open work already reads.
	"intro_request.created":   {contactStreamEntity, 1},
	"intro_request.decided":   {contactStreamEntity, 1},
	"intro_request.completed": {contactStreamEntity, 1},
	"intro_request.recorded":  {contactStreamEntity, 1},
	"intro_request.replied":   {contactStreamEntity, 1},
	"intro_request.closed":    {contactStreamEntity, 1},

	"approval.requested":            {approvalStreamEntity, 1},
	"approval.decided":              {approvalStreamEntity, 1},
	"approval.failure_acknowledged": {approvalStreamEntity, 1},

	"capture.received":   {captureStreamEntity, 1},
	"capture.normalized": {captureStreamEntity, 1},
	"capture.failed":     {captureStreamEntity, 1},
	"capture.skipped":    {captureStreamEntity, 1},

	// §5.11: signal is not one of the nine stream entities, the
	// detection lifecycle rides the capture stream (events.md §5.11
	// stream-routing rule).
	"signal.detected": {captureStreamEntity, 1},
	"signal.updated":  {captureStreamEntity, 1},
	"signal.resolved": {captureStreamEntity, 1},

	"coldstart.read_back_proposed": {coldstartStreamEntity, 1},
	"coldstart.accepted":           {coldstartStreamEntity, 1},
	"coldstart.rejected":           {coldstartStreamEntity, 1},

	"audit.appended": {auditStreamEntity, 1},

	// Revoking access cascades across all three: user, role and passport are
	// identity-owned facts, so they ride the identity stream rather than gaining
	// per-entity streams of their own. A subscriber watching one seat's access
	// reads them in one place and in order.
	"user.updated":              {identityStreamEntity, 1},
	"user.invited":              {identityStreamEntity, 1},
	"user.activated":            {identityStreamEntity, 1},
	"user.password_link_issued": {identityStreamEntity, 1},
	"user.mfa_removed":          {identityStreamEntity, 1},
	"user.deactivated":          {identityStreamEntity, 1},
	"user.reactivated":          {identityStreamEntity, 1},
	"role.changed":              {identityStreamEntity, 1},
	"team.changed":              {identityStreamEntity, 1},
	"passport.revoked":          {identityStreamEntity, 1},
	"onboarding.state_changed":  {identityStreamEntity, 1},

	"ai_budget.updated":            {aiBudgetStreamEntity, 1},
	"voice.profile_created":        {voiceStreamEntity, 1},
	"voice.profile_updated":        {voiceStreamEntity, 1},
	"voice.profile_archived":       {voiceStreamEntity, 1},
	"voice.corpus_changed":         {voiceStreamEntity, 1},
	"voice.build_changed":          {voiceStreamEntity, 1},
	"voice.version_changed":        {voiceStreamEntity, 1},
	"voice.draft_outcome_recorded": {voiceStreamEntity, 1},

	// The AI-activity projection feed (ai_task_run). One type with the state
	// inside, like voice.build_changed: a new state must never need a new type.
	"ai_task.state_changed": {aiTaskStreamEntity, 1},

	// Product telemetry: the morning Brief was read. Internal only, nothing
	// subscribes to it, and api/internal-events.yaml says why that file exists.
	"brief.opened": {briefStreamEntity, 1},

	// Deal Scout's suggestions and the decisions on them. Internal only, and
	// entity-less for the reason api/internal-events.yaml gives.
	"deal_suggestion.created":    {dealStreamEntity, 1},
	"deal_suggestion.accepted":   {dealStreamEntity, 1},
	"deal_suggestion.dismissed":  {dealStreamEntity, 1},
	"deal_suggestion.superseded": {dealStreamEntity, 1},

	// A deal's legal review: asked for, answered, taken back. Public, and the
	// payload names the deal and the review only, never the note or comments.
	"legal_review.requested": {dealStreamEntity, 1},
	"legal_review.decided":   {dealStreamEntity, 1},
	"legal_review.withdrawn": {dealStreamEntity, 1},

	// The tag scout's suggestions and the decisions on them. Internal only, and
	// entity-less for the reason api/internal-events.yaml gives. Tags ride the
	// contact stream, as lists do.
	"tag_suggestion.created":    {contactStreamEntity, 1},
	"tag_suggestion.accepted":   {contactStreamEntity, 1},
	"tag_suggestion.dismissed":  {contactStreamEntity, 1},
	"tag_suggestion.superseded": {contactStreamEntity, 1},

	// A website lead's Art. 14 notice: queued, not given, or bounced. Internal
	// only, and entity-less for the reason api/internal-events.yaml gives.
	"lead_privacy_notice.created": {leadStreamEntity, 1},
	"lead_privacy_notice.failed":  {leadStreamEntity, 1},
}

// IsPipelineEvent reports whether an event type is an entity-less
// pipeline-event class member (see pipelineEventTypes): its envelope may
// carry an empty Entity ref where a normal event must name its subject.
func IsPipelineEvent(eventType string) bool {
	_, ok := pipelineEventTypes[eventType]
	return ok
}

// Types returns every catalog event type, sorted, the enumerable set
// codegen and the naming fitness test walk.
func Types() []string {
	out := make([]string, 0, len(catalog))
	for t := range catalog {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// StreamFor routes an event type to its stream key. An unknown type is a
// programming error the publisher must surface before the outbox write,
// an unroutable row would wedge the relay forever.
//
// The catalog is consulted FIRST and the extension grammar second, so a core
// type can never be routed by shape. That ordering is belt to the braces of
// TestNoCatalogTypeLooksLikeAnExtensionType, which holds the two vocabularies
// apart at their source.
func StreamFor(eventType string) (string, error) {
	if spec, ok := catalog[eventType]; ok {
		return StreamPrefix + spec.stream, nil
	}
	if IsExtensionType(eventType) {
		return ExtensionStream(), nil
	}
	return "", fmt.Errorf("events: %q is neither an events.md §5 catalog type nor an ext_<namespace>.<verb> extension type", eventType)
}

// VersionOf returns the current payload schema version of a catalog type
// (0 for an unknown type; Validate rejects those via StreamFor first), and
// ExtensionEventVersion for an extension type. Publishers stamp envelopes
// from here, never a literal, so a future v2 bump happens in one
// place, and so the extension port has no version of its own to get wrong.
func VersionOf(eventType string) int {
	if spec, ok := catalog[eventType]; ok {
		return spec.version
	}
	if IsExtensionType(eventType) {
		return ExtensionEventVersion
	}
	return 0
}

// SplitType breaks a catalog type into its <entity>.<verb> segments
// (events.md §1). Multi-word verbs keep their underscores
// ("stage_changed", "read_back_proposed").
func SplitType(eventType string) (entity, verb string, err error) {
	entity, verb, ok := strings.Cut(eventType, ".")
	if !ok || entity == "" || verb == "" {
		return "", "", fmt.Errorf("events: %q is not <entity>.<verb>", eventType)
	}
	return entity, verb, nil
}
