// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The commitment signals written before commitments had a rule, read again
// through it.
//
// Such a signal says "a commitment was made" against an account, with the
// model's summary and nothing a claim needs: not the words, not who made it,
// not to whom. Copying it would file an ungrounded claim, which the claim
// writer refuses by design. So its message is read again — the cited message
// and the five before it — and what the reading finds goes through the rule
// like any new commitment. The signal is then settled in the same transaction,
// whatever the reading found, so each is read once and nothing is left open
// that nobody will look at again.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// commitmentDispatchedKey marks, in a commitment signal's audit image, that its
// commitment went through the rule when it was written. A signal without it is
// one the conversion still owes a reading.
const commitmentDispatchedKey = "commitment_dispatched"

// legacyCommitmentsPerPass bounds how many old signals one pass reads, so the
// conversion spends a small share of a pass's model budget and finishes over
// a few passes rather than starving the conversations that are due now.
const legacyCommitmentsPerPass = 10

// legacyCommitment is one signal still owed a reading.
type legacyCommitment struct {
	signal ids.UUID
	cited  ids.UUID
}

// convertLegacyCommitments reads the oldest commitment signals the rule has
// not seen, and reports how many it settled.
func (x *SignalExtractor) convertLegacyCommitments(ctx context.Context) (int, error) {
	var owed []legacyCommitment
	if err := database.WithTx(ctx, x.pool, func(tx pgx.Tx) error {
		var err error
		owed, err = legacyCommitmentsOwed(ctx, tx)
		return err
	}); err != nil {
		return 0, fmt.Errorf("signal extract: reading the commitment signals owed a reading: %w", err)
	}
	settled := 0
	var refused error
	for _, legacy := range owed {
		if stop, cancelled := outOfTime(ctx); stop {
			if cancelled {
				return settled, fmt.Errorf("signal extract: converting old commitment signals: %w", ctx.Err())
			}
			break
		}
		if err := x.convertLegacyCommitment(ctx, legacy); err != nil {
			// A deferral is the WORKSPACE's answer: every signal behind this one
			// meets the same block, so asking again costs the pass and finds nothing.
			//
			// Joined with whatever an earlier signal refused, not substituted for it:
			// a per-signal failure that only ever shows up on passes that then defer
			// is one nobody is told about. IsDeferral reads through the join, so the
			// caller still sees this for what it is.
			if ai.IsDeferral(err) {
				return settled, errors.Join(refused, err)
			}
			// Anything else costs only its own signal. These are read oldest first,
			// so ending the loop leaves the backlog behind one bad record for as
			// long as it is broken; the fault is reported after the rest have run.
			if refused == nil && !errors.Is(err, ai.ErrSubjectRestricted) {
				refused = err
			}
			continue
		}
		settled++
	}
	return settled, refused
}

// convertLegacyCommitment reads one signal's message through the rule and
// settles the signal.
func (x *SignalExtractor) convertLegacyCommitment(ctx context.Context, legacy legacyCommitment) error {
	asOf := x.now()
	var thread settledThread
	if err := database.WithTx(ctx, x.pool, func(tx pgx.Tx) error {
		var err error
		thread, err = legacyThread(ctx, tx, legacy)
		return err
	}); err != nil {
		return err
	}
	var events []extractedEvent
	if len(thread.Messages) > 0 {
		var err error
		readCtx, cancelRead := readDeadline(ctx)
		events, err = x.ask(readCtx, thread)
		cancelRead()
		if err != nil {
			return err
		}
	}
	for _, event := range events {
		if msg := validateEventEvidence(event, thread); msg != "" {
			return fmt.Errorf("%w: %s", errRefusedReading, msg)
		}
	}
	return database.WithTx(ctx, x.pool, func(tx pgx.Tx) error {
		if err := lockPromiseSources(ctx, tx, []ids.UUID{legacy.cited}); err != nil {
			return err
		}
		// Settled FIRST: a human who dismissed the signal while the model was
		// reading has answered it, and what the reading found is not filed.
		moved, err := signals.AcknowledgeTx(ctx, tx, legacy.signal, signals.ResolutionSourceCommitmentRule)
		if err != nil || !moved {
			return err
		}
		for _, event := range events {
			if event.Kind != extractKindCommitment || event.MessageID != legacy.cited.String() ||
				event.Confidence < extractConfidenceFloor {
				continue
			}
			if _, err := x.dispatchCommitment(ctx, tx, thread, event, legacy.cited, asOf); err != nil {
				if errors.Is(err, errRefusedReading) {
					continue
				}
				return err
			}
		}
		return nil
	})
}

// legacyCommitmentsOwed lists the open commitment signals the extractor wrote
// without the rule, oldest first. A signal a human filed is theirs and is left
// alone.
func legacyCommitmentsOwed(ctx context.Context, tx pgx.Tx) ([]legacyCommitment, error) {
	rows, err := tx.Query(ctx, `
		SELECT s.id, cite.activity
		  FROM signal s
		  JOIN LATERAL (
		       SELECT `+storekit.CitedActivityID("item")+` AS activity
		         FROM jsonb_array_elements(s.evidence) item
		        WHERE item->>'source_type' = 'activity'
		        LIMIT 1) cite ON true
		 WHERE s.kind = $1 AND s.status = 'open' AND s.archived_at IS NULL
		   AND `+signals.ScanWrittenSQL("s.")+`
		   AND s.resolved_company_id IS NOT NULL
		   AND NOT EXISTS (
		         SELECT 1 FROM audit_log al
		          WHERE al.entity_type = 'signal' AND al.entity_id = s.id
		            AND al.after @> jsonb_build_object($2::text, true))
		 ORDER BY s.detected_at, s.id
		 LIMIT $3`, extractKindCommitment, commitmentDispatchedKey, legacyCommitmentsPerPass)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []legacyCommitment
	for rows.Next() {
		var legacy legacyCommitment
		if err := rows.Scan(&legacy.signal, &legacy.cited); err != nil {
			return nil, err
		}
		out = append(out, legacy)
	}
	return out, rows.Err()
}

