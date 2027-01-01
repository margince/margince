// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
)

func TestHomeLayoutStaleDeviceCannotRestoreAnEmptyGrid(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	service := HomeLayouts{DB: e.DB()}
	ctx := e.Admin()
	initial, err := service.Read(ctx)
	if err != nil || initial.Custom || initial.Revision != 0 || len(initial.Panels) != len(extension.HomeSections()) {
		t.Fatalf("default %+v: %v", initial, err)
	}
	stale := initial
	initial.Panels = []HomePanel{}
	empty, err := service.Save(ctx, initial)
	if err != nil || !empty.Custom || empty.Revision != 1 {
		t.Fatalf("empty %+v: %v", empty, err)
	}
	if _, err := service.Save(ctx, stale); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("stale save: %v", err)
	}
	saved, err := service.Read(ctx)
	if err != nil || !saved.Custom || saved.Panels == nil || len(saved.Panels) != 0 || saved.Revision != 1 {
		t.Fatalf("saved %+v: %v", saved, err)
	}
	restored, err := service.Reset(ctx, saved.Revision)
	if err != nil || restored.Revision != 2 || restored.Custom || len(restored.Panels) == 0 {
		t.Fatalf("reset %+v: %v", restored, err)
	}
	if _, err := service.Save(ctx, empty); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("pre-reset save: %v", err)
	}
}

func TestHomeLayoutGrantsAndDefaultsStaySeparate(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	e.GrantRole(t, e.AdminUser, "rep")
	e.GrantRole(t, e.AdminUser, "manager")
	ctx := e.Admin()
	name := "demo.departures"
	definition := extension.HomeDefinition{Name: "departures", Version: 1, Object: "deal", Scope: "personal", Capabilities: []string{"content"}}
	s := HomeLayouts{DB: e.DB(), Extensions: &Extensions{home: homeDirectory{name: {spec: definition, model: &departures{definition}}}}}
	choices, err := s.Discover(ctx)
	if err != nil || len(choices.Suggested) != 2 {
		t.Fatalf("roles %+v: %v", choices, err)
	}
	preview, err := s.Preview(ctx, "rep")
	if err != nil || preview.Panels[0].ID != string(extension.HomeSectionLeads) {
		t.Fatalf("preview %+v: %v", preview, err)
	}
	preview.Panels = append(preview.Panels, HomePanel{ID: name, Row: 8, Span: 6})
	saved, err := s.Save(ctx, preview)
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.Read(e.As(e.Rep1, nil, principal.Permissions{}))
	if err != nil || other.Custom || other.Revision != 0 {
		t.Fatalf("other reader %+v: %v", other, err)
	}
	unavailable := HomeLayouts{DB: e.DB()}
	hidden, err := unavailable.Read(ctx)
	if err != nil || len(hidden.Panels) != len(saved.Panels) {
		t.Fatalf("missing provider: %+v %v", hidden, err)
	}
	if panel := hidden.Panels[len(hidden.Panels)-1]; !panel.Unavailable || panel.ID != "" || panel.Row != 8 {
		t.Fatalf("hidden: %+v", panel)
	}
	hidden.Panels[0].Density = "compact"
	edited, err := unavailable.Save(ctx, hidden)
	if err != nil || !edited.Panels[len(edited.Panels)-1].Unavailable || edited.Panels[len(edited.Panels)-1].ID != "" {
		t.Fatalf("edit while unavailable: %+v %v", edited, err)
	}
	saved.Panels[0].Density = "compact"
	saved.Revision = edited.Revision
	restored, err := s.Read(ctx)
	if err != nil || !slices.Equal(saved.Panels, restored.Panels) {
		t.Fatalf("restored %+v: %v", restored, err)
	}
	e.WsExec(t, `DELETE FROM role_assignment WHERE user_id=@reader`, pgx.NamedArgs{"reader": e.AdminUser})
	if _, err := s.Save(ctx, saved); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("stale authority: %v", err)
	}
	after, err := s.Read(ctx)
	if err != nil || after.Preset != "rep" || after.Revision != 2 || !after.Panels[len(after.Panels)-1].Unavailable {
		t.Fatalf("after role change %+v: %v", after, err)
	}
}

