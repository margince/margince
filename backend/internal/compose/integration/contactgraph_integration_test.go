// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The contact local graph against a real database.
//
// Every claim here is about a REFUSAL, and each one is per-arm: the graph
// applies row scope to the direct arm, the account arm and the receipts
// separately, because a root-only check would let it disclose by adjacency
// exactly what the record list withholds.

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/introductions"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// introAskPerms is graphPerms plus the grants an ask needs, for the one test
// that creates one.
var introAskPerms = func() principal.Permissions {
	p := graphPerms
	objects := map[string]principal.ObjectGrant{"introduction": {Create: true, Read: true}}
	maps.Copy(objects, graphPerms.Objects)
	p.Objects = objects
	return p
}()

// graphPerms is a bounded rep. The scope has to be team-level: an unbounded
// admin short-circuits the very clauses these tests exist to prove.
var graphPerms = principal.Permissions{
	RoleKeys: []string{"rep"},
	Objects: map[string]principal.ObjectGrant{
		"contact":               {Read: true},
		"company":               {Read: true},
		"relationship":          {Read: true},
		"activity":              {Read: true},
		"installation_settings": {Read: true},
	},
	RowScope: principal.RowScopeTeam,
}

// readGraph drives the real HTTP handler, so the wiring and the JSON shape are
// exercised rather than the service alone.
func readGraph(ctx context.Context, t *testing.T, e *Env, contactID ids.UUID) (int, contactsapi.ContactGraph) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/contacts/"+contactID.String()+"/graph", nil).WithContext(ctx)
	// The introductions reader is wired the way compose wires it, so an open
	// ask reaches the response through the real seam rather than through a
	// handler assembled only in this file.
	compose.NewContactGraphReads(e.Pool, e.DB()).GetContactGraph(rec, req, commonapi.Id(contactID))

	var out contactsapi.ContactGraph
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decoding the graph: %v", err)
		}
	}
	return rec.Code, out
}

// seedExchange records one two-way exchange between a colleague and a contact,
// then folds the projection the cg:graph-edge consumer would have folded.
func seedExchange(t *testing.T, e *Env, colleague, contact ids.UUID, subject string) {
	t.Helper()
	owner := OwnerConn(t)
	ctx := context.Background()
	id := ids.NewV7()
	if _, err := owner.Exec(ctx, `
		INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by)
		VALUES ($1, 'email', $2, now(), 'outbound', 'manual', 'human:x')`,
		id, subject); err != nil {
		t.Fatalf("seeding the exchange: %v", err)
	}
	LinkActivity(t, owner, id, "contact", contact)
	if _, err := owner.Exec(ctx, `
		INSERT INTO activity_participant (activity_id, user_id, role)
		VALUES ($1, $2, 'from')`, id, colleague); err != nil {
		t.Fatalf("seeding our side: %v", err)
	}
	if _, err := owner.Exec(ctx, `
		INSERT INTO activity_participant (activity_id, contact_id, role)
		VALUES ($1, $2, 'to')`, id, contact); err != nil {
		t.Fatalf("seeding their side: %v", err)
	}
	wsCtx := ctx
	if err := database.WithTx(wsCtx, e.Pool, func(tx pgx.Tx) error {
		return search.RecomputeEdgesForActivities(wsCtx, tx, []ids.UUID{id})
	}); err != nil {
		t.Fatalf("folding the edge: %v", err)
	}
}

// A contact outside the caller's row scope must 404. An empty graph would
// confirm the record exists and only its edges are withheld.
func TestContactGraphRefusesAContactOutsideRowScope(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	theirs := e.SeedContact(t, "Their Contact", &e.Rep3)
	e.MakeCapturePrivate(t, "contact", theirs, e.Rep3)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, graphPerms)

	if code, _ := readGraph(rep, t, e, theirs); code != http.StatusNotFound {
		t.Errorf("graph of a capture-private contact → %d, want 404", code)
	}
}

// The direct arm names the colleagues who corresponded, and attaches the real
// messages behind each edge — pooled counts alone would ask the reader to
// trust a number.
func TestContactGraphAttachesTheMessagesBehindADirectEdge(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	mine := e.SeedContact(t, "Anna Weber", &e.Rep1)
	seedExchange(t, e, e.Rep1, mine, "Q3 pricing")

	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, graphPerms)
	code, graph := readGraph(rep, t, e, mine)
	if code != http.StatusOK {
		t.Fatalf("graph → %d, want 200", code)
	}

	var direct int
	for _, n := range graph.Nodes {
		if n.Group == contactsapi.ContactGraphNodeGroupDirect {
			direct++
		}
	}
	if direct != 1 {
		t.Fatalf("direct colleagues = %d, want 1", direct)
	}
	if len(graph.Edges) != 1 {
		t.Fatalf("edges = %d, want 1", len(graph.Edges))
	}
	receipts := graph.Edges[0].Receipts
	if receipts == nil || len(*receipts) != 1 {
		t.Fatal("the direct edge carried no receipts; pooled counts alone are a number to trust")
	}
	if (*receipts)[0].Subject == nil || *(*receipts)[0].Subject != "Q3 pricing" {
		t.Error("the receipt did not name the message it was derived from")
	}
	if graph.Route == nil {
		t.Fatal("a direct relationship produced no recommended route")
	}
	if graph.Route.Why == "" {
		t.Error("the route carries no proof line, so it asks the reader to trust it")
	}
}

