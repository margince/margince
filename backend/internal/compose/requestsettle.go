// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The model judges whether later conversation evidence fulfills one request.
// An acknowledgement alone cannot settle it; without a configured model it remains owed.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

const (
	// settleBatchSize is how many threads one call judges. Four rather than the
	// owed pass's ten, because a candidate here is a CONVERSATION and not a
	// message: each carries several bodies, and ten of them would push one call
	// past the window the light tier reads well.
	settleBatchSize = 4
	// settleConfidenceFloor: below it the thread is re-asked solo, and below it
	// again the verdict is recorded as unsure — which leaves the request owed,
	// exactly as it was before this pass existed.
	settleConfidenceFloor = 0.7
	// settleCatchUpCap bounds one pass per workspace, for the reason the owed
	// pass states: a shared counter lets one large backlog starve every
	// workspace behind it.
	settleCatchUpCap = 200
	// settleThreadMessages is how much of one conversation reaches the prompt:
	// the request and the messages that followed it, oldest first. Eight rather
	// than the extractor's six because this window starts at a fixed anchor and
	// spends its budget forwards, where that one slides backwards through
	// history and can afford to be smaller.
	settleThreadMessages = 8
)

// settleDeclinedBy is what an UNSURE verdict records as its judge when no model
// judged the conversation: every rung declined it (declinedByTheModels). It
// stands in decided_by, whose other values name a classifier, because that is
// the column saying what reached the verdict — and here nothing did; no model is
// ever served under this name, so the two cannot be confused.
const settleDeclinedBy = "declined"

// settleCandidate is one answered request with the conversation behind it.
type settleCandidate struct {
	Request  activities.RepliedRequest
	Messages []threadMessage
}

// RequestSettler drives the settlement pass for one workspace at a time.
type RequestSettler struct {
	pool  *pgxpool.Pool
	store *activities.Store
	brain completer
	log   *slog.Logger
	// now bounds the candidate read at an instant, and is a field so a test can
	// pin it: the trigger set turns on which reply is newest as of this moment.
	now func() time.Time
}

// NewRequestSettler builds the engine over the pool and one model lane.
//
// The own-domain seam is bound for the reason the owed classifier binds it: the
// candidates are drawn through the waiting queue's own predicates, which
// exclude a colleague's message, and unbound the pass would judge internal mail.
func NewRequestSettler(pool *pgxpool.Pool, brain completer, now func() time.Time, log *slog.Logger) *RequestSettler {
	if now == nil {
		now = time.Now
	}
	db := InstallationDB(pool)
	return &RequestSettler{
		pool: pool,
		store: activities.NewStore(db.Bounded(activities.OwedReadBudget)).WithOwnDomains(
			ownDomainReader{store: capture.NewOwnDomainStore(db)}),
		brain: brain,
		log:   log,
		now:   now,
	}
}

// RunWorkspace judges up to cap answered requests in the installation's workspace.
//
// A budget stop, or no provider bound, ends the pass cleanly: what is judged is
// committed and the rest is simply still unjudged, which the next cycle reads
// again. The pass is bounded by the model calls it makes (sweepCalls), for the
// reason the owed pass gives: a batch where every verdict abstains makes no
// progress by the verdict count and would re-ask the same threads forever.
func (s *RequestSettler) RunWorkspace(ctx context.Context, maxVerdicts int) error {
	if maxVerdicts <= 0 {
		maxVerdicts = settleCatchUpCap
	}
	// No model is needed to see that a verdict's evidence is gone.
	if _, err := s.store.WithdrawLostSettlements(ctx, s.now(), maxVerdicts); err != nil {
		return fmt.Errorf("request settle: withdrawing verdicts whose evidence is gone: %w", err)
	}
	if s.brain == nil {
		return nil
	}
	judged := 0
	calls := newSweepCalls(maxVerdicts, settleBatchSize)
	for judged < maxVerdicts && calls.remain() {
		batch, err := s.candidates(ctx, settleBatchSize)
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		n, err := s.judgeBatch(ctx, batch, calls)
		judged += n
		if sweepPaused(err) {
			s.log.InfoContext(ctx, "request settle: stopping the pass", "judged", judged, "reason", err)
			return nil
		}
		if err != nil {
			return fmt.Errorf("request settle: draining the backlog: %w", err)
		}
		if n == 0 {
			s.log.InfoContext(ctx, "request settle: batch made no progress, moving on")
			return nil
		}
	}
	return nil
}

