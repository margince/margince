// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package privacyreads

// Fulfilling an erasure DSR against the REAL privacy.Eraser — exactly the
// composition compose/server.go wires in production (consent.Handlers.WithEraser
// over privacy.NewEraser) — rather than the recordingEraser fake the rest of
// modules/consent's own DSR suite drives. EraseContact anonymizes a contact row IN
// PLACE and never deletes it, so both cases here turn on a fact only the real
// eraser can produce: a genuine ErrNotFound for a subject_ref naming nobody, and a
// genuine nil on a harmless repeat scrub of an already-erased row. A fake can only
// return what a test tells it to, so it cannot stand in for either.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/erasureaccount"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// setupErasureDSR seeds one open erasure DSR naming subjectRef against e's
// pool/workspace, and returns the handler set wired to the real erase path plus
// the store an assertion can read the request back through.
func setupErasureDSR(t *testing.T, e *integration.Env, subjectRef string) (consent.Handlers, *consent.Store, ids.UUID) {
	t.Helper()
	store := consent.NewStore(e.DB())
	created, err := store.CreateDSR(e.Admin(), consent.CreateDSRInput{
		Kind: "erasure", SubjectRef: subjectRef, ReceivedAt: new(time.Date(2026, 8, 21, 0, 0, 0, 0, time.UTC)), DueAt: new(time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)),
	})
	if err != nil {
		t.Fatalf("creating erasure DSR: %v", err)
	}
	h := consent.NewHandlers(e.DB()).WithEraser(privacy.NewEraser(e.DB()).WithEdgeInvalidator(search.RecomputeEdgesForActivities))
	return h, store, created.ID
}

func fulfilErasureDSR(t *testing.T, e *integration.Env, h consent.Handlers, id ids.UUID, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPatch, "/v1/data-subject-requests/"+id.String(),
		strings.NewReader(body)).WithContext(e.Admin())
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.UpdateDataSubjectRequest(w, r, openapi_types.UUID(id))
	return w
}

// dsrValidationField decodes an httperr.Validation problem+json body and
// returns the failing field, so a test can assert WHICH guard fired instead of
// merely that the status code was 422.
func dsrValidationField(t *testing.T, body []byte) string {
	t.Helper()
	var problem struct {
		Details struct {
			Errors []struct {
				Field string `json:"field"`
			} `json:"errors"`
		} `json:"details"`
	}
	if err := json.Unmarshal(body, &problem); err != nil {
		t.Fatalf("decoding problem body: %v", err)
	}
	if len(problem.Details.Errors) != 1 {
		t.Fatalf("want exactly one field error, got %d: %s", len(problem.Details.Errors), body)
	}
	return problem.Details.Errors[0].Field
}

// TestFulfillErasureHTTPRefusesASyntacticallyValidButNonexistentSubject drives
// the real privacy.Eraser (not a fake that always succeeds): ids.Parse proves
// syntax only, so a well-formed UUID that names no contact in this workspace must
// be refused exactly like a subject_ref that never parsed at all, on the genuine
// "SELECT ... WHERE id = $1 found no row" ErrNotFound the real eraser returns —
// and the request must stay open, never certify a deletion that never ran.
func TestFulfillErasureHTTPRefusesASyntacticallyValidButNonexistentSubject(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	h, store, id := setupErasureDSR(t, e, ids.NewV7().String())

	w := fulfilErasureDSR(t, e, h, id, `{"status":"fulfilled","identity_check":"id_document"}`)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a well-formed but nonexistent subject must be refused 422, got %d: %s", w.Code, w.Body)
	}
	if field := dsrValidationField(t, w.Body.Bytes()); field != "subject_ref" {
		t.Fatalf("want the subject_ref field to fail, got %q: %s", field, w.Body)
	}
	after, err := store.GetDSR(e.Admin(), id)
	if err != nil {
		t.Fatalf("reading back: %v", err)
	}
	if after.Status != "open" {
		t.Fatalf("a refused fulfilment must not move the request: status=%q", after.Status)
	}
}

