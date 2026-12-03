// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"slices"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/initiatives"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// initiativeManager holds the grants a manager defining an initiative holds:
// the initiative itself, the reporting it narrows, and the records it reads.
func initiativeManager(e *forecastEnv) context.Context {
	return initiativeEditor(e, "")
}

// initiativeEditor holds the manager's grants except withheld, an object the
// editor's role may not read.
func initiativeEditor(e *forecastEnv, withheld string) context.Context {
	ctx := principal.WithCorrelationID(context.Background(), ids.NewV7())
	grants := map[string]principal.ObjectGrant{}
	for _, object := range []string{"sales_initiative", "report_definition", "installation_settings", "deal", "pipeline", "lead", "company", "product", "activity"} {
		if object != withheld {
			grants[object] = principal.ObjectGrant{Create: true, Read: true, Update: true}
		}
	}
	return principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalHuman, ID: "human:" + e.Rep1.String(), UserID: e.Rep1, SeatType: principal.SeatFull, TeamIDs: []ids.UUID{e.Team1}, Permissions: principal.Permissions{RowScope: principal.RowScopeAll, Objects: grants}})
}

func seedInitiativeDeals(t *testing.T, e *forecastEnv, start time.Time) (manufacturing, software ids.UUID, open map[string]ids.UUID) {
	t.Helper()
	manufacturing = e.seedID(t, `INSERT INTO company (id, display_name, industry, source, captured_by) VALUES ($1, 'Linden Manufacturing', 'manufacturing', 'manual', 'human:x')`)
	software = e.seedID(t, `INSERT INTO company (id, display_name, industry, source, captured_by) VALUES ($1, 'Tern Digital', 'software', 'manual', 'human:x')`)
	open = map[string]ids.UUID{}
	for name, company := range map[string]ids.UUID{"Linden press": manufacturing, "Linden line": manufacturing, "Tern portal": software} {
		open[name] = e.seedID(t, `INSERT INTO deal (id, name, pipeline_id, stage_id, owner_id, company_id, amount_minor, currency, status, created_at, expected_close_date, source, captured_by)
			VALUES ($1, $2, $3, $4, $5, $6, 10000, 'EUR', 'open', $7, current_date + 30, 'manual', 'human:x')`,
			name, e.pipeline, e.stages[pipelineTestStage], e.Rep1, company, start.Add(-24*time.Hour))
	}
	return manufacturing, software, open
}

