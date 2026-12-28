// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package provenance

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// ReservedSourceSystemPrefix namespaces a source_system only an IMPORT
// may write.
//
// The lead and activity stores key their idempotent replay on
// (source_system, source_id), and both columns arrive from the client on
// their create wire. Without a reserved namespace a caller could
// pre-plant a row under a guessed incumbent record id and have the store
// hand it back to a later import as already existing — silently
// suppressing the real record, and (because activities resolve their
// links through the same identity) attaching the incumbent's timeline to
// the planted row. The importer writes inside this namespace; every
// client-facing create path refuses it.
const ReservedSourceSystemPrefix = "mirror:"

// EmailRequestSource names reminders created by the internal request worker.
// Their source identity links task state to the original email obligation.
const EmailRequestSource = "email_request"

// AcceptedRecommendationSource keys a human-accepted observation for idempotent replay.
const AcceptedRecommendationSource = "accepted_recommendation"

// NoActivityReminderSource and CheckInCadenceSource name the quiet-account
// reminders the automation engine mints, and they are reserved for the same
// reason EmailRequestSource is: the activity store keys its idempotent replay
// on (source_system, source_id) and tests nothing else about the row it finds
// — not the source, not captured_by, not the kind. A caller able to spell one
// of these could plant a row under a reminder's key and have the scan read it
// back as already asked, so the reminder is never written and the silence
// looks like success.
//
// renewal_reminder is deliberately absent: it carries no natural key, because
// its due date stays on the anchor rather than a fixed horizon.
const (
	NoActivityReminderSource = "no_activity_reminder"
	CheckInCadenceSource     = "check_in_cadence"
)

// CommitmentTaskSource names a task written for a commitment one of our users
// made in a captured conversation. Its source_id is the commitment's evidence
// locator, so a task a rep dismissed is found again instead of being
// written anew.
const CommitmentTaskSource = "commitment"

// AnalyticsDecisionSource names a task a manager recorded from a sales review:
// a decision with an owner, a review date and an expected result.
const AnalyticsDecisionSource = "analytics_decision"

// The other native writers that create a task with no human behind it. Each
// stamps one of these, and storekit.TaskSourceFamilies says how its task stays
// current.
const (
	LeadSLATaskSource        = "lead_sla"
	LeadQualifyTaskSource    = "lead_qualify"
	AssuranceTaskSource      = "assurance"
	OvernightReconcileSource = "overnight-reconcile"
	// LeadRepliedSource asks a lead's owner to qualify a lead who wrote or
	// booked. LeadForContactSource tells a contact's owner about a lead that
	// arrived for their contact and was not created.
	LeadRepliedSource    = "lead_replied"
	LeadForContactSource = "lead_for_contact"
)

// FirstMeetingPrepSource names the task a guest's first booking on a host's
// booking page files for the host. Its source_id is the meeting, so the move
// or cancel that follows finds it again.
const FirstMeetingPrepSource = "first_meeting_prep"

// HolderReviewTaskSource names the task that asks a mail holder to share the
// mail with its deal or to say it is not about that deal.
// Its source_id is the message and the holder, so one pair opens one task.
const HolderReviewTaskSource = "holder_review"

// PrivacyRequestTaskSource names the task a data-subject request owes under a
// pack with deadlines of its own. Its source_id names the request's act.
const PrivacyRequestTaskSource = "privacy_request"

// WhichDealSource is the source stored on old "Which deal is this about?"
// tasks. No code writes it, since the question waits in the link suggestion
// queue. It stays reserved so no caller can spell it.
const WhichDealSource = "which_deal"

// WebsiteLeadSource names a lead read off a company's website and accepted by
// a human. Only that accept writes it. A lead under it is sent an Art. 14
// notice, held until the notice is through, and deleted when it fails.
const WebsiteLeadSource = "siteread"

// WebFormSource names a lead or note a website form wrote. Its source_id is
// the form and the submission's key, so a sender's retry lands once. That
// holds only while no client can spell it.
const WebFormSource = "web_form"

// DealRoomSource names a note a Deal Room event wrote on its deal's timeline.
const DealRoomSource = "deal_room"

