// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/analyticsquery"
	"github.com/margince/margince/backend/internal/compose/installseam"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/reportfixture"
	extensionsapi "github.com/margince/margince/backend/internal/contracts/extensions"
	"github.com/margince/margince/backend/internal/modules/customfields"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/recordkinds"
	"github.com/margince/margince/backend/pkg/extension"
)

const (
	reportDemoTable  = "ext_reportdemo_visit"
	reportDemoObject = "ext_reportdemo_visit"
)

// visitReports declares a visit kind with its table and the reports over it.
// It answers the reports a composition of that unit and any extra units serves.
func visitReports(t *testing.T, extra ...extension.Extension) []registeredReport {
	t.Helper()
	owner := integration.OwnerConn(t)
	ctx := context.Background()
	for _, stmt := range []string{
		`CREATE SCHEMA IF NOT EXISTS ext`,
		`GRANT USAGE ON SCHEMA ext TO margince_app`,
		`CREATE TABLE ext.` + reportDemoTable + ` (id uuid PRIMARY KEY DEFAULT uuidv7(), archived_at timestamptz, code text NOT NULL UNIQUE, site text, tier integer NOT NULL DEFAULT 2)`,
		`GRANT SELECT, INSERT, UPDATE, DELETE ON ext.` + reportDemoTable + ` TO margince_app`,
	} {
		if _, err := owner.Exec(ctx, stmt); err != nil {
			t.Fatalf("preparing the visit table (%s): %v", stmt, err)
		}
	}
	units := append([]extension.Extension{{
		Name: "reportdemo",
		RecordKinds: []extension.RecordKindDeclaration{{
			Kind: "visit", DisplayName: "Visit", Table: reportDemoTable,
			Fields:     []extension.RecordKindField{{Name: "code", Label: "Code"}, {Name: "site", Label: "Site"}, {Name: "tier", Label: "Tier"}},
			NaturalKey: []string{"code"},
		}},
		ReportCounts: []extension.ReportCount{{Name: "visits", Label: "Visits", Population: "visit"}},
		ReportBreakdowns: []extension.ReportBreakdown{
			{Name: "by_site", Label: "Visits by site", Population: "visit", By: "site"},
			{Name: "by_tier", Label: "Visits by tier", Population: "visit", By: "tier"},
		},
	}}, extra...)
	// A report reads the kind's row scope from the process-wide registry.
	for _, unit := range units {
		recordkinds.Register(unit.Name, unit.RecordKinds)
	}
	t.Cleanup(recordkinds.Reset)
	return composedReports(units)
}

func seedVisits(t *testing.T, site string, live, archived int) {
	t.Helper()
	owner := integration.OwnerConn(t)
	for i := range live + archived {
		var archivedAt any
		if i >= live {
			archivedAt = "now()"
		}
		if _, err := owner.Exec(context.Background(),
			`INSERT INTO ext.`+reportDemoTable+` (code, site, archived_at) VALUES ($1, $2, CASE WHEN $3::text IS NULL THEN NULL ELSE now() END)`,
			fmt.Sprintf("%s-%d", site, i), site, archivedAt); err != nil {
			t.Fatalf("seeding a visit: %v", err)
		}
	}
}

func visitReader(e *integration.Env, mask ...principal.FieldMask) context.Context {
	return e.As(e.Rep1, nil, principal.Permissions{
		Objects: map[string]principal.ObjectGrant{
			reportDemoObject:        {Read: true},
			"installation_settings": {Read: true},
		},
		// Team scope, because a seat that reads every row is exempt from masks.
		RowScope:   principal.RowScopeTeam,
		FieldMasks: mask,
	})
}

func runRegisteredReport(ctx context.Context, t *testing.T, e *integration.Env, reports []registeredReport, name string) extensionReportAnswer {
	t.Helper()
	engine := newReportEngine(e.Pool)
	for _, r := range reports {
		if r.name != name {
			continue
		}
		answer, ok, err := engine.runRegistered(ctx, r, analyticsquery.DefaultFloor)
		if err != nil || !ok {
			t.Fatalf("running %s: ok=%v err=%v", name, ok, err)
		}
		return answer
	}
	t.Fatalf("%s is not registered", name)
	return extensionReportAnswer{}
}

