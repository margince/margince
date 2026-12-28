// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// Worklist actions come from the same current rule evaluation as the deal page.

import (
	"context"
	"errors"
	"log/slog"

	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/owedwork"
)

const (
	sourceDealAdvice       = "deal_advice"
	sourceContactEmployers = "contact_employers"
)

// DealMoves checks the same deterministic rules as the record, over batched current facts.
// An absent deal has no verified action to offer; it cannot supply work on its own.
type DealMoves interface {
	CurrentMoves(ctx context.Context, dealIDs []ids.UUID) (map[ids.UUID]dealsapi.DealStatusCardMove, error)
}

// A waiting message has a more specific step than the deal as a whole.
func (s *Service) readingDealMoves(ctx context.Context, queue []briefapi.WorklistItem) *briefapi.WorklistSourceUnavailable {
	defer timeStage(ctx, "deal_moves")()
	if s.dealMoves == nil {
		return nil
	}
	wanted := make([]ids.UUID, 0, len(queue))
	seen := map[ids.UUID]bool{}
	for i := range queue {
		id, ok := needsDealMove(queue[i])
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		wanted = append(wanted, id)
	}
	if len(wanted) == 0 {
		return nil
	}
	var moves map[ids.UUID]dealsapi.DealStatusCardMove
	err := s.degradable(ctx, sourceDealAdvice, laneBudget, func(ctx context.Context) error {
		var err error
		moves, err = s.dealMoves.CurrentMoves(ctx, wanted)
		return err
	})
	if err != nil {
		reason := briefapi.WorklistSourceUnavailableReasonFailed
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			reason = briefapi.WorklistSourceUnavailableReasonWithheld
		}
		rowless := false
		note := &briefapi.WorklistSourceUnavailable{Source: sourceDealAdvice, Reason: reason, ContributesRows: &rowless}
		if reason == briefapi.WorklistSourceUnavailableReasonFailed {
			slog.Log(ctx, laneFailureLevel(ctx), "current deal advice could not be checked", "error", err)
		}
		return note
	}
	for i := range queue {
		id, ok := needsDealMove(queue[i])
		if !ok {
			continue
		}
		decided, found := moves[id]
		if !found {
			continue
		}
		queue[i].Move = worklistMoveOf(decided)
	}
	return nil
}

// needsDealMove answers which deal a row is about, where the row is about a
// deal and carries no step of its own.
func needsDealMove(item briefapi.WorklistItem) (ids.UUID, bool) {
	if (item.Source != sourceBriefItem && item.Source != sourceAtRisk) ||
		item.Move != nil || item.Subject == nil || item.Subject.Type != subjectDeal {
		return ids.UUID{}, false
	}
	return ids.UUID(item.Subject.Id), true
}

// worklistMoveOf carries one decided step onto the wire.
//
// Every verb travels unchanged EXCEPT one, and that exception is the whole of
// this function's judgement. The card spells both mail moves `draft_email` —
// writing to somebody for the first time, and answering a mail nobody replied
// to — because its own surface draws neither as a button and the distinction
// never had to reach a label. This queue does draw them, and it draws them
// differently: `draft_reply` opens the thread, `draft_email` starts one, and
// the contract says in as many words that collapsing the two answers a waiting
// buyer with a fresh message and no thread behind it.
//
// The OPERAND is what tells them apart, and it is not a heuristic. The card's
// arms are exhaustive. unansweredInbound names the mail being answered, so its
// move carries an activity_id. firstOutreach names nobody yet, so its move
// carries no arguments at all. The follow-up after a meeting names the meeting
// and links the contacts it goes to. A `draft_email` with a record and no
// recipients is a reply. One with recipients starts a conversation, so it
// names no record to answer.
//
// Held by: TestAnUnansweredMailReachesTheRowAsAReply and
// TestAMeetingFollowUpReachesTheRowAsAFreshMessage (dealmoves_test.go)
func worklistMoveOf(decided dealsapi.DealStatusCardMove) *commonapi.WorklistMove {
	if reply := decided.FollowUpMove; reply != nil && reply.Basis != nil && decided.BlockedReason == nil &&
		reply.Action == commonapi.WorklistMoveActionDraftReply && reply.Blocker == nil && reply.BlockedReason == nil {
		return reply
	}
	out := &commonapi.WorklistMove{Action: commonapi.WorklistMoveAction(decided.Action), Basis: decided.Basis, MailCoverage: decided.MailCoverage, Recommendation: decided.Recommendation}
	if out.Action == commonapi.WorklistMoveActionBringInManager {
		out.Reason = &decided.Reason
	}
	if decided.Arguments == nil {
		return out
	}
	args := *decided.Arguments
	out.Arguments = &args
	if _, addressed := args["links"]; addressed && out.Action == commonapi.WorklistMoveActionDraftEmail {
		return out
	}
	if id, ok := NamedActivityArgument(args); ok {
		named := openapi_types.UUID(id)
		out.ActivityId = &named
		if out.Action == commonapi.WorklistMoveActionDraftEmail {
			out.Action = commonapi.WorklistMoveActionDraftReply
		}
	}
	return out
}

// NamedActivityArgument shares the current-source gate's parser, including typed operands.
func NamedActivityArgument(args map[string]any) (ids.UUID, bool) {
	return owedwork.ActivityArgument(args)
}
