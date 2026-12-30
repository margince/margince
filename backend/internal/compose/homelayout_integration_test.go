// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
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
