// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package openchannel

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/margince/margince/backend/pkg/extension"
)

// The queued requests the drain fixtures act on. Canonical uuids because the
// ledger refuses anything else for an entity id, which is the core's own check
// and one the fake runs rather than waves through.
const (
	firstRequestID  = "7d2f4c11-9b83-4e6a-8f05-2a1c7b6d3e94"
	secondRequestID = "c0a83f26-15d7-4b8e-9a31-6f4d2e8b7c05"
	landedActivity  = "42b91e70-3c85-4d19-b6a7-8e05f1c2d3a4"
)

// queuedRow scripts one row of queuedColumns, in that order, so a column added
// to the projection is ONE edit in the fixtures rather than one per row.
func queuedRow(id string, attempts int, body string) []any {
	return []any{id, ownerUserID, ownerRef, []byte(body), signedAt, attempts, false}
}

// draining is the Runtime a tick meets: nobody behind it, which is what the core
// mints for a scheduled job, and one batch of rows waiting.
func draining(rows ...[]any) *fakeRuntime {
	rt := newRuntime().unattended()
	rt.tx.queryRows = rows
	return rt
}

// landable is a document the record builder accepts, so a test about the drain's
// own decisions is not also a test about the envelope.
func landable(tb testing.TB, messageID string) string {
	tb.Helper()
	doc := landableArrival()
	doc.MessageID = messageID
	return string(arrivalJSON(tb, doc))
}

// accepted is what the core answers for a record it kept.
func accepted() extension.Result {
	return extension.Result{
		Ref:         extension.Ref{Type: "activity", ID: landedActivity},
		Disposition: extension.DispositionAccepted,
	}
}

// A queued request becomes a timeline entry without anyone clicking, landed
// under the OWNER's name — the member frozen on the row at arrival, never
// anything the anonymous sender chose.
func TestAQueuedRequestBecomesATimelineEntryUnderTheOwnersName(t *testing.T) {
	t.Parallel()
	rt := draining(queuedRow(firstRequestID, 0, landable(t, "m-1")))
	rt.results = []extension.Result{accepted()}
	if err := drain(context.Background(), rt); err != nil {
		t.Fatalf("draining: %v", err)
	}
	if len(rt.ingested) != 1 {
		t.Fatalf("the tick handed the core %d record(s); one request was waiting", len(rt.ingested))
	}
	if string(rt.ingestedFor[0]) != ownerUserID {
		t.Fatalf("the record was landed for %q; it is the endpoint owner's authority that bounds it", rt.ingestedFor[0])
	}
	sql, args := rt.tx.statementMentioning(t, "activity_id = nullif")
	if !strings.Contains(sql, "SET state =") {
		t.Fatalf("the advance does not set the state:\n%s", sql)
	}
	// The state is chosen in the statement — landed, or withdrawn where an
	// archive got here first — so both spellings are arguments and the test
	// names them rather than the placeholder that happens to carry each.
	if args[1] != stateLanded || args[2] != landedActivity {
		t.Fatalf("the row was advanced to %v naming activity %v", args[1], args[2])
	}
	if args[4] != stateWithdrawn {
		t.Fatalf("the advance offers %v as its other state; an archive that arrived first "+
			"has to land the row withdrawn", args[4])
	}
}

// Once a request lands, its body is the core's: the row keeps the activity it
// became and lets go of what the sender wrote.
func TestALandedRequestKeepsNoBody(t *testing.T) {
	t.Parallel()
	rt := draining(queuedRow(firstRequestID, 0, landable(t, "m-1")))
	rt.results = []extension.Result{accepted()}
	if err := drain(context.Background(), rt); err != nil {
		t.Fatalf("draining: %v", err)
	}
	sql, _ := rt.tx.statementMentioning(t, "activity_id = nullif")
	if !strings.Contains(sql, "body = NULL") {
		t.Fatalf("the landing keeps the body:\n%s", sql)
	}
}

