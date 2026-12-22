// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The next-step pass.
//
// The row it exists for is a deal drifting: before this it named how long the
// deal had been quiet and nothing a rep could do about it, while the deal's own
// page — reading the same records — said which mail to answer.

import (
	"context"
	"reflect"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type stubDealMoves struct {
	moves map[ids.UUID]crmcontracts.DealStatusCardMove
	asked []ids.UUID
	calls int
	err   error
}

func (s *stubDealMoves) CurrentMoves(
	_ context.Context, dealIDs []ids.UUID,
) (map[ids.UUID]crmcontracts.DealStatusCardMove, error) {
	s.calls++
	s.asked = append(s.asked, dealIDs...)
	return s.moves, s.err
}

func riskRow(dealID ids.UUID) crmcontracts.WorklistItem {
	return crmcontracts.WorklistItem{
		Id:       dealID.String(),
		Source:   "deal_at_risk",
		Category: "deals_at_risk",
		Actions:  []crmcontracts.WorklistItemActions{},
		Subject: &crmcontracts.AttentionSubject{
			Type: subjectDeal,
			Id:   openapi_types.UUID(dealID),
		},
	}
}

func cardMove(action string, args map[string]any) crmcontracts.DealStatusCardMove {
	out := crmcontracts.DealStatusCardMove{Action: action}
	if args != nil {
		out.Arguments = &args
	}
	return out
}

// THE case this pass exists for. A drifting deal arrives naming a problem; the
// card already decided what to do about it, and the row carries that verb and
// that record rather than sending the reader to a second page to find them.
//
// The meeting verb, deliberately: it is the one that travels UNCHANGED, so this
// asserts the ordinary pass-through rather than the single translation
// worklistMoveOf makes (which has its own test below).
func TestADriftingDealCarriesTheCardsMove(t *testing.T) {
	dealID := ids.NewV7()
	booked := ids.NewV7()
	svc := (&Service{}).WithDealMoves(&stubDealMoves{
		moves: map[ids.UUID]crmcontracts.DealStatusCardMove{
			dealID: cardMove("open_meeting_brief", map[string]any{"activity_id": booked.String()}),
		},
	})
	queue := []crmcontracts.WorklistItem{riskRow(dealID)}

	if err := svc.readingDealMoves(context.Background(), queue); err != nil {
		t.Fatalf("naming the step: %v", err)
	}

	move := queue[0].Move
	if move == nil {
		t.Fatal("the drifting deal still names no step — the row the whole pass exists for")
	}
	if move.Action != crmcontracts.WorklistMoveActionOpenMeetingBrief {
		t.Fatalf("the row suggests %q, wanted the card's own verb open_meeting_brief", move.Action)
	}
	// The RECORD, not just the verb. "Read the brief" with nothing named is a
	// control the client cannot draw, which is the state this replaces.
	if move.ActivityId == nil || ids.UUID(*move.ActivityId) != booked {
		t.Fatalf("the move names %v, wanted the meeting the card picked %s", move.ActivityId, booked)
	}
}

// An owner that cannot verify a step leaves the underlying row available.
func TestADealWithoutAVerifiedStepKeepsItsRowUnchanged(t *testing.T) {
	dealID := ids.NewV7()
	moves := &stubDealMoves{moves: map[ids.UUID]crmcontracts.DealStatusCardMove{}}
	svc := (&Service{}).WithDealMoves(moves)
	queue := []crmcontracts.WorklistItem{riskRow(dealID)}

	if err := svc.readingDealMoves(context.Background(), queue); err != nil {
		t.Fatalf("naming the step: %v", err)
	}

	if queue[0].Move != nil {
		t.Fatalf("a deal without verified advice invented the step %+v", queue[0].Move)
	}
	if moves.calls != 1 {
		t.Fatalf("the pass made %d reads for one page, wanted exactly one", moves.calls)
	}
}

// One read for the whole page, and each deal asked for once. A row-at-a-time
// read is the shape this pass was written to avoid, and a duplicate id in the
// ask is that shape half-arrived.
func TestThePageIsReadOnceAndEachDealAskedForOnce(t *testing.T) {
	first, second := ids.NewV7(), ids.NewV7()
	moves := &stubDealMoves{moves: map[ids.UUID]crmcontracts.DealStatusCardMove{}}
	svc := (&Service{}).WithDealMoves(moves)
	// The same deal twice: a queue can hold two rows about one deal, and asking
	// for it twice would be a page-sized read that still grows per row.
	queue := []crmcontracts.WorklistItem{riskRow(first), riskRow(second), riskRow(first)}

	if err := svc.readingDealMoves(context.Background(), queue); err != nil {
		t.Fatalf("naming the step: %v", err)
	}

	if moves.calls != 1 {
		t.Fatalf("the pass made %d reads for one page, wanted exactly one", moves.calls)
	}
	// WHICH deals, not merely how many. A cardinality check alone passes when the
	// pass asks for `first` twice and never asks about `second` at all — the same
	// count, one deal silently unenriched.
	asked := map[ids.UUID]int{}
	for _, id := range moves.asked {
		asked[id]++
	}
	if asked[first] != 1 || asked[second] != 1 || len(asked) != 2 {
		t.Fatalf("the pass asked for %v over three rows naming two deals, "+
			"wanted each of %s and %s exactly once", asked, first, second)
	}
}

// A waiting row names the message a reply would answer, from its own id. The
// card reasons about the deal as a whole and knows no such message, so the more
// specific answer stands rather than being overwritten by the general one.
func TestARowThatAlreadyNamesItsStepKeepsIt(t *testing.T) {
	dealID := ids.NewV7()
	waiting := ids.NewV7()
	svc := (&Service{}).WithDealMoves(&stubDealMoves{
		moves: map[ids.UUID]crmcontracts.DealStatusCardMove{
			dealID: cardMove("create_task", map[string]any{"subject": "Agree the next step"}),
		},
	})
	row := riskRow(dealID)
	answers := openapi_types.UUID(waiting)
	row.Move = &crmcontracts.WorklistMove{
		Action:     crmcontracts.WorklistMoveActionDraftReply,
		ActivityId: &answers,
	}
	queue := []crmcontracts.WorklistItem{row}

	if err := svc.readingDealMoves(context.Background(), queue); err != nil {
		t.Fatalf("naming the step: %v", err)
	}

	if queue[0].Move.Action != crmcontracts.WorklistMoveActionDraftReply {
		t.Fatalf("the card's general step overwrote the row's own: %q", queue[0].Move.Action)
	}
	if queue[0].Move.ActivityId == nil || ids.UUID(*queue[0].Move.ActivityId) != waiting {
		t.Fatalf("the row lost the message it was waiting on: %v", queue[0].Move.ActivityId)
	}
}

// A verb whose operand is not a record carries its arguments and names none.
// Requiring a record here would make create_task undrawable, which is why the
// contract relaxed activity_id in the first place.
func TestAStepWithNoRecordStillTravels(t *testing.T) {
	dealID := ids.NewV7()
	svc := (&Service{}).WithDealMoves(&stubDealMoves{
		moves: map[ids.UUID]crmcontracts.DealStatusCardMove{
			dealID: cardMove("create_task", map[string]any{
				"subject": "Agree the next step on Acme",
				"source":  "manual",
			}),
		},
	})
	queue := []crmcontracts.WorklistItem{riskRow(dealID)}

	if err := svc.readingDealMoves(context.Background(), queue); err != nil {
		t.Fatalf("naming the step: %v", err)
	}

	move := queue[0].Move
	if move == nil || move.Action != crmcontracts.WorklistMoveActionCreateTask {
		t.Fatalf("the create_task step did not reach the row: %+v", move)
	}
	if move.ActivityId != nil {
		t.Fatalf("a step acting on no record named one: %v", move.ActivityId)
	}
	if move.Arguments == nil {
		t.Fatal("the step reached the row with no arguments — the client has nothing to send")
	}
	if (*move.Arguments)["subject"] != "Agree the next step on Acme" {
		t.Fatalf("the verb's own operand did not travel: %+v", *move.Arguments)
	}
}

// The one verb this pass translates, and why it must.
//
// The card spells BOTH mail moves `draft_email` — its own surface draws neither
// as a button, so the difference never had to reach a label. This queue draws
// them, and differently: a reply opens the thread the buyer is waiting on, a
// fresh message starts a new one. A row reading "Draft the email" over an
// unanswered mail would answer that buyer outside their own thread, which is
// the failure the contract names when it refuses to collapse the two verbs.
//
// The card's own reason for this move says "draft the reply" in as many words,
// so the row saying anything else is the two halves of one screen disagreeing.
func TestAnUnansweredMailReachesTheRowAsAReply(t *testing.T) {
	dealID := ids.NewV7()
	waiting := ids.NewV7()
	svc := (&Service{}).WithDealMoves(&stubDealMoves{
		moves: map[ids.UUID]crmcontracts.DealStatusCardMove{
			// Exactly what dealstatus/move.go's unansweredInbound arm builds.
			dealID: cardMove("draft_email", map[string]any{"activity_id": waiting.String()}),
		},
	})
	queue := []crmcontracts.WorklistItem{riskRow(dealID)}

	if err := svc.readingDealMoves(context.Background(), queue); err != nil {
		t.Fatalf("naming the step: %v", err)
	}

	move := queue[0].Move
	if move.Action != crmcontracts.WorklistMoveActionDraftReply {
		t.Fatalf("an unanswered mail reached the row as %q — the reader is offered a fresh message "+
			"where the card said to answer the one they are waiting on", move.Action)
	}
	if move.ActivityId == nil || ids.UUID(*move.ActivityId) != waiting {
		t.Fatalf("the reply names %v, wanted the mail being answered %s", move.ActivityId, waiting)
	}
}

func TestAMeetingFollowUpReachesTheRowAsAFreshMessage(t *testing.T) {
	dealID, meeting, attendee := ids.NewV7(), ids.NewV7(), ids.NewV7()
	svc := (&Service{}).WithDealMoves(&stubDealMoves{
		moves: map[ids.UUID]crmcontracts.DealStatusCardMove{
			// The shape dealstatus/followup.go's followUpMove stores.
			dealID: cardMove("draft_email", map[string]any{
				"activity_id": meeting.String(),
				"links":       []any{map[string]any{"entity_type": "contact", "entity_id": attendee.String()}},
			}),
		},
	})
	queue := []crmcontracts.WorklistItem{riskRow(dealID)}
	if err := svc.readingDealMoves(context.Background(), queue); err != nil {
		t.Fatalf("naming the step: %v", err)
	}
	move := queue[0].Move
	if move.Action != crmcontracts.WorklistMoveActionDraftEmail || move.ActivityId != nil {
		t.Fatalf("the follow-up reached the row as %q naming %v — a reply to the meeting, where the card "+
			"said to write to its attendees", move.Action, move.ActivityId)
	}
}

// A deal nobody has contacted yet. The card's firstOutreach arm builds its move
// with NO arguments — move(ActionDraftEmail, reason, nil) — and the card
// normalizes that nil to an empty object rather than leaving it null. So this is
// a shape production really produces, and the row must still offer the verb: a
// first outreach names no message because there is no message yet.
func TestAnOpeningOutreachCarriesNoRecordAndStillDraws(t *testing.T) {
	dealID := ids.NewV7()
	svc := (&Service{}).WithDealMoves(&stubDealMoves{
		moves: map[ids.UUID]crmcontracts.DealStatusCardMove{
			dealID: cardMove("draft_email", map[string]any{}),
		},
	})
	queue := []crmcontracts.WorklistItem{riskRow(dealID)}

	if err := svc.readingDealMoves(context.Background(), queue); err != nil {
		t.Fatalf("naming the step: %v", err)
	}

	move := queue[0].Move
	if move == nil || move.Action != crmcontracts.WorklistMoveActionDraftEmail {
		t.Fatalf("the opening outreach did not reach the row: %+v", move)
	}
	if move.ActivityId != nil {
		t.Fatalf("a move built with no arguments named a record: %v", move.ActivityId)
	}
}

// An activity_id the card wrote as something other than a uuid names no record
// this client can open. Carrying it through would draw a control that fails
// when it is pressed, which is worse than drawing none.
func TestAnUnreadableRecordArgumentNamesNoRecord(t *testing.T) {
	dealID := ids.NewV7()
	svc := (&Service{}).WithDealMoves(&stubDealMoves{
		moves: map[ids.UUID]crmcontracts.DealStatusCardMove{
			dealID: cardMove("draft_email", map[string]any{"activity_id": "not-a-uuid"}),
		},
	})
	queue := []crmcontracts.WorklistItem{riskRow(dealID)}

	if err := svc.readingDealMoves(context.Background(), queue); err != nil {
		t.Fatalf("naming the step: %v", err)
	}

	if queue[0].Move.ActivityId != nil {
		t.Fatalf("an unparseable record reached the wire as %v", queue[0].Move.ActivityId)
	}
}

// A row about a contact is not a deal row. Asking for it would send a contact's
// id into a deal-keyed read, and the answer would be a miss dressed as one.
func TestOnlyDealRowsAreAskedAbout(t *testing.T) {
	moves := &stubDealMoves{moves: map[ids.UUID]crmcontracts.DealStatusCardMove{}}
	svc := (&Service{}).WithDealMoves(moves)
	contact := riskRow(ids.NewV7())
	contact.Subject.Type = "contact"
	queue := []crmcontracts.WorklistItem{contact}

	if err := svc.readingDealMoves(context.Background(), queue); err != nil {
		t.Fatalf("naming the step: %v", err)
	}

	if moves.calls != 0 {
		t.Fatalf("a contact row provoked %d deal reads, wanted none", moves.calls)
	}
}

// An installation with no card service is one whose deal rows say what they
// said before this pass existed. Absent is not empty and it is not an error.
func TestAnUnboundMoveReaderLeavesEveryRowAlone(t *testing.T) {
	queue := []crmcontracts.WorklistItem{riskRow(ids.NewV7())}

	if err := (&Service{}).readingDealMoves(context.Background(), queue); err != nil {
		t.Fatalf("an unbound reader failed the page: %v", err)
	}

	if queue[0].Move != nil {
		t.Fatalf("an unbound reader invented the step %+v", queue[0].Move)
	}
}

func TestLinkedTasksDoNotInheritDealRecommendations(t *testing.T) {
	dealID := ids.NewV7()
	reader := &stubDealMoves{moves: map[ids.UUID]crmcontracts.DealStatusCardMove{dealID: cardMove("open_task", nil)}}
	svc := (&Service{}).WithDealMoves(reader)
	task := riskRow(dealID)
	task.Source = "task"
	notice := riskRow(dealID)
	notice.Source = "notice"
	queue := []crmcontracts.WorklistItem{task, notice, riskRow(dealID)}
	if err := svc.readingDealMoves(context.Background(), queue); err != nil {
		t.Fatal(err)
	}
	if queue[0].Move != nil || queue[1].Move != nil || queue[2].Move == nil {
		t.Fatalf("only deal work may inherit the deal's recommendation: %+v", queue)
	}
}

func TestWorklistPreservesTheDealRecommendationsScopedBasis(t *testing.T) {
	at := time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC)
	basis := &crmcontracts.WorkEvidenceBasis{
		Kind: "request_review", Scope: "deal", SourceActivityId: openapi_types.UUID(ids.NewV7()),
		SourceAt: at.AddDate(0, 0, -200), SourceVersion: new(crmcontracts.RowVersion(1)), EvaluatedAt: at,
		SourcePrecision: crmcontracts.OccurredPrecisionOccurredPrecisionInstant, PolicyVersion: "fixture",
	}
	move := worklistMoveOf(crmcontracts.DealStatusCardMove{Action: "create_task", Basis: basis})
	if !reflect.DeepEqual(move.Basis, basis) {
		t.Fatalf("Worklist lost the deal basis: %+v", move.Basis)
	}
}

func TestABlockedConversationLeavesTheDealTaskAvailable(t *testing.T) {
	t.Parallel()
	task := ids.NewV7()
	card := cardMove("open_task", map[string]any{"activity_id": task.String()})
	card.FollowUpMove = &crmcontracts.WorklistMove{
		Action:  crmcontracts.WorklistMoveActionNone,
		Basis:   &crmcontracts.WorkEvidenceBasis{},
		Blocker: new("ambiguous_recipient"),
	}
	for _, action := range []crmcontracts.WorklistMoveAction{crmcontracts.WorklistMoveActionNone, crmcontracts.WorklistMoveActionDraftReply} {
		card.FollowUpMove.Action = action
		move := worklistMoveOf(card)
		if move.Action != crmcontracts.WorklistMoveActionOpenTask || move.ActivityId == nil || ids.UUID(*move.ActivityId) != task {
			t.Fatalf("blocked conversation hid the task: %+v", move)
		}
	}
}
