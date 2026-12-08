// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// scheduledByInstruction holds a message at fire, directs it for a moment
// three hours ahead, and returns it waiting under that recorded decision.
func scheduledByInstruction(t *testing.T) (*preflightEnv, ids.UUID) {
	t.Helper()
	p, id := heldByAnObjectionAtFire(t)
	review := p.liveReviewFor(t, id)
	body := confirmationFor(t, p.AppEnv, review)
	body["scheduled_at"] = momentIn(3 * time.Hour)
	body["scheduled_tz"] = "UTC"
	if status := p.Call(t, "POST", "/v1/communication-reviews/"+review+"/direct-send", body, nil, nil); status != http.StatusAccepted {
		t.Fatalf("Send anyway with a moment → %d, want 202", status)
	}
	return p, id
}

type waitingMessage struct {
	Version     int64  `json:"version"`
	Status      string `json:"status"`
	ScheduledAt string `json:"scheduled_at"`
}

func (p *preflightEnv) waitingMessage(t *testing.T, id ids.UUID) waitingMessage {
	t.Helper()
	var row waitingMessage
	if status := p.Call(t, "GET", "/v1/scheduled-sends/"+id.String(), nil, nil, &row); status != http.StatusOK {
		t.Fatalf("reading the scheduled send → %d", status)
	}
	return row
}

// moveStatus asks to move a message to a later moment and answers the HTTP
// status, leaving the check on what changed to the caller.
func (p *preflightEnv) moveStatus(t *testing.T, id ids.UUID, at time.Time) int {
	t.Helper()
	current := p.waitingMessage(t, id)
	return p.Call(t, "PATCH", "/v1/scheduled-sends/"+id.String(),
		AnyMap{"scheduled_at": at.UTC().Format(time.RFC3339), "scheduled_tz": "UTC"},
		map[string]string{"If-Match": strconv.FormatInt(current.Version, 10)}, nil)
}

func (p *preflightEnv) instructionStatus(t *testing.T) string {
	t.Helper()
	var status string
	if err := p.Owner.QueryRow(t.Context(), `SELECT status FROM communication_instruction`).Scan(&status); err != nil {
		t.Fatalf("reading the decision: %v", err)
	}
	return status
}

// A decision that still answers the refusal lets the message move, and
// looking at it spends nothing.
func TestRescheduleUnderAStandingInstructionIsAcceptedAndSpendsNothing(t *testing.T) {
	t.Parallel()
	p, id := scheduledByInstruction(t)
	if status := p.moveStatus(t, id, clocktest.Now(t).Add(5*time.Hour)); status != http.StatusOK {
		t.Fatalf("moving a message whose decision still answers → %d, want 200", status)
	}
	if got := p.instructionStatus(t); got != "directed" {
		t.Fatalf("the decision reads %q after the check, want directed", got)
	}
	if got := p.waitingMessage(t, id).Status; got != activities.ScheduledStatusScheduled {
		t.Fatalf("the message reads %q, want scheduled", got)
	}
}

// A stop recorded after the decision means the decision no longer answers the
// refusal. The move is refused, and the row stays as it was.
func TestRescheduleRefusesADecisionAStopHasOvertaken(t *testing.T) {
	t.Parallel()
	p, id := scheduledByInstruction(t)
	p.grantCorrespondenceConsent(t)
	p.withdrawConsent(t)
	before := p.waitingMessage(t, id)
	if status := p.moveStatus(t, id, clocktest.Now(t).Add(5*time.Hour)); status != http.StatusConflict {
		t.Fatalf("moving a message whose decision a stop overtook → %d, want 409", status)
	}
	if after := p.waitingMessage(t, id); after != before {
		t.Fatalf("the row reads %+v after the refusal, want %+v", after, before)
	}
	if got := p.instructionStatus(t); got != "directed" {
		t.Fatalf("the decision reads %q after the refusal, want directed", got)
	}
}

// A decision revoked or expired no longer stands over the message, so
// the ordinary refusal applies to the move.
func TestRescheduleRefusesARevokedOrExpiredDecision(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"revoked": `UPDATE communication_instruction SET status = 'revoked', revoked_at = now(),
			revoked_by = directed_by, revoked_reason = 'withdrawn by the test'`,
		"expired": `UPDATE communication_instruction SET status = 'expired'`,
	} {
		t.Run(name, func(t *testing.T) {
			p, id := scheduledByInstruction(t)
			if _, err := p.Owner.Exec(t.Context(), change); err != nil {
				t.Fatal(err)
			}
			before := p.waitingMessage(t, id)
			if status := p.moveStatus(t, id, clocktest.Now(t).Add(5*time.Hour)); status != http.StatusConflict {
				t.Fatalf("moving a message whose decision is %s → %d, want 409", name, status)
			}
			if after := p.waitingMessage(t, id); after != before {
				t.Fatalf("the row reads %+v after the refusal, want %+v", after, before)
			}
		})
	}
}