// TestFulfillErasureHTTPIsIdempotentAcrossTwoFulfilments is the load-bearing
// proof for the premise the ErrNotFound-refusal path rests on: EraseContact
// anonymizes a contact row IN PLACE rather than deleting it, so fulfilling the SAME
// erasure request a second time must keep succeeding — the second call finds the
// (now-anonymized) row exactly like the first did, re-runs the scrub harmlessly,
// and returns nil, never ErrNotFound. Only the real eraser can prove this; a fake
// would succeed unconditionally either way. If this test fails, the
// anonymize-in-place premise is wrong and the handler's ErrNotFound refusal is
// blocking a re-fulfil idempotency actually requires to succeed.
func TestFulfillErasureHTTPIsIdempotentAcrossTwoFulfilments(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	contactID := e.SeedContact(t, "Erasure Subject", nil)
	h, store, id := setupErasureDSR(t, e, contactID.String())

	first := fulfilErasureDSR(t, e, h, id, `{"status":"fulfilled","identity_check":"in_person"}`)
	if first.Code != http.StatusOK {
		t.Fatalf("first fulfilment of a real contact must succeed, got %d: %s", first.Code, first.Body)
	}

	// The request is already "fulfilled"; validateDSRUpdate treats a status
	// equal to the current one as a no-op (not a transition), so this is legal
	// to submit again — and it re-triggers the erase side effect.
	second := fulfilErasureDSR(t, e, h, id, `{"status":"fulfilled"}`)
	if second.Code != http.StatusOK {
		t.Fatalf("re-fulfilling an already-erased contact must still succeed (idempotent), got %d: %s",
			second.Code, second.Body)
	}
	// The answer is the first erasure's, from the fixed list: the replay found
	// nothing left, and that does not rewrite what the first one did.
	if got := erasureAnswerOf(t, e, store, id); got != "erased" {
		t.Fatalf("the fulfilled erasure answers %q, want erased", got)
	}
}

// A dispute opened by the fulfilment itself holds the request's history as
// evidence, as one opened before it does. Mutation: read only the dispute the
// request held before the update, and the creation image is redacted.
func TestAnErasureThatOpensADisputeKeepsTheRequestHistory(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	contactID := e.SeedContact(t, "Disputed Erasure Subject", nil)
	h, _, id := setupErasureDSR(t, e, contactID.String())

	w := fulfilErasureDSR(t, e, h, id, `{"status":"fulfilled","identity_check":"in_person","dispute_open":true}`)
	if w.Code != http.StatusOK {
		t.Fatalf("fulfilling while opening a dispute must succeed, got %d: %s", w.Code, w.Body)
	}
	var kept bool
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(e.Admin(), `SELECT after IS NOT NULL FROM audit_log
		 WHERE entity_type='data_subject_request' AND entity_id=$1 AND action='create'`, id).Scan(&kept)
	}); err != nil {
		t.Fatal(err)
	}
	if !kept {
		t.Fatal("the fulfilment opened a dispute and still redacted the request's history")
	}
}

func erasureAnswerOf(t *testing.T, e *integration.Env, store *consent.Store, id ids.UUID) string {
	t.Helper()
	read, err := store.GetDSR(e.Admin(), id)
	if err != nil {
		t.Fatalf("reading the request: %v", err)
	}
	if read.Resolution == nil {
		return ""
	}
	return *read.Resolution
}

// A contact an earlier erasure already anonymised holds nothing more. An
// erasure request on it, fulfilled through the real eraser, answers
// nothing_held instead of claiming an erasure that removed nothing.
//
// Mutation: report a wired object store as uncounted whatever it destroyed,
// or let the contact update run on an anonymised row, and this answers erased.
func TestAnErasureOfAnAlreadyErasedContactAnswersNothingHeld(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	contactID := e.SeedContact(t, "Already Erased", nil)
	// Wired as production wires it: an object store and nothing in it for this
	// contact. A store that holds nothing for the subject destroys nothing.
	eraser := privacy.NewEraser(e.DB()).WithEdgeInvalidator(search.RecomputeEdgesForActivities).WithBlobstore(blobstore.NewMemory())
	if _, err := eraser.EraseContactCounted(e.Admin(), contactID, "test:earlier erasure"); err != nil {
		t.Fatalf("the earlier erasure: %v", err)
	}
	_, store, id := setupErasureDSR(t, e, contactID.String())
	h := consent.NewHandlers(e.DB()).WithEraser(eraser)

	if w := fulfilErasureDSR(t, e, h, id, `{"status":"fulfilled","identity_check":"id_document"}`); w.Code != http.StatusOK {
		t.Fatalf("fulfilling the erasure → %d: %s", w.Code, w.Body)
	}
	if got := erasureAnswerOf(t, e, store, id); got != "nothing_held" {
		t.Fatalf("the erasure of an already-erased contact answers %q, want nothing_held", got)
	}
}

