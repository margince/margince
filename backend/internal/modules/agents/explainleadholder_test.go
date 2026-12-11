// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// leadHeldRefusal is the form a contact write's lead-held refusal takes: a
// coded conflict that references the leads holding the key.
type leadHeldRefusal struct{ reference map[string]any }

func (leadHeldRefusal) Error() string                    { return "a live lead already holds this email address" }
func (r leadHeldRefusal) FaultReference() map[string]any { return r.reference }
func (leadHeldRefusal) Unreferenced() error              { return apperrors.ErrConflict }

func quietDispatcher(r *Registry) *Dispatcher {
	return NewDispatcher(r, nil, "t", "0").WithLogger(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
}

// The agent is told which lead holds the address, and, only when it may
// promote that lead, that promoting it is the way on.
func TestALeadHeldRefusalNamesTheLeadAndThePromotion(t *testing.T) {
	lead := "01a262ef-a349-72dc-82dc-e40b27a57242"
	srv := quietDispatcher(nil)

	convertible := srv.explain("create_record", leadHeldRefusal{reference: map[string]any{
		"lead_ids": []string{lead}, "convertible": true,
	}})
	if !strings.Contains(convertible, "held by lead "+lead) || !strings.Contains(convertible, "promote_lead") {
		t.Errorf("explain = %q, want the lead id and the promotion", convertible)
	}

	notOurs := srv.explain("create_record", leadHeldRefusal{reference: map[string]any{
		"lead_ids": []string{lead}, "convertible": false,
	}})
	if !strings.Contains(notOurs, "held by lead "+lead) || strings.Contains(notOurs, "promote_lead") {
		t.Errorf("explain = %q, want the lead id and no promotion the caller may not make", notOurs)
	}

	hidden := srv.explain("create_record", leadHeldRefusal{reference: map[string]any{}})
	if strings.Contains(hidden, "held by lead") {
		t.Errorf("explain = %q, want no lead named for a holder the caller may not read", hidden)
	}
}

// A refusal names a verb only a router reaches by that router's call, as the
// listing does. The agent is never sent to a tool its client does not list.
func TestARefusalNamesAFrontedVerbByItsRouter(t *testing.T) {
	r := NewRegistry(nil, nil)
	r.Register(&argsTool{spec: targetSpec("fake_a", principal.ScopeWrite, mcp.TierAutoExecute)})
	r.Register(fakeRouter{name: "fake_router", targets: map[string]string{"go": "fake_a"}})

	got := quietDispatcher(r).explain("create_record",
		httperr.Validation("convert_lead_ids", "convert_needs_a_human", "an agent converts a lead with fake_a"))
	if !strings.Contains(got, "an agent converts a lead with fake_router with action=go") || strings.Contains(got, "with fake_a") {
		t.Errorf("explain = %q, want the verb named by its router call", got)
	}

	plain := quietDispatcher(r).explain("create_record", errors.Join(apperrors.ErrConflict, errors.New("taken")))
	if strings.Contains(plain, "fake_router") {
		t.Errorf("explain = %q, want a refusal naming no verb left as it is", plain)
	}
}