// The rule the whole file exists to keep: a record is ingested with NONE of this
// unit's transactions open, and the row moves only afterwards.
//
// Both halves are asserted, because they fail differently. Nesting hangs a small
// connection pool in production and is refused by the fake exactly as the core
// refuses it; advancing first loses the message when the ingest then fails.
func TestARecordIsIngestedOutsideEveryTransactionAndTheRowMovesAfterwards(t *testing.T) {
	t.Parallel()
	rt := draining(
		queuedRow(firstRequestID, 0, landable(t, "m-1")),
		queuedRow(secondRequestID, 0, landable(t, "m-2")),
	)
	rt.results = []extension.Result{accepted(), accepted()}
	if err := drain(context.Background(), rt); err != nil {
		t.Fatalf("draining: %v", err)
	}
	// One statement had been issued when the first record was handed over: the
	// batch read. Anything more means a row was advanced before the core had
	// answered for it.
	if got := rt.ingestedAfter[0]; got != 1 {
		t.Fatalf("%d statement(s) had run when the first record was ingested; only the batch read may have", got)
	}
	if got := rt.ingestedAfter[1]; got != 2 {
		t.Fatalf("%d statement(s) had run when the second record was ingested; the first request's own advance is the only one that may have", got)
	}
}

// A skip is a SUCCESS. The core drops a wholly-internal message deliberately and
// commits a breadcrumb; treating that as a failure would retry a deliberate drop
// forever, on a cadence.
func TestASkippedRecordAdvancesTheRowJustAsAnAcceptedOneDoes(t *testing.T) {
	t.Parallel()
	rt := draining(queuedRow(firstRequestID, 0, landable(t, "m-1")))
	rt.results = []extension.Result{{Disposition: extension.DispositionSkipped}}
	if err := drain(context.Background(), rt); err != nil {
		t.Fatalf("a deliberate drop was reported as a failure: %v", err)
	}
	_, args := rt.tx.statementMentioning(t, "activity_id = nullif")
	if args[1] != stateLanded {
		t.Fatalf("a skipped request was left in state %v, so the next tick offers it again", args[1])
	}
	if args[2] != "" {
		t.Fatalf("a skipped request named activity %v; a skip creates no entry to name", args[2])
	}
}

// A record the core's grammar refuses is this row's own terminal fault, and it
// arrives as a DISPOSITION rather than an error.
//
// The core moved that distinction into its return value so a unit can tell "the
// core skipped this deliberately" from "I built something it cannot use"
// without matching on an error class — a change that must not quietly turn a
// permanent refusal into a landing. What a member reads on their own screen is
// the same class it always was.
func TestARecordTheCoreCannotRepresentParksRatherThanLanding(t *testing.T) {
	t.Parallel()
	rt := draining(queuedRow(firstRequestID, 0, landable(t, "m-1")))
	rt.results = []extension.Result{{
		Disposition: extension.DispositionUnrepresentable,
		Reason:      "activity.body: too long",
	}}
	if err := drain(context.Background(), rt); err != nil {
		t.Fatalf("a request only its own sender can fix failed the tick: %v", err)
	}
	_, args := rt.tx.statementMentioning(t, "last_error_class = $3")
	if args[1] != stateParked {
		t.Fatalf("the request was left in state %v; the same bytes build the same record every time", args[1])
	}
	if args[2] != classRefusedByTheCore.Class {
		t.Fatalf("the row records class %v, want %v — a disposition must reach the same class the "+
			"error class did, or a member reads something new for an unchanged fact",
			args[2], classRefusedByTheCore.Class)
	}
	if len(rt.tx.audited) != 1 {
		t.Fatalf("parking recorded %d ledger row(s); a message this installation accepted and will "+
			"never act on is a fact somebody asks about", len(rt.tx.audited))
	}
	// The core's own complaint travels into the ledger row: the class says
	// which wall the message hit, and only this says what about the message hit
	// it — which is the whole of what the sender can act on.
	if detail := string(rt.tx.audited[0].Detail); !strings.Contains(detail, "activity.body: too long") {
		t.Errorf("the ledger row reads %s, want it to carry the core's reason", detail)
	}
}

// An outcome this build has never heard of is NOT an acceptance.
//
// The published contract says so, and a switch that landed everything except
// the refusals it knows would mark a future one as landed the day it ships —
// silently, on a row nobody looks at again.
func TestADispositionThisBuildDoesNotKnowIsNotALanding(t *testing.T) {
	t.Parallel()
	rt := draining(queuedRow(firstRequestID, 0, landable(t, "m-1")))
	rt.results = []extension.Result{{Disposition: extension.Disposition("from_a_later_core")}}
	if err := drain(context.Background(), rt); err != nil {
		t.Fatalf("an unknown disposition failed the tick: %v", err)
	}
	_, args := rt.tx.statementMentioning(t, "last_error_class = $3")
	if args[1] != stateParked {
		t.Fatalf("an unrecognised outcome left the request in state %v, want it parked rather than "+
			"marked as landed", args[1])
	}
}

