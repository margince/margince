// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// What happened to an outbound message, for the row that shows it.
//
// The timeline carried DIRECTION and nothing else, which reads as a delivery
// state and is not one: a message parked because the channel refused its files,
// because the recipient blocked the bot, or because the credential was rejected
// rendered exactly like one the provider confirmed. The delivery row knew
// better the whole time and none of it reached the screen.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/deliveryreason"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
)

// DeliveryState is one message's delivery.
//
// Status and bounce are two fields because the row keeps them apart: a bounce
// is a later fact about a send the provider DID accept, so the status stays
// `sent` and the return is recorded beside it. Collapsing them here would lose
// the distinction the screen needs.
type DeliveryState struct {
	HandSentActivity *ids.UUID
	HandSentProvider *string
	HandSentAt       *time.Time
	Chat             bool
	CanRetryDelivery bool
	Status           string
	Reason           *string
	SentAt           *time.Time
	BouncedAt        *time.Time
	BounceReason     *string
	// Files is what the message was staged with, read back from the snapshot
	// the send wrote — never the live attachment list, which archiving a
	// document later rewrites.
	Files []OutboundFile
	// Controller marks a mail sent through the installation's own relay, and
	// FromAddress is the address it records.
	Controller  bool
	FromAddress *string
	// CanSendAgain is the one rule platform/mailresend states, read here so the
	// timeline cannot contradict the Worklist row for the same message.
	CanSendAgain bool
}

// spokenDeliverySQL selects the send that answers for the mail on the activity
// alias. A delivered Send again of it answers when one exists. Otherwise its
// own send does. A repeat still on its way, or refused too, leaves the first send answering.
func spokenDeliverySQL(activity string) string {
	return `SELECT spoken.* FROM comms_outbound own
	  JOIN comms_outbound spoken ON spoken.id = own.id
	    OR (spoken.resent_from = own.id AND spoken.bounced_at IS NULL AND ` + storekit.ProviderAcceptedSQL("spoken") + `)
	 WHERE own.activity_id = ` + activity + `.id
	 ORDER BY spoken.id = own.id LIMIT 1`
}

// undeliveredSQL holds for a mail on the activity alias that never reached
// them. Its answering send was parked before the provider took it, or it came
// back hard from its only addressee. A transmitted park, a soft bounce and mail
// logged by hand do not hold. Another addressee's copy still arrived.
func undeliveredSQL(activity string) string {
	return "(" + deliveryIssueSQL(activity, "") + ") IS NOT NULL"
}

// deliveryIssueSQL distinguishes a send the provider never took from a hard
// bounce. A successful resend replaces the original failure.
// Home needs positive evidence before calling a parked message unsent.
// Other readers only need to know whether to stop waiting for a reply.
const confirmedPark = ` AND undelivered.inflight_at IS NULL
      AND undelivered.reason IS DISTINCT FROM 'sent_by_hand'
      AND undelivered.sent_by_hand_activity_id IS NULL`

var parkedWithoutReceipt = `undelivered.status = 'parked' AND undelivered.sent_at IS NULL
      AND NOT ` + storekit.ProviderAcceptedSQL("undelivered")

func deliveryIssueSQL(activity, parkCondition string) string {
	return `SELECT CASE
    WHEN ` + parkedWithoutReceipt + parkCondition + ` THEN 'unsent'
    WHEN undelivered.bounce_kind = 'hard' AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements_text(
      undelivered.recipients || coalesce(undelivered.cc, '[]') || coalesce(undelivered.bcc, '[]')) reached
      WHERE lower(btrim(reached)) IS DISTINCT FROM lower(btrim(undelivered.bounce_recipient))) THEN 'bounced'
    END FROM (` + spokenDeliverySQL(activity) + `) undelivered`
}

// bouncedFromContactSQL holds for a mail on the activity alias whose answering
// send came back hard from the contact. The bounced address was the only one of
// theirs it went to.
func bouncedFromContactSQL(activity, contact string) string {
	return `EXISTS (SELECT 1 FROM (` + spokenDeliverySQL(activity) + `) refused
	  JOIN contact_email refusing ON refusing.contact_id = ` + contact + `
	   AND refusing.email = lower(btrim(refused.bounce_recipient))
	 WHERE refused.bounce_kind = 'hard'
	   AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements_text(
	         refused.recipients || coalesce(refused.cc, '[]') || coalesce(refused.bcc, '[]')) reached
	         JOIN contact_email held ON held.contact_id = ` + contact + ` AND held.email = lower(btrim(reached))
	        WHERE held.email <> refusing.email))`
}

// applyEmailStates stamps onto the email rows of a page what happened to
// each message.
//
// It does not decide which rows may carry one. emailIDsOf does, and a row it
// left out has no entry here and so is told nothing — which is why the two are
// separate: a withheld summary has had its content stripped, and "this message
// you may not read was parked because the recipient blocked us" is that content
// in smaller print. That rule governs every fact a page picks up, so it sits
// where the ids are chosen rather than being restated for each one.
//
// The timeline page and the single-message presentation both reach the delivery
// through here, the latter as a page of one.
func applyEmailStates(page []commonapi.Activity, states map[ids.UUID]EmailRowState) {
	for i := range page {
		summary := page[i].EmailSummary
		if summary == nil {
			continue
		}
		state, known := states[ids.UUID(page[i].Id)]
		summary.Delivery = contractDelivery(state.Delivery, known && state.Delivery.Status != "")
		page[i].ControllerSend = ControllerSendOf(state.Delivery.Controller, state.Delivery.FromAddress)
		if known {
			summary.Move = state.Move
			summary.RequestHasReminder = &state.RequestHasReminder
			summary.OurReply = state.OurReply
		}
	}
}

