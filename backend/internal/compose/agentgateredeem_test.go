// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

// The auto-executed arm's half of the approval loop
// (margince/margince/backend — margince/margince#812).
//
// A staged 🟡 call can resolve 🟢 on its retry: the record moved, or the
// per-field split staged an otherwise auto-execute patch. The token that retry
// presents is an assertion of authority, and this door used to read it for
// update_record alone — so for every other tool the approval stayed pending in a
// human's inbox for work that had already happened, and an invalid or replayed
// token was accepted by being ignored.
//
// Admission runs through the real gate and the real tier input, so what these
// assert is what the middleware produces rather than what a hand-set context
// claims.

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/platform/agentvolume"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// countingRedeemer is the approvals engine as this door uses it: it records what
// each redemption was asked about, so a test can say the token was validated
// against THIS call rather than merely consumed.
type countingRedeemer struct {
	pin      int64
	pinned   bool
	err      error
	redeemed int
	tools    []string
	hashes   []string
}

// StageVolumeRelease satisfies the seam; a step-up never reaches these tests.
func (*countingRedeemer) StageVolumeRelease(context.Context, agents.VolumeReleaseRequest) (ids.ApprovalID, bool, error) {
	return ids.ApprovalID{}, false, nil
}

func (*countingRedeemer) ReleasableByCaller(context.Context, agents.StageRequest) bool { return false }

func (*countingRedeemer) StageCall(context.Context, agents.StageRequest) (ids.ApprovalID, bool, error) {
	return ids.New[ids.ApprovalKind](), false, nil
}

func (c *countingRedeemer) Redeem(_ context.Context, _ ids.ApprovalID, tool, diffHash string) (int64, bool, error) {
	c.redeemed++
	c.tools = append(c.tools, tool)
	c.hashes = append(c.hashes, diffHash)
	if c.err != nil {
		return 0, false, c.err
	}
	return c.pin, c.pinned, nil
}

// sawRequest is what the handler behind the door was handed, or that it was
// never reached at all. The released marker is read through the seam's own
// exported probe — the same answer the egress backstop asks for — so a pin
// forwarded without the marker, or the reverse, is visible here.
type sawRequest struct {
	ran      bool
	ifMatch  string
	released bool
}

// autoExecutedMove runs one open→open deal move — a move the tier gate admits
// 🟢, reading the deal at version 12 — carrying the token and the caller
// If-Match given, and answers what the handler saw plus the status the door
// replied with.
func autoExecutedMove(t *testing.T, staging agents.Approvals, token, callerIfMatch string) (sawRequest, int) {
	t.Helper()
	deal, stage := ids.NewV7(), ids.NewV7()
	deps := restCommandDeps{
		stages:  reopenStages{semantics: map[ids.UUID]string{stage: "open"}},
		records: versionedDeal{stageID: stage, version: 12},
	}
	body := []byte(`{"to_stage_id":"` + stage.String() + `"}`)
	r := requestForDeal(t, deal)
	if token != "" {
		r.Header.Set(approvalTokenHeader, token)
	}
	if callerIfMatch != "" {
		r.Header.Set("If-Match", callerIfMatch)
	}
	r = r.WithContext(agentRequestCtx(r.Context()))

	reg, spec := advanceSpec(t, deps)
	pol := agentPolicies["POST /v1/deals/{id}/advance"]
	ctx, err := auth.NewGate(fullSeat{}).Admit(r.Context(), spec, tierInput(r.Context(), spec, pol, deps, r, body))
	if err != nil {
		t.Fatalf("the open→open move was refused before its token was ever read: %v", err)
	}
	r = r.WithContext(ctx)

	var saw sawRequest
	next := http.HandlerFunc(func(_ http.ResponseWriter, got *http.Request) {
		saw = sawRequest{ran: true, ifMatch: got.Header.Get("If-Match"), released: agents.ApprovalRedeemed(got.Context())}
	})
	recorder := httptest.NewRecorder()
	admitAgentCall(recorder, r, next, admissionOutcome{
		staging: staging, pol: pol, body: body, commands: deps, spec: spec, registry: reg,
	})
	return saw, recorder.Code
}