// A request nothing will ever land parks on the FIRST attempt rather than
// spending five ticks at the head of a queue, and parking is never a silent
// drop: the row stays, carrying the class, and a ledger row says what happened.
func TestARequestNothingWillEverLandParksVisiblyAtOnce(t *testing.T) {
	t.Parallel()
	rt := draining(queuedRow(firstRequestID, 0, "not the document at all"))
	if err := drain(context.Background(), rt); err != nil {
		t.Fatalf("a request only its own sender can fix failed the tick: %v", err)
	}
	if len(rt.ingested) != 0 {
		t.Fatal("a document this connector cannot read was handed to the core anyway")
	}
	_, args := rt.tx.statementMentioning(t, "last_error_class = $3")
	if args[1] != stateParked {
		t.Fatalf("the request was left in state %v; nothing will ever land it", args[1])
	}
	if args[2] != classPayloadUnusable.Class {
		t.Fatalf("the row records class %v", args[2])
	}
	if len(rt.tx.audited) != 1 || rt.tx.audited[0].ID != firstRequestID {
		t.Fatalf("parking recorded %d ledger row(s); a message this installation accepted and will never act on is a fact somebody asks about", len(rt.tx.audited))
	}
	if rt.tx.published[0].Verb != eventRequestParked {
		t.Fatalf("parking published %q", rt.tx.published[0].Verb)
	}
}

// A stall that a human can repair keeps its place in the queue until the cap,
// and parks there — visibly — rather than being retried forever or dropped.
func TestARepeatedlyStallingRequestKeepsItsPlaceUntilTheCap(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		attempts int
		want     string
		ledger   int
	}{
		{"below the cap", 0, stateWaiting, 0},
		{"one short of it", maxDrainAttempts - 2, stateWaiting, 0},
		{"reaching it", maxDrainAttempts - 1, stateParked, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rt := draining(queuedRow(firstRequestID, tc.attempts, landable(t, "m-1")))
			rt.ingestErrs = []error{fmt.Errorf("%w: that member was archived", extension.ErrForbidden)}
			err := drain(context.Background(), rt)
			if class, marked := extension.FailureClassOf(err); !marked || class.Class != classMemberNotPermitted.Class {
				t.Fatalf("the tick reported %v; a stall nobody else shares is still the tick landing nothing", err)
			}
			_, args := rt.tx.statementMentioning(t, "last_error_class = $3")
			if args[1] != tc.want {
				t.Fatalf("after %d prior attempt(s) the request is in state %v, want %v", tc.attempts, args[1], tc.want)
			}
			if len(rt.tx.audited) != tc.ledger {
				t.Fatalf("it recorded %d ledger row(s), want %d — parking is the fact worth recording and a retry is not", len(rt.tx.audited), tc.ledger)
			}
		})
	}
}

// A capture pipeline nobody can reach POSTPONES the tick rather than failing it.
// Failing spends the child's attempts and discards the row, which at this cadence
// manufactures one piece of dead work a minute for the length of an outage — each
// of them a banner saying a human must intervene in work no human can help with.
func TestAnUnreachableCapturePipelinePostponesTheTick(t *testing.T) {
	t.Parallel()
	rt := draining(
		queuedRow(firstRequestID, 0, landable(t, "m-1")),
		queuedRow(secondRequestID, 0, landable(t, "m-2")),
	)
	rt.ingestErrs = []error{errors.New("dial: connection refused"), errors.New("dial: connection refused")}
	err := drain(context.Background(), rt)
	class, marked := extension.FailureClassOf(err)
	if !marked || class.Class != classCaptureUnavailable.Class {
		t.Fatalf("the tick reported %v", err)
	}
	delay, postponed := extension.RescheduleAfter(err)
	if !postponed {
		t.Fatal("an outage failed the tick, so an outage of any length manufactures dead work at the cadence")
	}
	if delay != pollRetryDelay {
		t.Fatalf("it postponed by %s and the dispatcher ticks every %s", delay, pollRetryDelay)
	}
}

