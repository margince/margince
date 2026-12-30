// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
)

type departures struct{ spec extension.HomeDefinition }

func (d *departures) Definition() extension.HomeDefinition { return d.spec }
func (*departures) Content(context.Context, extension.HomeReader) ([]extension.HomeRow, error) {
	return []extension.HomeRow{{ID: "train-7", Title: "Departing at noon"}}, nil
}

type departureOptions struct {
	*departures
	settings []extension.HomeSetting
	lifetime time.Duration
}

func (d departureOptions) SettingsSchema() []extension.HomeSetting { return d.settings }
func (d departureOptions) CacheLifetime() time.Duration            { return d.lifetime }

type mailImport struct{ spec extension.HomeDefinition }

func (m mailImport) Definition() extension.HomeDefinition { return m.spec }
func (mailImport) Activation() extension.HomeActivation {
	return extension.HomeActivation{Control: "mail", Default: "on", Resume: "checkpoint"}
}

func (mailImport) Diagnostics() []extension.HomeOutcome {
	return []extension.HomeOutcome{{Code: "imported", Port: "mail"}, {Code: "replayed", Port: "mail"}}
}

func TestHomeDirectory(t *testing.T) {
	t.Parallel()
	port := extension.HomePort{Name: "mail", Version: 1, Unit: "message"}
	content := extension.HomeDefinition{Name: "departures", Version: 1, Object: "ext_demo_trip", Scope: "personal", Capabilities: []string{"content"}}
	processor := extension.HomeDefinition{Name: "import", Version: 1, Object: "ext_demo_trip", Scope: "personal", Capabilities: []string{"job"}, Binding: extension.HomeBinding{Kind: "job", Name: "refresh"}, Outputs: []extension.HomePort{port}}
	build := func(models ...extension.HomeComponent) (homeDirectory, error) {
		unit := unitWithJob("refresh", noopTick)
		unit.HomeComponents = models
		units := []extension.Extension{unit}
		jobs, err := buildExtensionJobs(units, []extension.JobDeclaration{jobDecl()})
		if err != nil {
			t.Fatal(err)
		}
		return buildHomeDirectory(units, []extension.Verb{{Unit: "demo", RbacObject: content.Object}}, jobs, nil)
	}
	provider := &departures{content}
	importer := mailImport{processor}
	directory, err := build(provider, importer)
	if err != nil || len(directory) != 2 {
		t.Fatalf("directory: %v, %v", directory, err)
	}
	if _, ok := directory["demo.import"]; !ok {
		t.Fatal("missing processor")
	}
	options := content
	options.Capabilities = []string{"content", "settings", "cache"}
	field := extension.HomeSetting{Name: "order", Version: 1, Type: "choice", Default: "time", Unit: "order", Owner: "demo.departures", Scope: "personal", Effect: "display", Read: "read", Write: "read", LabelKey: "order-label", HelpKey: "order-help", Choices: []string{"time", "station"}}
	configured := departureOptions{departures: &departures{options}, lifetime: time.Minute, settings: []extension.HomeSetting{field}}
	catalog, err := build(configured)
	if err != nil {
		t.Fatal(err)
	}
	field.Choices[0] = "other"
	if catalog["demo.departures"].fields[0].Choices[0] != "time" {
		t.Fatal("settings changed after admission")
	}
	field.Choices[0] = "time"
	for _, change := range []func(*extension.HomeSetting){
		func(f *extension.HomeSetting) { f.Owner = "demo.other" },
		func(f *extension.HomeSetting) { f.Version = 0 },
		func(f *extension.HomeSetting) { f.Type = "script" },
		func(f *extension.HomeSetting) { f.Default = "unknown" },
		func(f *extension.HomeSetting) { f.Name = "provider" },
		func(f *extension.HomeSetting) { f.HelpKey = "<script>" },
		func(f *extension.HomeSetting) { f.Choices = []string{"time", "time"} },
		func(f *extension.HomeSetting) { f.Effect = "action" },
	} {
		invalid := field
		change(&invalid)
		configured.settings[0] = invalid
		if _, err := build(configured); err == nil {
			t.Fatalf("accepted %+v", invalid)
		}
	}
	configured.settings[0] = field
	configured.lifetime = 0
	if _, err := build(configured); err == nil {
		t.Fatal("missing cache lifetime")
	}
	configured.lifetime = time.Minute
	for _, invalid := range [][]extension.HomeSetting{nil, {field, field}, {{Name: "order", Choices: []string{"time", "time"}}}, {{Name: "order", Choices: []string{" "}}}} {
		configured.settings = invalid
		if _, err := build(configured); err == nil {
			t.Fatalf("accepted settings %+v", invalid)
		}
	}
	unavailable := content
	unavailable.Inputs = []extension.HomeInput{{From: "demo.missing", Port: port}}
	crossScope := content
	crossScope.Scope = "company"
	crossScope.Inputs = []extension.HomeInput{{From: "demo.import", Port: port}}
	unsafe := content
	unsafe.Inputs = []extension.HomeInput{{From: "demo.import", Port: port, Optional: true}}
	override := processor
	override.Capabilities = []string{"job", "required"}
	optional := unavailable
	optional.Inputs = []extension.HomeInput{{From: "demo.missing", Port: port, Optional: true, Fallback: "omit"}}
	if _, err := build(&departures{optional}); err != nil {
		t.Fatalf("optional producer: %v", err)
	}
	var absent *departures
	missing := processor
	missing.Binding.Name = "unknown"
	cycle := processor
	cycle.Inputs = []extension.HomeInput{{From: "demo.import", Port: port}}
	wrong := content
	wrong.Inputs = []extension.HomeInput{{From: "demo.import", Port: extension.HomePort{Name: "mail", Unit: "thread", Version: 1}}}
	for name, models := range map[string][]extension.HomeComponent{
		"missing source":   {&departures{unavailable}},
		"scope mismatch":   {importer, &departures{crossScope}},
		"missing fallback": {importer, &departures{unsafe}},
		"self protection":  {mailImport{override}},
		"typed nil":        {absent}, "duplicate": {provider, provider}, "unknown job": {mailImport{missing}},
		"cycle": {mailImport{cycle}}, "unit mismatch": {importer, &departures{wrong}},
		"missing processor policy": {&departures{processor}},
	} {
		if _, err := build(models...); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestHomeDiagnosticsFollowTheAdmittedJob(t *testing.T) {
	t.Parallel()
	var retained extension.HomeReporter
	unit := unitWithJob("refresh", func(_ context.Context, rt extension.Runtime) error {
		reporter, ok := rt.(extension.HomeReporter)
		if !ok {
			t.Fatal("runtime lacks diagnostics")
		}
		retained = reporter
		for _, bad := range []extension.HomeOutcome{{Code: "imported", Port: "other"}, {Code: "undeclared", Port: "mail"}} {
			if err := reporter.ReportHome(bad, 1); err == nil {
				t.Errorf("accepted %v", bad)
			}
		}
		return reporter.ReportHome(extension.HomeOutcome{Code: "imported", Port: "mail"}, 920)
	})
	composed := registeredImporter(t, unit)

	var log bytes.Buffer
	job := composed.jobs[0]
	worker := extJobWorkspaceWorker{composed: composed, decl: job.decl, handle: job.handle, log: slog.New(slog.NewJSONHandler(&log, nil))}
	if err := worker.tick(t.Context(), 2); err != nil {
		t.Fatal(err)
	}
	if retained == nil || !errors.Is(retained.ReportHome(extension.HomeOutcome{}, 1), extension.ErrRuntimeExpired) {
		t.Fatal("handler kept a live reporter")
	}
	for _, want := range []string{`"imported":920`, `"component":"demo.import"`, `"retries":1`, `"status":"completed"`} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("missing %s in %s", want, log.String())
		}
	}
}