// candidates reads answered requests and the conversation behind each.
//
// The window starts AT THE REQUEST, which is what the settlement question is
// about: everything before it is a different exchange, and paying a model to
// read years of history to judge one ask would spend the budget on text that
// cannot change the answer.
func (s *RequestSettler) candidates(ctx context.Context, limit int) ([]settleCandidate, error) {
	// ONE instant for the candidate read and the conversation read alike. Two
	// calls to now() would let a message land between them and reach the model
	// as evidence over a trigger set that never saw it.
	asOf := s.now()
	requests, err := s.store.RepliedRequests(ctx, asOf, limit)
	if err != nil {
		return nil, fmt.Errorf("request settle: reading answered requests: %w", err)
	}
	if len(requests) == 0 {
		return nil, nil
	}
	var out []settleCandidate
	err = InstallationDB(s.pool).Tx(ctx, func(tx pgx.Tx) error {
		for _, request := range requests {
			// A request naming no correspondent cannot be bound to one, and an
			// unbound read is the forged-thread window this pass just closed.
			// The selection already refuses these; refused here too, so the
			// window never depends on a predicate in another statement.
			if request.CounterpartyEmail == "" {
				continue
			}
			messages, err := settleEvidence(ctx, tx, request, asOf)
			if err != nil {
				return err
			}
			// A conversation the window cannot read — the thread key is gone, or
			// every message has been narrowed since — is not judged rather than
			// judged on nothing.
			if len(messages) < 2 {
				continue
			}
			out = append(out, settleCandidate{Request: request, Messages: messages})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// requestConversation reads the request and the messages that followed it.
//
// ITS OWN READ, and not signal extraction's window, which was the first attempt
// and was wrong in a way that would have been hard to see. That window takes the
// NEWEST messages of a thread — it walks a long history backwards, which is
// right for "what has this conversation ever stated" — so on a thread with six
// messages after the request, the request itself falls out of the window while
// this prompt goes on saying the first message is the request. The model would
// then read a later exchange, find it answered, and close an ask nobody had
// done. The two callers want opposite ends of the same thread, and one function
// cannot honestly serve both.
//
// So this anchors the request itself, always first, and then reads the NEWEST
// messages after it: a thread past the cap loses its middle, never the
// question and never the last word, which is where a re-ask or the answer the
// verdict is recorded through sits.
//
// asOf bounds it above, the same instant the trigger set used. Without it a
// scheduled send — a message written but not yet delivered — would reach the
// model as though the customer had already read it, and the whole point of the
// bound in the candidate query is that such a message has settled nothing.
func requestConversation(ctx context.Context, tx pgx.Tx, requestID ids.UUID,
	counterparty string, asOf time.Time,
) ([]threadMessage, error) {
	messages, err := conversationRows(ctx, tx, requestID, counterparty, asOf, nil, settleThreadMessages)
	if err != nil {
		return nil, err
	}
	inTimeOrder(messages)
	return messages, nil
}

// conversationRows is requestConversation's read: the request and then the
// NEWEST limit-1 messages after it, or only the one message only names when it
// is set. Rows come back request first and newest next; callers put them in
// time order. After it means activities.SettlementThreadSQL, the rows the completeness check covers.
func conversationRows(ctx context.Context, tx pgx.Tx, requestID ids.UUID,
	counterparty string, asOf time.Time, only *ids.UUID, limit int,
) ([]threadMessage, error) {
	judgeable, err := activities.JudgeableAudienceTx(ctx, tx, "activity")
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT activity.id, coalesce(`+activities.WriterSideSQL("activity", "true")+`, ''), coalesce(activity.subject, ''),
		       coalesce(left(activity.body, $1), ''), activity.occurred_at, NOT `+provenance.MailBodyCompleteSQL("activity")+`
		  FROM activity
		  JOIN activity request ON request.id = $2
		 WHERE activity.thread_key = request.thread_key
		   AND activity.thread_key IS NOT NULL
		   AND activity.kind = request.kind
		   AND activity.channel_provider IS NOT DISTINCT FROM request.channel_provider
		   -- One correspondent, because the thread triple names no one. A
		   -- sender types their own References root, so a stranger who has seen
		   -- one of our Message-IDs can hang a message off another customer's
		   -- conversation; every message of THAT thread would then be read here
		   -- and sent to the model as context for the stranger's request.
		   -- Outbound also has to be attested — the provider's own record of
		   -- having sent it to this address — or a colleague's mail held as a
		   -- copy, the one exception activities.ourOutboundInThisThread makes.
		   AND activity.counterparty_email = $5
		   AND (activity.id = $2 OR `+activities.CapturedInboundSQL("activity")+`
		        OR activity.counterparty_outbound_attested OR activity.sent_by_colleague IS NOT NULL)
		   AND activity.archived_at IS NULL
		   -- Tested HERE too: a thread can be narrowed after the candidate read.
		   AND `+judgeable+`
		   AND `+occurredday.BegunSQL("activity", "$3")+`
		   AND (activity.id = $2 OR `+activities.SettlementThreadSQL("activity", "request")+`)
		   AND ($6::uuid IS NULL OR activity.id = $6)
		 ORDER BY activity.id = $2 DESC, activity.occurred_at DESC, activity.id DESC
		 LIMIT $4`, extractBodyLimit, requestID, asOf, limit, counterparty, only)
	if err != nil {
		return nil, fmt.Errorf("request settle: reading the conversation: %w", err)
	}
	defer rows.Close()
	var out []threadMessage
	for rows.Next() {
		var message threadMessage
		if err := rows.Scan(&message.ID, &message.Direction, &message.Subject,
			&message.Body, &message.At, &message.Incomplete); err != nil {
			return nil, err
		}
		out = append(out, message)
	}
	return out, rows.Err()
}

// judgeBatch judges one batch with ONE model call and commits each verdict.
//
// The per-call commit IS the checkpoint. A thread below the floor is re-asked
// on its own, as a different request from its batch, so the model answers it
// afresh. One still below the floor is recorded UNSURE rather than guessed. The
// request stays owed and the watermark advances. The same conversation is not
// re-read until somebody writes on it again.
func (s *RequestSettler) judgeBatch(ctx context.Context, batch []settleCandidate, calls *sweepCalls) (int, error) {
	if !calls.take() {
		return 0, nil
	}
	verdicts, err := s.ask(ctx, batch)
	if declinedByTheModels(err) || errors.Is(err, ai.ErrSubjectRestricted) {
		return s.judgeEach(ctx, batch, calls)
	}
	if err != nil {
		return 0, err
	}
	byID := map[string]settleCandidate{}
	for _, c := range batch {
		byID[c.Request.RequestID.String()] = c
	}
	judged := 0
	var retry []settleCandidate
	// A conversation with no usable answer is retried alone like a below-floor
	// one. Otherwise bad answers at the front of the queue would starve the rest.
	answered := make(map[string]bool, len(verdicts.results))
	for _, v := range verdicts.results {
		candidate, ok := byID[v.ID]
		if !ok {
			continue // the validator guarantees this; belt and braces
		}
		answered[v.ID] = true
		if v.Confidence < settleConfidenceFloor || !settleRemainderStands(v, batch) {
			retry = append(retry, candidate)
			continue
		}
		if err := s.commit(ctx, candidate, v, verdicts.judge); err != nil {
			return judged, err
		}
		judged++
	}
	for _, c := range batch {
		if !answered[c.Request.RequestID.String()] {
			retry = append(retry, c)
		}
	}
	solo, err := s.judgeEach(ctx, retry, calls)
	return judged + solo, err
}

// judgeEach asks about each conversation in its own call. One still below the
// floor is recorded UNSURE, and so is one every rung declines, judged by
// settleDeclinedBy: either way the request stays owed and is not re-read until
// somebody writes on it again, so the next conversation is asked.
func (s *RequestSettler) judgeEach(ctx context.Context, candidates []settleCandidate, calls *sweepCalls) (int, error) {
	judged := 0
	for _, candidate := range candidates {
		if !calls.take() {
			return judged, nil
		}
		result := settleResult{ID: candidate.Request.RequestID.String(), Verdict: activities.RequestUnsure}
		solo, err := s.ask(ctx, []settleCandidate{candidate})
		switch {
		case declinedByTheModels(err):
			s.log.WarnContext(ctx, "request settle: the models declined one conversation, recorded unsure",
				"request_id", candidate.Request.RequestID, "err", err)
			solo.judge = settleDeclinedBy
		case errors.Is(err, ai.ErrSubjectRestricted):
			// Left unjudged: the conversation is read once the restriction lifts.
			continue
		case err != nil:
			return judged, err
		case len(solo.results) == 1 && solo.results[0].Confidence >= settleConfidenceFloor:
			result = solo.results[0]
		}
		if err := s.commit(ctx, candidate, result, solo.judge); err != nil {
			return judged, err
		}
		judged++
	}
	return judged, nil
}

// commit applies one verdict through the store's single transaction.
func (s *RequestSettler) commit(ctx context.Context, candidate settleCandidate, v settleResult, judge string) error {
	in := activities.RequestSettlementInput{
		Request:    candidate.Request,
		Verdict:    v.Verdict,
		Remaining:  strings.TrimSpace(v.Remaining),
		DueAt:      settleDueDate(v.DueAt),
		Confidence: float64(v.Confidence),
		DecidedBy:  judge,
	}
	if err := s.store.SettleRequest(ctx, in); err != nil {
		return fmt.Errorf("request settle: recording the verdict: %w", err)
	}
	return nil
}

// settleDueDate reads the model's date, or nothing.
//
// A date the model invented is worse than no date: it puts a deadline on
// somebody's task that nobody agreed to. So an unparseable value is dropped
// rather than guessed at, and the task simply stays undated — which is what
// every machine-filed reminder is anyway. A date outside the storable range is
// dropped the same way.
func settleDueDate(value string) *time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if at, err := time.Parse(layout, value); err == nil && datasource.InstantInRange(at) {
			return &at
		}
	}
	return nil
}

// ask makes one structured call for the given conversations.
func (s *RequestSettler) ask(ctx context.Context, batch []settleCandidate) (settleAnswer, error) {
	resp, err := ai.Ask(ctx, s.brain, settleRequest(batch), settleShapeValid(batch))
	if err != nil {
		return settleAnswer{}, err
	}
	var payload settlePayload
	if err := json.Unmarshal([]byte(ai.Unfence(resp.Text)), &payload); err != nil {
		return settleAnswer{}, fmt.Errorf("request settle: unparseable model output: %w", err)
	}
	if msg := validateSettlePayload(payload, batch); msg != "" {
		return settleAnswer{}, fmt.Errorf("request settle: %s", msg)
	}
	return settleAnswer{results: resolveSettleResults(payload, settleRefs(batch)), judge: judgeOf(resp)}, nil
}