// A tick whose own context is done did not meet an outage: it met its own window,
// and every later tick spends the same window and expires in the same place.
// Postponing that hides a drain that can never finish.
func TestATickThatRanOutOfItsOwnWindowFailsRatherThanPostponing(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rt := draining(queuedRow(firstRequestID, 0, landable(t, "m-1")))
	rt.ingestErrs = []error{errors.New("dial: connection refused")}
	err := drain(ctx, rt)
	if _, postponed := extension.RescheduleAfter(err); postponed {
		t.Fatal("a tick that ran out of wall clock postponed itself, which hides a fan-out that can never finish behind a row that looks patient")
	}
	if class, marked := extension.FailureClassOf(err); !marked || class.Class != classCaptureUnavailable.Class {
		t.Fatalf("the tick reported %v", err)
	}
}

// A composition that does not admit this unit's ingress needs a human. Postponing
// it would be the unit quietly deciding not to tell anybody.
func TestBeingRefusedAtTheCapturePortFailsRatherThanPostponing(t *testing.T) {
	t.Parallel()
	rt := draining(queuedRow(firstRequestID, 0, landable(t, "m-1")))
	rt.ingestErrs = []error{extension.ErrIngressNotDeclared}
	err := drain(context.Background(), rt)
	if _, postponed := extension.RescheduleAfter(err); postponed {
		t.Fatal("a mis-composed installation postponed itself, so nothing on any screen would ever say so")
	}
	if class, _ := extension.FailureClassOf(err); class.Class != classCaptureNotDeclared.Class {
		t.Fatalf("the tick reported class %q", class.Class)
	}
}

// Requests stalling for DIFFERENT reasons is not one outage, and the class for it
// says so rather than picking one request's cause to speak for the rest.
func TestRequestsStallingDifferentlyAreNotReportedAsOneOutage(t *testing.T) {
	t.Parallel()
	rt := draining(
		queuedRow(firstRequestID, 0, landable(t, "m-1")),
		queuedRow(secondRequestID, 0, landable(t, "m-2")),
	)
	rt.ingestErrs = []error{
		errors.New("dial: connection refused"),
		fmt.Errorf("%w: that member was archived", extension.ErrForbidden),
	}
	err := drain(context.Background(), rt)
	if _, postponed := extension.RescheduleAfter(err); postponed {
		t.Fatal("several unrelated problems postponed the tick, so none of their owners is told")
	}
	if class, _ := extension.FailureClassOf(err); class.Class != classEveryRequestFailed.Class {
		t.Fatalf("the tick reported class %q", class.Class)
	}
}

// One request's failure does not stop the others, and a tick that landed anything
// is a tick that worked: reporting it as failed would put a banner on a pass that
// delivered messages.
func TestOneStalledRequestDoesNotFailATickThatLandedAnother(t *testing.T) {
	t.Parallel()
	rt := draining(
		queuedRow(firstRequestID, 0, landable(t, "m-1")),
		queuedRow(secondRequestID, 0, landable(t, "m-2")),
	)
	rt.results = []extension.Result{accepted()}
	rt.ingestErrs = []error{nil, errors.New("dial: connection refused")}
	if err := drain(context.Background(), rt); err != nil {
		t.Fatalf("a tick that landed a message reported %v", err)
	}
	if len(rt.ingested) != 2 {
		t.Fatalf("the tick stopped after %d record(s); one request's failure is not the others' problem", len(rt.ingested))
	}
}

// The batch is BOUNDED and taken oldest first. Unbounded, one flooded endpoint
// spends every other member's turn and the child's wall clock with it.
func TestTheTickTakesABoundedBatchOldestFirst(t *testing.T) {
	t.Parallel()
	rt := draining()
	if err := drain(context.Background(), rt); err != nil {
		t.Fatalf("draining an empty queue: %v", err)
	}
	sql, args := rt.tx.statementMentioning(t, "ORDER BY q.received_at")
	if !strings.Contains(sql, "LIMIT $2") {
		t.Fatalf("the batch read is unbounded:\n%s", sql)
	}
	if args[0] != stateWaiting || args[1] != drainBatch {
		t.Fatalf("the read took %v rows in state %v", args[1], args[0])
	}
}

