// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	homeReaderArg    = "reader"
	homeRevisionKey  = "revision"
	layoutActionKey  = "action"
	presetVersionArg = "version"
)

func (s HomeLayouts) withChoices(ctx context.Context, fn func(pgx.Tx, ids.UUID, HomeChoices) error) error {
	return s.withReader(ctx, func(live context.Context, tx pgx.Tx, user ids.UUID) error {
		choices, err := s.choices(live)
		if err != nil {
			return err
		}
		return fn(tx, user, choices)
	})
}

func (s HomeLayouts) withReader(ctx context.Context, fn func(context.Context, pgx.Tx, ids.UUID) error) error {
	if err := auth.RequireHuman(ctx); err != nil {
		return err
	}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalHuman || actor.UserID.IsZero() {
		return apperrors.ErrPermissionDenied
	}
	user := actor.UserID
	return s.DB.Tx(ctx, func(tx pgx.Tx) error {
		live, ok, err := seatAuthorityTx(ctx, tx, user)
		if err != nil {
			return err
		}
		if !ok {
			return apperrors.ErrPermissionDenied
		}
		return fn(live, tx, user)
	})
}

func (s HomeLayouts) Read(ctx context.Context) (HomeLayout, error) {
	var layout HomeLayout
	err := s.withChoices(ctx, func(tx pgx.Tx, user ids.UUID, choices HomeChoices) error {
		var err error
		layout, err = readGrid(ctx, tx, user, choices)
		if err != nil {
			return err
		}
		layout.conceal(choices)
		return nil
	})
	if err != nil {
		return HomeLayout{}, err
	}
	return layout, nil
}

// Save rejects a stale revision so another tab cannot overwrite a newer choice.
func (s HomeLayouts) Save(ctx context.Context, layout HomeLayout) (HomeLayout, error) {
	return s.write(ctx, layout, false)
}

// Reset restores defaults without reviving an older layout.
func (s HomeLayouts) Reset(ctx context.Context, revision int64) (HomeLayout, error) {
	layout := HomeLayout{Revision: revision}
	return s.write(ctx, layout, true)
}

func (s HomeLayouts) write(ctx context.Context, layout HomeLayout, reset bool) (HomeLayout, error) {
	err := s.withChoices(ctx, func(tx pgx.Tx, user ids.UUID, choices HomeChoices) error {
		return saveGrid(ctx, tx, user, choices, &layout, reset)
	})
	if err != nil {
		return HomeLayout{}, err
	}
	return layout, nil
}

// A settings-only insert reserves a row without consuming the first layout revision.
// Old binaries also treat its null panels as the default.
const layoutRevisionSQL = "CASE WHEN panels IS NULL AND preset='preferences' THEN 0 ELSE revision END"

// SQL NULL is a reset. An empty JSON array is the reader's choice to hide every panel.
func storeHomeLayout(ctx context.Context, tx pgx.Tx, args pgx.NamedArgs) (int64, error) {
	var revision int64
	err := tx.QueryRow(ctx, `WITH first_save AS (
 INSERT INTO home_layout(user_id,revision,schema_version,preset,preset_version,panels)
 SELECT @reader,1,@schema,@preset,@version,@panels WHERE @expected::bigint=0
 ON CONFLICT (user_id) DO NOTHING RETURNING revision
 ), edit AS (
 UPDATE home_layout SET revision=@expected+1,schema_version=@schema,preset=@preset,preset_version=@version,panels=@panels
 WHERE user_id=@reader AND `+layoutRevisionSQL+`=@expected AND schema_version=@schema RETURNING revision
 )
 SELECT revision FROM first_save UNION ALL SELECT revision FROM edit`, args).Scan(&revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, apperrors.ErrConflict
	}
	return revision, err
}

func recordHomeLayout(ctx context.Context, tx pgx.Tx, user ids.UUID, layout HomeLayout) error {
	action := "layout_saved"
	if !layout.Custom {
		action = "layout_reset"
	}
	audit, err := storekit.Audit(ctx, tx, "update", entityUser, user, map[string]string{homeRevisionKey: fmt.Sprint(layout.Revision - 1)}, map[string]string{homeRevisionKey: fmt.Sprint(layout.Revision), layoutActionKey: action})
	if err != nil {
		return err
	}
	return storekit.Emit(ctx, tx, audit, "reporting.changed", entityUser, user, eventsapi.InternalEventReportingChanged{Object: entityUser, Action: action})
}

func readGrid(ctx context.Context, tx pgx.Tx, user ids.UUID, choices HomeChoices) (HomeLayout, error) {
	var layout HomeLayout
	var panels []byte
	err := tx.QueryRow(ctx, `SELECT `+layoutRevisionSQL+`,schema_version,preset,preset_version,panels FROM home_layout WHERE user_id=@reader`, pgx.NamedArgs{homeReaderArg: user}).Scan(&layout.Revision, &layout.Schema, &layout.Preset, &layout.PresetVersion, &panels)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return HomeLayout{}, err
	}
	if err == nil && layout.Schema != 1 {
		return HomeLayout{}, apperrors.ErrConflict
	}
	if panels == nil {
		initial := choices.presetLayout("default")
		initial.Revision = layout.Revision
		return initial, nil
	}
	layout.Custom = true
	if err := json.Unmarshal(panels, &layout.Panels); err != nil {
		return HomeLayout{}, err
	}
	return layout, nil
}

func placeholder(p HomePanel) HomePanel {
	return HomePanel{Row: p.Row, Column: p.Column, Span: p.Span, Unavailable: true}
}

func (l *HomeLayout) conceal(choices HomeChoices) {
	for i, p := range l.Panels {
		if !slices.Contains(choices.Panels, p.ID) {
			l.Panels[i] = placeholder(p)
		}
	}
}

// A placeholder may reserve its original cells but cannot name a provider.
func (l *HomeLayout) retain(prior HomeLayout, choices *HomeChoices) error {
	if l.Panels == nil || len(l.Panels) > homeRows {
		return apperrors.ErrInvalidArgument
	}
	kept := slices.Clone(l.Panels)
	for _, p := range prior.Panels {
		if slices.Contains(choices.Panels, p.ID) {
			continue
		}
		if i := slices.Index(kept, placeholder(p)); i >= 0 {
			kept[i] = p
		} else {
			kept = append(kept, p)
		}
		choices.Panels = append(choices.Panels, p.ID)
	}
	l.Panels = kept
	return nil
}

func saveGrid(ctx context.Context, tx pgx.Tx, user ids.UUID, choices HomeChoices, layout *HomeLayout, reset bool) error {
	prior, err := readGrid(ctx, tx, user, choices)
	if err != nil {
		return err
	}
	if prior.Revision != layout.Revision {
		return apperrors.ErrConflict
	}
	visible := choices
	if reset {
		*layout = choices.presetLayout("default")
		layout.Revision = prior.Revision
	} else if err := layout.retain(prior, &choices); err != nil {
		return err
	}
	if err := layout.validate(choices); err != nil {
		return err
	}
	args := pgx.NamedArgs{homeReaderArg: user, "expected": layout.Revision, "schema": layout.Schema, "preset": layout.Preset, presetVersionArg: layout.PresetVersion, "panels": nil}
	if !reset {
		panels, err := json.Marshal(layout.Panels)
		if err != nil {
			return err
		}
		args["panels"] = panels
	}
	revision, err := storeHomeLayout(ctx, tx, args)
	if err != nil {
		return err
	}
	layout.Revision = revision
	layout.Custom = !reset
	layout.conceal(visible)
	return recordHomeLayout(ctx, tx, user, *layout)
}
