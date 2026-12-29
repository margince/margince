// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package recordarchive takes an archived record off its lists and drops its tags.
// It is apart from storekit because the table-ownership gate does not read storekit.
package recordarchive

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// DropMemberships deletes and logs the list memberships that the predicate memberships
// selects by @record.
func DropMemberships(ctx context.Context, tx pgx.Tx, cascade *storekit.ArchiveCascade, memberships string, id ids.UUID) error {
	actor, err := storekit.CapturedBy(ctx)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx,
		`WITH gone AS (
			DELETE FROM list_member WHERE `+memberships+`
			RETURNING list_id, entity_type, entity_id, added_by, created_at, note),
		logged AS (
			INSERT INTO list_member_event (list_id, entity_type, entity_id, action, reason, actor)
			SELECT list_id, entity_type, entity_id, 'removed', 'record_archived', @actor FROM gone)
		SELECT list_id, added_by, created_at, note FROM gone`,
		pgx.StrictNamedArgs{"record": id, "actor": actor})
	if err != nil {
		return fmt.Errorf("drop list memberships: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var m storekit.ListMembership
		if err := rows.Scan(&m.ListID, &m.AddedBy, &m.CreatedAt, &m.Note); err != nil {
			return fmt.Errorf("drop list memberships: %w", err)
		}
		cascade.Memberships = append(cascade.Memberships, m)
	}
	return rows.Err()
}

type forgottenTag struct{}

// ForgettingTag makes the archives under ctx delete this tag without recording
// it. An undone import files nothing, so a later restore must not bring its tag back.
func ForgettingTag(ctx context.Context, tag ids.TagID) context.Context {
	return context.WithValue(ctx, forgottenTag{}, tag)
}

// DropTags deletes the record's tags by the same predicate.
func DropTags(ctx context.Context, tx pgx.Tx, cascade *storekit.ArchiveCascade, memberships string, id ids.UUID) error {
	rows, err := tx.Query(ctx,
		`DELETE FROM taggable WHERE `+memberships+` RETURNING tag_id, assigned_by, assigned_by_kind, assigned_at`,
		pgx.StrictNamedArgs{"record": id})
	if err != nil {
		return fmt.Errorf("drop tags: %w", err)
	}
	defer rows.Close()
	forgotten, forgets := ctx.Value(forgottenTag{}).(ids.TagID)
	for rows.Next() {
		var tag storekit.TagAssignment
		if err := rows.Scan(&tag.TagID, &tag.AssignedBy, &tag.AssignedByKind, &tag.AssignedAt); err != nil {
			return fmt.Errorf("drop tags: %w", err)
		}
		if forgets && tag.TagID == forgotten.UUID {
			continue
		}
		cascade.Tags = append(cascade.Tags, tag)
	}
	return rows.Err()
}