// A rule on the customer's industry includes the manufacturing deals and no
// other. A pick adds one more, and an exclusion stands over the rule. The
// launch freezes those deals as the baseline, and a report narrowed to the
// initiative reads them alone.
func TestAnInitiativeIsDefinedByItsRulesPicksAndExclusions(t *testing.T) {
	e := setupForecast(t)
	start := clocktest.Now(t).UTC().Truncate(time.Second)
	_, _, open := seedInitiativeDeals(t, e, start)
	ctx := initiativeManager(e)
	store := NewInitiativeStore(e.Pool)
	target := int64(5)
	draft, err := store.Create(ctx, initiatives.Definition{Name: "Manufacturing expansion", Objective: reportingQualifiedOpportunitiesCreated, Target: &target, Deadline: start.AddDate(0, 3, 0), DealRule: &initiativeRulePredicate})
	if err != nil {
		t.Fatalf("defining the initiative: %v", err)
	}
	id := ids.UUID(draft.Id)
	members, err := store.Members(ctx, id, nil)
	if err != nil {
		t.Fatalf("reading the draft's members: %v", err)
	}
	if members.Deals != 2 || members.Companies != 1 {
		t.Fatalf("the rule matched %d deals of %d companies, want the 2 manufacturing deals of 1 company: %+v", members.Deals, members.Companies, members.Data)
	}
	picked := []crmcontracts.SalesInitiativeMemberRef{{RecordType: "deal", RecordId: openapi_types.UUID(open["Tern portal"])}}
	excluded := []crmcontracts.SalesInitiativeMemberRef{{RecordType: "deal", RecordId: openapi_types.UUID(open["Linden line"])}}
	members, err = store.ReplaceMembers(ctx, id, picked, excluded)
	if err != nil {
		t.Fatalf("setting picks and exclusions: %v", err)
	}
	reasons := map[string]string{}
	for _, member := range members.Data {
		reasons[member.Label] = string(member.Reason)
		if member.Label == "Linden line" && member.Included {
			t.Fatal("an excluded rule match is still included")
		}
	}
	if reasons["Tern portal"] != "picked" || reasons["Linden press"] != "rule" || reasons["Linden line"] != "excluded" {
		t.Fatalf("the reasons are %v", reasons)
	}
	if members.Deals != 2 {
		t.Fatalf("%d deals belong, want the rule match and the pick", members.Deals)
	}

	live, err := store.Launch(ctx, id, nil)
	if err != nil {
		t.Fatalf("launching: %v", err)
	}
	if live.Status != "live" || live.LaunchAt == nil {
		t.Fatalf("the launch left %+v", live)
	}
	var rowXact, auditXact, eventXact string
	if err := e.owner.QueryRow(context.Background(), `
		SELECT i.xmin::text, a.xmin::text, o.xmin::text
		  FROM sales_initiative i
		  JOIN audit_log a ON a.entity_type = 'sales_initiative' AND a.entity_id = i.id AND a.action = 'update'
		  JOIN event_outbox o ON o.envelope #>> '{trace,audit_log_id}' = a.id::text
		 WHERE i.id = $1 AND o.envelope->>'type' = 'sales_initiative.updated' AND o.envelope #>> '{entity,id}' = i.id::text
		 ORDER BY o.seq DESC LIMIT 1`, id).Scan(&rowXact, &auditXact, &eventXact); err != nil {
		t.Fatalf("reading back the launch with its audit row: %v", err)
	}
	if auditXact != rowXact || eventXact != rowXact {
		t.Errorf("the initiative, audit and event were written by transactions %s, %s and %s; they must be one",
			rowXact, auditXact, eventXact)
	}
	var baseline []ids.UUID
	rows, err := e.Pool.Query(context.Background(), `SELECT deal_id FROM sales_initiative_baseline WHERE initiative_id = $1 ORDER BY deal_id`, id)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var deal ids.UUID
		if err := rows.Scan(&deal); err != nil {
			t.Fatal(err)
		}
		baseline = append(baseline, deal)
	}
	rows.Close()
	if len(baseline) != 2 || slices.Contains(baseline, open["Linden line"]) {
		t.Fatalf("the baseline holds %v, want the two members and not the excluded deal", baseline)
	}
	if _, err := store.Launch(ctx, id, nil); err == nil {
		t.Fatal("a second launch was accepted")
	}

	service := newReportingService(e.Pool, func() time.Time { return start.Add(time.Hour) })
	interval := crmcontracts.ReportingWindow{StartAt: start.AddDate(0, 0, -3), EndAt: start.AddDate(0, 0, 3)}
	wire := openapi_types.UUID(id)
	selection := crmcontracts.ReportingSelection{Scope: crmcontracts.ReportingScope{Kind: "workspace"}, Period: "custom", Interval: &interval, TargetBasis: "month", CloseWindow: "all_open", InitiativeId: &wire, Metrics: []crmcontracts.ReportingMetricID{reportingOpenPipeline, reportingInitiativePipeline}, Blocks: []crmcontracts.ReportingBlockKind{"breakdown", "metric_reading"}}
	result, err := service.Evaluate(ctx, selection)
	if err != nil {
		t.Fatalf("evaluating under the initiative: %v", err)
	}
	if got := sectionsValue(t, result, reportingOpenPipeline); got != 20_000 {
		t.Fatalf("open pipeline under the initiative is %v, want the two members' 20000", got)
	}
	if result.Context.InitiativeLabel == nil || *result.Context.InitiativeLabel != "Manufacturing expansion" {
		t.Fatalf("the context names the initiative %v", result.Context.InitiativeLabel)
	}
	origins, _ := sectionsBreakdown(t, result, reportingInitiativePipeline)
	if origins["origin:existing"] != 20_000 {
		t.Fatalf("the origin split is %v, want 20000 existing at launch", origins)
	}
	reader := sectionsReader(e, e.Rep1, []ids.UUID{e.Team1}, principal.RowScopeAll, "sales_initiative")
	if _, err := service.Evaluate(reader, selection); err == nil {
		t.Fatal("a reader without the initiative grant narrowed a report to it")
	}
}

