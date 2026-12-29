// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/salutation"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/mailquote"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
)

func insertLoggedActivityRow(ctx context.Context, tx pgx.Tx, in LogActivityInput, by string, assignee, host *ids.UserID) (ids.ActivityID, time.Time, error) {
	if !in.productRaw {
		if err := refuseReservedRaw(in.Raw); err != nil {
			return ids.ActivityID{}, time.Time{}, err
		}
	}
	// After every link is settled, inherited ones included.
	if err := checkLoggedMark(ctx, in); err != nil {
		return ids.ActivityID{}, time.Time{}, err
	}
	id := ids.New[ids.ActivityKind]()
	origin := in.Origin
	if origin == "" {
		origin = OriginHuman
	}
	counterparty, entity, err := prepareLoggedCorrespondence(ctx, tx, in, host)
	if err != nil {
		return ids.ActivityID{}, time.Time{}, err
	}
	if in.ThreadKey == "" && in.ownThread {
		in.ThreadKey = ownThreadKey(id.UUID)
	}
	authorCols, authorHolders, args := storekit.AuthorInsertFragments(in.Author, []any{
		// NULLIF on channel_provider: the column FKs into channel_provider, and
		// '' names no provider, so anything without a transport stores NULL.
		id, in.Kind, in.ChannelProvider, in.Subject, in.Body, in.OccurredAt, in.Direction, in.MeetingStatus,
		in.DueAt, in.RemindAt, assignee, host, in.ClaimsHostSlot, in.SourceSystem, in.SourceID, in.Source, by,
		in.ThreadKey, counterparty, in.CounterpartyOutboundAttested, origin,
		in.sourceActivity(), in.Raw, in.DurationSeconds, loggedSenderIsMachine(in), in.DueHasTime, in.CallOutcome,
		in.TaskType,
	})
	args = append(args, entity)
	entityHolder := storekit.SQLf("$%d", len(args))
	args = append(args, mailquote.OwnEnd(in.Kind, optional.OrEmpty(in.Subject), in.Body))
	ownEndHolder := storekit.SQLf(", $%d", len(args))
	args = append(args, salutation.ClosesThread(in.Kind, optional.OrEmpty(in.Direction), optional.OrEmpty(in.Subject), in.Body))
	ownEndHolder += storekit.SQLf(", $%d", len(args))
	args = append(args, orWallClock(in.recordedAt))
	undated := occurredday.UndatedSQL(storekit.SQLf("$%d", len(args)))
	args = append(args, pickedWall(in.DueIntent), pickedZone(in.DueIntent), pickedWall(in.RemindIntent), pickedZone(in.RemindIntent), pickedWall(in.MeetingIntent), pickedZone(in.MeetingIntent))
	timeHolders := storekit.SQLf(",$%d::text::timestamp,$%d,$%d::text::timestamp,$%d,$%d::text::timestamp,$%d", len(args)-5, len(args)-4, len(args)-3, len(args)-2, len(args)-1, len(args))
	systemCol, systemHolder, args := systemTextInsert(ctx, in, args)
	precisionCol, precisionHolder, args := precisionInsertFragment(in.OccurredPrecision, args)
	languageCol, languageHolder, args := languageInsertFragment(in, args)
	assistedCol, assistedHolder, args := aiAssistedInsertFragment(in.AIAssisted, args)
	cfCols, cfHolders, args, err := storekit.InsertFragmentsIn(ctx, tx, in.customColumns, in.CustomFields, args)
	if err != nil {
		return ids.ActivityID{}, time.Time{}, err
	}
	// An undated activity has happened both for now() and for the store's clock.
	var occurredAt time.Time
	args = append(args, in.businessChatLink, in.businessChatCustomerKeys)
	businessChatHolder := storekit.SQLf(", $%d, $%d", len(args)-1, len(args))
	err = tx.QueryRow(ctx,
		`INSERT INTO activity (id, kind, channel_provider, subject, body, occurred_at, direction, meeting_status,
		                       due_at, remind_at, assignee_id, host_user_id, claims_host_slot, booking_interval_exact, source_system, source_id, source, captured_by,
		                       thread_key, counterparty_email, counterparty_outbound_attested, origin,
		                       source_activity_id, raw, duration_seconds, sender_is_machine, due_has_time, call_outcome, task_type`+authorCols+`, legal_entity_id, body_own_end, closes_thread`+precisionCol+languageCol+assistedCol+systemCol+cfCols+`, due_wall, due_zone, remind_wall, remind_zone, meeting_wall, meeting_zone, business_chat_link_id, business_chat_customer_keys)
		 VALUES ($1, $2, NULLIF($3, ''), $4, $5, coalesce($6, `+undated+`), $7, $8, $9, $10, $11, $12, $13, $13, $14, $15, $16, $17, NULLIF($18, ''),
		         NULLIF($19, ''), $20, $21, $22, $23, $24, $25, $26, $27, $28`+authorHolders+`, `+entityHolder+ownEndHolder+precisionHolder+languageHolder+assistedHolder+systemHolder+cfHolders+timeHolders+businessChatHolder+`) RETURNING occurred_at`,
		args...).Scan(&occurredAt)
	if err != nil {
		if storekit.IsUniqueViolation(err) {
			return ids.ActivityID{}, time.Time{}, apperrors.ErrConflict
		}
		return ids.ActivityID{}, time.Time{}, err
	}

	return id, occurredAt, nil
}

