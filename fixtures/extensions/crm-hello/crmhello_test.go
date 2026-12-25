// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package crmhello

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/margince/margince/backend/pkg/extension"
)

func TestNewDeclaresTheFixtureUnit(t *testing.T) {
	e := New()
	if e.Name != "crm-hello" {
		t.Fatalf("Name = %q, want the unit's directory name crm-hello", e.Name)
	}
	if e.Version == "" {
		t.Fatal("Version is empty — the boot inventory records it")
	}
	if len(e.Jurisdictions) != 1 {
		t.Fatalf("declaration carries %d jurisdiction packs, want 1", len(e.Jurisdictions))
	}
	if got := e.Jurisdictions[0].Code(); got != "zz" {
		t.Fatalf("pack code = %q, want the user-assigned fixture code zz", got)
	}
	if ret := e.Jurisdictions[0].Retention(); ret != nil {
		t.Fatalf("fixture pack carries retention classes %v, want none", ret.Classes())
	}
}

func TestTheFixtureDeclaresAValidDealPanel(t *testing.T) {
	e := New()
	if len(e.Panels) != 1 || e.Panels[0].Slot != extension.SlotDealPanel {
		t.Fatalf("panels = %+v, want one on the deal page", e.Panels)
	}
	if err := e.Panels[0].Validate(e.Name); err != nil {
		t.Fatalf("panel: %v", err)
	}
}

// dealReader answers one scripted Deals().GetAs and records what it was asked,
// and as whom.
type dealReader struct {
	extension.Deals
	asked  []string
	as     []extension.UserID
	answer extension.DealSummary
	err    error
}

func (d *dealReader) GetAs(_ context.Context, actAs extension.UserID, id string) (extension.DealSummary, error) {
	d.asked = append(d.asked, id)
	d.as = append(d.as, actAs)
	return d.answer, d.err
}

// serviceMember is the member a delivery to the unit names.
const serviceMember = "0193b8c4-0000-7000-8000-00000000c0de"

// readerRuntime is a Runtime whose only ports are Deals and Caller; any other
// call panics. member is the service member the delivery names, or empty.
type readerRuntime struct {
	extension.Runtime
	deals  *dealReader
	member string
}

func (r readerRuntime) Deals() extension.Deals { return r.deals }

// Caller answers as production does: the zero Caller when no member is bound.
func (r readerRuntime) Caller() extension.Caller {
	if r.member == "" {
		return extension.Caller{}
	}
	return extension.Caller{Type: extension.CallerHuman, UserID: r.member}
}

func TestTheFixtureDeclaresTheDealReadItsSubscriptionMakes(t *testing.T) {
	e := New()
	if len(e.Subscriptions) != 1 || len(e.SystemReads) != 1 || e.SystemReads[0] != extension.SystemReadDeals {
		t.Fatalf("subscriptions = %d, system reads = %v, want one subscription reading deals",
			len(e.Subscriptions), e.SystemReads)
	}
}

func TestADealChangeIsNotedWithItsStage(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	deals := &dealReader{answer: extension.DealSummary{ID: "d-1", StageName: "Qualified"}}
	delivery := extension.Delivery{Type: "deal.updated", Entity: extension.EntityRef{Type: "deal", ID: "d-1"}}
	if err := New().Subscriptions[0].Handle(context.Background(), readerRuntime{deals: deals, member: serviceMember}, delivery); err != nil {
		t.Fatal(err)
	}
	if len(deals.asked) != 1 || deals.asked[0] != "d-1" || deals.as[0] != serviceMember {
		t.Errorf("the handler read %v as %v, want the delivered deal d-1 as the service member", deals.asked, deals.as)
	}
	if !strings.Contains(logged.String(), "stage=Qualified") {
		t.Errorf("the log does not name the stage it read:\n%s", logged.String())
	}
}

func TestAGoneDealIsHandledAndAFailedReadIsRetried(t *testing.T) {
	handle := New().Subscriptions[0].Handle
	delivery := extension.Delivery{Entity: extension.EntityRef{Type: "deal", ID: "d-1"}}
	gone := readerRuntime{deals: &dealReader{err: extension.ErrNotFound}, member: serviceMember}
	if err := handle(context.Background(), gone, delivery); err != nil {
		t.Errorf("a deleted deal: err = %v, want it handled", err)
	}
	failed := readerRuntime{deals: &dealReader{err: errors.New("the core could not answer")}, member: serviceMember}
	if err := handle(context.Background(), failed, delivery); err == nil {
		t.Error("a failed read was marked handled, so the bus never delivers it again")
	}
}

func TestTheFixtureDeclaresAValidInstrumentation(t *testing.T) {
	in := New().Instrumentation
	if in == nil {
		t.Fatal("Instrumentation is nil — the census needs a live declaring unit")
	}
	if err := in.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
	if in.Browser != "instrument" {
		t.Fatalf("Browser = %q, want the frontend export instrument", in.Browser)
	}
}

