// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// The subjects of a line that names nothing private to its reader: who has the
// record now, and a lead they may no longer see.
const (
	WebsiteLeadTakenWords   = "form.lead_taken"
	websiteLeadTakenByWords = "form.lead_taken_by"
	websiteLeadHiddenWords  = "form.lead_hidden"
	leadReminderHiddenWords = "notice.lead_sla.hidden"
)

// handedTables are the records a website post lands on.
var handedTables = []string{"lead", "contact"}

// leadLines are one read's lines about a website lead or an overdue one. Their
// stored words name the lead, so each is checked against what its reader may
// open now.
type leadLines []*Notice

func (w *leadLines) add(n *Notice) {
	if n.Kind == KindWebsiteLead || n.Kind == KindLeadSLA {
		*w = append(*w, n)
	}
}

// bind takes the lead's name and words out of every line whose record or post
// its reader may no longer open. It marks the lines whose record they may still
// give to a colleague.
func (w leadLines) bind(ctx context.Context, tx pgx.Tx, seat ids.UUID) error {
	if len(w) == 0 {
		return nil
	}
	posts := map[ids.UUID]bool{}
	if auth.Allows(ctx, "activity", principal.ActionRead) {
		named := make([]ids.UUID, len(w))
		for i, n := range w {
			named[i] = n.websitePost
		}
		var err error
		if posts, err = auth.ActivityContentSubset(ctx, tx, named, true); err != nil {
			return err
		}
	}
	for _, table := range handedTables {
		var lines leadLines
		for _, n := range w {
			if n.Target.Type == table {
				lines = append(lines, n)
			}
		}
		if err := lines.bindTable(ctx, tx, seat, table, posts); err != nil {
			return err
		}
	}
	return nil
}

// bindTable is bind for the lines about one kind of record.
func (w leadLines) bindTable(ctx context.Context, tx pgx.Tx, seat ids.UUID, table string, posts map[ids.UUID]bool) error {
	if len(w) == 0 {
		return nil
	}
	records := make([]ids.UUID, len(w))
	for i, n := range w {
		records[i] = n.Target.ID
	}
	visible, err := auth.VisibleSubset(ctx, tx, table, records)
	if err != nil {
		return err
	}
	waiting, err := waitingFor(ctx, tx, table, records, seat)
	if err != nil {
		return err
	}
	for _, n := range w {
		if !visible[n.Target.ID] || (n.Kind == KindWebsiteLead && !posts[n.websitePost]) {
			if err := n.withholdVisitor(ctx); err != nil {
				return err
			}
			continue
		}
		mine, live := waiting[n.Target.ID]
		n.unowned, n.ownedByReader = live && !mine, mine
	}
	return nil
}

// waitingFor lists the live records nobody owns, as false, and those the seat
// owns, as true. It is empty for a seat that may not change such a record.
func waitingFor(ctx context.Context, tx pgx.Tx, table string, records []ids.UUID, seat ids.UUID) (map[ids.UUID]bool, error) {
	if !auth.AllowsWrite(ctx, table, principal.ActionUpdate) {
		return map[ids.UUID]bool{}, nil
	}
	rows, err := tx.Query(ctx, storekit.SQLf(`SELECT id, owner_id IS NOT NULL FROM %s
		 WHERE id = ANY($1) AND archived_at IS NULL AND (owner_id IS NULL OR owner_id = $2)`, table), records, seat)
	if err != nil {
		return nil, fmt.Errorf("notices: reading who has a website lead: %w", err)
	}
	defer rows.Close()
	out := map[ids.UUID]bool{}
	for rows.Next() {
		var id ids.UUID
		var mine bool
		if err := rows.Scan(&id, &mine); err != nil {
			return nil, fmt.Errorf("notices: reading who has a website lead: %w", err)
		}
		out[id] = mine
	}
	return out, rows.Err()
}

// withholdVisitor leaves a line that opens nothing and repeats nothing the
// visitor sent. A line that says who has the record still says that, since it is
// why its reader lost sight of the record. It names the colleague alone.
func (n *Notice) withholdVisitor(ctx context.Context) error {
	hidden := systemtext.Sentence(websiteLeadHiddenWords)
	if n.Kind == KindLeadSLA {
		hidden = systemtext.Sentence(leadReminderHiddenWords)
	}
	if n.SystemText != nil && n.SystemText.Subject != nil && n.SystemText.Subject.Code == WebsiteLeadTakenWords && len(n.SystemText.Subject.Args) > 0 {
		hidden = systemtext.Sentence(websiteLeadTakenByWords, n.SystemText.Subject.Args[0])
	}
	subject, err := hidden.Render(textlang.English)
	if err != nil {
		return fmt.Errorf("notices: wording a lead its reader may no longer see: %w", err)
	}
	n.Target, n.Body, n.withheld, n.Subject = Target{}, "", true, subject
	n.SystemText = systemtext.ForWrite(ctx, &systemtext.Message{Version: 1, Subject: hidden}, subject, "")
	n.SystemDisplay = noticeSystemDisplay(ctx, n.SystemText, n.Subject, n.Body)
	return nil
}

// Assignable says a line's reader may still give its record to a colleague.
// Either nobody owns it, or it was given to them and the line is unread.
func (i CentreItem) Assignable() bool {
	return i.unowned || (i.ownedByReader && i.ReadAt == nil)
}
