// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The run record for reading a meeting transcript for the next steps in it
// (S-E04.3), and the four store methods that move one through its life.
//
// A model call takes seconds and can fail, so it cannot run inside the request
// that asks for it: the POST answers 202 with a read id and the client polls
// this row until it is terminal. Deep read (contacts/siteread.go) is the same
// shape for the same reason, and this mirrors it deliberately rather than
// inventing a second vocabulary for the same idea.
//
// This module owns the row; it does not own the reading. The engine that calls
// the model and stages the proposals lives in compose, because a module never
// imports the ai module or a sibling — compose claims the row, reports on it,
// and finishes it through the methods here.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// NotATranscriptError maps to 422: reading for next steps addresses the lines
// of a transcript, so an activity that carries none has nothing to cite. The
// message never echoes the caller's kind — an activity kind reaching here has
// already passed the DB CHECK, but the same rule that keeps TranscriptKindError
// quiet applies to every message a client sees.
type NotATranscriptError struct{}

func (e *NotATranscriptError) Error() string {
	return "only an activity logged with source_system=transcript can be read for next steps"
}

// FieldFault names the offending field; the caller's value is left to the
// wire's own field pointer, not interpolated into the message.
func (e *NotATranscriptError) FieldFault() (field, code, message string) {
	return "id", faultInvalid, e.Error()
}

// TranscriptReadLease is how long a claimed reading may go unfinished before it
// is treated as abandoned. The job's own wall is four minutes; the extra minute
// is the terminal write's headroom, so a worker that is merely slow to close a
// reading never has it taken away mid-commit.
//
// One number, read by both halves: the worker claims with it and the door
// re-arms with it. Two numbers here would let a reading be reclaimable by one
// and not the other, which is the state nothing can get out of.
const TranscriptReadLease = 5 * time.Minute

// Transcript read statuses. Queued and running are live; done and failed are
// terminal. Done with no proposals is a CORRECT answer — a transcript that
// states no next steps — and is why it is not folded into failed.
const (
	TranscriptReadQueued  = "queued"
	TranscriptReadRunning = "running"
	TranscriptReadDone    = "done"
	TranscriptReadFailed  = "failed"
)

// TranscriptRead is one reading of one transcript.
type TranscriptRead struct {
	ID           ids.UUID
	ActivityID   ids.ActivityID
	Status       string
	StatusDetail *string
	LineCount    int
	// ProposalIDs are the approvals this read staged, so the surface can say
	// how many questions are waiting without consulting the inbox. It records
	// what the read produced; the authority is on each approval row (ADR-0036).
	ProposalIDs []ids.UUID
	// Outcome is what a finished reading did, as facts. Nil while it runs, and
	// on a reading finished before facts were kept.
	Outcome     *TranscriptReadFacts
	RequestedBy string
	StartedAt   *time.Time
	FinishedAt  *time.Time
	CreatedAt   time.Time
	// Attempt counts the times this reading has been handed to a worker. The
	// AI-activity projection guards on it: a re-arm that announced the same
	// attempt as the failure it recovers from would lose to that failure, and
	// the rail would show a dead reading while a live one runs.
	Attempt int
	// AttemptAt is when THIS attempt was enqueued, not the reading's first. The
	// projection ages a live row from it, so a reading re-armed an hour after
	// it was created would otherwise be past its lease before a worker saw it.
	AttemptAt time.Time
	// Summary is the meeting's summary as this reading leaves it: its own, or
	// an earlier reading's. Set only by the two reads that serve the report.
	Summary *StandingTranscriptSummary
}

// Live reports whether the reading is still expected to move on its own — the
// one question the polling client actually asks.
func (r TranscriptRead) Live() bool {
	return r.Status == TranscriptReadQueued || r.Status == TranscriptReadRunning
}

// transcriptReadColumns is the column list scanTranscriptRead pairs with. A
// statement using it names transcript_read without an alias, which the
// proposal list's subquery reads.
var transcriptReadColumns = `id, activity_id, status, status_detail, line_count, ` +
	storekit.KeyedUUIDListSQL("transcript_read", "proposal_ids", "transcript_read_proposal", "transcript_read_id", "approval_id") +
	`, outcome, requested_by, started_at, finished_at, created_at, attempt, attempt_at`

func scanTranscriptRead(r pgx.Row) (TranscriptRead, error) {
	var read TranscriptRead
	var outcome []byte
	err := r.Scan(&read.ID, &read.ActivityID, &read.Status, &read.StatusDetail, &read.LineCount,
		&read.ProposalIDs, &outcome, &read.RequestedBy, &read.StartedAt, &read.FinishedAt, &read.CreatedAt,
		&read.Attempt, &read.AttemptAt)
	if err != nil {
		return read, err
	}
	read.Outcome, err = decodeTranscriptFacts(outcome)
	return read, err
}

