// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// One reading of one transcript, from claiming the run record to closing it.
// transcriptpropose.go owns the question and the answer; this file owns the
// run. "Still reading", "it stated nothing" and "could not read it" stay apart.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/meetingprofile"
	"github.com/margince/margince/backend/internal/compose/transcriptsummary"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// transcriptTargetType is the transcript a proposal is filed against. The
// proposal adds an activity and changes none, so the target is not pinned.
const transcriptTargetType = string(recordTypeActivity)

// Read performs one reading: claim the run, put the transcript to the model,
// stage what it says was promised, and close the run with what happened.
//
// It returns an error only for a fault the job should retry. A reading that
// could not be used closes as failed: a retry would get the same answer.
func (p *TranscriptProposer) Read(ctx context.Context, store transcriptReadStore, readID ids.UUID, activityID ids.ActivityID) error {
	reader := *p
	reader.said = transcriptCopyFor(identity.BaseLanguageForPrompt(ctx, p.pool))
	return reader.readTranscript(ctx, store, readID, activityID)
}

func (p *TranscriptProposer) readTranscript(ctx context.Context, store transcriptReadStore, readID ids.UUID, activityID ids.ActivityID) error {
	claim, err := store.BeginTranscriptRead(runBooks(ctx), readID, activities.TranscriptReadLease)
	if err != nil {
		return err
	}
	if err := p.readClaimed(ctx, store, readID, activityID); err != nil {
		return p.retryable(ctx, store, claim, err)
	}
	return nil
}

// retryable hands the reading back before handing the job its fault, as
// DocumentExtractor.retryable does. A reading left running is refused to the
// next try as somebody else's. That try then ends as success, on "reading…".
func (p *TranscriptProposer) retryable(
	ctx context.Context, store transcriptReadStore, claim activities.TranscriptRead, cause error,
) error {
	if claim.StartedAt == nil {
		return cause
	}
	// Detached: a try that ran out of time still hands its reading back.
	releaseCtx, cancel := terminalCtx(runBooks(ctx))
	defer cancel()
	if err := store.ReleaseTranscriptRead(releaseCtx, claim.ID, *claim.StartedAt); err != nil {
		p.log.WarnContext(ctx, "could not release a transcript reading being retried",
			"transcript_read_id", claim.ID, "error", err)
	}
	return cause
}

// readClaimed is one reading of a claimed run. Every error it returns is the
// job's to retry, and readTranscript hands the reading back before it does.
func (p *TranscriptProposer) readClaimed(ctx context.Context, store transcriptReadStore, readID ids.UUID, activityID ids.ActivityID) error {
	reading, err := store.ReadTranscript(ctx, activityID)
	if err != nil {
		if failure, terminal := unreadableTranscript(err); terminal {
			return p.fail(ctx, store, readID, activityID, *failure)
		}
		// A transient fault is the job's to retry, not a verdict for the rep.
		return err
	}
	if reading.Links, err = meetingFiledUnder(ctx, store, activityID); err != nil {
		return err
	}
	// Checked again: the body can be edited between the request and the reading.
	if err := activities.WithinReadingBounds(reading.Lines); err != nil {
		if failure, terminal := unreadableTranscript(err); terminal {
			return p.fail(ctx, store, readID, activityID, *failure)
		}
		return err
	}
	// "By Friday" resolves against the day the meeting is filed under, which
	// the rep may backdate; the card shows the resulting day before any task.
	// The call names the meeting as its subject, so an erasure of anyone
	// quoted in it reaches the captured request by citation.
	parties, err := p.readCommitmentParties(ctx, activityID)
	if err != nil {
		return err
	}
	var evidence meetingEvidence
	if err := database.WithTx(ctx, p.pool, func(tx pgx.Tx) error {
		var err error
		evidence, err = p.evidenceFor(ctx, tx, activityID.UUID)
		return err
	}); err != nil {
		return err
	}
	reply, err := p.ask(ai.WithSubject(ctx, activityID.Ref(), ""), activityID.UUID,
		reading.Lines, reading.OccurredAt.Format(time.DateOnly), parties, evidence)
	if err != nil {
		if errors.Is(err, errRefusedTranscript) {
			p.log.WarnContext(ctx, "transcript reading refused",
				"transcript_read_id", readID, "activity_id", activityID, "reason", err)
			return p.fail(ctx, store, readID, activityID, refusedTranscriptFailure(err))
		}
		return err
	}
	err = p.stageAndFinish(ctx, store, readID, reply, reading, activityID, parties, evidence)
	if _, refused := errors.AsType[*activities.UnattendedProjectFilingError](err); refused {
		// A refusal no retry can lift: say so now, not after five tries.
		return p.fail(ctx, store, readID, activityID,
			activities.TranscriptFailure{Code: activities.TranscriptFailureProjectFiling})
	}
	return err
}

