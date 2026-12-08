// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A seat change committed after the early seat gate answered and before the
// provider call. The window is where pacing runs, so a policy changes the
// seat there, the way an admin's deactivation would land.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/comms"
)

type seatChangeDuringPacing struct {
	t      *testing.T
	p      *preflightEnv
	change string
	ran    bool
}

func (s *seatChangeDuringPacing) Name() string { return "seat changed during pacing" }

func (s *seatChangeDuringPacing) Wait(context.Context, comms.Delivery) time.Duration {
	if !s.ran {
		s.ran = true
		if err := apptest.InWorkspace(s.p.AppEnv, s.t, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), `UPDATE app_user SET `+s.change+` WHERE id = $1`, s.p.user)
			return err
		}); err != nil {
			s.t.Errorf("changing the sender's seat: %v", err)
		}
	}
	return 0
}

func TestASeatChangedBeforeTheWireStopsAPersonalSend(t *testing.T) {
	t.Parallel()
	cases := map[string]struct{ change, reason string }{
		"deactivated": {`status = 'deactivated'`, "no longer active"},
		"suspended":   {`status = 'suspended'`, "no longer active"},
		"departed":    {`archived_at = now()`, "no longer active"},
		"read seat":   {`seat_type = 'read'`, "read-only seat"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			p := setupPreflight(t)
			p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
			p.stakeADeal(t)
			sentActivity := p.sendExpectingAcceptance(t, "transactional", "Re: Inbound question", "As discussed.")
			deliveryID, _ := p.deliveryFor(t, sentActivity)
			policy := &seatChangeDuringPacing{t: t, p: p, change: tc.change}

			outcome, captured, _ := p.dispatchOnceWith(t, deliveryID, "", []comms.SendPolicy{policy})

			if !policy.ran {
				t.Fatal("the policy never ran, so nothing was committed inside the window")
			}
			if outcome != comms.OutcomeParked {
				t.Fatalf("dispatch after the seat changed inside the window → %q, want parked", outcome)
			}
			if captured.raw != "" {
				t.Error("the message reached the provider although the seat was gone before it was handed over")
			}
			if reason := p.deliveryReason(t, deliveryID); !strings.Contains(reason, tc.reason) {
				t.Errorf("parked reason = %q, want it to say %q", reason, tc.reason)
			}
		})
	}
}
