// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The lifetime and the scope of the per-call Runtime, without a database:
// both properties are decided before a connection is ever taken from the
// pool, so they are pinned here rather than in the integration suite. What
// the Runtime does once it IS live — pin a workspace, wall off a sibling
// unit's secret namespace — is a property of real SQL under real RLS and
// lives in extruntime_integration_test.go.

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/model"
	"github.com/margince/margince/backend/pkg/extension"
)

// bindRuntimeForTest binds the process-wide runtime dependencies and restores
// whatever was bound before, rather than clearing to nil: a test that clears
// leaves the next one unwired if the two ever run concurrently, and the
// refusal it would then meet names a deployment fault that is not there.
func bindRuntimeForTest(t *testing.T, pool *pgxpool.Pool, vault keyvault.Vault) {
	t.Helper()
	previous := boundExtensionRuntime()
	BindExtensionRuntime(pool, vault)
	t.Cleanup(func() { BindExtensionRuntime(previous.pool, previous.vault) })
}

// invokeTool adapts ONE handler-bearing declaration exactly as the boot does
// and calls it once. It is the only route to a Runtime in this package's
// tests, deliberately: an extension never constructs one either.
func invokeTool(t *testing.T, unit string, h extension.ToolHandler) {
	t.Helper()
	adapted, err := adaptExtensionTool(extension.Name(unit),
		extension.Tool{Name: "probe", Handle: h},
		unitVerb(unit, "probe", extension.TierAutoExecute, extension.ScopeRead))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := adapted.Handle(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
}

// TestRuntimeFailsClosedAfterHandlerReturns: Runtime wraps call-scoped
// resources. A handler that stashes it in a package var and uses it later
// must fail, not silently work against a released transaction — and it must
// fail that way on BOTH capabilities, because runtime.go promises it of both.
func TestRuntimeFailsClosedAfterHandlerReturns(t *testing.T) {
	// A non-nil pool, so ErrRuntimeExpired can only be the release talking:
	// against an unwired role every call below refuses anyway, and the test
	// would pass without a lifetime at all. Nothing here reaches the pool —
	// both refusals are decided before a connection is taken.
	bindRuntimeForTest(t, &pgxpool.Pool{}, nil)

	var escaped extension.Runtime
	invokeTool(t, "demo", func(_ context.Context, rt extension.Runtime, _ json.RawMessage) (json.RawMessage, error) {
		escaped = rt
		return json.RawMessage(`{}`), nil
	})

	if _, err := escaped.Secrets().Get(context.Background(), "k"); !errors.Is(err, extension.ErrRuntimeExpired) {
		t.Fatalf("retained Runtime still served a secret read: err=%v", err)
	}
	// The Secrets VALUE outlives the call too when a handler stashes that
	// instead of the Runtime, so the guard cannot live on Runtime.Secrets().
	// All six verbs, because runtime.go promises EVERY method — and a wall
	// with one gate left open is not a wall. The user-scoped trio is checked
	// with a well-formed UUID, so a refusal here can only be the lifetime and
	// never the id parse that would otherwise front-run it.
	stale := escaped.Secrets()
	member := extension.UserID("0195d3f2-0000-7000-8000-000000000001")
	ctx := context.Background()
	for name, call := range map[string]func() error{
		"Get":        func() error { _, err := stale.Get(ctx, "k"); return err },
		"Put":        func() error { return stale.Put(ctx, "k", []byte("v")) },
		"Delete":     func() error { return stale.Delete(ctx, "k") },
		"GetUser":    func() error { _, err := stale.GetUser(ctx, member, "k"); return err },
		"PutUser":    func() error { return stale.PutUser(ctx, member, "k", []byte("v")) },
		"DeleteUser": func() error { return stale.DeleteUser(ctx, member, "k") },
	} {
		if err := call(); !errors.Is(err, extension.ErrRuntimeExpired) {
			t.Errorf("a Secrets taken during the call still served %s: err=%v", name, err)
		}
	}

	ran := false
	err := escaped.Tx(context.Background(), func(context.Context, extension.Tx) error {
		ran = true
		return nil
	})
	if !errors.Is(err, extension.ErrRuntimeExpired) {
		t.Fatalf("retained Runtime still opened a transaction: err=%v", err)
	}
	if ran {
		t.Fatal("a released Runtime ran the transaction callback before refusing")
	}
}

// TestRuntimeIsScopedToTheInvokingUnit. Core builds the Runtime and knows
// which unit it is invoking, so a handler cannot reach another unit's
// namespace. Two halves, because the property has two halves:
//
//   - the WIRING: the Runtime the adapter mints carries the name of the unit
//     whose declaration carried the handler, not the tool's own verb and not
//     some ambient default. Get this wrong and every wall below it is drawn
//     around the wrong namespace.
//   - the SHAPE: there is no re-scoping method on the published type, and no
//     parameter through which a unit name could arrive. This is the half the
//     brief's stub gestured at, and it is checkable — a unit name is a string,
//     so a Runtime method (or a callback it hands out) that takes one is
//     exactly the surface this test exists to refuse.
//
// What neither half can show is that the wall HOLDS in the database; that is
// TestRuntimeSecretsCannotReachAnotherUnitsNamespace, over real RLS.
func TestRuntimeIsScopedToTheInvokingUnit(t *testing.T) {
	var got extension.Runtime
	invokeTool(t, "alpha", func(_ context.Context, rt extension.Runtime, _ json.RawMessage) (json.RawMessage, error) {
		got = rt
		return json.RawMessage(`{}`), nil
	})
	call, ok := got.(*callRuntime)
	if !ok {
		t.Fatalf("the adapter handed the handler a %T, not the core's per-call runtime", got)
	}
	if call.unit != "alpha" {
		t.Fatalf("Runtime is scoped to unit %q, want the invoking unit alpha", call.unit)
	}

	rt := reflect.TypeFor[extension.Runtime]()
	for m := range rt.Methods() {
		for _, named := range stringParams(m.Type) {
			if !nameableOnThisSurface.Waived(t, named) {
				t.Errorf("extension.Runtime.%s takes a %s — a unit name is a string, so this is a parameter "+
					"through which a handler could ask to be re-scoped", m.Name, named)
			}
		}
	}
	// An exception nothing on the interface reaches any more is a review nobody
	// asked for: report it rather than letting it read as ratification of a
	// parameter that has since been removed.
	nameableOnThisSurface.AssertAllMatched(t)
}

// nameableOnThisSurface is the reviewed exception list to the rule above, and
// every entry is narrow for the same reason: what it names is something OTHER
// than a unit, and naming it buys the caller nothing it could not already do.
//
// Three classes so far, and they are different questions:
//
//   - a MEMBER of this installation. Ingest takes one because a connector poll
//     acts for the member whose credential produced the record, and that member
//     has to be named. The name is not TRUSTED: the core checks the member
//     currently holds one of this unit's user-scoped secrets — depositing a
//     credential is the consent act — and then resolves what they may do right
//     now, so naming a colleague buys a unit nothing.
//
//   - a JOB the calling unit declares. SyncNow takes one because a unit with
//     two jobs has two answers to "run it now". It is resolved against the
//     declarations of the unit the Runtime was minted for, so a name belonging
//     to another unit reads as a name belonging to nobody.
//
//   - an OAUTH APP the calling unit declares. Resolved against the unit's own
//     declarations exactly as a job name is, so another unit's app reads as
//     no app at all.
//
// A bare string stays refused. The exceptions are by TYPE, so a future
// parameter that means something else cannot arrive under one of them.
var nameableOnThisSurface = gatekit.Waive(map[string]string{
	"extension.UserID": "a connector poll acts for the member whose credential produced the record, and that " +
		"member has to be named — see the reasoning above for why the name is checked rather than trusted",
	"extension.JobName": "the job a unit asks to run NOW, resolved against the declarations of the unit the " +
		"Runtime was minted for. It cannot re-scope anything: a name belonging to another unit reads as a " +
		"name belonging to nobody, and the workspace the run lands in is the invocation's rather than this " +
		"parameter's",
	"extension.SourceName": "an ingress source the calling unit declared, resolved against the declarations of " +
		"the unit the Runtime was minted for; another unit's source reads as undeclared",
	"extension.BatchPosition": "the unit's own cursor text, stored under the invoking unit and never read by the core; " +
		"it names nothing, so it cannot re-scope anything",
	"extension.OAuthProvider": "the OAuth app whose grant a unit reads, resolved against the declarations of " +
		"the unit the Runtime was minted for; another unit's app reads as none, and the grant is the " +
		"invocation's workspace's",
})

// stringParams reports EVERY string-kinded parameter of fn, by type name,
// descending into a callback parameter (Tx hands the unit a func, and a unit
// name could arrive there just as easily).
//
// Every one, not the first one, and the difference is the whole check: a method
// whose first string parameter is the allowed extension.UserID would otherwise
// answer for the ones after it, so `Method(on extension.UserID, unit string)`
// — the exact shape this test exists to refuse — would read as reviewed.
func stringParams(fn reflect.Type) []string {
	var named []string
	for in := range fn.Ins() {
		switch in := in; in.Kind() {
		case reflect.String:
			named = append(named, in.String())
		case reflect.Func:
			named = append(named, stringParams(in)...)
		default:
		}
	}
	return named
}

// TestRuntimeRefusesBeforeTouchingAnUnwiredPool: a role that never bound the
// runtime dependencies has no pool to open a transaction on. The refusal is
// by name, at the seam, rather than a nil dereference three frames down in
// pgx — and it is NOT ErrRuntimeExpired, which would tell a unit author to
// look at their own handler's lifetime for a deployment's wiring fault.
func TestRuntimeRefusesBeforeTouchingAnUnwiredPool(t *testing.T) {
	rt := runtimeFor(context.Background(), "demo", "1.0.0", "tool/probe", extensionRuntimeBinding{})
	if _, err := rt.Secrets().Get(context.Background(), "k"); !errors.Is(err, errExtensionRuntimeUnwired) {
		t.Fatalf("unwired Secrets().Get = %v, want errExtensionRuntimeUnwired", err)
	}
	if err := rt.Tx(context.Background(), func(context.Context, extension.Tx) error { return nil }); !errors.Is(err, errExtensionRuntimeUnwired) {
		t.Fatalf("unwired Tx = %v, want errExtensionRuntimeUnwired", err)
	}
}

// TestRuntimeCallerIsTheInvocationsPrincipal walks the four callers a unit can
// meet. The property is one property said four ways: Caller is READ from the
// invocation's own principal, so a unit stamping authorship gets the contact
// accountable for the row and never an identity a request body could carry.
//
// The agent and connector cases pin the "agent ≤ human" half — the id handed
// over is the HUMAN the seat acts for, not the seat — and the systemless case
// pins the fail-towards-nobody default.
func TestRuntimeCallerIsTheInvocationsPrincipal(t *testing.T) {
	human := ids.NewV7()
	seat := ids.NewV7()

	for name, tc := range map[string]struct {
		actor *principal.Principal
		want  extension.Caller
	}{
		"human": {
			actor: &principal.Principal{Type: principal.PrincipalHuman, UserID: human},
			want:  extension.Caller{Type: extension.CallerHuman, UserID: human.String()},
		},
		"agent on a human's authority": {
			actor: &principal.Principal{
				Type: principal.PrincipalAgent, UserID: seat, OnBehalfOf: human,
			},
			want: extension.Caller{Type: extension.CallerAgent, UserID: human.String(), IsAgent: true},
		},
		"connector on a human's authority": {
			actor: &principal.Principal{
				Type: principal.PrincipalConnector, UserID: seat, OnBehalfOf: human,
			},
			want: extension.Caller{Type: extension.CallerConnector, UserID: human.String(), IsAgent: true},
		},
		"no principal at all": {actor: nil, want: extension.Caller{}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			if tc.actor != nil {
				ctx = principal.WithActor(ctx, *tc.actor)
			}
			if got := runtimeFor(ctx, "demo", "1.0.0", "tool/probe", extensionRuntimeBinding{}).Caller(); got != tc.want {
				t.Fatalf("Caller() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestRuntimeCallerNeverRendersAZeroUserID: the absence of a user must read as
// absent. ids.UUID spells its zero value as the all-zero uuid, which is a
// perfectly valid-looking id a unit would stamp on a row and an operator would
// then have to explain — so the emptiness has to survive the crossing into the
// published string.
func TestRuntimeCallerNeverRendersAZeroUserID(t *testing.T) {
	for name, actor := range map[string]principal.Principal{
		"human with no user id":  {Type: principal.PrincipalHuman},
		"agent behind no human":  {Type: principal.PrincipalAgent},
		"the system principal":   {Type: principal.PrincipalSystem},
		"an unknown actor class": {Type: principal.PrincipalType("martian")},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := principal.WithActor(context.Background(), actor)
			if got := runtimeFor(ctx, "demo", "1.0.0", "tool/probe", extensionRuntimeBinding{}).Caller(); got.UserID != "" {
				t.Fatalf("Caller().UserID = %q, want the empty string", got.UserID)
			}
		})
	}
}

// TestRuntimeCallerOfAJobTickIsTheSystem. A tick's context carries an actor,
// because the tenant policies and the audit rows need one — but there is no
// human behind it, and runtime.go promises a tick answers the zero Caller.
// Without this the unit would be handed a synthetic id as if it were the contact
// accountable for the row.
//
// The principal here carries a UserID that a real tick's does NOT: the mint is a
// pure function of the declaration and sets no user. That is the point of the
// fixture — jobRuntimeFor must answer the zero Caller from the SHAPE of the
// call, not from the actor happening to have no user to hand over.
func TestRuntimeCallerOfAJobTickIsTheSystem(t *testing.T) {
	ctx := principal.WithActor(context.Background(), principal.Principal{
		Type:   principal.PrincipalAgent,
		ID:     "agent:demo",
		UserID: ids.NewV7(),
	})
	if got := jobRuntimeFor(ctx, "demo", "", "job/probe", extensionRuntimeBinding{}).Caller(); got != (extension.Caller{}) {
		t.Fatalf("a job tick's Caller() = %+v, want the zero Caller", got)
	}
}

// TestRuntimeCallerStillAnswersAfterRelease. Every other capability fails
// closed once the call is over; this one does not, and the difference is that
// it grants nothing — Caller is a copied value runtime.go says is harmless to
// retain, and it has no error to refuse with. A deferred log line that names
// its caller must not be told the call was made by nobody.
func TestRuntimeCallerStillAnswersAfterRelease(t *testing.T) {
	human := ids.NewV7()
	ctx := principal.WithActor(context.Background(),
		principal.Principal{Type: principal.PrincipalHuman, UserID: human})

	rt := runtimeFor(ctx, "demo", "1.0.0", "tool/probe", extensionRuntimeBinding{})
	live := rt.Caller()
	rt.release()
	if got := rt.Caller(); got != live {
		t.Fatalf("a released Runtime's Caller() = %+v, want the unchanged %+v", got, live)
	}
}

// TestBoundExtensionRuntimeDepsReachTheHandler: the boot binds one pool and
// one custodian per process, and the per-call Runtime is built over them.
// Without this the whole tier is inert — every handler would meet the unwired
// refusal above.
func TestBoundExtensionRuntimeDepsReachTheHandler(t *testing.T) {
	// A non-nil pool value is enough: nothing here issues a query, and the
	// property under test is that the binding is what the adapter reads.
	pool := &pgxpool.Pool{}
	vault := keyvault.NewMemory()
	bindRuntimeForTest(t, pool, vault)

	var got *callRuntime
	invokeTool(t, "alpha", func(_ context.Context, rt extension.Runtime, _ json.RawMessage) (json.RawMessage, error) {
		got, _ = rt.(*callRuntime)
		return json.RawMessage(`{}`), nil
	})
	if got == nil {
		t.Fatal("the adapter did not hand the handler the core's per-call runtime")
	}
	if got.deps.pool != pool || got.deps.vault != vault {
		t.Fatalf("the per-call Runtime was built over pool=%p vault=%v, not the bound pair", got.deps.pool, got.deps.vault)
	}
}

type countingLane struct{ calls int }

func (*countingLane) AttachmentMIMEsFor(context.Context) []string { return nil }

func (c *countingLane) Complete(context.Context, model.Request) (model.Response, error) {
	c.calls++
	return model.Response{Text: "ok"}, nil
}

// laneOf serves one completer for every extension task.
func laneOf(c extensionLane) func(ai.Task) extensionLane {
	return func(ai.Task) extensionLane { return c }
}

// The tasks the "summaries" fixture unit declares: one interactive, one background.
const (
	askTask     = "ext_summaries_ask"
	nightlyTask = "ext_summaries_nightly"
)

func registerSummariesTasks(t *testing.T) {
	t.Helper()
	err := ai.RegisterExtensionTasks([]ai.ExtensionTask{
		{Task: askTask, Unit: "summaries", DisplayName: "Ask", Summary: "Answers a question.", Ladder: []ai.Tier{ai.TierCheapCloud}, Sites: []string{"one_shot"}},
		{Task: nightlyTask, Unit: "summaries", DisplayName: "Nightly", Summary: "Summarises overnight.", Ladder: []ai.Tier{ai.TierCheapCloud}, Background: true, Sites: []string{"one_shot"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ai.ResetExtensionTasks)
}

var oneMessage = extension.CompleteRequest{Messages: []extension.Message{{Role: "user", Text: "hi"}}, NoContactData: "a greeting"}

// composeNeeds composes one unit, "summaries", declaring needs, and mints a
// Runtime for it in a fresh workspace.
func composeNeeds(t *testing.T, deps extensionRuntimeBinding, needs ...extension.Need) (*callRuntime, context.Context) {
	t.Helper()
	setComposedExtensions([]extension.Extension{{Name: "summaries", Version: "1.0.0", Needs: needs}})
	t.Cleanup(func() { setComposedExtensions(nil) })
	registerSummariesTasks(t)
	ctx := context.Background()
	deps.pool = &pgxpool.Pool{}
	rt := runtimeFor(ctx, "summaries", "1.0.0", "tool/probe", deps)
	t.Cleanup(rt.release)
	return rt, ctx
}

func TestAnUndeclaredCapabilityIsRefusedAndNeverReached(t *testing.T) {
	lane, blob := &countingLane{}, blobstore.NewMemory()
	rt, ctx := composeNeeds(t, extensionRuntimeBinding{models: laneOf(lane), blob: blob})
	_, getErr := rt.Objects().Get(ctx, "report")
	_, completeErr := rt.Models().Complete(ctx, askTask, oneMessage)
	for name, err := range map[string]error{
		"Complete": completeErr, "Get": getErr,
		"Put": rt.Objects().Put(ctx, "report", []byte("x")), "Delete": rt.Objects().Delete(ctx, "report"),
	} {
		if !errors.Is(err, extension.ErrNotDeclared) {
			t.Errorf("%s, undeclared: err = %v, want ErrNotDeclared", name, err)
		}
	}
	if lane.calls != 0 {
		t.Errorf("the model lane was reached %d times by a unit that declared no Models", lane.calls)
	}
}

func TestAnUnattendedRuntimeRefusesInteractiveAndUndeclaredTasks(t *testing.T) {
	lane := &countingLane{}
	_, ctx := composeNeeds(t, extensionRuntimeBinding{}, extension.Need{Capability: extension.CapabilityModels, Reason: "Summarises a thread."})
	deps := extensionRuntimeBinding{pool: &pgxpool.Pool{}, models: laneOf(lane)}
	for name, mint := range map[string]func(context.Context, string, string, string, extensionRuntimeBinding) *callRuntime{
		"job tick": jobRuntimeFor, "bus delivery": deliveryRuntimeFor,
	} {
		rt := mint(ctx, "summaries", "1.0.0", "probe", deps)
		if _, err := rt.Models().Complete(ctx, askTask, oneMessage); !errors.Is(err, extension.ErrForbidden) {
			t.Errorf("%s calling an interactive task: err = %v, want ErrForbidden", name, err)
		}
		if _, err := rt.Models().Complete(ctx, "ext_summaries_ghost", oneMessage); !errors.Is(err, extension.ErrNotDeclared) {
			t.Errorf("%s calling an undeclared task: err = %v, want ErrNotDeclared", name, err)
		}
		rt.release()
	}
	// A background call is not made here: it would write the audit row, and this
	// fixture has no database. extcapability's tests cover it.
	if lane.calls != 0 {
		t.Errorf("the lane was reached %d times by refused calls", lane.calls)
	}
}

func TestADeclaredCapabilityGrantsOnlyItselfAndRemovingItCutsAccess(t *testing.T) {
	rt, ctx := composeNeeds(t, extensionRuntimeBinding{models: laneOf(&countingLane{}), blob: blobstore.NewMemory(),
		objectsWorkspace: func(context.Context) (ids.WorkspaceID, error) { return ids.New[ids.WorkspaceKind](), nil }},
		extension.Need{Capability: extension.CapabilityObjects, Reason: "Keeps generated files."})
	if _, err := rt.Models().Complete(ctx, askTask, oneMessage); !errors.Is(err, extension.ErrNotDeclared) {
		t.Errorf("Complete with only Objects declared: err = %v, want ErrNotDeclared", err)
	}
	// Get reaches the store without the database this fixture lacks, so it
	// shows the declaration admitting the call.
	if _, err := rt.Objects().Get(ctx, "a"); !errors.Is(err, extension.ErrNotFound) {
		t.Fatalf("Get while declared: err = %v, want the store's ErrNotFound", err)
	}
	setComposedExtensions([]extension.Extension{{Name: "summaries", Version: "1.0.0"}})
	if err := rt.Objects().Put(ctx, "a", []byte("x")); !errors.Is(err, extension.ErrNotDeclared) {
		t.Errorf("Put after the declaration was removed: err = %v, want ErrNotDeclared", err)
	}
}