// A valid token on an auto-executed call is CONSUMED, and consumed against this
// exact call: the approval it names stops being a pending question in a human's
// inbox about work that has already happened.
func TestAnAutoExecutedCallConsumesThePresentedToken(t *testing.T) {
	staging := &countingRedeemer{pin: 12, pinned: true}

	saw, status := autoExecutedMove(t, staging, ids.New[ids.ApprovalKind]().String(), "")

	if staging.redeemed != 1 {
		t.Fatalf("the token was redeemed %d times, want exactly once — an unread token leaves the "+
			"approval pending for work that already happened", staging.redeemed)
	}
	if staging.tools[0] != "advance_deal" || staging.hashes[0] == "" {
		t.Errorf("redeemed against tool %q and hash %q — a token must be validated against the call "+
			"presenting it, not merely spent", staging.tools[0], staging.hashes[0])
	}
	if !saw.ran || status != http.StatusOK {
		t.Fatalf("the released call ran=%v at status %d, want it through at 200", saw.ran, status)
	}
	if !saw.released {
		t.Error("the handler ran without the released marker — the seam's egress backstop reads exactly that")
	}
}

// An asserted authority that does not hold is REFUSED, never ignored. All three
// failures are one answer: nothing ran, and the caller is told why.
func TestAnAutoExecutedCallRefusesATokenThatDoesNotHold(t *testing.T) {
	for name, tc := range map[string]struct {
		staging agents.Approvals
		token   string
	}{
		"a token that is not an approval id": {staging: &countingRedeemer{}, token: "not-an-approval-id"},
		"a replayed or expired approval": {
			staging: &countingRedeemer{err: apperrors.ErrApprovalTokenInvalid},
			token:   ids.New[ids.ApprovalKind]().String(),
		},
		"a surface with no approvals engine": {staging: nil, token: ids.New[ids.ApprovalKind]().String()},
	} {
		t.Run(name, func(t *testing.T) {
			saw, status := autoExecutedMove(t, tc.staging, tc.token, "")

			if status != http.StatusForbidden {
				t.Errorf("status = %d, want 403 — an assertion of authority that does not hold must be "+
					"answered, not stepped over", status)
			}
			if saw.ran {
				t.Error("the handler ran anyway, which is the call being admitted with its own asserted " +
					"authority left unread")
			}
		})
	}
}

// A redeemed call takes the SERVER's pin over anything the caller sent, and is
// never refused for the disagreement.
//
// The refusal this replaced looked right and was not: consumePresentedToken has
// already spent the approval by the time the pin is decided, so a 409 here
// destroys a human's one-shot yes on a call that never ran and can never be
// redeemed again — while the 🟡 arm accepts the identical call. Forwarding
// concedes nothing, because the store re-checks the pin inside the transaction
// that mutates and refuses there unless the row is at the approved version.
func TestAReleasedRetryTakesTheServersPinOverTheCallersIfMatch(t *testing.T) {
	staging := &countingRedeemer{pin: 12, pinned: true}

	saw, status := autoExecutedMove(t, staging, ids.New[ids.ApprovalKind]().String(), "4")

	if status != http.StatusOK || !saw.ran {
		t.Fatalf("the released retry answered %d and ran=%v — refusing it burns the approval it just "+
			"consumed on a call that never happened", status, saw.ran)
	}
	if saw.ifMatch != "12" {
		t.Errorf("forwarded If-Match = %q, want \"12\" — the caller's header is a version nothing proved, "+
			"and this door hashes none into what the human approved", saw.ifMatch)
	}
}