// ChatSummarySource names a note summarising chat channel talk. Its source_id
// is the channel, the talk's first message and the record, so a replay files
// nothing. A client that could spell it would claim a summary before it is
// written.
const (
	ChatSummarySource = "dispact"
	// ChatSummaryOrigin identifies recaps whose source provenance must remain traceable.
	ChatSummaryOrigin = "chat_links"
)

// ChatScreenshotSource keys a chat filed from a screenshot on the reading it was
// read by, so filing one reading twice lands on the same message.
const ChatScreenshotSource = "chat_screenshot"

// WebsiteInquirySource binds a task and its handling run to one accepted submission.
const WebsiteInquirySource = "website_inquiry"

// WebsiteInquiryTaskSource preserves the immediate contact task's existing identity.
func WebsiteInquiryTaskSource(submission string, contact bool) (string, string) {
	if contact {
		return LeadForContactSource, WebFormSource + ":" + submission
	}
	return WebsiteInquirySource, submission
}

// IsWebsiteInquiryTask reports whether a task's source names a website
// inquiry, for a lead or for a contact.
func IsWebsiteInquiryTask(system, source string) bool {
	contact, prefix := WebsiteInquiryTaskSource("", true)
	return source != "" && (system == WebsiteInquirySource || (system == contact && strings.HasPrefix(source, prefix)))
}

// WebsiteInquirySubmission is the submission key a website inquiry task was
// filed for, and false for any other task.
func WebsiteInquirySubmission(system, source string) (string, bool) {
	if !IsWebsiteInquiryTask(system, source) {
		return "", false
	}
	contact, prefix := WebsiteInquiryTaskSource("", true)
	if system == contact {
		return strings.TrimPrefix(source, prefix), true
	}
	return source, true
}

// WebsiteInquiryTaskSQL is IsWebsiteInquiryTask in SQL, over the activity at
// alias. alias is a compile-time literal.
func WebsiteInquiryTaskSQL(alias string) string {
	contact, prefix := WebsiteInquiryTaskSource("", true)
	return fmt.Sprintf("COALESCE((%[1]s.source_id <> '' AND (%[1]s.source_system = '%[2]s' OR (%[1]s.source_system = '%[3]s' AND starts_with(%[1]s.source_id, '%[4]s')))), FALSE)", alias, WebsiteInquirySource, contact, prefix)
}

// WebFormSourceID is a website form submission's source_id: the form, then the
// submission's own part. WebFormIDSQL reads the form back out of it.
func WebFormSourceID(form, submission string) string { return form + ":" + submission }

// WebFormIDSQL is the form a row under alias came through, as text, or NULL
// for a row no website form wrote.
func WebFormIDSQL(alias string) string {
	return fmt.Sprintf(`CASE WHEN %[1]s.source_system = '%[2]s' THEN split_part(%[1]s.source_id, ':', 1) END`,
		alias, WebFormSource)
}

// internalSourceSystems are the exact identities only an internal writer may
// spell. Exact names rather than a second prefix: these are already written
// into rows, and renaming them to fit a namespace would strand every row that
// carries the old spelling.
var internalSourceSystems = map[string]bool{
	BusinessReplyTaskSource:      true,
	EmailRequestSource:           true,
	AcceptedRecommendationSource: true,
	NoActivityReminderSource:     true,
	CheckInCadenceSource:         true,
	CommitmentTaskSource:         true,
	AnalyticsDecisionSource:      true,
	WebsiteLeadSource:            true,
	WhichDealSource:              true,
	LeadRepliedSource:            true,
	LeadForContactSource:         true,
	WebFormSource:                true,
	WebsiteInquirySource:         true,
	ChatSummarySource:            true,
	FirstMeetingPrepSource:       true,
	HolderReviewTaskSource:       true,
	LeadSLATaskSource:            true,
	LeadQualifyTaskSource:        true,
	AssuranceTaskSource:          true,
	OvernightReconcileSource:     true,
	PrivacyRequestTaskSource:     true,
	DealRoomSource:               true,
	ChatScreenshotSource:         true,
}

// ReservedSourceSystem reports whether a client-supplied source system
// trespasses on the importer's namespace.
func ReservedSourceSystem(sourceSystem string) bool {
	return internalSourceSystems[sourceSystem] || strings.HasPrefix(sourceSystem, ReservedSourceSystemPrefix)
}