func TestHomeLayoutRejectsNonHumanReaders(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	s := HomeLayouts{DB: e.DB()}
	for _, kind := range []principal.PrincipalType{principal.PrincipalAgent, principal.PrincipalConnector, principal.PrincipalSystem} {
		ctx := principal.WithActor(e.Admin(), principal.Principal{Type: kind, UserID: e.AdminUser, ID: "test"})
		if _, err := s.Reset(ctx, 0); !errors.Is(err, apperrors.ErrPermissionDenied) {
			t.Fatalf("%s: %v", kind, err)
		}
	}
}

func TestHomeLayoutConcurrentDevices(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	s := HomeLayouts{DB: e.DB()}
	ctx := e.Admin()
	for rev := range int64(2) {
		grid, err := s.Read(ctx)
		if err != nil || grid.Revision != rev {
			t.Fatalf("device read: %+v %v", grid, err)
		}
		ready := make(chan struct{})
		results := make(chan error, 2)
		for range 2 {
			go func() {
				<-ready
				_, err := s.Save(ctx, grid)
				results <- err
			}()
		}
		close(ready)
		a, b := <-results, <-results
		if a == nil {
			a, b = b, a
		}
		if b != nil || !errors.Is(a, apperrors.ErrConflict) {
			t.Fatalf("competing devices: %v %v", a, b)
		}
	}
}

func TestHomeSettingsKeepExplicitZeroAcrossLayoutReset(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	e.GrantRole(t, e.AdminUser, "admin")
	s := HomeLayouts{DB: e.DB()}
	ctx := e.Admin()
	original, err := s.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	initial, err := s.Settings(ctx)
	if err != nil || !initial.Revision.IsZero() {
		t.Fatalf("initial: %+v %v", initial, err)
	}
	edit := HomeEdit{Component: "pipeline", Name: "limit", Version: 1, Value: new("0")}
	preview, err := s.PreviewSetting(ctx, edit)
	if err != nil || preview.Effective != "0" {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	saved, err := s.SaveSetting(ctx, edit)
	if err != nil || saved.Revision.IsZero() {
		t.Fatalf("save: %+v %v", saved, err)
	}
	if _, err := s.SaveSetting(ctx, edit); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("stale: %v", err)
	}
	grid, err := s.Read(ctx)
	if err != nil || grid.Revision != original.Revision || grid.Custom {
		t.Fatalf("layout %+v %v", grid, err)
	}
	if _, err := s.Reset(ctx, original.Revision); err != nil {
		t.Fatal(err)
	}
	got, err := s.Settings(ctx)
	if err != nil || got.Revision != saved.Revision || got.Fields["pipeline.limit"].Effective != "0" || got.Fields["pipeline.limit"].Override == nil {
		t.Fatalf("reset changed preferences: %+v %v", got, err)
	}
	other, err := s.Settings(e.As(e.Rep1, nil, principal.Permissions{}))
	if err != nil || !other.Revision.IsZero() || other.Fields["pipeline.limit"].Override != nil {
		t.Fatalf("leaked: %+v %v", other, err)
	}
	edit.Revision = saved.Revision
	edit.Value = new("01")
	if _, err := s.SaveSetting(ctx, edit); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("noncanonical: %v", err)
	}
	edit.Value = nil
	restored, err := s.SaveSetting(ctx, edit)
	if err != nil || restored.Revision == saved.Revision || restored.Fields["pipeline.limit"].Override != nil || restored.Fields["pipeline.limit"].Origin != "default" {
		t.Fatalf("reset: %+v %v", restored, err)
	}
}

type departureView struct{ *departures }

func (v departureView) Content(_ context.Context, r extension.HomeReader) ([]extension.HomeRow, error) {
	settings, ok := r.(extension.HomeSettingReader)
	if !ok {
		return nil, extension.ErrNotDeclared
	}
	value, ok := settings.Setting("order")
	if !ok {
		return nil, extension.ErrNotDeclared
	}
	if _, ok := settings.Setting("limit"); ok {
		return nil, apperrors.ErrPermissionDenied
	}
	return []extension.HomeRow{{ID: "display", Title: value}}, nil
}