// The released pin and the pin the tier gate read disagreeing is REPORTED, and
// the write goes through on the released one.
//
// Through the real stager it is unreachable: approvals pins server-side only for
// a concrete, version-checkable target, versions are monotonic, and the gate's
// read precedes the redemption's — so admitted ≤ current = released, and a row
// that really moved fails validateRedemptionTarget inside the redemption first.
// This reaches the branch only because countingRedeemer answers a pin without
// the target re-check production performs, which is why the case is stated here
// rather than driven through the engine: a fixture that supplies its own version
// of production proves nothing about production, and saying so is better than a
// double pretending otherwise.
//
// It used to fail closed. That was settled the other way (#1069) on the order of
// events: consumePresentedToken has already spent the approval by the time this
// runs, so a 409 destroys a human's one-shot yes on a call that never ran and
// can never be redeemed again — the agent is told to re-read and retry with
// nothing left to retry with. The file argued against itself, eighteen lines
// below, where an approval carrying no pin says "the approval is already spent,
// so a refusal here would destroy it".
//
// Forwarding concedes nothing: the store re-checks the pin inside the
// transaction that mutates and refuses there, without consuming anything. What
// is not conceded is silence — an unreachable case that quietly becomes
// reachable is the failure mode with no witness.
func TestADisagreementBetweenTheTwoServerPinsIsForwardedAndReported(t *testing.T) {
	var logged bytes.Buffer
	restore := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(restore) })

	// versionedDeal reports 12 to the tier gate; the approval was granted at 9.
	staging := &countingRedeemer{pin: 9, pinned: true}

	saw, status := autoExecutedMove(t, staging, ids.New[ids.ApprovalKind]().String(), "")

	if status != http.StatusOK || !saw.ran {
		t.Fatalf("the released retry answered %d and ran=%v — refusing it burns the approval it just "+
			"consumed on a call that never happened", status, saw.ran)
	}
	if saw.ifMatch != "9" {
		t.Errorf("forwarded If-Match = %q, want \"9\" — the store re-checks the APPROVED version inside "+
			"the transaction that mutates, which is where a genuine disagreement refuses without "+
			"destroying anything", saw.ifMatch)
	}
	if line := logged.String(); !strings.Contains(line, "did not read") {
		t.Errorf("the disagreement was not recorded anywhere: a case the system believes cannot happen "+
			"and no longer refuses has nothing else to say it happened.\n  logged: %q", line)
	}
}

// Where the gate read no record, on a static auto-execute tier, the approval's
// own pin conditions the write. The redeemed retry goes straight to the handler.
func TestAReleasedRetryOnAStaticTierIsPinned(t *testing.T) {
	contact := ids.NewV7()
	pol := agentPolicies["PATCH /v1/contacts/{id}"]
	if pol.Tier != tierAutoExecute || pol.Tool != "update_record" {
		t.Fatalf("PATCH /v1/contacts/{id} is %q on %s — this case is about a redeemed retry of an update", pol.Tier, pol.Tool)
	}
	body := []byte(`{"display_name":"Ada"}`)
	r := httptest.NewRequest(http.MethodPatch, "/v1/contacts/"+contact.String(), http.NoBody)
	r.Header.Set(approvalTokenHeader, ids.New[ids.ApprovalKind]().String())
	routeCtx := chi.NewRouteContext()
	routeCtx.URLParams.Add("id", contact.String())
	r = r.WithContext(context.WithValue(agentRequestCtx(r.Context()), chi.RouteCtxKey, routeCtx))

	var saw sawRequest
	next := http.HandlerFunc(func(_ http.ResponseWriter, got *http.Request) {
		saw = sawRequest{ran: true, ifMatch: got.Header.Get("If-Match"), released: agents.ApprovalRedeemed(got.Context())}
	})
	reg := agents.NewRegistry(nil, auth.NewGate(fullSeat{}))
	agents.RegisterCoreTools(reg, seamRecord{}, nil, nil, nil, nil, nil)
	spec, _, ok := operationSpec(pol, reg)
	if !ok {
		t.Fatal("the registry serves no update_record spec for the REST twin to admit against")
	}
	admitAgentCall(httptest.NewRecorder(), r, next, admissionOutcome{
		staging: &countingRedeemer{pin: 7, pinned: true},
		pol:     pol, body: body, commands: restCommandDeps{records: seamRecord{}},
		spec: spec, registry: reg,
	})

	if !saw.ran || !saw.released {
		t.Fatalf("the released patch ran=%v with the marker=%v, want both", saw.ran, saw.released)
	}
	if saw.ifMatch != "7" {
		t.Errorf("forwarded If-Match = %q, want \"7\" — with no version read at admission the approval's "+
			"own pin is the only one anything proved", saw.ifMatch)
	}
}

