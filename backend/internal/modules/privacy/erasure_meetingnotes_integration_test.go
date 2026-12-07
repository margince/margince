// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package privacy

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestUnlinkedMeetingNotesLoseSubjectMentionsWithoutChangingTheInvitation(t *testing.T) {
	t.Parallel()
	env := setupSARIdentifiers(t)
	ordinary, held, deal, pipeline, stage := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	ctx := context.Background()
	mustExec(ctx, t, env.owner, `INSERT INTO pipeline(id,name) VALUES($1,'Meetings')`, pipeline)
	mustExec(ctx, t, env.owner, `INSERT INTO stage(id,pipeline_id,name,position,semantic,win_probability) VALUES($1,$2,'Open',0,'open',10)`, stage, pipeline)
	mustExec(ctx, t, env.owner, `INSERT INTO deal(id,name,pipeline_id,stage_id,legal_hold,source,captured_by) VALUES($1,'Held renewal',$2,$3,true,'manual','system:test')`, deal, pipeline, stage)
	for _, id := range []ids.UUID{ordinary, held} {
		mustExec(ctx, t, env.owner, `INSERT INTO activity(id,kind,subject,body,meeting_notes,source,source_system,captured_by,meeting_status)
 VALUES($1,'meeting','Calendar review','Provider agenda','Anna Example approved the renewal','gcal','gcal','connector:gcal','held')`, id)
	}
	mustExec(ctx, t, env.owner, `INSERT INTO activity_link(activity_id,entity_type,deal_id) VALUES($1,'deal',$2)`, held, deal)
	var changed []ids.UUID
	if err := env.db.Tx(env.ctx, func(tx pgx.Tx) error {
		var err error
		changed, err = redactUnlinkedNotes(env.ctx, tx, subjectKeys{displayName: "Anna Example"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(changed) != 1 || changed[0] != ordinary {
		t.Fatalf("changed=%v, want only the unheld meeting", changed)
	}
	for _, id := range []ids.UUID{ordinary, held} {
		var body, notes string
		if err := env.owner.QueryRow(ctx, `SELECT body,meeting_notes FROM activity WHERE id=$1`, id).Scan(&body, &notes); err != nil {
			t.Fatal(err)
		}
		if body != "Provider agenda" {
			t.Fatalf("invitation text changed: %q", body)
		}
		if strings.Contains(notes, "Anna Example") != (id == held) {
			t.Fatalf("wrong note redaction for %v: %q", id, notes)
		}
	}
}
