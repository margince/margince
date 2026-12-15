// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Transport-level idempotency (crm.yaml `IdempotencyKey`): a mutating
// request carrying an Idempotency-Key is safe to retry — the first
// attempt claims the key inside the caller's workspace scope, a replay
// within 24h returns the recorded response verbatim, and the same key
// with a DIFFERENT body is refused (409 idempotency_key_conflict, never
// a silent replay of mismatched intent). The claim row is written
// insert-first, so two concurrent attempts under one key can never both
// execute: the loser sees the claim and answers 409 while the first is
// in flight.
//
// A 2xx outcome is recorded for replay. A refusal that saved nothing releases
// the claim, so the client may retry the same key. Replaying stored failures would pin transient
// faults for 24h and would break the stage-then-redeem approval flow, whose
// retry is the same request.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/agentvolume"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/httpserver"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const idempotencyKeyHeader = "Idempotency-Key"

// replayWindow is how long a settled claim stays replayable — the contract's
// 24h. Spelled once: claimKey re-claims a row past it, and the retention sweep
// (idempotencyretention.go) deletes one past it, and those two must be talking
// about the same moment or the sweep would delete rows a replay could still
// legitimately serve.
const replayWindow = 24 * time.Hour

// claimOutcome is what the claim transaction decided.
type claimOutcome int

const (
	claimFresh      claimOutcome = iota // this request executes
	claimReplay                         // recorded response is returned
	claimInProgress                     // first attempt has not finished
	claimMismatch                       // same key, different request digest
	claimFailed                         // an earlier attempt RAN and recorded no result
)

// The claim itself — claimKey, settleClaim, releaseClaim — takes a CONTEXT and
// the four values that identify a claim, never an *http.Request: the governed
// tool surface claims keys through the same three functions for a tools/call
// (agentidempotency.go), and two transports each holding their own claim
// transaction would be two answers to the question "is this the same call".
//
// idempotency is a contract-router middleware; it rides inside the
// session middleware, so workspace and principal are bound (the claim
// queries below key on principal_id themselves — the table carries no
// workspace column and needs none).
func idempotency(pool *pgxpool.Pool, probes map[string]replayProbe, restore replayRestore) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get(idempotencyKeyHeader)
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}
			route := r.Method + " " + chi.RouteContext(r.Context()).RoutePattern()
			target, replayable := replayableOperations[route]
			if !replayable {
				next.ServeHTTP(w, r)
				return
			}
			if len(key) > 255 {
				httperr.Write(w, r, httperr.TooLong(idempotencyKeyHeader, 255, len(key)))
				return
			}
			actor, ok := principal.Actor(r.Context())
			if !ok {
				next.ServeHTTP(w, r) // unauthenticated requests fail auth downstream
				return
			}

			// Bound the buffer at the site (the chassis LimitBodies cap also
			// applies, but the invariant should be visible here, as it is in
			// the agent gate's maxGatedBody read).
			body, err := io.ReadAll(io.LimitReader(r.Body, maxGatedBody+1))
			if err != nil || len(body) > maxGatedBody {
				httperr.Write(w, r, httperr.Validation("body", "unreadable", "request body unreadable or too large"))
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			endpoint, digest := claimIdentity(target, r.Method+" "+r.URL.Path, route, body)

			outcome, hold, stored, err := claimKey(r.Context(), pool, retryHolder(actor), key, endpoint, digest)
			if err != nil && admittedByTheTool(r) { // a tool's caller asked for at most once, so it is refused
				slog.ErrorContext(r.Context(), "idempotency claim failed; a tool call was not run", "err", err)
				httperr.Write(w, r, httperr.IdempotencyUnavailable("this call"))
				return
			}
			if err != nil {
				// Degraded, not refused: idempotency is a retry-safety layer,
				// and refusing the request because the layer itself hiccupped
				// would make retries LESS safe than not sending the header at
				// all. The tool surface REFUSES instead, and the two are
				// reasoned about together in claimKey's own comment.
				slog.ErrorContext(r.Context(), "idempotency claim failed; executing without replay protection", "err", err)
				// And no hold: executing without replay protection means there
				// is nothing to settle, so the settle below writes nothing
				// rather than writing under three columns it does not own.
				outcome, hold, stored = claimFresh, claimHold{}, storedResponse{}
			}
			if outcome != claimFresh {
				if outcome == claimReplay { // a replay changes nothing, so it charges no write or send
					agentvolume.NoteEffects(r.Context(), 0)
				}
				writeClaimOutcome(w, r, pool, probes, restore, route, outcome, stored)
				return
			}

			rec := &replayRecorder{ResponseWriter: w, status: http.StatusOK}
			work, committed := database.WatchCommits(r.Context())
			next.ServeHTTP(rec, r.WithContext(work))
			// Zero records: this door records no served count, so its claims carry
			// none (0198).
			// Detached, because the request context may be over: the caller left,
			// or the handler ran out of time. A settle on it fails and leaves the
			// key "in progress" for the whole replay window.
			settleCtx, release := context.WithTimeout(context.WithoutCancel(r.Context()), httpserver.DetachedOutcomeTimeout)
			defer release()
			if err := settleHTTPClaim(settleCtx, pool, hold, route, rec, committed()); err != nil {
				slog.ErrorContext(settleCtx, "idempotency claim settlement failed", "err", err)
			}
		})
	}
}