// countingCharges is the volume meter as the REST door uses it: it only ever
// receives charges, and keeps them per counter.
type countingCharges struct {
	spent map[agentvolume.Counter]int
	// full refuses every reservation, as a spent window does.
	full bool
}

func (c *countingCharges) Consume(_ context.Context, counter agentvolume.Counter, n int) error {
	c.spent[counter] += n
	return nil
}

func (c *countingCharges) Reserve(ctx context.Context, counter agentvolume.Counter, n int) (agentvolume.Reading, bool, error) {
	if c.full {
		return agentvolume.Reading{Counter: counter}, false, nil
	}
	return agentvolume.Reading{Counter: counter}, true, c.Consume(ctx, counter, n)
}

func (c *countingCharges) Refund(_ context.Context, counter agentvolume.Counter, n int, _ int64) error {
	c.spent[counter] -= n
	return nil
}

// stagedDeal is a deal the record seam serves as its OWN — authoritative, at a
// known version, sitting in a known stage. Authority is stamped because
// refuseStagingElsewhere reads exactly that flag: an unstamped fixture would be
// refused before the 🟡 arm this exercises was ever reached.
type stagedDeal struct {
	datasource.SystemOfRecordProvider
	stageID ids.UUID
	version int64
}

func (p stagedDeal) Read(_ context.Context, ref datasource.EntityRef) (datasource.Record, error) {
	return datasource.Record{
		Ref:       ref,
		Fields:    json.RawMessage(`{"stage_id":"` + p.stageID.String() + `","name":"Acme"}`),
		Version:   p.version,
		Freshness: datasource.FreshnessInfo{Authoritative: true},
	}, nil
}

// gateCallCharges runs ONE request through the whole middleware — the only place
// both call-charge points are reachable — and answers what it spent against the
// call ceiling, plus the status.
//
// sourceSemantic decides the arm: an open source is the 🟢 move, a won one is
// the 🟡 refusal, and the tool, the route and the policy are identical either
// way. That is the point: the claim is one charge per CALL, not one per arm.
func gateCallCharges(t *testing.T, sourceSemantic, token string, redeemErr error) (int, int) {
	t.Helper()
	deal, current, target := ids.NewV7(), ids.NewV7(), ids.NewV7()
	stages := reopenStages{semantics: map[ids.UUID]string{current: sourceSemantic, target: "open"}}
	var records datasource.SystemOfRecordProvider = stagedDeal{stageID: current, version: 12}
	charger := &countingCharges{spent: map[agentvolume.Counter]int{}}

	reg := agents.NewRegistry(nil, auth.NewGate(fullSeat{}), agents.WithVolumeCharger(charger))
	agents.RegisterCoreTools(reg, records, stages, nil, nil, nil, nil)

	r := httptest.NewRequest(http.MethodPost, "/v1/deals/"+deal.String()+"/advance",
		strings.NewReader(`{"to_stage_id":"`+target.String()+`"}`))
	if token != "" {
		r.Header.Set(approvalTokenHeader, token)
	}
	routeCtx := chi.NewRouteContext()
	routeCtx.RoutePatterns = []string{"/v1/deals/{id}/advance"}
	routeCtx.URLParams.Add("id", deal.String())
	r = r.WithContext(context.WithValue(agentRequestCtx(r.Context()), chi.RouteCtxKey, routeCtx))

	staging := &countingRedeemer{pin: 12, pinned: true, err: redeemErr}
	recorder := httptest.NewRecorder()
	// nil tags: this walk redeems a deal advance, and a nil seam is a legal
	// wiring for every command that does not name a tag.
	gate := agentGate(reg, nil, staging, stages, records, nil, nil, nil, nil, auth.NewGate(fullSeat{}))
	gate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(recorder, r)

	return charger.spent[agentvolume.Calls], recorder.Code
}