func TestHomeSettingsIsolateMatchingComponentKeys(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	e.GrantRole(t, e.AdminUser, "admin")
	ctx := e.Admin()
	x := &Extensions{home: homeDirectory{}}
	x.BindRuntime(e.Pool, nil)
	for _, name := range []extension.Name{"train", "bus"} {
		id := "demo." + string(name)
		spec := extension.HomeDefinition{Name: name, Version: 1, Object: "deal", Scope: "personal", Capabilities: []string{"content", "settings"}}
		field := extension.HomeSetting{Name: "order", Version: 1, Type: "choice", Unit: "order", Default: "time", Choices: []string{"time", "station"}, LabelKey: "order", HelpKey: "order-help", Scope: "personal", Owner: id, Read: "read", Write: "read", Effect: "display"}
		x.home[id] = homeEntry{unit: "demo", spec: spec, model: departureView{&departures{spec}}, fields: []extension.HomeSetting{field}}
	}
	s := HomeLayouts{DB: e.DB(), Extensions: x}
	edit := HomeEdit{Component: "demo.train", Name: "order", Version: 1, Value: new("station")}
	first, err := s.SaveSetting(ctx, edit)
	if err != nil {
		t.Fatal(err)
	}
	hidden := HomeLayouts{DB: e.DB()}
	view, err := hidden.Settings(ctx)
	if err != nil || view.Fields[edit.key()].Override != nil {
		t.Fatalf("unavailable unit leaked: %v", err)
	}
	if _, err := hidden.SaveSetting(ctx, HomeEdit{Component: "pipeline", Name: "limit", Version: 1, Value: new("5"), Revision: first.Revision}); err != nil {
		t.Fatal(err)
	}
	for component, want := range map[string]string{"demo.train": "station", "demo.bus": "time"} {
		rows, err := x.HomeContent(ctx, component)
		if err != nil || len(rows) != 1 || rows[0].Title != want {
			t.Fatalf("%s: %+v %v", component, rows, err)
		}
	}
	x.home["demo.train"].fields[0].Version = 2
	view, err = s.Settings(ctx)
	if err != nil || view.Fields[edit.key()].Editable || view.Fields[edit.key()].Locked != "incompatible-version" {
		t.Fatalf("unsupported version silently accepted: %+v %v", view, err)
	}
	edit.Revision, edit.Version, edit.Value = view.Revision, 2, nil
	reset, err := s.SaveSetting(ctx, edit)
	if err != nil || reset.Fields[edit.key()].Effective != "time" || !reset.Fields[edit.key()].Editable {
		t.Fatalf("reset incompatible field: %+v %v", reset, err)
	}
}

func TestCoreHomeReadersUseRegisteredPanels(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	e.GrantRole(t, e.AdminUser, "admin")
	x, err := RegisterExtensions(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	x.BindRuntime(e.Pool, nil)
	ctx := e.Admin()
	layouts := HomeLayouts{DB: e.DB(), Extensions: x}
	choices, err := layouts.Discover(ctx)
	if err != nil || !slices.Equal(choices.Panels, choices.Default) {
		t.Fatalf("default panels duplicated: %+v %v", choices, err)
	}
	panels, err := x.HomePanels(ctx, extension.HomeSections()...)
	if err != nil || len(panels) != len(extension.HomeSections()) {
		t.Fatalf("combined Home read: %v %v", panels, err)
	}
	for _, section := range extension.HomeSections() {
		id := string(section)
		if _, err := x.HomeContent(ctx, id); err != nil {
			t.Errorf("%s: %v", id, err)
		}
		denied := e.As(e.Rep1, nil, principal.Permissions{})
		if _, err := x.HomeContent(denied, id); !errors.Is(err, apperrors.ErrPermissionDenied) {
			t.Errorf("%s leaked to a restricted reader: %v", id, err)
		}
	}
	if _, err := x.HomeContent(ctx, dealCheckID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("rendered a processor: %v", err)
	}
	view, err := layouts.Settings(ctx)
	if err != nil || len(view.Fields) != len(dealFields()) {
		t.Fatalf("display settings included processor controls: %+v, %v", view, err)
	}
	if _, err := layouts.SaveSetting(ctx, HomeEdit{Component: "review", Name: "time", Version: 1, Value: new("09:00")}); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("processor control via display settings: %v", err)
	}
	after, err := layouts.Settings(ctx)
	if err != nil || after.Revision != view.Revision {
		t.Fatalf("rejected control changed preferences: %+v %v", after, err)
	}
}