// threadReaderQuery asks the extractor's own rule about one conversation as it
// stands now. It answers the account it reaches and the member it is private
// to. It also says whether every message is shared rather than routine-private.
func threadReaderQuery(private bool) string {
	return conversationCTE(" AND a.thread_key = $1", private) + `
		SELECT c.one_company::uuid, CASE WHEN c.shared THEN NULL ELSE c.private_owner::uuid END,
		       c.every_message_open
		  FROM conversation c
		 WHERE ` + threadHasAHumanSender + `
		   AND ` + threadReachesOneAccount + `
		   AND ` + threadIsOneBodyOfWork + `
		   AND ` + threadIsFullyOpen + `
		   AND ` + threadIsFullyRead + `
		   AND ` + threadHasANamedReader
}

// legacyThread is the cited message and the five before it on its thread. A
// message since archived or held, or a thread the extractor would not read
// today, reads as an empty conversation, which settles the signal with
// nothing filed.
func legacyThread(ctx context.Context, tx pgx.Tx, legacy legacyCommitment) (settledThread, error) {
	var thread settledThread
	var key *string
	var at time.Time
	err := tx.QueryRow(ctx, `
		SELECT thread_key, occurred_at FROM activity
		 WHERE id = $1 AND kind = 'email' AND archived_at IS NULL AND restricted_at IS NULL AND hidden_at IS NULL`,
		legacy.cited).Scan(&key, &at)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && key == nil) {
		return thread, nil
	}
	if err != nil {
		return settledThread{}, fmt.Errorf("signal extract: reading a commitment signal's message: %w", err)
	}
	reader, err := threadReaderNow(ctx, tx, *key)
	if err != nil || !reader.offered || !reader.everyMessageOpen {
		return settledThread{}, err
	}
	thread.CompanyID, thread.PrivateTo, thread.Key = reader.company, reader.privateTo, *key
	messages, err := threadWindow(ctx, tx, *key, &at, &legacy.cited, &legacy.cited)
	if err != nil {
		return settledThread{}, err
	}
	thread.Messages, err = withCurrentThreadContext(ctx, tx, *key, messages)
	return thread, err
}

// threadReader is what the rule says about one conversation at this moment.
// offered is false when the rule would not read it at all. everyMessageOpen is
// false when some message is private by a routine setting.
type threadReader struct {
	company, privateTo ids.UUID
	offered            bool
	everyMessageOpen   bool
}

// threadReaderNow is the account a conversation reaches and the one member it
// is private to, if any, as the rule reads it at this moment. The commitment
// dispatch asks it inside the transaction that files. A conversation can be
// made private, or reach another account, while the model reads it.
func threadReaderNow(ctx context.Context, tx pgx.Tx, key string) (threadReader, error) {
	private, err := activities.SharesPrivateRequestsTx(ctx, tx)
	if err != nil {
		return threadReader{}, err
	}
	var reader threadReader
	var privateTo *ids.UUID
	err = tx.QueryRow(ctx, threadReaderQuery(private), key).Scan(&reader.company, &privateTo, &reader.everyMessageOpen)
	if errors.Is(err, pgx.ErrNoRows) {
		return threadReader{}, nil
	}
	if err != nil {
		return threadReader{}, fmt.Errorf("signal extract: asking the rule about a conversation: %w", err)
	}
	if privateTo != nil {
		reader.privateTo = *privateTo
	}
	reader.offered = true
	return reader, nil
}

// unreadableSourceRefusal says why the rule does not read a commitment's source.
// Only the source row's captured_by counts as "by hand"; the company count ignores the private-mail switch.
func unreadableSourceRefusal(ctx context.Context, tx pgx.Tx, key string, captured bool) error {
	companies := 0
	if captured {
		err := tx.QueryRow(ctx, conversationCTE(" AND a.thread_key = $1", false)+
			`SELECT c.company_count FROM conversation c`, key).Scan(&companies)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("compose: counting the companies a commitment's conversation reaches: %w", err)
		}
	}
	return sourceRefusal(captured, companies)
}

func sourceRefusal(captured bool, companies int) error {
	switch {
	case !captured:
		return fmt.Errorf("this promise cannot become a task: its mail was recorded by hand, "+
			"so who may read it cannot be told: %w", apperrors.ErrConflict)
	case companies > 1:
		return fmt.Errorf("this promise cannot become a task: its mail reaches more than one company, "+
			"so it belongs to no single account: %w", apperrors.ErrConflict)
	}
	return fmt.Errorf("the conversation this commitment was read from changed since, "+
		"and who may read it is no longer known — review conversation access before retrying: %w",
		apperrors.ErrConflict)
}