// TranscriptReadEnqueue hands the reading to a worker inside the SAME
// transaction that creates the row, so no queued read can exist with no work
// behind it — and no job can reference a row that rolled back.
type TranscriptReadEnqueue func(ctx context.Context, tx pgx.Tx, read TranscriptRead) error

// StartTranscriptReadQueued creates the queued reading of a transcript, or
// JOINS the one already in flight — pressing the button twice attaches the
// caller to the running read rather than paying for the same transcript twice
// and staging every proposal in duplicate. joined reports which happened.
//
// Row-scoped: a transcript the caller cannot see answers ErrNotFound
// (existence-hiding), and one that is not a transcript at all is refused
// rather than read, because there are no addressable lines to cite.
func (s *Store) StartTranscriptReadQueued(
	ctx context.Context, activityID ids.ActivityID, requestedBy string, enqueue TranscriptReadEnqueue,
) (TranscriptRead, bool, error) {
	// Create, not read: what this act produces is proposed task activities. A
	// caller who may read the timeline but not add to it has nothing to gain
	// from a reading whose every outcome they could not accept.
	if err := auth.Require(ctx, "activity", principal.ActionCreate); err != nil {
		return TranscriptRead{}, false, err
	}
	var out TranscriptRead
	var joined bool
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, joined, err = startTranscriptReadInTx(ctx, tx, activityID, requestedBy, enqueue)
		return err
	})
	if err != nil {
		return TranscriptRead{}, false, err
	}
	return out, joined, nil
}

// StartTranscriptReadQueuedTx is the same act inside a transaction the caller
// already holds.
//
// It exists so a transcript can be read the moment it LANDS, rather than only
// when somebody asks. The create path writes the activity and enqueues the
// reading in one transaction — no window where the row exists and the job does
// not — which the wrapper above cannot offer, because it opens a transaction
// of its own and a caller already in one cannot join it.
func (s *Store) StartTranscriptReadQueuedTx(
	ctx context.Context, tx pgx.Tx, activityID ids.ActivityID, requestedBy string, enqueue TranscriptReadEnqueue,
) (TranscriptRead, bool, error) {
	if err := auth.Require(ctx, "activity", principal.ActionCreate); err != nil {
		return TranscriptRead{}, false, err
	}
	return startTranscriptReadInTx(ctx, tx, activityID, requestedBy, enqueue)
}

func startTranscriptReadInTx(
	ctx context.Context, tx pgx.Tx, activityID ids.ActivityID, requestedBy string, enqueue TranscriptReadEnqueue,
) (TranscriptRead, bool, error) {
	var out TranscriptRead
	var joined bool
	err := func(tx pgx.Tx) error {
		lineCount, err := transcriptLineCount(ctx, tx, activityID)
		if err != nil {
			return err
		}
		readID := ids.NewV7()
		// In-flight uniqueness is arbitrated by uq_transcript_read_inflight
		// itself: DO NOTHING rather than catching the violation keeps the
		// transaction alive, so the join SELECT below sees the winning row in
		// the same tx, with no second-transaction gap for it to finish in.
		inserted := tx.QueryRow(ctx, `
			INSERT INTO transcript_read (id, activity_id, requested_by, line_count)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT DO NOTHING
			RETURNING `+transcriptReadColumns,
			readID, activityID, requestedBy, lineCount)
		out, err = scanTranscriptRead(inserted)
		if err == nil {
			if enqueue != nil {
				if err := enqueue(ctx, tx, out); err != nil {
					return err
				}
			}
			// Audit-only: the closed catalog (events.md §5) defines no
			// transcript_read.* type. What the reading produces is staged as
			// approvals, each emitting its own event when it is accepted.
			if _, err := storekit.Audit(ctx, tx, "create", "transcript_read", readID, nil, map[string]any{
				"activity_id": activityID.String(), "requested_by": requestedBy, "line_count": lineCount,
			}); err != nil {
				return fmt.Errorf("audit transcript read start: %w", err)
			}
			// The rail's first sight of the reading. A JOIN does not announce:
			// the occurrence already exists and the joiner changed nothing
			// about it, so re-announcing would restate a state at the same
			// attempt for the sake of a second button press.
			return logTranscriptActivity(ctx, tx, out)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("start transcript read: %w", err)
		}
		joined = true
		out, err = scanTranscriptRead(tx.QueryRow(ctx, `
			SELECT `+transcriptReadColumns+`
			  FROM transcript_read
			 WHERE activity_id = $1 AND status IN ('queued','running')`, activityID))
		if errors.Is(err, pgx.ErrNoRows) {
			// The reading finished between the insert's conflict and this
			// select. Nothing is wrong and nothing is in flight — saying so
			// beats a 500 on an innocent second press.
			return fmt.Errorf("%w: the previous reading of this transcript finished as this one was starting; ask again",
				apperrors.ErrConflict)
		}
		if err != nil {
			return fmt.Errorf("join in-flight transcript read: %w", err)
		}
		return rearmIfAbandoned(ctx, tx, &out, enqueue)
	}(tx)
	return out, joined, err
}

