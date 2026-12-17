// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package relstrength

// Whether a human wrote an activity, or a system sent it. Every exchange
// reader asks this through InteractionCountsSQL. The facts are the ones
// capture stores on the row. A row with none of them counts, so mail of
// unknown provenance is never dropped without proof.

import (
	"fmt"
	"slices"

	"github.com/margince/margince/backend/internal/shared/kernel/mailsubject"
)

// AutomaticKind names what sent an activity no human wrote. Empty means a
// human wrote it.
type AutomaticKind string

// The automatic kinds, in the order Automatic checks them.
const (
	// AutomaticProduct is a row the product wrote itself: its own mail to a
	// contact, or work it filed about a record.
	AutomaticProduct AutomaticKind = "product"
	// AutomaticCalendar is a mail carrying a calendar method: an invitation, a
	// response to one, or a cancellation.
	AutomaticCalendar AutomaticKind = "calendar"
	// AutomaticSendingSystem is mail whose sender is a sending system: a
	// file-share notice, a notification, a delivery report.
	AutomaticSendingSystem AutomaticKind = "sending_system"
	// AutomaticBulk is mail that carried a List-Unsubscribe header: a
	// newsletter or a campaign, sent to a list rather than written to one contact.
	AutomaticBulk AutomaticKind = "bulk"
)

// AutomaticKinds lists every automatic kind, for the contract enum check.
func AutomaticKinds() []AutomaticKind {
	return []AutomaticKind{AutomaticProduct, AutomaticCalendar, AutomaticSendingSystem, AutomaticBulk}
}

// systemOrigins are the activity origins that mean the product wrote the row.
var systemOrigins = []string{"system_remediation", "system_notice"}

const kindEmail = "email"

// Evidence is what capture stored about who sent one activity row.
type Evidence struct {
	Kind            string
	Origin          string
	CalendarMethod  string
	SenderIsMachine bool
	BulkMail        bool
}

// Automatic is WrittenByHumanSQL for a reader holding the row in Go, naming
// the reason instead of answering a bool.
func (e Evidence) Automatic() AutomaticKind {
	switch {
	case slices.Contains(systemOrigins, e.Origin):
		return AutomaticProduct
	case e.Kind != kindEmail:
		return ""
	case e.CalendarMethod != "":
		return AutomaticCalendar
	case e.SenderIsMachine:
		return AutomaticSendingSystem
	case e.BulkMail:
		return AutomaticBulk
	}
	return ""
}

// OriginIsEngagementSQL admits a row the product did not write itself. The
// recency readers reach it through auth.OriginIsEngagement.
func OriginIsEngagementSQL(alias string) string {
	return alias + ".origin NOT IN (" + sqlList(systemOrigins) + ")"
}

// SendingSystemSQL is Automatic naming AutomaticSendingSystem, over the stored
// columns of activity alias.
func SendingSystemSQL(alias string) string {
	return "(" + OriginIsEngagementSQL(alias) + " AND " + alias + ".kind = '" + kindEmail + "' AND " +
		"coalesce(" + alias + ".calendar_method, '') = '' AND " + alias + ".sender_is_machine)"
}

// WrittenByHumanSQL admits an activity row a human wrote to the other side. A
// call, meeting or chat message passes unless the product wrote it. An email
// also needs no calendar method and a sender that is not a sending system. It
// carries no List-Unsubscribe header (BulkMailSQL) and is no forward to self
// (ForwardToSelfSQL).
func WrittenByHumanSQL(alias string) string {
	return "(" + OriginIsEngagementSQL(alias) + " AND NOT " + BulkMailSQL(alias) + " AND NOT " + ForwardToSelfSQL(alias) +
		" AND (" + alias + ".kind <> '" + kindEmail + "' OR (NOT " + alias + ".sender_is_machine AND " + alias + ".calendar_method IS NULL)))"
}

// ForwardToSelfSQL admits mail a seat forwarded to their own address. It is
// filed under the customer it carries, but nobody wrote to or heard from them.
// So no reply, waiting or engagement reader may count it. Evidence.Automatic
// does not name it: a human did write it.
func ForwardToSelfSQL(alias string) string {
	return alias + ".forwarded_to_self"
}

// BulkMailSQL admits an email that carried a List-Unsubscribe header
// (AutomaticBulk). The exchange readers and the last-activity clocks both
// refuse it through this one text.
func BulkMailSQL(alias string) string {
	return "(" + alias + ".kind = '" + kindEmail + "' AND " + alias + ".bulk_mail_attested)"
}

// DirectionClockSQL admits a row to a "they last wrote" or "we last wrote"
// clock read at now. The row is customer correspondence written by a human
// that moves the last-activity clock (ExternalActivityCountsSQL).
func DirectionClockSQL(alias, now string) string {
	return "(" + ExternalActivityCountsSQL(alias, now) + " AND " + WrittenByHumanSQL(alias) + ")"
}

// HeardFromSQL admits a row to a "last from them" clock. wrote says they wrote
// it: TheyWroteSQL for one contact, or the same asked of an account's contacts. The
// contact page and the company page both ask it, so they cannot name two days.
func HeardFromSQL(alias, now, wrote string) string {
	return "(" + wrote + " AND " + DirectionClockSQL(alias, now) + ")"
}

// AutomaticReplySQL includes older mail captured before the sender stamp.
func AutomaticReplySQL(alias string) string {
	return inboundNoticeSQL(alias, mailsubject.AutomaticReplyPattern)
}

// DeliveryFailureSQL distinguishes a failed delivery from a buyer's reply.
func DeliveryFailureSQL(alias string) string {
	return inboundNoticeSQL(alias, mailsubject.DeliveryFailurePattern)
}

func inboundNoticeSQL(alias, pattern string) string {
	return fmt.Sprintf(`(%[1]s.kind='email' AND coalesce(%[1]s.direction,'')='inbound' AND coalesce(%[1]s.subject,'') ~ '%[2]s')`, alias, pattern)
}

// LeadMessageSQL includes both mail and messages on a channel.
func LeadMessageSQL(alias string) string {
	return alias + ".kind IN ('email','message')"
}

// InboundMessageSQL includes requests whose classification a person has reviewed.
func InboundMessageSQL(alias string) string {
	return "(" + alias + ".direction = 'inbound' AND " + LeadMessageSQL(alias) + ")"
}

// InboundReplySQL is a reply someone sent us, on the activity row alias.
func InboundReplySQL(alias string) string {
	return "(" + InboundMessageSQL(alias) + " AND " + WrittenByHumanSQL(alias) +
		" AND NOT " + AutomaticReplySQL(alias) + " AND NOT " + DeliveryFailureSQL(alias) + ")"
}