// claimIdentity is the endpoint a key is spent on and the digest a retry must
// match. The concrete path, not the pattern, so /deals/A and /deals/B never collide.
func claimIdentity(target replayTarget, path, route string, body []byte) (endpoint, digest string) {
	endpoint, digested := path, body
	if target.claimScope != "" {
		endpoint = target.claimScope
		// The home route digests its body alone, as a replica without the scope does.
		// Another route digests itself too, so a switch of route never matches.
		if route != target.claimScope {
			digested = append([]byte(route+"\n"), body...)
		}
	}
	sum := sha256.Sum256(digested)
	return endpoint, hex.EncodeToString(sum[:])
}

type storedResponse struct {
	status      int
	body        string
	contentType string
	// records is how many records the recorded answer handed over, for the
	// surface that tells an empty answer from a full one. Zero for a REST claim.
	records int
	// Set on a mismatch only: when the key was first spent, and how that call stands.
	firstUsedAt time.Time
	earlier     claimOutcome
}

// claimKey runs the insert-first claim and REPORTS a claim-infrastructure
// failure to its caller rather than deciding what it means.
//
// The two doors answer that question differently on purpose, so neither answer
// belongs here. This middleware degrades to executing — a client may not even
// have meant the header it sent, and refusing would leave its retries less safe
// than sending no header at all. The tool surface refuses, because there the
// argument IS the caller asking for at-most-once about an irreversible act
// (agents.Registry.claimFor). A caller reading claimFresh from this function
// must therefore check err first: fresh with an error means no claim was
// acquired.
func claimKey(ctx context.Context, pool *pgxpool.Pool, principalID, key, endpoint, digest string) (claimOutcome, claimHold, storedResponse, error) {
	outcome := claimFresh
	var hold claimHold
	var stored storedResponse
	err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		attempt, claimed, err := insertClaim(ctx, tx, principalID, key, endpoint, digest)
		if err != nil {
			return err
		}
		if claimed {
			hold = claimHold{principalID: principalID, key: key, endpoint: endpoint, attempt: attempt}
			return nil // fresh claim
		}
		var reclaimed ids.UUID
		outcome, reclaimed, stored, err = resolveExistingClaim(ctx, tx, principalID, key, endpoint, digest)
		hold = claimHold{principalID: principalID, key: key, endpoint: endpoint, attempt: reclaimed}
		return err
	})
	if err != nil {
		return claimFresh, claimHold{}, storedResponse{}, err
	}
	return outcome, hold, stored, nil
}

// claimHold names the ATTEMPT that took a claim, and is what every settlement
// is predicated on.
//
// The row is identified by (principal, key, endpoint), and that was the whole
// identity a settle or a release matched. But the row is RE-CLAIMED in place
// once past the replay window — new digest, cleared response, same three
// columns — so an attempt still in flight when its claim expired could settle
// the replacement's row: overwriting a result a later replay serves for the
// wrong call, or deleting a live claim and letting a third attempt run beside
// the second.
//
// A zero attempt means this caller holds nothing to settle: it read somebody
// else's claim rather than taking one. Every settle and release refuses such a
// hold outright rather than falling back to the three columns, because falling
// back is the behaviour being removed.
type claimHold struct {
	principalID string
	key         string
	endpoint    string
	attempt     ids.UUID
}

// holdsClaim reports whether this hold names an attempt of its own.
func (h claimHold) holdsClaim() bool { return h.attempt != ids.Nil }