//testdb:serial registers into a process-wide record-kind registry
func TestARegisteredBreakdownCountsLiveRowsOfTheKind(t *testing.T) {
	e := integration.Setup(t)
	reports := visitReports(t)
	seedVisits(t, "north", 6, 3)
	seedVisits(t, "south", 7, 0)

	answer := runRegisteredReport(visitReader(e), t, e, reports, "ext:reportdemo:by_site")
	if answer.Withheld || answer.Total == nil || *answer.Total != 13 {
		t.Fatalf("answer = %+v, want 13 live visits and nothing withheld (archived rows are not counted)", answer)
	}
	counts := map[string]int{}
	for _, g := range answer.Groups {
		counts[fmt.Sprint(g.Key)] = g.Count
	}
	if counts["north"] != 6 || counts["south"] != 7 {
		t.Errorf("groups = %v, want north=6 south=7", counts)
	}
	count := runRegisteredReport(visitReader(e), t, e, reports, "ext:reportdemo:visits")
	if count.Total == nil || *count.Total != 13 {
		t.Errorf("count = %+v, want 13", count)
	}
}

//testdb:serial registers into a process-wide record-kind registry
func TestAReaderWithoutTheKindsReadRightCannotRunItsReports(t *testing.T) {
	e := integration.Setup(t)
	reports := visitReports(t)
	seedVisits(t, "north", 6, 0)
	ctx := e.As(e.Rep1, nil, principal.Permissions{RowScope: principal.RowScopeAll})

	_, _, err := newReportEngine(e.Pool).runRegistered(ctx, reports[0], analyticsquery.DefaultFloor)
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("err = %v, want permission denied", err)
	}
}

//testdb:serial registers into a process-wide record-kind registry
func TestTheFloorWithholdsTheSmallestGroupsAndTheTotal(t *testing.T) {
	e := integration.Setup(t)
	reports := visitReports(t)
	seedVisits(t, "tiny", 1, 0)
	seedVisits(t, "small", 5, 0)
	seedVisits(t, "large", 9, 0)

	answer := runRegisteredReport(visitReader(e), t, e, reports, "ext:reportdemo:by_site")
	if !answer.Withheld || answer.Total != nil {
		t.Fatalf("withheld=%v total=%v, want the total withheld with the groups", answer.Withheld, answer.Total)
	}
	shown := map[string]int{}
	for _, g := range answer.Groups {
		if !g.Withheld {
			shown[fmt.Sprint(g.Key)] = g.Count
		}
	}
	if len(shown) != 1 || shown["large"] != 9 {
		t.Errorf("shown = %v, want only the large group: the tiny one and the smallest remaining are withheld", shown)
	}
}

//testdb:serial registers into a process-wide record-kind registry
func TestAFieldMaskExcludesTheKindsRowsAndCountsThem(t *testing.T) {
	e := integration.Setup(t)
	reports := visitReports(t)
	seedVisits(t, "north", 6, 0)
	seedVisits(t, "south", 7, 0)

	masked := visitReader(e, principal.FieldMask{Object: reportDemoObject, Field: "site", Condition: principal.MaskAlways})
	answer := runRegisteredReport(masked, t, e, reports, "ext:reportdemo:by_site")
	if answer.ExcludedByPermission == nil || *answer.ExcludedByPermission != 13 {
		t.Fatalf("excluded_by_permission = %v, want 13", answer.ExcludedByPermission)
	}
	if answer.Total == nil || *answer.Total != 0 || len(answer.Groups) != 0 {
		t.Errorf("answer = %+v, want the masked rows out of every group and the total", answer)
	}
	open := runRegisteredReport(visitReader(e), t, e, reports, "ext:reportdemo:by_site")
	if open.ExcludedByPermission != nil {
		t.Errorf("unmasked excluded_by_permission = %v, want none", *open.ExcludedByPermission)
	}
}

//testdb:serial registers into a process-wide record-kind registry
func TestABreakdownByANonTextColumnKeepsItsKeys(t *testing.T) {
	e := integration.Setup(t)
	reports := visitReports(t)
	seedVisits(t, "north", 6, 0)

	answer := extensionReportWire(runRegisteredReport(visitReader(e), t, e, reports, "ext:reportdemo:by_tier"))
	if len(answer.Groups) != 1 || answer.Groups[0].Key == nil || *answer.Groups[0].Key != "2" {
		t.Fatalf("groups = %+v, want one group keyed \"2\": an integer column is text on the wire", answer.Groups)
	}
}