// A save replaces the picks its editor can read and no others. A pick the
// editor cannot read was never shown to them. Leaving it out of what they send
// back does not remove it.
// An exclusion on a type the editor cannot read stays out of their reading as a
// pick does. Their save lands, and it does not fail on the read it returns.
func TestAnExclusionTheEditorCannotReadDoesNotFailTheirSave(t *testing.T) {
	e := setupForecast(t)
	start := clocktest.Now(t).UTC().Truncate(time.Second)
	_, _, open := seedInitiativeDeals(t, e, start)
	manager := initiativeManager(e)
	store := NewInitiativeStore(e.Pool)
	draft, err := store.Create(manager, initiatives.Definition{Name: "Portal push", Objective: reportingQualifiedOpportunitiesCreated, Deadline: start.AddDate(0, 3, 0)})
	if err != nil {
		t.Fatalf("defining the initiative: %v", err)
	}
	id := ids.UUID(draft.Id)
	excluded := []crmcontracts.SalesInitiativeMemberRef{{RecordType: "deal", RecordId: openapi_types.UUID(open["Tern portal"])}}
	if _, err := store.ReplaceMembers(manager, id, nil, excluded); err != nil {
		t.Fatalf("excluding a deal: %v", err)
	}

	editor := initiativeEditor(e, "deal")
	if _, err := store.ReplaceMembers(editor, id, nil, nil); err != nil {
		t.Fatalf("saving as an editor who reads no deals: %v", err)
	}
	read, err := store.Members(editor, id, nil)
	if err != nil {
		t.Fatalf("reading the members as that editor: %v", err)
	}
	if len(read.Data) != 0 {
		t.Errorf("that editor read %+v, want no deal", read.Data)
	}
	kept, err := store.Members(manager, id, nil)
	if err != nil {
		t.Fatalf("reading the members: %v", err)
	}
	if len(kept.Data) != 1 || kept.Data[0].Reason != "excluded" {
		t.Errorf("the members are %+v, want the exclusion kept", kept.Data)
	}
}