// stageAndFinish commits the quotations, the summary and the run record as one fact, under
// the lock the engines that destroy a transcript take (storekit.
// LockTranscriptBody). The reading is re-read under it: an erasure that came
// first leaves nothing to stage, and one that comes second scrubs what was.
func (p *TranscriptProposer) stageAndFinish(
	ctx context.Context,
	store transcriptReadStore,
	readID ids.UUID,
	reply transcriptPayload,
	reading activities.TranscriptReading,
	activityID ids.ActivityID,
	parties []commitmentParty,
	evidence meetingEvidence,
) error {
	return p.finishUnderLock(ctx, store, readID, activityID,
		func(tx pgx.Tx) (activities.TranscriptReadOutcome, error) {
			kept := aboveFloor(reply.proposals())
			staged, err := p.stage(ctx, tx, kept, reading, activityID, evidence)
			if err != nil {
				return activities.TranscriptReadOutcome{}, err
			}
			facts := staged.facts(len(kept))
			transcriptsummary.Onto(ctx, p.log, facts, reply.Summary, len(reading.Lines))
			if err := meetingprofile.Apply(ctx, tx, p.log, reply.CompanyProfile, len(reading.Lines), activityID, parties); err != nil {
				return activities.TranscriptReadOutcome{}, err
			}
			return activities.TranscriptReadOutcome{
				Status:      activities.TranscriptReadDone,
				ProposalIDs: staged.approvalIDs(),
				LineCount:   len(reading.Lines),
				Detail:      p.said.outcomeSentence(*facts, transcriptAudience{}),
				Facts:       facts,
			}, nil
		})
}

// finishUnderLock closes a run in one transaction with the lock and the probe.
// Every close goes through it: one outside the lock would retry, forever, a
// reading an erasure deleted.
func (p *TranscriptProposer) finishUnderLock(
	ctx context.Context,
	store transcriptReadStore,
	readID ids.UUID,
	activityID ids.ActivityID,
	produce func(tx pgx.Tx) (activities.TranscriptReadOutcome, error),
) error {
	return database.WithTx(ctx, p.pool, func(tx pgx.Tx) error {
		if err := storekit.LockTranscriptBody(ctx, tx, []ids.UUID{activityID.UUID}); err != nil {
			return err
		}
		// A reading whose row is gone had its transcript destroyed: quote nothing.
		live, err := readingIsRunning(ctx, tx, readID)
		if err != nil {
			return err
		}
		if !live {
			p.log.WarnContext(ctx, "transcript reading abandoned: its record is gone",
				"transcript_read_id", readID, "activity_id", activityID)
			return nil
		}
		outcome, err := produce(tx)
		if err != nil {
			return err
		}
		return store.FinishTranscriptReadTx(runBooks(ctx), tx, readID, outcome)
	})
}

// readingIsRunning asks whether the reading this worker holds still exists and
// is still the running one, with the row locked so a destructive pass queues
// behind this transaction rather than inside it.
func readingIsRunning(ctx context.Context, tx pgx.Tx, readID ids.UUID) (bool, error) {
	var one int
	err := tx.QueryRow(ctx,
		`SELECT 1 FROM transcript_read WHERE id = $1 AND status = 'running' FOR UPDATE`, readID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("compose: re-reading the transcript reading under its lock: %w", err)
	}
	return true, nil
}

// fail closes the run with a reason a rep can act on. A failure to record the
// failure is returned, so a run cannot be left claimed and silent.
func (p *TranscriptProposer) fail(
	ctx context.Context, store transcriptReadStore, readID ids.UUID, activityID ids.ActivityID,
	failure activities.TranscriptFailure,
) error {
	return p.finishUnderLock(ctx, store, readID, activityID,
		func(pgx.Tx) (activities.TranscriptReadOutcome, error) {
			return p.said.failedOutcome(failure), nil
		})
}

