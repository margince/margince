// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
)

const defaultOrigin = "default"

// HomePreferences binds the visible fields to the version a reader can change.
type HomePreferences struct {
	Revision ids.UUID
	Fields   map[string]HomeValue
}

// HomeValue keeps an explicit choice separate from the value in use.
type HomeValue struct {
	CanReset                  bool
	Field                     extension.HomeSetting
	Override                  *string
	Effective, Origin, Locked string
	Editable                  bool
}

// HomeEdit resets just this field when Value is nil.
type HomeEdit struct {
	Component string
	Name      extension.Name
	Version   int
	Revision  ids.UUID
	Value     *string
}

type savedHomeValue struct {
	Version int    `json:"version"`
	Value   string `json:"value"`
}

// Preserve unknown fields and schema versions when editing a different field.
type homeOverrides map[string]json.RawMessage

// Settings omits fields the reader cannot see.
func (s HomeLayouts) Settings(ctx context.Context) (HomePreferences, error) {
	return s.preferences(ctx, nil, false)
}

// PreviewSetting checks a proposed change without advancing the saved revision.
func (s HomeLayouts) PreviewSetting(ctx context.Context, edit HomeEdit) (HomeValue, error) {
	view, err := s.preferences(ctx, &edit, false)
	return view.Fields[edit.key()], err
}

// SaveSetting rejects a stale device even when its field still exists.
func (s HomeLayouts) SaveSetting(ctx context.Context, edit HomeEdit) (HomePreferences, error) {
	return s.preferences(ctx, &edit, true)
}

func (e HomeEdit) key() string { return e.Component + "." + string(e.Name) }

func (s HomeLayouts) preferences(ctx context.Context, edit *HomeEdit, write bool) (HomePreferences, error) {
	var view HomePreferences
	err := s.withReader(ctx, func(live context.Context, tx pgx.Tx, user ids.UUID) error {
		rev, saved, err := loadOverrides(live, tx, user)
		if err != nil {
			return err
		}
		view = HomePreferences{Revision: rev, Fields: map[string]HomeValue{}}
		if (s.Extensions == nil || s.Extensions.home[string(extension.HomeSectionPipeline)].model == nil) && auth.Allows(live, "deal", principal.ActionRead) {
			view.addSettings(live, "deal", dealFields(), saved)
		}
		for _, desc := range s.Extensions.HomeDirectory(live) {
			if desc.Definition.Binding.Kind == "" || s.Extensions.home[desc.ID].unit != "" {
				view.addSettings(live, desc.Definition.Object, desc.Settings, saved)
			}
		}
		if edit == nil {
			return nil
		}
		if err := view.change(*edit, saved); err != nil {
			return err
		}
		if !write {
			return nil
		}
		view.Revision, err = storeOverrides(live, tx, user, rev, saved)
		return err
	})
	if err != nil {
		return HomePreferences{}, err
	}
	return view, nil
}

func (v HomePreferences) addSettings(ctx context.Context, object string, fields []extension.HomeSetting, saved homeOverrides) {
	for _, field := range fields {
		key := field.Owner + "." + string(field.Name)
		value := HomeValue{Field: field, Effective: field.Default, Origin: defaultOrigin, Editable: true}
		if field.Scope != personalScope || field.Effect != displayEffect || field.Preview {
			value.Editable, value.Locked = false, "owner-required"
		} else if !auth.Allows(ctx, object, principal.Action(field.Write)) {
			value.Editable, value.Locked = false, "permission"
		}
		value.CanReset = value.Editable
		if raw, ok := saved[key]; ok {
			var stored savedHomeValue
			if json.Unmarshal(raw, &stored) != nil || stored.Version != field.Version || !acceptsHomeValue(field, stored.Value) {
				value.Editable, value.Locked = false, "incompatible-version"
			} else {
				value.Override, value.Effective, value.Origin = &stored.Value, stored.Value, personalScope
			}
		}
		v.Fields[key] = value
	}
}

func (v HomePreferences) change(edit HomeEdit, saved homeOverrides) error {
	key := edit.key()
	field, ok := v.Fields[key]
	if !ok || edit.Name.Validate() != nil || field.Field.Owner != edit.Component {
		return apperrors.ErrInvalidArgument
	}
	resetIncompatible := edit.Value == nil && field.Locked == "incompatible-version" && field.CanReset
	if !field.Editable && !resetIncompatible {
		return apperrors.ErrPermissionDenied
	}
	if edit.Revision != v.Revision || edit.Version != field.Field.Version {
		return apperrors.ErrConflict
	}
	if edit.Value == nil {
		delete(saved, key)
		field.Editable, field.Locked = true, ""
		field.Override, field.Effective, field.Origin = nil, field.Field.Default, defaultOrigin
	} else {
		if !acceptsHomeValue(field.Field, *edit.Value) {
			return apperrors.ErrInvalidArgument
		}
		raw, err := json.Marshal(savedHomeValue{Version: edit.Version, Value: *edit.Value})
		if err != nil {
			return err
		}
		saved[key] = raw
		field.Override, field.Effective, field.Origin = new(*edit.Value), *edit.Value, personalScope
	}
	v.Fields[key] = field
	return nil
}

func loadOverrides(ctx context.Context, tx pgx.Tx, user ids.UUID) (ids.UUID, homeOverrides, error) {
	var revision *ids.UUID
	saved := homeOverrides{}
	err := tx.QueryRow(ctx, `SELECT preference_revision,preferences FROM home_layout WHERE user_id=@reader`, pgx.StrictNamedArgs{homeReaderArg: user}).Scan(&revision, &saved)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.Nil, saved, nil
	}
	if err != nil {
		return ids.Nil, nil, err
	}
	if revision == nil {
		return ids.Nil, saved, nil
	}
	return *revision, saved, nil
}

func storeOverrides(ctx context.Context, tx pgx.Tx, user, prior ids.UUID, saved homeOverrides) (ids.UUID, error) {
	revision := ids.NewV7()
	var expected *ids.UUID
	if !prior.IsZero() {
		expected = &prior
	}
	args := pgx.StrictNamedArgs{homeReaderArg: user, "expected": expected, "next": revision, "values": saved}
	var stored ids.UUID
	err := tx.QueryRow(ctx, `WITH changed AS (
 UPDATE home_layout SET preferences=@values, preference_revision=@next
 WHERE user_id=@reader AND preference_revision IS NOT DISTINCT FROM @expected::uuid RETURNING preference_revision
 ), created AS (
 INSERT INTO home_layout(user_id,revision,schema_version,preset,preset_version,preferences,preference_revision)
 SELECT @reader,1,1,'preferences',1,@values,@next WHERE @expected::uuid IS NULL AND NOT EXISTS(SELECT FROM changed)
 ON CONFLICT DO NOTHING RETURNING preference_revision
 )
 SELECT preference_revision FROM changed UNION ALL SELECT preference_revision FROM created`, args).Scan(&stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.Nil, apperrors.ErrConflict
	}
	if err != nil {
		return ids.Nil, err
	}
	const action = "home_preferences_changed"
	audit, err := storekit.Audit(ctx, tx, "update", entityUser, user, map[string]string{homeRevisionKey: prior.String()}, map[string]string{homeRevisionKey: revision.String(), layoutActionKey: action})
	if err != nil {
		return ids.Nil, fmt.Errorf("audit Home preference: %w", err)
	}
	return stored, storekit.Emit(ctx, tx, audit, "reporting.changed", entityUser, user, eventsapi.InternalEventReportingChanged{Object: entityUser, Action: action})
}