// An empty queue is not a failure, and a tick that found nothing must not report
// one: at this cadence that is a dead row a minute saying a schedule ran.
func TestAnEmptyQueueIsNotAFailure(t *testing.T) {
	t.Parallel()
	rt := draining()
	if err := drain(context.Background(), rt); err != nil {
		t.Fatalf("an empty queue reported %v", err)
	}
	if len(rt.tx.audited) != 0 {
		t.Fatal("a tick that found nothing wrote a ledger row, which is one per cadence forever to say a schedule ran")
	}
}

// A fleet-wide outage must not spend a request's own attempt budget. The cap is
// there to stop ONE request being retried forever on a fault of its own; an
// unreachable capture pipeline is a fault of nothing in the row, and every
// waiting row gets the same answer in the same tick. Counting it would park an
// installation's whole queue the moment an outage outlived five cadences — and
// classCaptureUnavailable's remedy tells an operator, in those words, that no
// received request is lost and the drain catches up by itself.
func TestAnOutageDoesNotSpendTheRequestsOwnAttemptBudget(t *testing.T) {
	t.Parallel()
	req := queued{id: "11111111-1111-1111-1111-111111111111", attempts: maxDrainAttempts - 1}
	rt := &fakeRuntime{tx: &fakeTx{}}
	if err := markStalled(context.Background(), rt, req, classCaptureUnavailable, false, ""); err != nil {
		t.Fatalf("marking stalled: %v", err)
	}
	_, args := rt.tx.statementMentioning(t, "SET state =")
	if args[1] != stateWaiting {
		t.Fatalf("a request on its last attempt was moved to %v by an outage — the queue parks itself "+
			"the moment an outage outlives the cadence budget, which the class promises cannot happen", args[1])
	}
	if args[4] != 0 {
		t.Fatalf("an outage spent %v of the request's own attempt budget", args[4])
	}
}

// AND THE EXEMPTION MUST NOT LEAK. Every class below is one production's own
// classifier hands to markStalled for a fault the ROW owns — a member whose
// authority went, a body the core will not take, a record that is gone. Each
// must still spend the budget and park at the cap, or the exemption above has
// swallowed the very thing the cap exists to bound and a permanent fault is
// retried on every cadence forever.
//
// Driven through drainFailure rather than named directly, so a class that stops
// being reachable, or a new one that starts landing in the shared bucket, fails
// here instead of quietly widening the exemption.
func TestAFaultTheRequestOwnsStillSpendsItsBudget(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		cause error
	}{
		{"a member whose authority is gone", extension.ErrForbidden},
		{"a body the core refuses", extension.ErrInvalid},
		{"a record that no longer exists", extension.ErrNotFound},
		{"a record that changed under the attempt", extension.ErrConflict},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			class, terminal := drainFailure(tc.cause)
			if class.Class == classCaptureUnavailable.Class {
				t.Fatalf("%v is classified as the shared outage class, which is exempt from the attempt "+
					"budget — a fault this request owns would be retried on every cadence forever", tc.cause)
			}
			req := queued{id: "11111111-1111-1111-1111-111111111111", attempts: maxDrainAttempts - 1}
			rt := &fakeRuntime{tx: &fakeTx{}}
			if err := markStalled(context.Background(), rt, req, class, terminal, ""); err != nil {
				t.Fatalf("marking stalled: %v", err)
			}
			_, args := rt.tx.statementMentioning(t, "SET state =")
			if args[1] != stateParked {
				t.Fatalf("a request on its last attempt was left %v by a fault of its own", args[1])
			}
			if args[4] != 1 {
				t.Fatalf("a fault the request owns spent %v of its budget, want 1", args[4])
			}
		})
	}
}

func TestRequestedTaskUsesTheMessageAsItsReplayKey(t *testing.T) {
	row := queuedRow(firstRequestID, 0, landable(t, "m-1"))
	row[len(row)-1] = true
	rt := draining(row)
	rt.results = []extension.Result{accepted(), accepted()}
	if err := drain(context.Background(), rt); err != nil {
		t.Fatal(err)
	}
	if len(rt.ingested) != 2 {
		t.Fatal("missing task")
	}
	task := rt.ingested[1]
	if task.Key != "task:"+landedActivity || task.Activity.SourceActivityID != landedActivity || !task.Activity.NextWorkday || task.Activity.AssigneeID != ownerUserID {
		t.Fatalf("task=%+v", task.Activity)
	}
	if err := task.Validate(); err != nil {
		t.Fatal(err)
	}
}