func TestTheInstrumentsWorkHookRunsTheWorkOnceAndReturnsItsError(t *testing.T) {
	proc := extension.Process{
		Role:       "api",
		Logger:     slog.New(slog.DiscardHandler),
		RedactPath: func(s string) string { return s },
	}
	ins, err := New().Instrumentation.Start(context.Background(), proc)
	if err != nil {
		t.Fatalf("Start() = %v, want nil", err)
	}
	if ins.Work == nil {
		t.Fatal("Start returned no Work hook")
	}
	want := errors.New("the job failed")
	calls := 0
	before := workRuns.Load()
	got := ins.Work(context.Background(), extension.Work{Kind: extension.WorkJob, Name: "x"}, func(context.Context) error {
		calls++
		return want
	})
	if calls != 1 {
		t.Fatalf("run called %d times, want exactly once", calls)
	}
	if got != want {
		t.Fatalf("Work returned %v, want the run's error unchanged", got)
	}
	if runs := workRuns.Load() - before; runs != 1 {
		t.Fatalf("the Work hook counted %d runs, want 1", runs)
	}
}

func TestTheInstrumentationEdgeAnswersGetPingAndRefusesPost(t *testing.T) {
	edge := New().Instrumentation.Edge
	for method, want := range map[string]int{http.MethodGet: http.StatusNoContent, http.MethodPost: http.StatusMethodNotAllowed} {
		rec := httptest.NewRecorder()
		edge.ServeHTTP(rec, httptest.NewRequest(method, "/ping", nil))
		if rec.Code != want {
			t.Errorf("%s /ping = %d, want %d", method, rec.Code, want)
		}
	}
}

func TestTheFixtureReachesATableItsMigrationCreates(t *testing.T) {
	e := New()
	if len(e.Reach) != 1 {
		t.Fatalf("declaration reaches %d tables, want the one note table", len(e.Reach))
	}
	table := e.Reach[0]
	if err := table.Validate(); err != nil {
		t.Fatalf("reach: %v", err)
	}
	sql, err := fs.ReadFile(e.Migrations, "migrations/0001_note.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sql), "."+table.Name+" (") {
		t.Fatalf("the migration does not create %s", table.Name)
	}
	for _, l := range table.Links {
		if !strings.Contains(string(sql), "\n    "+l.Column+" ") {
			t.Errorf("the migration has no column %s, which the reach links", l.Column)
		}
	}
	for _, c := range table.Erase {
		if !strings.Contains(string(sql), "\n    "+c.Column+" ") {
			t.Errorf("the migration has no column %s, which the erasure clears", c.Column)
		}
	}
}

// The boot refuses a unit table with no privacy declaration, so the note table
// carries one, and its links are the ones the reach moves.
func TestTheFixtureDeclaresPrivacyForTheTableItReaches(t *testing.T) {
	e := New()
	namespace, err := e.Name.Namespace()
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Privacy) != 1 || e.Privacy[0].Name != e.Reach[0].Name {
		t.Fatalf("privacy declares %v, want the one note table %s", e.Privacy, e.Reach[0].Name)
	}
	if err := e.Privacy[0].Validate(namespace); err != nil {
		t.Fatalf("privacy: %v", err)
	}
	reached := map[string]bool{}
	for _, l := range e.Reach[0].Links {
		reached[l.Column] = true
	}
	for _, l := range e.Privacy[0].Links {
		if !reached[l.Column] {
			t.Errorf("privacy links %s, which the reach does not move, so a merge of a record it names is refused", l.Column)
		}
	}
}

func TestTheFixtureDeclaresAMailHookThatKeepsCoresAnswer(t *testing.T) {
	hooks := New().MailHooks
	if hooks.Deal == nil {
		t.Fatal("no deal hook declared")
	}
	if err := hooks.Validate(); err != nil {
		t.Fatalf("declared reasons are not valid: %v", err)
	}
	in := extension.MailDeal{Outcome: "none"}
	if out, err := hooks.Deal(context.Background(), extension.MailView{}, in); err != nil || out.Outcome != in.Outcome {
		t.Fatalf("hook changed core's answer: %v, %v", out, err)
	}
}

func TestTheFixtureDeclaresAChatHookThatKeepsCoresAnswer(t *testing.T) {
	hooks := New().ChatHooks
	if err := hooks.Validate(); err != nil || hooks.Counterparty == nil {
		t.Fatalf("declared chat hook is not valid: %v", err)
	}
	in := extension.ChatCounterparty{DisplayName: "Ann"}
	if out, err := hooks.Counterparty(context.Background(), extension.ChatView{}, in); err != nil || !reflect.DeepEqual(out, in) {
		t.Fatalf("hook changed core's answer: %v, %v", out, err)
	}
}

// With no service member the delivery names nobody to read as, so the
// handler reads nothing and marks the delivery handled.
func TestADealChangeWithNoServiceMemberReadsNothing(t *testing.T) {
	deals := &dealReader{}
	delivery := extension.Delivery{Entity: extension.EntityRef{Type: "deal", ID: "d-1"}}
	if err := New().Subscriptions[0].Handle(context.Background(), readerRuntime{deals: deals}, delivery); err != nil {
		t.Fatalf("err = %v, want the delivery handled", err)
	}
	if len(deals.asked) != 0 {
		t.Errorf("the handler read %v with no seat to read as", deals.asked)
	}
}