// EngineReminderSource reports whether a source system is one the automation
// engine stamps on its own quiet-account reminders.
//
// It exists so the caller allowed to write these names — the engine, acting
// under the system principal — can be told apart from every other caller
// without that caller restating which names those are. It is deliberately
// narrower than ReservedSourceSystem: the importer's namespace has its own
// writer and is never admitted here.
//
// Held by: TestAnOrdinaryCallerMayNotStampAReminderIdentity and
// TestTheSystemPrincipalDoesNotUnlockTheImporterNamespace
// (backend/internal/modules/activities/provider_reminderidentity_test.go)
func EngineReminderSource(sourceSystem string) bool {
	return slices.Contains(EngineReminderSources(), sourceSystem)
}

// ReminderAnchorSeparator sits between a quiet-account reminder's identity and
// its anchor (the last genuine touch, RFC 3339 in UTC) in the reminder's
// source_id. The automation engine writes the key with it and the activities
// resolver reads the anchor back with it.
const ReminderAnchorSeparator = ":anchor:"

// EngineReminderSources lists the quiet-account reminder identities, for a
// query that selects the reminders themselves.
func EngineReminderSources() []string {
	return []string{NoActivityReminderSource, CheckInCadenceSource}
}

// EngineTaskSources are the task identities admitted only for the system writer.
// Inquiry work keeps its own lifecycle and is not a quiet-account reminder.
func EngineTaskSources() []string {
	return append(EngineReminderSources(), WebsiteInquirySource, LeadForContactSource)
}

// SystemTaskSources are the identities of the work the system opens under its
// own name, which a follow-up completes. Such work may also name none. Another
// writer's task, such as a commitment's, keeps its own lifecycle.
func SystemTaskSources() []string {
	return append(EngineTaskSources(), LeadSLATaskSource, AssuranceTaskSource, LeadRepliedSource)
}

// EngineTaskSource reports whether source is one of EngineTaskSources.
func EngineTaskSource(source string) bool { return slices.Contains(EngineTaskSources(), source) }

// RoutedTaskSource reports whether the writer that filed a task of this source
// system routes it. It goes to a privacy operator, a lead's owner, a promise's
// claim or an assurance bundle. Nobody else may take such a task.
func RoutedTaskSource(source string) bool {
	switch source {
	case PrivacyRequestTaskSource, LeadSLATaskSource, LeadQualifyTaskSource, AssuranceTaskSource,
		OvernightReconcileSource, LeadRepliedSource, CommitmentTaskSource, FirstMeetingPrepSource, HolderReviewTaskSource:
		return true
	}
	return EngineTaskSource(source)
}

// RetiredTaskSources are automatic task families whose writers were removed.
// Their historical rows keep their original source.
func RetiredTaskSources() []string { return []string{LeadQualifyTaskSource, FirstMeetingPrepSource} }

