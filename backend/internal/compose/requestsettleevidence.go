// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// settleEvidence is what the model judges a request on: the request and the
// messages of its thread that followed, and our answers from outside the
// thread, each once, in time order and cut to settleThreadMessages.
//
// The window keeps the request, the newest answer and then the NEWEST of the
// rest. The verdict is recorded through the newest answer, and the prompt's own
// rules turn on what came after our reply, a re-ask above all, so it is the
// middle of a long exchange that is left out. A request whose newest answer can
// no longer be read under these filters is not judged (nil).
func settleEvidence(ctx context.Context, tx pgx.Tx, request activities.RepliedRequest,
	asOf time.Time,
) ([]threadMessage, error) {
	messages, err := requestEvidenceHead(ctx, tx, request, asOf)
	// The request leads the evidence or nothing is judged: narrowed since the
	// candidate read, it is gone from the window, and the first reply would be
	// read as the ask.
	if err != nil || len(messages) == 0 || messages[0].ID != request.RequestID {
		return nil, err
	}
	answers, err := activities.OffThreadAnswersTx(ctx, tx, request.RequestID, asOf,
		extractBodyLimit, settleEvidenceFetch)
	if err != nil {
		return nil, fmt.Errorf("request settle: reading the answers off the thread: %w", err)
	}
	seen := make(map[ids.UUID]bool, len(messages)+len(answers))
	for _, message := range messages {
		seen[message.ID] = true
	}
	for _, answer := range answers {
		if seen[answer.ID] {
			continue
		}
		seen[answer.ID] = true
		message := threadMessage{
			ID: answer.ID, Direction: string(crmcontracts.ActivityDirectionOutbound), Subject: answer.Subject,
			Body: answer.Body, At: answer.At, OffThread: answer.Kind, Incomplete: answer.Incomplete,
		}
		if answer.SameThread {
			message.OffThread = ""
		}
		messages = append(messages, message)
	}
	if !seen[request.NewestAnswerID] {
		newest, err := conversationRows(ctx, tx, request.RequestID, request.CounterpartyEmail, asOf,
			&request.NewestAnswerID, 1)
		if err != nil || len(newest) == 0 {
			return nil, err
		}
		messages = append(messages, newest...)
	}
	// A message read only in part may be the re-ask or the withdrawal the
	// verdict turns on, so a conversation holding one is not judged.
	if slices.ContainsFunc(messages, func(message threadMessage) bool { return message.Incomplete }) {
		return nil, nil
	}
	inTimeOrder(messages)
	messages = windowKeeping(messages, request.NewestAnswerID, settleThreadMessages)
	messageIDs := make([]ids.UUID, len(messages))
	for i, message := range messages {
		messageIDs[i] = message.ID
	}
	files, err := activities.AttachmentNamesFor(ctx, tx, messageIDs)
	if err != nil {
		return nil, err
	}
	for i := range messages {
		messages[i].Attachments = files[messages[i].ID]
	}
	return messages, nil
}

// settleEvidenceFetch is how much of each evidence read the window chooses
// from: enough that its newest messages are among them on any exchange a
// window could hold.
const settleEvidenceFetch = 4 * settleThreadMessages

// inTimeOrder sorts messages by (time, id) after the request, which stays
// first: the order the thread read itself keeps, so a tie reads the same way
// on every pass.
func inTimeOrder(messages []threadMessage) {
	if len(messages) < 2 {
		return
	}
	rest := messages[1:]
	sort.SliceStable(rest, func(i, j int) bool {
		if rest[i].At.Equal(rest[j].At) {
			return rest[i].ID.String() < rest[j].ID.String()
		}
		return rest[i].At.Before(rest[j].At)
	})
}

// windowKeeping cuts messages, request first and the rest in time order, to
// size: the request, the message keep names, and the newest of the others,
// still in time order.
func windowKeeping(messages []threadMessage, keep ids.UUID, size int) []threadMessage {
	if len(messages) <= size {
		return messages
	}
	kept := map[int]bool{0: true}
	room := size - 1
	for i := 1; i < len(messages); i++ {
		if messages[i].ID == keep {
			kept[i] = true
			room--
		}
	}
	for i := len(messages) - 1; i > 0 && room > 0; i-- {
		if !kept[i] {
			kept[i] = true
			room--
		}
	}
	out := make([]threadMessage, 0, size)
	for i, message := range messages {
		if kept[i] {
			out = append(out, message)
		}
	}
	return out
}

// requestEvidenceHead is the request and the messages of its own conversation.
// A mail request reads its thread. A request the buyer made aloud has no thread.
// Its ask, as the transcript stated it, leads as the buyer's first message, and
// the buyer's later mail follows. The prompt reads both as it reads a thread.
func requestEvidenceHead(ctx context.Context, tx pgx.Tx, request activities.RepliedRequest, asOf time.Time) ([]threadMessage, error) {
	spoken, isSpoken, err := activities.SpokenConversationTx(ctx, tx, request.RequestID, asOf, extractBodyLimit, settleEvidenceFetch)
	if err != nil {
		return nil, err
	}
	if !isSpoken {
		return conversationRows(ctx, tx, request.RequestID, request.CounterpartyEmail, asOf, nil, settleEvidenceFetch)
	}
	inbound := string(crmcontracts.ActivityDirectionInbound)
	out := []threadMessage{{ID: request.RequestID, Direction: inbound, Subject: spoken.Subject, Body: spoken.Ask, At: spoken.At}}
	for _, reply := range spoken.Replies {
		out = append(out, threadMessage{ID: reply.ID, Direction: inbound, Subject: reply.Subject, Body: reply.Body, At: reply.At, Incomplete: reply.Incomplete})
	}
	return out, nil
}