func TestHomeContentChecksTheReaderEachTime(t *testing.T) {
	t.Parallel()
	unit := extension.Extension{Name: "demo", Version: "1.0.0", Description: "Lists departures.", HomeComponents: []extension.HomeComponent{
		&departures{extension.HomeDefinition{Name: "train", Version: 1, Object: noteObject, Scope: "personal", Capabilities: []string{"content"}}},
	}}
	x, err := RegisterExtensions([]extension.Extension{unit}, []extension.Verb{gatedVerb("list_notes", extension.RbacRead)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	user := principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:reader", UserID: ids.NewV7(), SeatType: principal.SeatFull,
		Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{noteObject: {Read: true}}},
	}
	visible := x.HomeDirectory(principal.WithActor(t.Context(), user))
	if len(visible) != 1 || visible[0].ID != "demo.train" {
		t.Fatalf("directory: %v", visible)
	}
	visible[0].Definition.Capabilities[0] = "job"
	if x.HomeDirectory(principal.WithActor(t.Context(), user))[0].Definition.Capabilities[0] != "content" {
		t.Fatal("mutable directory")
	}
	rows, err := x.HomeContent(principal.WithActor(t.Context(), user), "demo.train")
	if err != nil || len(rows) != 1 || rows[0].ID != "train-7" {
		t.Fatalf("departures %v, %v", rows, err)
	}
	user.Permissions = principal.Permissions{}
	rows, err = x.HomeContent(principal.WithActor(t.Context(), user), "demo.train")
	if err == nil || len(rows) > 0 || len(x.HomeDirectory(principal.WithActor(t.Context(), user))) != 0 {
		t.Fatal("departures leaked after read access was removed")
	}
}

func registeredImporter(t *testing.T, unit extension.Extension) *Extensions {
	t.Helper()
	unit.Description = "Imports buyer messages."
	unit.HomeComponents = []extension.HomeComponent{mailImport{extension.HomeDefinition{
		Name: "import", Version: 1, Object: noteObject, Scope: "company", Capabilities: []string{"job"},
		Binding: extension.HomeBinding{Kind: "job", Name: "refresh"},
		Outputs: []extension.HomePort{{Name: "mail", Version: 1, Unit: "message"}},
	}}}
	composed, err := RegisterExtensions([]extension.Extension{unit}, []extension.Verb{gatedVerb("list_notes", extension.RbacRead)}, []extension.JobDeclaration{jobDecl()})
	if err != nil {
		t.Fatal(err)
	}

	return composed
}