// transcriptLineCount resolves how many addressable lines the transcript has,
// and is the gate that refuses a non-transcript. It reads through
// readActivity so the row scope every other single-row access takes applies
// here too — an activity the caller cannot see is ErrNotFound, not an empty
// transcript.
func transcriptLineCount(ctx context.Context, tx pgx.Tx, activityID ids.ActivityID) (int, error) {
	activity, err := readActivityContent(ctx, tx, activityID, storekit.LiveOnly)
	if err != nil {
		return 0, err
	}
	if activity.SourceSystem == nil || *activity.SourceSystem != transcriptSourceSystem {
		return 0, &NotATranscriptError{}
	}
	if activity.Body == nil || *activity.Body == "" {
		return 0, ErrBlankTranscript
	}
	lines := transcriptLines(*activity.Body)
	// Refused at the door rather than by the worker: everything needed to say
	// no is already in hand here, and a queued reading that fails minutes later
	// for a reason knowable now is a worse answer to the same question.
	if err := WithinReadingBounds(lines); err != nil {
		return 0, err
	}
	return len(lines), nil
}

// TranscriptReading is everything a reader needs about one transcript, read
// under one gate so the lines and the records they belong to cannot come from
// two different answers to "may you see this".
type TranscriptReading struct {
	// Lines are the addressable lines, index i holding line i+1.
	Lines []string
	// Links are the records the transcript is attached to. A task proposed out
	// of this meeting inherits them: a next step that hangs off no account is
	// one nobody will find again.
	Links []ActivityLinkInput
	// OccurredAt is the day the activity is filed under — the day the meeting
	// happened where the rep set one, and the day it was logged where they
	// left the composer's default. It is what a relative deadline in the
	// transcript counts from, so a backdated transcript filed under today
	// resolves "by Friday" against the wrong week.
	OccurredAt time.Time
}

// ReadTranscript hands back a transcript's lines and the records it belongs to.
//
// It exists so the engine that reads a transcript never splits one itself. The
// split is what line numbers MEAN (ADR-0058), and a second spelling of it
// elsewhere would cite numbers that disagree with the ones on screen without
// either side looking wrong.
func (s *Store) ReadTranscript(ctx context.Context, activityID ids.ActivityID) (TranscriptReading, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return TranscriptReading{}, err
	}
	var out TranscriptReading
	err := s.tx(ctx, func(tx pgx.Tx) error {
		activity, err := readActivityContent(ctx, tx, activityID, storekit.LiveOnly)
		if err != nil {
			return err
		}
		if activity.SourceSystem == nil || *activity.SourceSystem != transcriptSourceSystem {
			return &NotATranscriptError{}
		}
		if activity.Body == nil || *activity.Body == "" {
			return ErrBlankTranscript
		}
		out.Lines = transcriptLines(*activity.Body)
		out.OccurredAt = activity.OccurredAt
		out.Links = filedUnder(activity)
		return nil
	})
	return out, err
}