// The call ceiling counts CALLS THAT RAN: one apiece whichever arm carried them,
// and none at all for a call that ran nothing.
//
// The last row is the one that costs something to get wrong. Exhausting
// MCP-SESS-CALLS suspends the Passport for the window, so charging a call whose
// token opened nothing lets an agent looping one consumed token spend its own
// credential's whole day — on REST only, since the MCP door refuses to count
// exactly that (registry.go: "a replayed token that opens nothing"). Charging
// the redemption on top of the admission would bill a 🟢 retry twice for one
// act; leaving the 🟡 redemption uncharged would leave the arm that redeems free.
func TestOneRestCallSpendsOneOfTheCallCeiling(t *testing.T) {
	for name, tc := range map[string]struct {
		source, token string
		redeemErr     error
		wantCalls     int
		wantStatus    int
	}{
		"auto-executed, no token": {source: "open", wantCalls: 1, wantStatus: http.StatusOK},
		"auto-executed, redeeming a token": {
			source: "open", token: ids.New[ids.ApprovalKind]().String(), wantCalls: 1, wantStatus: http.StatusOK,
		},
		"confirm-first, redeeming a token": {
			source: "won", token: ids.New[ids.ApprovalKind]().String(), wantCalls: 1, wantStatus: http.StatusOK,
		},
		"confirm-first, staged and never run": {source: "won", wantCalls: 0, wantStatus: http.StatusForbidden},
		"auto-executed, presenting a token that opens nothing": {
			source: "open", token: ids.New[ids.ApprovalKind]().String(),
			redeemErr: apperrors.ErrApprovalTokenInvalid, wantCalls: 0, wantStatus: http.StatusForbidden,
		},
		"confirm-first, presenting a token that opens nothing": {
			source: "won", token: ids.New[ids.ApprovalKind]().String(),
			redeemErr: apperrors.ErrApprovalTokenInvalid, wantCalls: 0, wantStatus: http.StatusForbidden,
		},
	} {
		t.Run(name, func(t *testing.T) {
			calls, status := gateCallCharges(t, tc.source, tc.token, tc.redeemErr)
			if status != tc.wantStatus {
				t.Fatalf("status = %d, want %d — this case is not the arm it names", status, tc.wantStatus)
			}
			if calls != tc.wantCalls {
				t.Errorf("the call ceiling was charged %d, want %d", calls, tc.wantCalls)
			}
		})
	}
}

func TestARestSendWithoutAllowanceNeverReachesItsHandler(t *testing.T) {
	spec := mcp.ToolSpec{Name: "send_email", RequiredScope: principal.ScopeSend, Egress: true}
	for full, want := range map[bool]int{true: http.StatusTooManyRequests, false: http.StatusOK} {
		charger := &countingCharges{spent: map[agentvolume.Counter]int{}, full: full}
		reg := agents.NewRegistry(nil, auth.NewGate(fullSeat{}), agents.WithVolumeCharger(charger))
		r := httptest.NewRequest(http.MethodPost, "/v1/emails", nil)
		w := httptest.NewRecorder()
		ran := false

		runAutoExecuted(w, r.WithContext(agentRequestCtx(r.Context())),
			http.HandlerFunc(func(http.ResponseWriter, *http.Request) { ran = true }),
			admissionOutcome{spec: spec, registry: reg})

		if w.Code != want || ran == full {
			t.Errorf("full=%v: status %d, handler ran=%v", full, w.Code, ran)
		}
		if got := charger.spent[agentvolume.Egress]; got != map[bool]int{true: 0, false: 1}[full] {
			t.Errorf("full=%v: %d egress charged", full, got)
		}
	}
}

func TestARestSendThatChangedNothingReturnsItsAllowance(t *testing.T) {
	spec := mcp.ToolSpec{Name: "send_email", RequiredScope: principal.ScopeSend, Egress: true}
	charger := &countingCharges{spent: map[agentvolume.Counter]int{}}
	reg := agents.NewRegistry(nil, auth.NewGate(fullSeat{}), agents.WithVolumeCharger(charger))
	r := httptest.NewRequest(http.MethodPost, "/v1/emails", nil)

	// What a replayed idempotency key does: it answers and notes no effect.
	runAutoExecuted(httptest.NewRecorder(), r.WithContext(agentRequestCtx(r.Context())),
		http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { agentvolume.NoteEffects(r.Context(), 0) }),
		admissionOutcome{spec: spec, registry: reg})

	if got := charger.spent[agentvolume.Egress]; got != 0 {
		t.Errorf("a send that changed nothing spent %d of egress", got)
	}
}