// gatedEraser wraps the real eraser so the test can act WHILE a scrub is in
// flight: it signals entry, blocks until released, then delegates. EraseContact
// runs only after FulfilErasure has already taken the request's FOR UPDATE
// lock, so "inside the gate" is exactly the window the lock must span.
type gatedEraser struct {
	inner   consent.Eraser
	entered chan struct{}
	release chan struct{}
}

func (g *gatedEraser) EraseContactCounted(ctx context.Context, contactID ids.UUID, reason string) (erasureaccount.Account, error) {
	close(g.entered)
	<-g.release
	return g.inner.EraseContactCounted(ctx, contactID, reason)
}

// errLockHeld marks the one expected failure of the probe below: the row is
// locked by the in-flight fulfilment (55P03). Returning it, not nil, keeps
// WithTx on its rollback path. A `FOR UPDATE NOWAIT` that trips 55P03 aborts the
// transaction, and committing it would surface pgx.ErrTxCommitRollback instead
// of the clean signal.
var errLockHeld = errors.New("request row lock held")

// dsrRowLockHeld probes whether the request row is currently locked by another
// transaction, without blocking. `FOR UPDATE NOWAIT` turns a contended lock into
// an immediate 55P03 rather than a wait, so the assertion is deterministic (no
// sleep, no racing timeout). It runs through database.WithTx like every other
// module statement, never over a raw pool connection.
func dsrRowLockHeld(t *testing.T, e *integration.Env, id ids.UUID) bool {
	t.Helper()
	err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		var got ids.UUID
		scanErr := tx.QueryRow(context.Background(),
			`SELECT id FROM data_subject_request WHERE id = $1 FOR UPDATE NOWAIT`, id).Scan(&got)
		if scanErr == nil {
			return nil // the lock was free — nobody is holding it
		}
		var pgErr *pgconn.PgError
		if errors.As(scanErr, &pgErr) && pgErr.Code == "55P03" {
			return errLockHeld
		}
		return scanErr
	})
	if err == nil {
		return false
	}
	if errors.Is(err, errLockHeld) {
		return true
	}
	t.Fatalf("probing the request lock: %v", err)
	return false
}

// TestFulfillErasureHoldsTheRequestLockedAcrossTheErase pins the concurrency
// guarantee the whole FulfilErasure shape exists for: the request's FOR UPDATE
// lock is held for the ENTIRE erase, not dropped between "this fulfil is legal"
// and the scrub. Without it, a second officer could reject or re-fulfil the
// same request in that window — leaving a subject erased on a request the queue
// still shows open or rejected. The gate freezes execution mid-scrub so the
// probe observes the lock while it must be held; a bare fulfil would complete
// too fast to catch the window at all.
func TestFulfillErasureHoldsTheRequestLockedAcrossTheErase(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	contactID := e.SeedContact(t, "Locked Subject", nil)

	store := consent.NewStore(e.DB())
	created, err := store.CreateDSR(e.Admin(), consent.CreateDSRInput{
		Kind: "erasure", SubjectRef: contactID.String(), ReceivedAt: new(time.Date(2026, 8, 21, 0, 0, 0, 0, time.UTC)), DueAt: new(time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)),
	})
	if err != nil {
		t.Fatalf("creating erasure DSR: %v", err)
	}
	gate := &gatedEraser{
		inner:   privacy.NewEraser(e.DB()).WithEdgeInvalidator(search.RecomputeEdgesForActivities),
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	h := consent.NewHandlers(e.DB()).WithEraser(gate)

	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		done <- fulfilErasureDSR(t, e, h, created.ID, `{"status":"fulfilled","identity_check":"id_document"}`)
	}()

	<-gate.entered // the scrub is running ⇒ the request lock must be held now
	if !dsrRowLockHeld(t, e, created.ID) {
		t.Fatal("the request row must stay locked for the whole erase; a concurrent lock succeeded mid-scrub")
	}
	close(gate.release) // let the scrub commit and the fulfil finalize

	w := <-done
	if w.Code != http.StatusOK {
		t.Fatalf("the fulfilment must succeed once the erase completes, got %d: %s", w.Code, w.Body)
	}
	// Once the lock releases the probe finds it free again, and the request has
	// actually reached fulfilled — the lock was held across the scrub, not left
	// dangling.
	if dsrRowLockHeld(t, e, created.ID) {
		t.Fatal("the request lock must release once the fulfilment commits")
	}
	after, err := store.GetDSR(e.Admin(), created.ID)
	if err != nil {
		t.Fatalf("reading back: %v", err)
	}
	if after.Status != "fulfilled" {
		t.Fatalf("the request must end fulfilled, got %q", after.Status)
	}
}