// stage hands each promise to the commitment rule under one bundle id, since
// they were read together. Each keeps its own diff hash, expiry and verdict.
func (p *TranscriptProposer) stage(
	ctx context.Context, tx pgx.Tx, steps []proposedStep,
	reading activities.TranscriptReading, activityID ids.ActivityID, evidence meetingEvidence,
) (transcriptStaging, error) {
	holds, err := p.evidenceHolds(ctx, tx, evidence, activityID.UUID)
	if err != nil {
		return transcriptStaging{}, err
	}
	if !holds {
		evidence = meetingEvidence{}
	}
	bundleID := ids.NewV7()
	asOf := p.now()
	out := newTranscriptStaging()
	if err := lockPromiseSources(ctx, tx, []ids.UUID{activityID.UUID}); err != nil {
		return transcriptStaging{}, err
	}
	for _, step := range steps {
		commitment, err := p.commitmentFrom(ctx, tx, step, reading, activityID, asOf, evidence)
		if err != nil {
			return transcriptStaging{}, err
		}
		known, err := p.messages.TranscriptFollowUpExistsTx(ctx, tx, activityID, commitment.Summary, commitment.Seat)
		if err != nil {
			return transcriptStaging{}, err
		}
		if known {
			out.known[derefSeat(commitment.Seat)]++
			continue
		}
		filer := fileFor(ctx, &commitment)
		_, withoutProject := activities.WithoutUnattendedProjectFilings(filer, commitment.Links)
		outcome, id, err := p.dispatch.DispatchTx(filer, tx, commitment, bundleID)
		if err != nil {
			return transcriptStaging{}, err
		}
		if outcome == commitmentRequestOutcome && commitment.Theirs != nil && commitment.PromiserSpoke {
			// A buyer's ask is held as a request like one in mail, so it
			// reaches the deal owner's standing. A line a colleague spoke is not.
			if _, err := p.messages.FileTranscriptRequestTx(runBooks(ctx), tx, activities.TranscriptRequest{
				Source: activityID, Buyer: *commitment.Theirs, Party: commitment.Party, Ask: commitment.Quote, AsOf: asOf,
			}); err != nil {
				return transcriptStaging{}, err
			}
		}
		if outcome.withheld() {
			out.withheld[outcome]++
			continue
		}
		switch outcome {
		case CommitmentWatched:
			// The customer's promise, and the follow-up when somebody chases it.
			out.watched++
			if id.IsZero() {
				continue
			}
			fallthrough
		case CommitmentProposed, CommitmentHistoricalProposed:
			seat, err := proposalDecider(ctx, tx, id)
			if err != nil {
				return transcriptStaging{}, err
			}
			out.proposals = append(out.proposals, activities.TranscriptProposal{ApprovalID: id, SeatID: seat})
		case CommitmentTaskWritten:
			if err := p.suggestCompany(ctx, tx, commitment.askSpans, commitment.askContactNames, id); err != nil {
				return transcriptStaging{}, err
			}
			seat, err := transcriptTaskAssignee(ctx, tx, id)
			if err != nil {
				return transcriptStaging{}, err
			}
			out.tasks[seat]++
			if len(withoutProject) > 0 {
				out.withoutProject++
			}
		case CommitmentRemembered, CommitmentRetained:
			// Already a task, already waiting, refused or dismissed: this
			// reading adds nothing new, and says whom it was put to.
			out.known[derefSeat(commitment.Seat)]++
		}
	}
	return out, nil
}

// refusedTranscriptFailure names why a reading the product would not act on
// closed. A reply from the offline stand-in model means no AI provider is set
// up, which an admin fixes; reading it again would change nothing.
func refusedTranscriptFailure(err error) activities.TranscriptFailure {
	if errors.Is(err, ai.ErrUnconfiguredModel) {
		return activities.TranscriptFailure{Code: activities.TranscriptFailureNoModel}
	}
	return activities.TranscriptFailure{Code: activities.TranscriptFailureRefused}
}

// fileFor is who files a commitment the reading found. The requester's own
// promise is the requester's agent's to file, under their grants. Another
// colleague's is the system's, on the requester's behalf, so its record says
// whose meeting it came from.
func fileFor(ctx context.Context, c *Commitment) context.Context {
	reader, ok := principal.Actor(ctx)
	if ok && c.Seat != nil && *c.Seat == reader.OnBehalfOf {
		return ctx
	}
	books := runBooks(ctx)
	if system, ok := principal.Actor(books); ok && system.Type == principal.PrincipalSystem {
		c.Extractor = system.ID
	}
	return books
}

// meetingFiledUnder reads the records the meeting is filed under as the run's
// bookkeeping. A proposal carries them all, and accepting it is refused
// while any is one the decider cannot see. Read under the requester's scope,
// the hidden ones would drop out and that refusal would never fire.
func meetingFiledUnder(ctx context.Context, store transcriptReadStore, activityID ids.ActivityID) ([]activities.ActivityLinkInput, error) {
	whole, err := store.ReadTranscript(runBooks(ctx), activityID)
	if err != nil {
		return nil, err
	}
	return whole.Links, nil
}
