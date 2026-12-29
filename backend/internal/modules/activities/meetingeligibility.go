// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/meetingoutcome"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// CustomerMeetingSQL shares the customer-link rule between capture and reporting.
// The activity alias must be a compile-time identifier.
func CustomerMeetingSQL(activityAlias string) string {
	return "EXISTS(SELECT 1 FROM activity_link al WHERE al.activity_id=" + activityAlias + ".id AND " + customerLinkSQL + ")"
}

// customerLinkSQL is what makes a link under alias al a customer link.
const customerLinkSQL = "(al.contact_id IS NOT NULL OR al.lead_id IS NOT NULL OR al.company_id IS NOT NULL)"

// OpenMeetingStatusSQL is a meeting under alias a whose result nobody has recorded. NULL counts:
// capture writes calendar events with no status, and dropping them would empty
// the question on a connected calendar. A transcript is the record of a
// meeting, so it never owes an outcome of its own.
const OpenMeetingStatusSQL = "((a.meeting_status IS NULL OR a.meeting_status = 'booked') AND a.source_system IS DISTINCT FROM '" + transcriptSourceSystem + "')"

// appendCustomerMeetingClause narrows a list to customer meetings, counting
// only a customer link whose record this reader may see. A link to a record
// they cannot see would otherwise decide whether the meeting appears, which
// tells them the link is there.
func appendCustomerMeetingClause(ctx context.Context, in ListActivitiesInput, arg func(any) int, where []string) ([]string, error) {
	if !in.CustomerMeetingsOnly {
		return where, nil
	}
	customer, err := customerMeetingClause(ctx, arg)
	if err != nil {
		return nil, err
	}
	return append(where, customer), nil
}

func customerMeetingClause(ctx context.Context, arg func(any) int) (string, error) {
	visible, err := auth.LinkTargetReadableClause(ctx, "al", arg)
	if err != nil {
		return "", err
	}
	if visible == "" {
		visible = scopeUnbounded
	}
	// OFFSET 0 keeps the activity filter ahead of the visibility test when links look empty, as salesLinkSQL does.
	return `a.kind = 'meeting' AND EXISTS (SELECT 1 FROM activity_link al WHERE al.activity_id = a.id
	   AND ` + customerLinkSQL + ` AND (` + visible + `) OFFSET 0)`, nil
}

// appendOutsidePartyClause keeps the meetings with somebody from outside on
// them, when the read asks for WithOutsideParty.
func appendOutsidePartyClause(in ListActivitiesInput, arg func(any) int, where []string) ([]string, error) {
	if in.outsideParty == nil || in.AwaitingOutcomeAsOf != nil {
		return where, nil
	}
	outside, err := in.outsideParty(arg)
	if err != nil {
		return nil, err
	}
	return append(where, outside), nil
}

func appendAwaitingOutcomeClause(ctx context.Context, in ListActivitiesInput, arg func(any) int, where []string) ([]string, error) {
	if in.AwaitingOutcomeAsOf == nil {
		return where, nil
	}
	owed, err := awaitingOutcomeClause(ctx, *in.AwaitingOutcomeAsOf, arg, in.outsideParty)
	if err != nil {
		return nil, err
	}
	return append(where, owed), nil
}

// awaitingOutcomeClause is a live customer meeting with no result recorded that
// took place by asOf and is not travel logistics. The outcome lane filters on it
// and every Activity read stamps it (stampAwaitingOutcome).
func awaitingOutcomeClause(ctx context.Context, asOf time.Time, arg func(any) int, outsideParty func(func(any) int) (string, error)) (string, error) {
	open, tookPlace, err := openCustomerMeeting(ctx, asOf, arg)
	if err != nil {
		return "", err
	}
	if outsideParty == nil {
		return "", errors.New("activities: outcome eligibility needs the outside-party reader")
	}
	outside, err := outsideParty(arg)
	if err != nil {
		return "", err
	}
	travel, err := travelLogisticsClause(ctx, arg)
	if err != nil {
		return "", err
	}
	return "(a.archived_at IS NULL AND " + open + " AND " + tookPlace + " AND " + outside + " AND NOT " + travel + ")", nil
}

// UpcomingMeetingClause is a live customer meeting under alias a with no
// result recorded that has not taken place by asOf. It and
// awaitingOutcomeClause split the open meetings between them.
func UpcomingMeetingClause(ctx context.Context, asOf time.Time, arg func(any) int) (string, error) {
	open, tookPlace, err := openCustomerMeeting(ctx, asOf, arg)
	return "(a.archived_at IS NULL AND " + open + " AND NOT " + tookPlace + ")", err
}

func openCustomerMeeting(ctx context.Context, asOf time.Time, arg func(any) int) (string, string, error) {
	customer, err := customerMeetingClause(ctx, arg)
	if err != nil {
		return "", "", err
	}
	return customer + " AND " + OpenMeetingStatusSQL, occurredday.MeetingTookPlaceSQL("a", sprintf("$%d::timestamptz", arg(asOf))), nil
}

// ReadyForRecap checks the meeting as the authorizer can see it.
func (s *Store) ReadyForRecap(ctx context.Context, id ids.ActivityID, asOf time.Time) (bool, error) {
	rows, _, err := s.ListActivities(ctx, ListActivitiesInput{
		IDs:                  []ids.ActivityID{id},
		CustomerMeetingsOnly: true,
		ReadableOnly:         true,
		WithOutsideParty:     true,
		ConversationAsOf:     &asOf,
	})
	if err != nil || len(rows) == 0 {
		return false, err
	}
	var ready bool
	err = database.WithTx(ctx, s.db.Pool(), func(tx pgx.Tx) error {
		var err error
		ready, err = meetingReadyForRecapTx(ctx, tx, rows[0])
		return err
	})
	return ready, err
}

// meetingReadyForRecapTx is shared by event admission and the recap worker.
// Provider descriptions alone are not rep notes; old body edits need their audit proof.
func meetingReadyForRecapTx(ctx context.Context, tx pgx.Tx, meeting commonapi.Activity) (bool, error) {
	if meeting.SourceSystem != nil && provenance.ImporterNamespace(*meeting.SourceSystem) {
		return false, nil
	}
	if meeting.Kind != commonapi.ActivityKindMeeting || meeting.MeetingStatus == nil || *meeting.MeetingStatus != commonapi.ActivityMeetingStatusHeld {
		return false, nil
	}
	if meeting.MeetingNotes != nil {
		return values.HasVisibleText(*meeting.MeetingNotes), nil
	}
	if !values.HasVisibleText(optional.OrEmpty(meeting.Body)) {
		return false, nil
	}
	if meetingoutcome.LegacyManualNotes(meeting.SourceSystem, meeting.InvitationStatus != nil, meeting.CapturedBy) {
		return true, nil
	}
	var notes bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM audit_log edit
 WHERE edit.entity_type='activity' AND edit.entity_id=@id AND `+meetingBodyAuthoredSQL+`)`, pgx.NamedArgs{"id": ids.UUID(meeting.Id)}).Scan(&notes)
	return notes, err
}

func meetingReadyForRecap(meeting commonapi.Activity) bool {
	return meeting.Kind == commonapi.ActivityKindMeeting && meeting.MeetingStatus != nil &&
		*meeting.MeetingStatus == commonapi.ActivityMeetingStatusHeld && values.HasVisibleText(meetingNotesText(meeting))
}