// insertClaim writes the claim row insert-first and reports whether THIS
// attempt is the one that claimed the key: false means a row for the same
// (workspace, principal, key, endpoint) already exists.
func insertClaim(ctx context.Context, tx pgx.Tx, principalID, key, endpoint, digest string) (ids.UUID, bool, error) {
	// RETURNING, so the attempt id comes from the row rather than from a value
	// this function chose and hoped matched. A settlement is predicated on it,
	// and a predicate compared against something the writer only believes was
	// stored is not a predicate.
	var attempt ids.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO idempotency_key (principal_id, key, endpoint, request_digest)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (principal_id, key, endpoint) DO NOTHING
		RETURNING attempt_id`,
		principalID, key, endpoint, digest).Scan(&attempt)
	if errors.Is(err, pgx.ErrNoRows) {
		// DO NOTHING fired: a row for this key already exists and this attempt
		// did not claim it.
		return ids.Nil, false, nil
	}
	if err != nil {
		return ids.Nil, false, err
	}
	return attempt, true, nil
}

// resolveExistingClaim decides what an already-claimed key means for this
// attempt: a replay of the recorded response, a first attempt still in flight,
// the same key reused for a different body, or — past the replay window — a
// re-claim in place. The row is read FOR UPDATE inside the caller's
// transaction, so two concurrent attempts under one key cannot both execute.
func resolveExistingClaim(ctx context.Context, tx pgx.Tx, principalID, key, endpoint, digest string) (claimOutcome, ids.UUID, storedResponse, error) {
	return resolveClaimRow(ctx, tx, principalID, key, endpoint, digest, true)
}

// resolveClaimRow is resolveExistingClaim's body. mayReclaim is false on the
// second pass — the one that reads back what a rival left after this attempt
// lost the re-claim — so a row that vanishes twice inside one transaction
// cannot loop.
func resolveClaimRow(ctx context.Context, tx pgx.Tx, principalID, key, endpoint, digest string, mayReclaim bool) (claimOutcome, ids.UUID, storedResponse, error) {
	var storedDigest, contentType string
	var status *int
	var respBody *string
	var records int
	var createdAt time.Time
	var expired bool
	err := tx.QueryRow(ctx, `
		SELECT request_digest, response_status, response_body, response_content_type, response_records,
		       created_at, created_at < now() - make_interval(secs => $4)
		FROM idempotency_key
		WHERE principal_id = $1 AND key = $2 AND endpoint = $3
		FOR UPDATE`,
		principalID, key, endpoint, replayWindow.Seconds()).Scan(&storedDigest, &status, &respBody, &contentType, &records, &createdAt, &expired)
	if errors.Is(err, pgx.ErrNoRows) {
		// The retention sweep removed the row between the INSERT above and
		// this read. It was past the replay window, so it was protecting
		// nothing — but simply erroring here would degrade to executing
		// with NO claim recorded, and two concurrent retries of one key
		// would then both execute. Claim it again instead.
		if !mayReclaim {
			// The row went twice inside one transaction. Nothing is left to
			// read, and in-flight is the answer that costs least if wrong:
			// it tells the caller to retry rather than inventing a result.
			return claimInProgress, ids.Nil, storedResponse{}, nil
		}
		attempt, claimed, err := insertClaim(ctx, tx, principalID, key, endpoint, digest)
		if err != nil {
			return claimFresh, ids.Nil, storedResponse{}, err
		}
		if claimed {
			return claimFresh, attempt, storedResponse{}, nil
		}
		// A rival re-created it in the same instant. What they left is not
		// necessarily in flight — it may already carry a stored response, or a
		// different request digest — and the four verdicts below are what
		// decide which. Reading it is the difference between answering
		// "already used with a different request" and telling that caller
		// their own retry is still running.
		//
		// The read blocks rather than racing: the losing INSERT waited on the
		// rival's uncommitted row, so by the time it answered the winner had
		// committed and FOR UPDATE sees it.
		return resolveClaimRow(ctx, tx, principalID, key, endpoint, digest, false)
	}
	if err != nil {
		return claimFresh, ids.Nil, storedResponse{}, err
	}
	if expired {
		// Past the retention window the key means nothing anymore: re-claim it
		// in place for this attempt, under a NEW attempt id. That id is what
		// stops the previous holder — still in flight, or it would not be
		// returning — from settling the row it no longer owns.
		var reclaimed ids.UUID
		err := tx.QueryRow(ctx, `
			UPDATE idempotency_key
			SET request_digest = $4, response_status = NULL, response_body = NULL,
			    response_content_type = DEFAULT, response_records = DEFAULT,
			    created_at = now(), attempt_id = uuidv7()
			WHERE principal_id = $1 AND key = $2 AND endpoint = $3
			RETURNING attempt_id`,
			principalID, key, endpoint, digest).Scan(&reclaimed)
		return claimFresh, reclaimed, storedResponse{}, err
	}
	if storedDigest != digest {
		return claimMismatch, ids.Nil, storedResponse{firstUsedAt: createdAt, earlier: settledVerdict(status)}, nil
	}
	verdict := settledVerdict(status)
	if verdict == claimInProgress {
		return claimInProgress, ids.Nil, storedResponse{}, nil
	}
	stored := storedResponse{status: *status, contentType: contentType, records: records}
	if respBody != nil {
		stored.body = *respBody
	}
	return verdict, ids.Nil, stored, nil
}

// settledVerdict reads a claim's recorded status: in flight, failed or succeeded.
// It answers a same-request retry and describes the first call on a mismatch.
func settledVerdict(status *int) claimOutcome {
	switch {
	case status == nil:
		return claimInProgress
	case *status < 200 || *status >= 300:
		// A RECORDED failure — the attempt reached its handler and answered a
		// refusal it could not take back. The tool surface writes one for a run
		// that produced no result; REST writes one when a handler reported that
		// it had already committed before refusing (settleClaim). It is not a
		// replay and not a free key: whether the effect landed is exactly what
		// the recording could not determine, so the body carries the reason and
		// the caller decides.
		return claimFailed
	default:
		return claimReplay
	}
}

// settleClaim records a 2xx outcome for replay. It gives the key back for a
// refusal that saved nothing, so the caller can fix the call and retry under
// the same key. A refusal after a write committed is recorded as failed.
func settleClaim(ctx context.Context, pool *pgxpool.Pool, hold claimHold,
	status int, body, contentType string, committed bool,
) error {
	// A caller that took no claim settles nothing. It reached here after
	// reading somebody else's row — a replay, a mismatch, or an infrastructure
	// failure the door degraded past — and writing under those three columns
	// would be settling an attempt that is not this one.
	if !hold.holdsClaim() {
		return nil
	}
	if claimIsReleased(status, committed) {
		return releaseClaim(ctx, pool, hold)
	}
	return recordClaimOutcome(ctx, pool, hold, status, body, contentType, 0)
}

// claimIsReleased is the rule a refusal is judged by. A key goes back for any
// outcome that is not a success, unless a write already committed. A retry
// would then save a second time, as agents.Registry.settleRun also refuses.
//
// A function rather than an inline condition because it is the whole of what
// settleClaim decides, and a case can then state it without a database — the
// two arms it chooses between are each already held.
func claimIsReleased(status int, committed bool) bool {
	return !committed && (status < 200 || status >= 300)
}

// recordClaimOutcome writes a settled response onto a held claim, whatever that
// response says. settleClaim reaches it for a success; failClaim reaches it for
// a run that produced none.
func recordClaimOutcome(ctx context.Context, pool *pgxpool.Pool, hold claimHold,
	status int, body, contentType string, records int,
) error {
	return database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		// attempt_id, so a settlement lands only on the attempt that made it.
		// Without it a holder whose claim expired mid-flight would overwrite
		// the REPLACEMENT's recorded result, and a later replay would serve the
		// wrong call's document under a key that looks settled.
		_, err := tx.Exec(ctx, `
			UPDATE idempotency_key
			SET response_status = $5, response_body = $6, response_content_type = $7, response_records = $8
			WHERE principal_id = $1 AND key = $2 AND endpoint = $3 AND attempt_id = $4`,
			hold.principalID, hold.key, hold.endpoint, hold.attempt, status, body, contentType, records)
		return err
	})
}

// releaseClaim gives an unsettled key back, so the caller may retry it. Only a
// claim with no recorded response is released: a settled one is a result
// somebody may still replay, and deleting it here would turn a completed call
// into one that executes a second time.
func releaseClaim(ctx context.Context, pool *pgxpool.Pool, hold claimHold) error {
	return database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		// attempt_id here for the harder half of the same reason: a stale
		// release DELETES a live claim, and the key is then free while the
		// attempt holding it is still running — so a third attempt executes
		// beside the second, which is the one thing the key exists to prevent.
		_, err := tx.Exec(ctx, `
			DELETE FROM idempotency_key
			WHERE principal_id = $1 AND key = $2 AND endpoint = $3 AND attempt_id = $4
			  AND response_status IS NULL`,
			hold.principalID, hold.key, hold.endpoint, hold.attempt)
		return err
	})
}

// replayRecorder tees the response so a later replay can repeat it.
type replayRecorder struct {
	http.ResponseWriter
	status int
	buf    bytes.Buffer
}

func (r *replayRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *replayRecorder) Write(p []byte) (int, error) {
	r.buf.Write(p)
	return r.ResponseWriter.Write(p)
}