// Satellites and the first meeting transition commit with the activity row.
func writeActivitySatellites(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID, in LogActivityInput,
	occurredAt time.Time, by string,
) error {
	if err := insertActivityLinks(ctx, tx, id, in, in.inheritedProject); err != nil {
		return err
	}
	// After the links lock the reach in order: a share lock taken first would
	// need an upgrade there, and two such writes would deadlock.
	if err := ensureMarkTarget(ctx, tx, in.AIAssistedOn); err != nil {
		return err
	}
	// The guests come first, because a held transition keeps the seats credited
	// when it is recorded. Link admission already checked their parent visibility.
	if err := stampLoggedParticipants(ctx, tx, id, in); err != nil {
		return err
	}
	// The first transition, where this capture named a status. A meeting
	// arrives `booked` far more often than not, and that booking is the fact
	// every "how many did we book this period" question counts.
	if err := recordMeetingTransition(ctx, tx, meetingTransition{
		RecordedAt:   in.recordedAt,
		ActivityID:   id,
		Status:       optional.OrEmpty(in.MeetingStatus),
		Scheduled:    scheduledAs(occurredAt, storedPrecision(in.OccurredPrecision)),
		SourceSystem: in.SourceSystem,
		SourceID:     in.SourceID,
	}); err != nil {
		return err
	}
	if err := recordImportedProvenance(ctx, tx, id, in, by); err != nil {
		return err
	}
	return recordInitialActivity(ctx, tx, id, in)
}

func logActivityInTx(ctx context.Context, tx pgx.Tx, in LogActivityInput) (commonapi.Activity, bool, error) {
	if err := prepareLoggedActivity(ctx, tx, &in); err != nil {
		return commonapi.Activity{}, false, err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return commonapi.Activity{}, false, err
	}
	assignee, err := checkedTaskAssignee(ctx, tx, in)
	if err != nil {
		return commonapi.Activity{}, false, err
	}
	host := meetingHost(ctx, in)

	if landed, found, err := landedBefore(ctx, tx, &in); err != nil || found {
		return landed, false, err
	}
	if err := refuseLoggedOutcomeBeforeStart(ctx, tx, in); err != nil {
		return commonapi.Activity{}, false, err
	}
	if err := refuseLoggedAhead(ctx, tx, in); err != nil {
		return commonapi.Activity{}, false, err
	}
	// Refused before the filing below probes each link.
	if len(in.Links) > maxActivityLinks {
		return commonapi.Activity{}, false, &TooManyLinksError{Count: len(in.Links)}
	}
	if err := applyLoggedDealFiling(ctx, tx, &in); err != nil {
		return commonapi.Activity{}, false, err
	}
	if err := inheritDealProject(ctx, tx, &in); err != nil {
		return commonapi.Activity{}, false, err
	}

	id, occurredAt, err := insertLoggedActivityRow(ctx, tx, in, by, assignee, host)
	if err != nil {
		return commonapi.Activity{}, false, err
	}

	if err := writeActivitySatellites(ctx, tx, id, in, occurredAt.UTC(), by); err != nil {
		return commonapi.Activity{}, false, err
	}
	out, err := readActivityAt(ctx, tx, id, storekit.LiveOnly, orWallClock(in.recordedAt))
	if err != nil {
		return commonapi.Activity{}, false, err
	}
	// After the answer is read: a message that joins a hidden thread is hidden
	// itself, and the ordinary read above would no longer find it.
	if err := inheritHiddenThread(ctx, tx, id, in); err != nil {
		return commonapi.Activity{}, false, err
	}
	return out, true, nil
}

// landedBefore finds the row an earlier write already landed for this log: a
// replayed request, a scheduled run's note, or a message the inbox recognized.
func landedBefore(ctx context.Context, tx pgx.Tx, in *LogActivityInput) (commonapi.Activity, bool, error) {
	if replayed, found, err := replayLanding(ctx, tx, *in); err != nil || found {
		return replayed, found, err
	}
	if prior, found, err := scheduledRunNoteLanding(ctx, tx, in); err != nil || found {
		return prior, found, err
	}
	return recognizedMessage(ctx, tx, *in)
}

// aiAssistedInsertFragment stamps a row whose words a model rewrote; every
// other row keeps the column's false default.
func aiAssistedInsertFragment(assisted bool, base []any) (col, holder string, args []any) {
	if !assisted {
		return "", "", base
	}
	args = append(append(make([]any, 0, len(base)+1), base...), true)
	return ", ai_assisted", storekit.SQLf(", $%d", len(args)), args
}