// InternalSourceSystems lists the exact reserved identities, sorted. It is the
// one place that knows the membership, so the refusal message and any census
// over it read the same set rather than two copies that can drift.
func InternalSourceSystems() []string {
	names := make([]string, 0, len(internalSourceSystems))
	for name := range internalSourceSystems {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// internalSourceSystemList names the reserved identities for a refusal. Derived
// rather than written out again: a fourth identity must not be addable without
// the refusal naming it.
func internalSourceSystemList() string {
	return strings.Join(InternalSourceSystems(), ", ")
}

// ReservedError refuses a client write into the importer's namespace,
// naming the field it arrived on. One type rather than one per module:
// the rule is a single invariant — no client-facing path may write this
// namespace — and three copies of it would be three places for the next
// provenance field to be forgotten.
type ReservedError struct{ Field, Value string }

func (e *ReservedError) Error() string {
	return e.Field + " " + e.Value + " is reserved for internal writes; omit it or choose ordinary provenance outside the " + ReservedSourceSystemPrefix + " namespace and " + internalSourceSystemList()
}

// FieldFault states the refusal as caller-fixable, which is how it
// reaches every surface — the HTTP mapper and the MCP tool surface both
// read this rather than each module restating it.
func (e *ReservedError) FieldFault() (field, code, message string) {
	return e.Field, "reserved_source_system", e.Error()
}

// ImporterNamespace reports whether a source system sits in the importer's
// prefix, and nothing else.
//
// Narrower than ReservedSourceSystem on purpose: that one also holds the exact
// internal identities (internalSourceSystems), which no import may spell. The
// door that admits a declared importer asks this, so admitting an importer
// never admits one of them.
func ImporterNamespace(sourceSystem string) bool {
	return strings.HasPrefix(sourceSystem, ReservedSourceSystemPrefix)
}

// DisplaySourceSystem renders a source system for a reader.
//
// author.via is set verbatim from the column, so an imported row would
// otherwise read "Logged in mirror:hubspot by …". The prefix is machinery for
// the replay key, not something a reader should ever see.
func DisplaySourceSystem(sourceSystem string) string {
	return strings.TrimPrefix(sourceSystem, ReservedSourceSystemPrefix)
}

// DisplayVia is DisplaySourceSystem over the nullable column, for the four
// record reads that project author.via straight out of it.
//
// Here rather than four identical locals in four modules: the stripping rule
// belongs to the namespace, and a fifth read added later gets it by calling
// this rather than by remembering that it exists.
func DisplayVia(sourceSystem *string) *string {
	if sourceSystem == nil {
		return nil
	}
	shown := DisplaySourceSystem(*sourceSystem)
	return &shown
}

// csvImportConnector is the connector segment the CSV importer writes after the
// reserved prefix. The importer's own name for it is migration.ConnectorCSV; a
// test in compose holds the two together.
const csvImportConnector = "csv"

// ImportedFrom answers where an imported row came from: nil when no import
// wrote it, else the name of the source the import was run for. An empty name is
// an import that was given none. A CSV run is named by its source name, so
// `mirror:csv:bundle` reads `bundle`; another connector reads as itself.
//
// One derivation for every record kind an import writes, so the screens agree on
// which rows are imported without each spelling the namespace.
func ImportedFrom(sourceSystem *string) *string {
	if sourceSystem == nil || !ImporterNamespace(*sourceSystem) {
		return nil
	}
	name := DisplaySourceSystem(*sourceSystem)
	if name == csvImportConnector {
		name = ""
	}
	name = strings.TrimPrefix(name, csvImportConnector+":")
	if seated, ok := strings.CutPrefix(name, OwnImportSeatSegment); ok && len(seated) >= seatIDLength {
		name = strings.TrimPrefix(seated[seatIDLength:], ":")
	}
	return &name
}

// OwnImportSeatSegment opens the segment that keeps one seat's own imports in
// a namespace of their own. ImportedFrom drops it, so the screen shows the
// source name the importer typed.
const OwnImportSeatSegment = "seat-"

const seatIDLength = 36

// RefuseWire guards BOTH provenance fields a create wire can carry, in one
// statement so a mapper spends one line rather than two `if err != nil` blocks.
//
// source_system is checked first because it is the field the reserved
// namespace is actually keyed on; a caller sending both reserved values hears
// about that one.
func RefuseWire(source string, sourceSystem *string) error {
	return RefuseWireAdmitting(source, sourceSystem, false)
}

// RefuseWireAdmitting is RefuseWire with the declared importer's door: when
// importer is true, a source_system inside the mirror: namespace passes. The
// exact internal identities stay refused for the importer too, and
// `source` is nobody's to forge. Whether the caller IS a declared importer is
// decided at the HTTP handler (auth.DeclaredImporter) and nowhere else.
func RefuseWireAdmitting(source string, sourceSystem *string, importer bool) error {
	if sourceSystem != nil && (!importer || !ImporterNamespace(*sourceSystem)) {
		if err := Refuse("source_system", *sourceSystem); err != nil {
			return err
		}
	}
	return RefuseSource(source)
}

// Refuse guards ONE provenance field on a create wire. The flip stamps
// its own writes inside this namespace and reads them back to recognize
// records a crashed attempt landed, which is safe only while nothing
// else can spell the prefix.
func Refuse(field, value string) error {
	if ReservedSourceSystem(value) {
		return &ReservedError{Field: field, Value: value}
	}
	return nil
}