// BeginTranscriptRead claims a queued reading, moving it to running.
//
// The compare-and-set is the claim, and it has TWO arms because a second
// delivery of the same job means two different things. A live holder is inside
// its lease and must be left alone — reading the transcript twice bills it
// twice and stages every proposal in duplicate. A holder past its lease is a
// dead attempt: the worker was killed, timed out, or the process went away
// mid-model-call, and the row it left behind is `running` with nobody working
// it.
//
// Without the second arm every retry after a transient provider failure finds
// the row already running, declines it as somebody else's, and returns. The
// reading is then stranded running forever — and because uq_transcript_read_inflight
// counts `running` as in flight, the transcript becomes permanently unreadable:
// every later attempt joins the corpse instead of starting a reading.
func (s *Store) BeginTranscriptRead(ctx context.Context, readID ids.UUID, reclaimAfter time.Duration) (TranscriptRead, error) {
	if err := auth.Require(ctx, "activity", principal.ActionCreate); err != nil {
		return TranscriptRead{}, err
	}
	if reclaimAfter <= 0 {
		return TranscriptRead{}, errors.New("activities: the transcript-read reclaim interval must be positive")
	}
	var out TranscriptRead
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		// RETURNING hands the worker the CLAIMED row's own identity, so the
		// reading is attributed to whoever the row says asked for it rather
		// than to a job payload that could in principle disagree with it.
		out, err = scanTranscriptRead(tx.QueryRow(ctx, `
			UPDATE transcript_read
			   SET status = 'running', status_detail = NULL, started_at = now()
			 WHERE id = $1
			   AND (status = 'queued'
			     OR (status = 'running' AND started_at < now() - ($2 * interval '1 microsecond')))
			RETURNING `+transcriptReadColumns, readID, reclaimAfter.Microseconds()))
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: transcript read %s is not claimable", apperrors.ErrConflict, readID)
		}
		if err != nil {
			return fmt.Errorf("claim transcript read: %w", err)
		}
		return logTranscriptActivity(ctx, tx, out)
	})
	return out, err
}

// TranscriptReadOutcome is what a finished reading has to report.
type TranscriptReadOutcome struct {
	// Status is done or failed. Done with no proposals is the honest answer
	// for a transcript that states no next steps, and Detail says so.
	Status string
	// Detail explains the outcome in words a rep can act on. Required for
	// failed, and for a done reading that produced nothing — an empty result
	// that does not explain itself reads as a broken feature.
	Detail string
	// ProposalIDs are the approvals staged, in the order they were staged.
	ProposalIDs []ids.UUID
	// Facts is what the reading did, for the report to phrase per reader.
	Facts *TranscriptReadFacts
	// LineCount is how many lines the reading actually addressed. The door
	// stamps its own count when the reading is queued; this is the count at
	// READ time, which is the one a citation was checked against — a body
	// edited in between would otherwise leave "line 3 of 48" describing a
	// transcript that no longer has 48 lines.
	LineCount int
}

// GetTranscriptRead answers the client's poll. It is a read of a record, so it
// carries the row-scope gate like every other one: a reading of a transcript
// the caller cannot see does not exist.
func (s *Store) GetTranscriptRead(ctx context.Context, activityID ids.ActivityID, readID ids.UUID) (TranscriptRead, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return TranscriptRead{}, err
	}
	var out TranscriptRead
	err := s.db.WithReadAdmission().Read(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := readActivityContent(ctx, tx, activityID, storekit.LiveOnly); err != nil {
			return err
		}
		var err error
		out, err = scanTranscriptRead(tx.QueryRow(ctx, `
			SELECT `+transcriptReadColumns+`
			  FROM transcript_read
			 WHERE id = $1 AND activity_id = $2`, readID, activityID))
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: transcript read %s", apperrors.ErrNotFound, readID)
		}
		if err != nil {
			return fmt.Errorf("read transcript read: %w", err)
		}
		return withStandingSummary(ctx, tx, &out)
	})
	return out, err
}

// LatestTranscriptRead answers "has this transcript been read, and how did it
// go" when the surface loads without a read id in hand. ErrNotFound means
// never read, which the client renders as the offer to read it.
func (s *Store) LatestTranscriptRead(ctx context.Context, activityID ids.ActivityID) (TranscriptRead, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return TranscriptRead{}, err
	}
	var out TranscriptRead
	err := s.db.WithReadAdmission().Read(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := readActivityContent(ctx, tx, activityID, storekit.LiveOnly); err != nil {
			return err
		}
		var err error
		out, err = scanTranscriptRead(tx.QueryRow(ctx, `
			SELECT `+transcriptReadColumns+`
			  FROM transcript_read
			 WHERE activity_id = $1
			 ORDER BY created_at DESC
			 LIMIT 1`, activityID))
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: no transcript read for activity %s", apperrors.ErrNothingYet, activityID)
		}
		if err != nil {
			return fmt.Errorf("read latest transcript read: %w", err)
		}
		return withStandingSummary(ctx, tx, &out)
	})
	return out, err
}

// withStandingSummary attaches the meeting's summary as read leaves it.
func withStandingSummary(ctx context.Context, tx pgx.Tx, read *TranscriptRead) error {
	summary, found, err := standingTranscriptSummary(ctx, tx, *read)
	if found {
		read.Summary = &summary
	}
	return err
}