// The counts are pooled metadata and disclosable; the messages are
// correspondence and are not. A caller with no activity grant keeps the edge
// and loses the receipts.
func TestContactGraphWithholdsReceiptsFromACallerWithNoActivityGrant(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	mine := e.SeedContact(t, "Anna Weber", &e.Rep1)
	seedExchange(t, e, e.Rep1, mine, "Q3 pricing")

	noActivity := graphPerms
	noActivity.Objects = map[string]principal.ObjectGrant{
		"contact": {Read: true}, "company": {Read: true}, "relationship": {Read: true},
	}
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, noActivity)

	code, graph := readGraph(rep, t, e, mine)
	if code != http.StatusOK {
		t.Fatalf("graph → %d, want 200 — the edge stands on the contact grant alone", code)
	}
	if len(graph.Edges) != 1 {
		t.Fatalf("edges = %d, want 1: losing the activity grant must not lose the route", len(graph.Edges))
	}
	if r := graph.Edges[0].Receipts; r != nil && len(*r) != 0 {
		t.Errorf("a caller with no activity grant was handed %d message(s)", len(*r))
	}
	if graph.Edges[0].Interactions90d == 0 {
		t.Error("the pooled count went with the receipts; it is disclosable where the messages are not")
	}
	if sent := graph.Edges[0].Sent90d; sent != nil {
		t.Errorf("a caller with no activity grant was told the colleague sent %d message(s)", *sent)
	}
	for _, route := range routesOf(t, graph) {
		if route.Evidence.Sent90d != nil {
			t.Errorf("route %s states a sent count to a caller with no activity grant", route.RouteId)
		}
	}
}

// The sender count reaches the graph edge and the route evidence for a caller
// who may read activity, so a route names who actually wrote.
func TestContactGraphStatesWhatTheColleagueSent(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	mine := e.SeedContact(t, "Anna Weber", &e.Rep1)
	seedExchange(t, e, e.Rep1, mine, "Q3 pricing")

	code, graph := readGraph(e.As(e.Rep1, []ids.UUID{e.Team1}, graphPerms), t, e, mine)
	if code != http.StatusOK || len(graph.Edges) != 1 {
		t.Fatalf("graph → %d with %d edges, want 200 with 1", code, len(graph.Edges))
	}
	if sent := graph.Edges[0].Sent90d; sent == nil || *sent != 1 {
		t.Errorf("the edge's sent_90d = %v, want 1 for the one message Rep1 sent", sent)
	}
	for _, route := range routesOf(t, graph) {
		if sent := route.Evidence.Sent90d; sent == nil || *sent != 1 {
			t.Errorf("route %s carries sent_90d = %v, want 1", route.RouteId, sent)
		}
	}
}

// routesOf is the graph's routes, which a graph with an edge always offers.
func routesOf(t *testing.T, graph contactsapi.ContactGraph) []contactsapi.ContactGraphRouteCandidate {
	t.Helper()
	if graph.Routes == nil || len(*graph.Routes) == 0 {
		t.Fatal("a graph with an edge offered no route")
	}
	return *graph.Routes
}

// The account arm is row-scoped IN the query. A coworker outside the caller's
// scope — a colleague's capture-private contact — is absent, and the graph
// must not disclose them by adjacency.
func TestContactGraphHidesCoworkersOutsideRowScope(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	owner := OwnerConn(t)
	company := e.SeedCompany(t, "ScaleCommerce", &e.Rep1)
	mine := e.SeedContact(t, "Anna Weber", &e.Rep1)
	visible := e.SeedContact(t, "Visible Coworker", &e.Rep1)
	hidden := e.SeedContact(t, "Hidden Coworker", &e.Rep3)
	e.MakeCapturePrivate(t, "contact", hidden, e.Rep3)

	for _, p := range []ids.UUID{mine, visible, hidden} {
		SeedIDRow(t, owner, `INSERT INTO relationship
			(id, kind, contact_id, company_id, source, captured_by)
			VALUES ($1, 'employment', '`+p.String()+`', '`+company.String()+`', 'manual', 'human:x')`)
	}

	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, graphPerms)
	code, graph := readGraph(rep, t, e, mine)
	if code != http.StatusOK {
		t.Fatalf("graph → %d, want 200", code)
	}
	for _, n := range graph.Nodes {
		if n.Label == "Hidden Coworker" {
			t.Fatal("the account arm named a coworker the caller's row scope hides")
		}
	}
	var named bool
	for _, n := range graph.Nodes {
		if n.Label == "Visible Coworker" {
			named = true
		}
	}
	if !named {
		t.Error("the account arm dropped a coworker the caller CAN read; the scope is too narrow")
	}
	// The remainder must not leak the hidden coworker either: it counts over
	// the same row-scoped predicate the page draws from.
	if graph.DroppedCount != nil && graph.DroppedCount.Account != nil && *graph.DroppedCount.Account != 0 {
		t.Errorf("dropped_count.account = %d, want 0 — it must count only what the caller may read",
			*graph.DroppedCount.Account)
	}
}

