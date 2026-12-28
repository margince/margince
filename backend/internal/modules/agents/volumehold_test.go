// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/platform/agentvolume"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// cappedCharger admits reservations up to a ceiling on the egress counter.
type cappedCharger struct {
	*countingCharger
	ceiling int
}

func (c cappedCharger) Reserve(ctx context.Context, counter agentvolume.Counter, n int) (agentvolume.Reading, bool, error) {
	if counter == agentvolume.Egress && c.charged[counter]+n > c.ceiling {
		return agentvolume.Reading{Counter: counter, Observed: c.charged[counter], Limit: c.ceiling}, false, nil
	}
	return c.countingCharger.Reserve(ctx, counter, n)
}

// sendingTool runs during while it is still in flight.
type sendingTool struct {
	servingTool
	during func(context.Context)
}

func (s *sendingTool) Handle(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
	if during := s.during; during != nil {
		s.during = nil
		during(ctx)
	}
	return s.servingTool.Handle(ctx, args)
}

func cappedSendRegistry(t *testing.T, tool *sendingTool, ceiling int) (*Registry, *countingCharger, context.Context) {
	t.Helper()
	tool.spec = readToolSpec("send_email")
	tool.spec.RequiredScope, tool.spec.Egress = principal.ScopeSend, true
	charger := newCountingCharger()
	r, _, ctx := chargingRegistry(t, tool, withScope(principal.ScopeSend))
	r.volume = cappedCharger{countingCharger: charger, ceiling: ceiling}
	return r, charger, ctx
}

func TestASendInFlightHoldsItsAllowanceAgainstTheNextOne(t *testing.T) {
	for ceiling, refused := range map[int]bool{1: true, 2: false} {
		tool := &sendingTool{}
		r, charger, ctx := cappedSendRegistry(t, tool, ceiling)
		var second error
		tool.during = func(context.Context) {
			_, second = r.Invoke(ctx, "send_email", json.RawMessage(`{}`))
		}

		if _, err := r.Invoke(ctx, "send_email", json.RawMessage(`{}`)); err != nil {
			t.Fatalf("ceiling %d: the first send: %v", ceiling, err)
		}

		var over *auth.VolumeExceededError
		if refused != errors.As(second, &over) || (!refused && second != nil) {
			t.Errorf("ceiling %d: the second send answered %v", ceiling, second)
		}
		if got := charger.charged[agentvolume.Egress]; got != ceiling {
			t.Errorf("ceiling %d: %d sends charged", ceiling, got)
		}
	}
}

func TestASendThatDidNotRunReturnsItsAllowance(t *testing.T) {
	r, charger, ctx := cappedSendRegistry(t, &sendingTool{servingTool: servingTool{fail: true}}, 1)

	if _, err := r.Invoke(ctx, "send_email", json.RawMessage(`{}`)); err == nil {
		t.Fatal("the failing handler reported success")
	}

	if got := charger.charged[agentvolume.Egress]; got != 0 {
		t.Errorf("a send that failed spent %d of egress", got)
	}
}