func TestAMultiselectCustomFieldSplitsDealsByCombinationWithoutDoubleCounting(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	catalog := customfields.NewService(e.Pool, integration.SchemaPool(t))
	field, err := catalog.Create(e.As(e.Rep1, nil, integration.CustomFieldAdminPerms), customfields.FieldSpec{
		Object: "deal", Label: "Regions", Type: customfields.TypeMultiselect,
		Options: []string{"emea", "apac", "amer"}, Source: "manual",
	})
	if err != nil {
		t.Fatalf("create the multiselect field: %v", err)
	}
	column := *field.ColumnName
	pipeline, open, _ := integration.DealFixture(t, e)
	store := deals.NewStore(e.DB(), installseam.Deals()).WithFieldCatalog(catalog)
	for i, regions := range [][]string{
		{"emea", "apac"},
		{"apac", "emea"},
		{"emea", "apac"},
		{"emea", "apac"},
		{"emea", "apac"},
		{"amer"},
		{"amer"},
		{"amer"},
		{"amer"},
		{"amer"},
	} {
		if _, err := store.CreateDeal(e.Admin(), deals.CreateDealInput{
			Source: "manual",
			Name:   fmt.Sprintf("Regional deal %d", i), PipelineID: pipeline, StageID: open,
			CustomFields: map[string]any{column: regions},
		}); err != nil {
			t.Fatalf("seed deal %d: %v", i, err)
		}
	}
	reports := composedReports([]extension.Extension{{
		Name: "reportdemo",
		ReportBreakdowns: []extension.ReportBreakdown{
			{Name: "by_region", Label: "Deals by region", Population: "pipeline-current", By: column},
		},
	}})

	answer := runRegisteredReport(e.Admin(), t, e, reports, "ext:reportdemo:by_region")
	counts := map[string]int{}
	for _, g := range answer.Groups {
		counts[fmt.Sprint(g.Key)] = g.Count
	}
	if counts["apac,emea"] != 5 || counts["amer"] != 5 || answer.Total == nil || *answer.Total != 10 {
		t.Errorf("groups = %v total = %v, want {emea,apac} in one group of 5, amer 5, total 10", counts, answer.Total)
	}
}