// A contact nobody has corresponded with recommends nothing. Inventing a route
// from an empty picture is the failure the evidence posture exists to avoid.
func TestContactGraphRecommendsNothingWithoutAnEdge(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	mine := e.SeedContact(t, "Anna Weber", &e.Rep1)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, graphPerms)

	code, graph := readGraph(rep, t, e, mine)
	if code != http.StatusOK {
		t.Fatalf("graph → %d, want 200", code)
	}
	if graph.Route != nil {
		t.Errorf("a contact with no exchanges produced a route via %q", graph.Route.ViaDisplayName)
	}
	if len(graph.Nodes) != 1 {
		t.Errorf("nodes = %d, want just the anchor", len(graph.Nodes))
	}
}

// An erased contact is archived in place with owner_id left alone, so the
// plain visibility probe still admits their owner. The graph uses the LIVE
// probe, which is what keeps it from serving who corresponded with a subject
// the controller certified erased.
func TestContactGraphRefusesAnArchivedContact(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	owner := OwnerConn(t)
	mine := e.SeedContact(t, "Anna Weber", &e.Rep1)
	seedExchange(t, e, e.Rep1, mine, "Q3 pricing")
	if _, err := owner.Exec(context.Background(),
		`UPDATE contact SET archived_at = now() WHERE id = $1`, mine); err != nil {
		t.Fatalf("archiving: %v", err)
	}

	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, graphPerms)
	if code, _ := readGraph(rep, t, e, mine); code != http.StatusNotFound {
		t.Errorf("graph of an archived contact → %d, want 404", code)
	}
}

// The service-level refusal, so the sentinel is asserted rather than inferred
// from a status code the handler chose.
func TestContactGraphServiceReturnsNotFoundForAForeignContact(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	theirs := e.SeedContact(t, "Their Contact", &e.Rep3)
	e.MakeCapturePrivate(t, "contact", theirs, e.Rep3)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, graphPerms)

	err := database.WithTx(rep, e.Pool, func(tx pgx.Tx) error {
		_, err := search.EdgesForContact(rep, tx, theirs, 10)
		return err
	})
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("EdgesForContact out of scope → %v, want ErrNotFound", err)
	}
}

// A colleague can reach the contact directly AND know somebody else at the
// same company. They are one contact and get one node; the two edges hang off
// it, or the diagram draws the same human twice.
func TestContactGraphGivesAColleagueOneNodeAcrossBothArms(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	owner := OwnerConn(t)
	company := e.SeedCompany(t, "ScaleCommerce", &e.Rep1)
	mine := e.SeedContact(t, "Anna Weber", &e.Rep1)
	coworker := e.SeedContact(t, "Their Colleague", &e.Rep1)

	for _, p := range []ids.UUID{mine, coworker} {
		SeedIDRow(t, owner, `INSERT INTO relationship
			(id, kind, contact_id, company_id, source, captured_by)
			VALUES ($1, 'employment', '`+p.String()+`', '`+company.String()+`', 'manual', 'human:x')`)
	}
	// The SAME colleague corresponds with both.
	seedExchange(t, e, e.Rep1, mine, "with Anna")
	seedExchange(t, e, e.Rep1, coworker, "with their colleague")

	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, graphPerms)
	code, graph := readGraph(rep, t, e, mine)
	if code != http.StatusOK {
		t.Fatalf("graph → %d, want 200", code)
	}
	seen := map[string]int{}
	for _, n := range graph.Nodes {
		seen[n.Id]++
	}
	for id, n := range seen {
		if n > 1 {
			t.Errorf("node %q appears %d times; one human is one node", id, n)
		}
	}
	if len(graph.Edges) != 2 {
		t.Fatalf("edges = %d, want 2 — one per relationship, both hanging off the one node", len(graph.Edges))
	}
	// The point of the case is that ONE human with two relationships is drawn
	// once. Counting nodes and rejecting duplicate ids cannot show that: a
	// graph that drew the colleague twice under two different ids, or hung the
	// two edges off unrelated nodes, satisfies both checks. So name the shared
	// end and require both edges to meet there.
	shared := ""
	for _, end := range []string{graph.Edges[0].From, graph.Edges[0].To} {
		if end == graph.Edges[1].From || end == graph.Edges[1].To {
			shared = end
		}
	}
	if shared == "" {
		t.Errorf("the two edges share no node (%s→%s and %s→%s); the one colleague is drawn as two contacts",
			graph.Edges[0].From, graph.Edges[0].To, graph.Edges[1].From, graph.Edges[1].To)
	}
	if len(graph.Nodes) != 3 {
		t.Errorf("nodes = %d, want 3 — the anchor, the shared colleague, and the second contact", len(graph.Nodes))
	}
}