func TestSavingMembersKeepsThePicksTheEditorCannotRead(t *testing.T) {
	e := setupForecast(t)
	start := clocktest.Now(t).UTC().Truncate(time.Second)
	_, _, open := seedInitiativeDeals(t, e, start)
	manager := initiativeManager(e)
	store := NewInitiativeStore(e.Pool)
	draft, err := store.Create(manager, initiatives.Definition{Name: "Portal push", Objective: reportingQualifiedOpportunitiesCreated, Deadline: start.AddDate(0, 3, 0)})
	if err != nil {
		t.Fatalf("defining the initiative: %v", err)
	}
	id := ids.UUID(draft.Id)
	pick := func(names ...string) []crmcontracts.SalesInitiativeMemberRef {
		refs := []crmcontracts.SalesInitiativeMemberRef{}
		for _, name := range names {
			refs = append(refs, crmcontracts.SalesInitiativeMemberRef{RecordType: "deal", RecordId: openapi_types.UUID(open[name])})
		}
		return refs
	}
	picked := func() []string {
		t.Helper()
		members, err := store.Members(manager, id, nil)
		if err != nil {
			t.Fatalf("reading the members: %v", err)
		}
		labels := []string{}
		for _, member := range members.Data {
			if member.Reason == "picked" {
				labels = append(labels, member.Label)
			}
		}
		slices.Sort(labels)
		return labels
	}
	if _, err := store.ReplaceMembers(manager, id, pick("Tern portal", "Linden press"), nil); err != nil {
		t.Fatalf("picking two deals: %v", err)
	}

	// An editor whose role reads no deals saves the members step.
	if _, err := store.ReplaceMembers(initiativeEditor(e, "deal"), id, nil, nil); err != nil {
		t.Fatalf("saving as an editor who reads no deals: %v", err)
	}
	if got := picked(); !slices.Equal(got, []string{"Linden press", "Tern portal"}) {
		t.Fatalf("the picks are %v after an editor who reads no deals saved, want both kept", got)
	}

	// A picked deal is archived, so the next save cannot see it; restored, it is
	// picked again.
	archive := func(at any) {
		t.Helper()
		if _, err := e.owner.Exec(context.Background(), `UPDATE deal SET archived_at = $2 WHERE id = $1`, open["Linden press"], at); err != nil {
			t.Fatalf("archiving or restoring the deal: %v", err)
		}
	}
	archive(start)
	if _, err := store.ReplaceMembers(manager, id, pick("Tern portal"), nil); err != nil {
		t.Fatalf("saving with a picked deal archived: %v", err)
	}
	archive(nil)
	if got := picked(); !slices.Equal(got, []string{"Linden press", "Tern portal"}) {
		t.Fatalf("the picks are %v once the archived deal is restored, want it picked again", got)
	}
}

// The deal rule of the test: the customer's industry is manufacturing.
var initiativeRulePredicate = storekitPredicate("company_industry", "eq", "manufacturing")

func storekitPredicate(field, op, value string) storekit.Predicate {
	return storekit.Predicate{Field: field, Op: op, Value: value}
}

// A role that masks the deal's company reads an initiative's deal members
// without that company: no name, and no count of companies.
func TestAnInitiativeMemberHidesTheCompanyTheDealReadMasks(t *testing.T) {
	e := setupForecast(t)
	start := clocktest.Now(t).UTC().Truncate(time.Second)
	_, _, open := seedInitiativeDeals(t, e, start)
	manager := initiativeManager(e)
	store := NewInitiativeStore(e.Pool)
	draft, err := store.Create(manager, initiatives.Definition{Name: "Portal push", Objective: reportingQualifiedOpportunitiesCreated, Deadline: start.AddDate(0, 3, 0)})
	if err != nil {
		t.Fatalf("defining the initiative: %v", err)
	}
	id := ids.UUID(draft.Id)
	picked := []crmcontracts.SalesInitiativeMemberRef{{RecordType: "deal", RecordId: openapi_types.UUID(open["Tern portal"])}}
	if _, err := store.ReplaceMembers(manager, id, picked, nil); err != nil {
		t.Fatalf("picking the deal: %v", err)
	}
	actor, _ := principal.Actor(manager)
	actor.Permissions.RowScope = principal.RowScopeOwn
	bounded := principal.WithActor(manager, actor)
	actor.Permissions.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "company_id", Condition: principal.MaskAlways}}
	masked := principal.WithActor(manager, actor)

	for _, tc := range []struct {
		name      string
		ctx       context.Context
		companies int
		label     bool
	}{{"unmasked", bounded, 1, true}, {"masked", masked, 0, false}} {
		members, err := store.Members(tc.ctx, id, nil)
		if err != nil {
			t.Fatalf("%s: reading members: %v", tc.name, err)
		}
		if len(members.Data) != 1 {
			t.Fatalf("%s: members %+v, want the one picked deal", tc.name, members.Data)
		}
		if members.Companies != tc.companies || (members.Data[0].CompanyLabel != nil) != tc.label {
			t.Errorf("%s: %d companies, company label %v; want %d companies and a label = %v",
				tc.name, members.Companies, members.Data[0].CompanyLabel, tc.companies, tc.label)
		}
	}
}
