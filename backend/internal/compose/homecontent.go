// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/unitsql"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
)

// HomeDescription exposes capabilities without handing out the handler.
type HomeDescription struct {
	ID         string
	Definition extension.HomeDefinition
	Activation extension.HomeActivation
	Outcomes   []extension.HomeOutcome
	Settings   []extension.HomeSetting
}

// HomeDirectory limits discovery to components the caller may read.
func (x *Extensions) HomeDirectory(ctx context.Context) []HomeDescription {
	if x == nil || extensionCaller(ctx).Type != extension.CallerHuman {
		return nil
	}
	return x.permittedComponents(ctx)
}

func (x *Extensions) permittedComponents(ctx context.Context) []HomeDescription {
	if x == nil {
		return nil
	}
	var descriptions []HomeDescription
	for id, e := range x.home {
		if !auth.Allows(ctx, e.spec.Object, principal.ActionRead) {
			continue
		}
		spec := e.spec
		spec.Inputs = slices.Clone(spec.Inputs)
		spec.Outputs = slices.Clone(spec.Outputs)
		spec.Capabilities = slices.Clone(spec.Capabilities)
		descriptions = append(descriptions, HomeDescription{ID: id, Definition: spec, Activation: e.activation, Outcomes: slices.Clone(e.outcomes), Settings: cloneFields(e.fields)})
	}
	slices.SortFunc(descriptions, func(a, b HomeDescription) int { return strings.Compare(a.ID, b.ID) })
	return descriptions
}

var _ extension.HomeSettingReader = homeReader{}

type homeReader struct {
	rt       *callRuntime
	settings map[extension.Name]string
}

func (r homeReader) Setting(name extension.Name) (string, bool) {
	if r.rt.usable() != nil {
		return "", false
	}
	value, ok := r.settings[name]
	return value, ok
}

//nolint:ireturn // Content providers accept the published reader contract.
func (x *Extensions) componentReader(ctx context.Context, rt *callRuntime, entry homeEntry) (extension.HomeReader, error) {
	reader := homeReader{rt: rt}
	if entry.unit == "" || len(entry.fields) == 0 {
		return reader, nil
	}
	if rt.deps.pool == nil {
		return nil, apperrors.ErrNotFound
	}
	prefs, err := (HomeLayouts{DB: InstallationDB(rt.deps.pool), Extensions: x}).Settings(ctx)
	if err != nil {
		return nil, err
	}
	reader.settings = make(map[extension.Name]string, len(entry.fields))
	for _, field := range entry.fields {
		value, ok := prefs.Fields[field.Owner+"."+string(field.Name)]
		if !ok {
			return nil, apperrors.ErrPermissionDenied
		}
		if field.Scope == personalScope && field.Effect == displayEffect {
			reader.settings[field.Name] = value.Effective
		}
	}
	return reader, nil
}

func (r homeReader) Caller() extension.Caller { return r.rt.Caller() }

type homeQuery struct{ extension.HomeQuery }

func (r homeReader) Read(fn func(extension.HomeQuery) error) error {
	if err := r.rt.usable(); err != nil {
		return err
	}
	ctx := r.rt.callCtx
	return database.WithTx(ctx, r.rt.deps.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET TRANSACTION READ ONLY"); err != nil {
			return err
		}
		return unitsql.Run(tx, func(q unitsql.Tx) error { return fn(homeQuery{q}) })
	})
}

// HomeContent bounds the lifetime and size of a provider response.
func (x *Extensions) HomeContent(ctx context.Context, id string) (rows []extension.HomeRow, err error) {
	if x == nil {
		return nil, apperrors.ErrNotFound
	}
	entry, ok := x.home[id]
	if !ok {
		return nil, apperrors.ErrNotFound
	}
	if !auth.Allows(ctx, entry.spec.Object, principal.ActionRead) {
		return nil, apperrors.ErrPermissionDenied
	}
	provider, ok := entry.model.(extension.ContentProvider)
	if !ok {
		return nil, apperrors.ErrNotFound
	}
	caller := extensionCaller(ctx)
	if caller.Type != extension.CallerHuman || caller.UserID == "" {
		return nil, apperrors.ErrPermissionDenied
	}
	budget := 2 * time.Second
	if entry.unit == "" {
		budget = corePanelBudget
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	rt := runtimeFor(ctx, string(entry.unit), "", "home/"+id, x.binding())
	defer rt.release()
	defer func() {
		if recover() != nil {
			rows = nil
			err = fmt.Errorf("compose: Home provider %q panicked", id)
		}
	}()
	reader, err := x.componentReader(ctx, rt, entry)
	if err != nil {
		return nil, err
	}
	rows, err = provider.Content(ctx, reader)
	if err != nil {
		return nil, fmt.Errorf("compose: Home provider %q failed: %w", id, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return checkedHomeRows(id, rows)
}

const (
	homeRowLimit = 100
	homeRowBytes = 4096
)

func checkedHomeRows(id string, rows []extension.HomeRow) ([]extension.HomeRow, error) {
	if len(rows) > homeRowLimit {
		return nil, fmt.Errorf("compose: Home provider %q exceeded the row limit", id)
	}
	seen := map[string]bool{}
	for _, row := range rows {
		if row.ID == "" || row.Title == "" || seen[row.ID] || len(row.ID)+len(row.Title)+len(row.Detail) > homeRowBytes {
			return nil, fmt.Errorf("compose: Home provider %q returned an invalid row", id)
		}
		seen[row.ID] = true
	}
	return slices.Clone(rows), nil
}