// withEmailStateOn fills in what happened to ONE message.
//
// A page of one, so which rows may carry a delivery is decided where the
// timeline decides it. Not WithEmailRowFacts: the single-message read already
// has the attachments in hand, and counting them again would be a statement
// for a number that caller can see.
//
// It answers the message's controller-send mark, read with its delivery.
func withEmailStateOn(
	ctx context.Context, tx pgx.Tx, id openapi_types.UUID, summary *commonapi.EmailSummary, asOf time.Time,
) (*commonapi.ControllerSend, error) {
	row := []commonapi.Activity{{Id: id, EmailSummary: summary}}
	states, err := EmailStatesFor(ctx, tx, emailIDsOf(row), asOf)
	if err != nil {
		return nil, err
	}
	applyEmailStates(row, states)
	return row[0].ControllerSend, nil
}

// contractDelivery renders one delivery for the wire, or nil when the message
// has none to report.
//
// A bounce outranks the status it sits on: the provider accepted the message,
// so the row says `sent`, and the receiving system handed it straight back.
// Showing `sent` there tells a rep their mail arrived.
//
// The reason travels only with a state that has one and the instant only with
// `sent`, because each is meaningless beside the others: a reason on a sent
// message would be the last park it recovered from, and a delivered_at on a
// parked one is the attempt that failed.
func contractDelivery(state DeliveryState, known bool) *commonapi.EmailDelivery {
	if !known {
		return nil
	}
	out := commonapi.EmailDelivery{
		State: commonapi.EmailDeliveryState(state.Status),
		Files: contractDeliveryFiles(state.Files),
	}
	sendAgain := state.CanSendAgain
	out.CanSendAgain = &sendAgain
	switch {
	case state.BouncedAt != nil:
		out.State = commonapi.EmailDeliveryStateBounced
		out.Reason = state.BounceReason
		out.ReasonCode = optional.NonEmpty(bounceReasonCode(state))
	case out.State == commonapi.EmailDeliveryStateParked:
		out.Reason = state.Reason
		out.ReasonCode = optional.NonEmpty(deliveryreason.Code(optional.OrEmpty(state.Reason)))
		if out.ReasonCode != nil && *out.ReasonCode == deliveryreason.SentByHand {
			out.SentByHandActivityId = (*openapi_types.UUID)(state.HandSentActivity)
			out.SentByHandProvider = state.HandSentProvider
			out.SentByHandAt = state.HandSentAt
			out.CanRetryDelivery = &state.CanRetryDelivery
		}
	case out.State == commonapi.EmailDeliveryStateSent:
		out.DeliveredAt = state.SentAt
	}
	return &out
}

// bounceReasonCode names why a sent message came back. Only a chat bounce's
// reason is read for a code, since a mail server's words may match a phrase.
func bounceReasonCode(state DeliveryState) string {
	if !state.Chat {
		return deliveryreason.Bounced
	}
	if code := deliveryreason.Code(optional.OrEmpty(state.BounceReason)); code != deliveryreason.Unknown {
		return code
	}
	return deliveryreason.Bounced
}

// contractDeliveryFiles renders the staged snapshot for the wire.
//
// Always a slice, never nil: "this message carried nothing" and "this row does
// not say what it carried" are the same answer here, because every delivery row
// records its attachments and an empty array is what the column holds when
// there were none.
func contractDeliveryFiles(files []OutboundFile) *[]commonapi.EmailDeliveryFile {
	out := make([]commonapi.EmailDeliveryFile, 0, len(files))
	for _, file := range files {
		rendered := commonapi.EmailDeliveryFile{Filename: file.Filename}
		if file.ContentType != "" {
			rendered.ContentType = &file.ContentType
		}
		if file.ByteSize != 0 {
			rendered.ByteSize = &file.ByteSize
		}
		out = append(out, rendered)
	}
	return &out
}

// withMessageDeliveries stamps on each readable chat message the send that
// carried it, read and rendered as a mail's is. A message captured from the
// chat has no send of ours and gets none.
func withMessageDeliveries(ctx context.Context, tx pgx.Tx, page []commonapi.Activity) error {
	messages := messageIDsOf(page)
	if len(messages) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT a.id, `+storekit.DeliveryStatusSQL("delivery")+`, delivery.reason, delivery.sent_at,
	 delivery.bounced_at, delivery.bounce_reason, coalesce(delivery.attachments, '[]'::jsonb)
	 FROM activity a JOIN LATERAL (`+spokenDeliverySQL("a")+`) delivery ON true
	 WHERE a.id = ANY($1) AND a.restricted_at IS NULL`, messages)
	if err != nil {
		return fmt.Errorf("activities: reading what became of each chat message sent: %w", err)
	}
	states := map[ids.UUID]DeliveryState{}
	for rows.Next() {
		var id ids.UUID
		state := DeliveryState{Chat: true}
		if err := rows.Scan(&id, &state.Status, &state.Reason, &state.SentAt,
			&state.BouncedAt, &state.BounceReason, &state.Files); err != nil {
			rows.Close()
			return fmt.Errorf("activities: reading what became of each chat message sent: %w", err)
		}
		states[id] = state
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("activities: reading what became of each chat message sent: %w", err)
	}
	for i := range page {
		if state, ok := states[ids.UUID(page[i].Id)]; ok {
			page[i].MessageDelivery = contractDelivery(state, true)
		}
	}
	return nil
}
