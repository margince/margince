// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"log/slog"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/collections"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func labelsOnContact(t *testing.T, e *integration.Env, contact ids.UUID) []ids.UUID {
	t.Helper()
	var out []ids.UUID
	err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(),
			`SELECT tag_id FROM taggable WHERE entity_type = 'contact' AND entity_id = $1 ORDER BY tag_id`, contact)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id ids.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			out = append(out, id)
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatalf("reading the labels: %v", err)
	}
	return out
}

// A chat hook files only live labels, files each once, and never brings back a
// label a colleague took off the contact.
func TestChatLabelsSkipRetiredAndHumanRemovedLabels(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	live := seedTag(t, e, "Chat live", false)
	retired := seedTag(t, e, "Chat retired", true)
	removed := seedTag(t, e, "Chat removed", false)
	contact := ids.NewV7()
	err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(),
			`INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, 'Chat sender', 'manual', 'human:x')`, contact)
		return err
	})
	if err != nil {
		t.Fatalf("seeding the contact: %v", err)
	}
	p := contactsEnsurer{pool: e.Pool, log: slog.Default()}
	cid := ids.From[ids.ContactKind](contact)
	if filed := p.fileChatLabels(e.Admin(), cid, []ids.UUID{removed, retired, live}); !slices.Equal(filed, []ids.UUID{removed, live}) {
		t.Errorf("labels reported as filed = %v, want %v without the retired one", filed, []ids.UUID{removed, live})
	}
	if _, err := collections.NewStore(InstallationDB(e.Pool)).RemoveTag(e.Admin(), ids.From[ids.TagKind](removed), "contact", contact); err != nil {
		t.Fatalf("a colleague removing the label: %v", err)
	}
	if filed := p.fileChatLabels(e.Admin(), cid, []ids.UUID{removed, retired, live, ids.NewV7()}); len(filed) != 0 {
		t.Errorf("labels reported as filed = %v, want none when the live one is there already", filed)
	}
	got := labelsOnContact(t, e, contact)
	if len(got) != 1 || got[0] != live {
		t.Errorf("labels on the contact = %v, want only the live one %v", got, live)
	}
}