//testdb:serial registers into a process-wide record-kind registry
func TestOneReportThatCannotRunLeavesTheOthersOnTheDirectory(t *testing.T) {
	e := integration.Setup(t)
	// A kind whose table is missing: its report fails when it runs.
	broken := extension.Extension{
		Name: "brokendemo",
		RecordKinds: []extension.RecordKindDeclaration{{
			Kind: "gone", DisplayName: "Gone", Table: "ext_brokendemo_gone",
			Fields: []extension.RecordKindField{{Name: "code", Label: "Code"}}, NaturalKey: []string{"code"},
		}},
		ReportCounts: []extension.ReportCount{{Name: "gone", Label: "Gone", Population: "gone"}},
	}
	reports := visitReports(t, broken)
	seedVisits(t, "north", 6, 0)
	ctx := e.As(e.Rep1, nil, principal.Permissions{
		Objects: map[string]principal.ObjectGrant{
			reportDemoObject: {Read: true}, "ext_brokendemo_gone": {Read: true}, "installation_settings": {Read: true},
		},
		RowScope: principal.RowScopeAll,
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/extension-reports", nil).WithContext(ctx)
	analyticsQueryHandlers{db: e.DB(), floor: analyticsquery.DefaultFloor, extensions: &Extensions{reportSet: reports}}.ListExtensionReports(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s; want 200", rec.Code, rec.Body.String())
	}
	var directory extensionsapi.ExtensionReportDirectory
	if err := json.Unmarshal(rec.Body.Bytes(), &directory); err != nil {
		t.Fatal(err)
	}
	byName := map[string]extensionsapi.ExtensionReport{}
	for _, report := range directory.Data {
		byName[report.Name] = report
	}
	gone := byName["ext:brokendemo:gone"]
	if gone.Status != extensionsapi.ExtensionReportStatusUnavailable || len(gone.Groups) != 0 || gone.Total != nil {
		t.Errorf("the broken report = %+v, want it listed unavailable with no figures", gone)
	}
	visits := byName["ext:reportdemo:visits"]
	if visits.Status != extensionsapi.ExtensionReportStatusOk || visits.Total == nil || *visits.Total != 6 {
		t.Errorf("the healthy report = %+v, want ok with 6 visits", visits)
	}
	if strings.Contains(rec.Body.String(), "ext_brokendemo_gone") {
		t.Errorf("the answer names the failing table: %s", rec.Body.String())
	}
}

// prepareVisitTable makes the visit table. The fixture registers the kind into
// the process-wide registry, which the test clears when it ends.
func prepareVisitTable(t *testing.T) {
	t.Helper()
	reportfixture.PrepareTable(t)
	t.Cleanup(recordkinds.Reset)
}

type joinedVisitReport struct {
	reportfixture.Fixture
	report registeredReport
}

func prepareJoinedVisitReport(t *testing.T) joinedVisitReport {
	t.Helper()
	f := reportfixture.Prepare(t, prepareVisitTable)
	return joinedVisitReport{Fixture: f, report: registeredReport{name: "ext:reportdemo:joined", unit: "reportdemo", kind: extReportBreakdown, population: "pipeline-current", by: *f.Field.ColumnName + ".site"}}
}

func (f joinedVisitReport) run(ctx context.Context, t *testing.T, floor analyticsquery.Floor) extensionReportAnswer {
	t.Helper()
	answer, ok, err := newReportEngine(f.E.Pool).runRegistered(ctx, f.report, floor)
	if err != nil || !ok {
		t.Fatalf("joined report: offered=%v err=%v", ok, err)
	}
	return answer
}

//testdb:serial registers into a process-wide record-kind registry
func TestAJoinedReportKeepsBothRowScopesAndOneDealPerRow(t *testing.T) {
	f := prepareJoinedVisitReport(t)
	for _, c := range []struct {
		scope        principal.RowScope
		north, south int
	}{{principal.RowScopeOwn, 6, 0}, {principal.RowScopeTeam, 7, 2}, {principal.RowScopeAll, 8, 2}} {
		answer := f.run(f.Reader(c.scope), t, analyticsquery.Floor(1))
		counts := map[string]int{}
		for _, g := range answer.Groups {
			counts[fmt.Sprint(g.Key)] = g.Count
		}
		if counts["north"] != c.north || counts["south"] != c.south || counts["archived"] != 0 {
			t.Fatalf("scope %s counts=%v", c.scope, counts)
		}
	}
}

//testdb:serial registers into a process-wide record-kind registry
func TestAJoinedReportNeedsBothOptInsAndTheKindsReadRight(t *testing.T) {
	f := prepareJoinedVisitReport(t)
	denied := f.E.As(f.E.Rep1, nil, principal.Permissions{Objects: map[string]principal.ObjectGrant{"deal": {Read: true}}, RowScope: principal.RowScopeAll})
	if _, _, err := newReportEngine(f.E.Pool).runRegistered(denied, f.report, analyticsquery.Floor(1)); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("missing kind read: %v", err)
	}
	no := false
	if _, err := f.Catalog.Update(f.E.As(f.E.Rep1, nil, integration.CustomFieldAdminPerms), ids.UUID(f.Field.Id), customfields.FieldPatch{Reportable: &no}, nil); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := newReportEngine(f.E.Pool).runRegistered(f.E.Admin(), f.report, analyticsquery.Floor(1)); err != nil || ok {
		t.Fatalf("unreportable picker: offered=%v err=%v", ok, err)
	}
}

//testdb:serial registers into a process-wide record-kind registry
func TestAJoinedReportKeepsTheFloorAndExtensionFieldMasks(t *testing.T) {
	f := prepareJoinedVisitReport(t)
	answer := f.run(f.Reader(principal.RowScopeAll), t, analyticsquery.DefaultFloor)
	if !answer.Withheld || answer.Total != nil {
		t.Fatal("a small joined group disclosed its total")
	}
	masked := f.E.As(f.E.Rep1, nil, principal.Permissions{Objects: map[string]principal.ObjectGrant{"deal": {Read: true}, reportDemoObject: {Read: true}, "installation_settings": {Read: true}}, RowScope: principal.RowScopeOwn, FieldMasks: []principal.FieldMask{{Object: reportDemoObject, Field: "site", Condition: principal.MaskAlways}}})
	answer = f.run(masked, t, analyticsquery.Floor(1))
	for _, g := range answer.Groups {
		if g.Key != nil {
			t.Fatalf("masked kind value escaped: %+v", g)
		}
	}
	if answer.ExcludedByPermission == nil || *answer.ExcludedByPermission != 6 {
		t.Fatalf("masked joined rows=%v, want 6", answer.ExcludedByPermission)
	}
}