// The account arm shows counts and dates and never the messages. Pooled
// interaction metadata is disclosable where the correspondence behind it is
// not, so the absence of receipts here is the rule working, not missing data.
func TestContactGraphAccountEdgesCarryCountsAndNoMessages(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	owner := OwnerConn(t)
	company := e.SeedCompany(t, "ScaleCommerce", &e.Rep1)
	mine := e.SeedContact(t, "Anna Weber", &e.Rep1)
	coworker := e.SeedContact(t, "Their Colleague", &e.Rep1)

	for _, p := range []ids.UUID{mine, coworker} {
		SeedIDRow(t, owner, `INSERT INTO relationship
			(id, kind, contact_id, company_id, source, captured_by)
			VALUES ($1, 'employment', '`+p.String()+`', '`+company.String()+`', 'manual', 'human:x')`)
	}
	// Nobody knows Anna; somebody knows her coworker. That is exactly the case
	// the account arm exists for.
	seedExchange(t, e, e.Rep1, coworker, "with their colleague")

	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, graphPerms)
	code, graph := readGraph(rep, t, e, mine)
	if code != http.StatusOK {
		t.Fatalf("graph → %d, want 200", code)
	}
	if len(graph.Edges) != 1 {
		t.Fatalf("edges = %d, want the one account edge", len(graph.Edges))
	}
	if r := graph.Edges[0].Receipts; r != nil && len(*r) != 0 {
		t.Errorf("an account edge carried %d message(s); the counts are disclosable and the mail is not", len(*r))
	}
	if graph.Edges[0].Interactions90d == 0 {
		t.Error("the account edge carries no count, so it says nothing at all")
	}
	// And the route goes THROUGH the coworker, naming them — otherwise the
	// reader is told to ask somebody with no idea why.
	if graph.Route == nil {
		t.Fatal("nobody knows Anna directly and no indirect route was offered")
	}
	if graph.Route.ThroughDisplayName == nil || *graph.Route.ThroughDisplayName != "Their Colleague" {
		t.Error("the indirect route did not name who it goes through")
	}
}

// A live ask reaches the tab as a route it cannot use.
//
// The claim is about the WIRING, which is why it drives the assembled handler
// rather than the stamping function: the reader is the piece most easily left
// out, and left out it stamps nothing, so every route reads `available`
// exactly as it did before the seam existed and every other test still passes.
//
// The ask is created through the introductions store — the real writer — so
// what the graph reads is a row the product actually produces.
func TestContactGraphMarksARouteThatAlreadyHasAnOpenAsk(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	mine := e.SeedContact(t, "Anna Weber", &e.Rep1)
	seedExchange(t, e, e.Rep2, mine, "Q3 pricing")

	asking := e.As(e.Rep1, []ids.UUID{e.Team1}, introAskPerms)
	if _, err := introductions.NewStore(e.DB(), time.Now).Create(asking, introductions.NewRequest{
		ContactID:      mine,
		IntroducerUser: e.Rep2,
		RouteType:      "direct",
		InternalReason: "Anna reopened the retrofit conversation.",
		DueAt:          time.Now().AddDate(0, 0, 7),
	}); err != nil {
		t.Fatalf("creating the ask: %v", err)
	}

	code, graph := readGraph(e.As(e.Rep1, []ids.UUID{e.Team1}, introAskPerms), t, e, mine)
	if code != http.StatusOK {
		t.Fatalf("graph → %d, want 200", code)
	}
	if graph.Routes == nil || len(*graph.Routes) == 0 {
		t.Fatal("a direct relationship produced no route to stamp")
	}
	got := (*graph.Routes)[0].Availability
	if got != contactsapi.ContactGraphRouteAvailabilityAlreadyRequested {
		t.Errorf("the route with a live ask reached the tab as %q; want already_requested — "+
			"the rep would compose the whole ask and be refused by the guard index", got)
	}
}
