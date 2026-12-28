// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package approvals

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Deciding a change to an activity or an edge takes write authority over it,
// while a reply, which only adds to the conversation, takes read access.
func TestDecidingAChangeTakesWriteAuthorityOverItsTarget(t *testing.T) {
	t.Parallel()
	e := setupStaging(t)
	colleague := e.secondRep(t)
	seed := func(query string, args ...any) {
		t.Helper()
		if _, err := e.owner.Exec(context.Background(), query, args...); err != nil {
			t.Fatalf("seeding: %v", err)
		}
	}
	contact, company, edge, note := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	seed(`INSERT INTO contact (id, full_name, source, captured_by, owner_id, visibility)
		VALUES ($1, 'P', 'manual', 'system', $2, 'workspace')`, contact, colleague)
	seed(`INSERT INTO company (id, display_name, source, captured_by, owner_id, visibility)
		VALUES ($1, 'C', 'manual', 'system', $2, 'workspace')`, company, colleague)
	seed(`INSERT INTO relationship (id, kind, source, captured_by, contact_id, company_id)
		VALUES ($1, 'employment', 'manual', 'system', $2, $3)`, edge, contact, company)
	seed(`INSERT INTO activity (id, kind, source, captured_by, audience)
		VALUES ($1, 'note', 'manual', $2, 'workspace')`, note, "human:"+colleague.String())
	seed(`INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1, 'contact', $2)`, note, contact)

	activity, relationship := objectActivity, targetRelationship
	refs := []targetRef{{&activity, &note}, {&relationship, &edge}}
	full := principal.ObjectGrant{Create: true, Read: true, Update: true, Delete: true}
	seat := func(user ids.UUID) (context.Context, principal.Principal) {
		p := principal.Principal{
			Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user,
			Permissions: principal.Permissions{RowScope: principal.RowScopeOwn, Objects: map[string]principal.ObjectGrant{
				objectActivity: full, targetRelationship: full, tableContact: full, tableCompany: full,
			}},
		}
		return principal.WithActor(principal.WithCorrelationID(context.Background(), ids.NewV7()), p), p
	}
	permitted := func(user ids.UUID, want targetAuthority) []bool {
		t.Helper()
		ctx, _ := seat(user)
		var out []bool
		if err := e.svc.db.Tx(ctx, func(tx pgx.Tx) error {
			var err error
			out, err = targetsPermitted(ctx, tx, refs, want)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return out
	}

	for name, tc := range map[string]struct {
		user ids.UUID
		want targetAuthority
		pass bool
	}{
		"a colleague's reader sees both":    {e.rep, forReading, true},
		"a colleague's reader decides none": {e.rep, forDeciding, false},
		"the owner decides both":            {colleague, forDeciding, true},
	} {
		if got := permitted(tc.user, tc.want); got[0] != tc.pass || got[1] != tc.pass {
			t.Errorf("%s: activity=%t edge=%t", name, got[0], got[1])
		}
	}

	ctx, reader := seat(e.rep)
	rows := []row{
		{Kind: "send_email", TargetType: &activity, TargetID: &note},
		{Kind: "relink_activity", TargetType: &activity, TargetID: &note},
	}
	if err := e.svc.db.Tx(ctx, func(tx pgx.Tx) error {
		decides, err := decidableRows(ctx, tx, reader, rows)
		if err != nil {
			return err
		}
		if !decides[0] || decides[1] {
			t.Errorf("a read-only seat: reply=%t relink=%t, want true and false", decides[0], decides[1])
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
