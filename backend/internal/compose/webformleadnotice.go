// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// A website form post tells the owner of the record it landed on, when the form
// asks for that. The notice holds the form's name and the record and nothing
// the visitor wrote; the mail reads those as the owner when it is sent.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/inquiries"
	"github.com/margince/margince/backend/internal/compose/webformlead"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// noticeMailDelay is how long a notice's message waits before it is sent. A
// website lead's goes at once; an approval's waits to gather its burst.
func noticeMailDelay(kind string) time.Duration {
	if kind == notices.KindWebFormLead {
		return 0
	}
	return approvalMailDelay
}

// newWebFormOwnerTeller tells a post's owner for the lander, which knows the
// owner once the lead writer has landed the post.
func newWebFormOwnerTeller(db *database.DB) webformlead.OwnerTeller {
	return func(ctx context.Context, post webformlead.Post) error {
		return tellWebFormLeadOwner(ctx, db, post)
	}
}

// newPlannedWebFormOwnerTeller tells the colleague a handling plan assigned.
// The post is read off the note the plan works from, whose source names the form.
func newPlannedWebFormOwnerTeller(db *database.DB) inquiries.OwnerTeller {
	return func(ctx context.Context, owner ids.UUID, target datasource.EntityRef, source ids.UUID) error {
		post := webformlead.Post{Owner: ids.From[ids.UserKind](owner), RecordType: string(target.Type), RecordID: target.ID}
		var notify bool
		err := db.Tx(ctx, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT f.name, f.notify_owner, a.source_id FROM activity a
				JOIN web_form f ON f.id::text = `+provenance.WebFormIDSQL("a")+`
				WHERE a.id = $1`, source).Scan(&post.FormName, &notify, &post.SourceKey)
		})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return nil
		case err != nil:
			return fmt.Errorf("compose: reading the website form behind an inquiry: %w", err)
		case !notify:
			return nil
		}
		return tellWebFormLeadOwner(ctx, db, post)
	}
}

// tellWebFormLeadOwner writes the post's notice for a live owner and stages its
// mail, in one transaction. A deactivated owner is told nothing.
func tellWebFormLeadOwner(ctx context.Context, db *database.DB, post webformlead.Post) error {
	wsID, ok := principal.WorkspaceID(ctx)
	if !ok {
		return errors.New("compose: a website form post landed outside a bound workspace")
	}
	mail, err := callerTxJobs()
	if err != nil {
		return err
	}
	return db.Tx(ctx, func(tx pgx.Tx) error {
		var live bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM app_user WHERE id = $1 AND `+
			identity.LiveMemberSQL("")+`)`, post.Owner).Scan(&live); err != nil {
			return fmt.Errorf("compose: reading the post's owner: %w", err)
		}
		if !live {
			return nil
		}
		return recordNoticeWithMail(ctx, tx, notices.NewStore(nil).CreateTx, mail, wsID, webFormLeadNotice(post))
	})
}

func webFormLeadNotice(post webformlead.Post) notices.NewNotice {
	return notices.NewNotice{
		Recipient:  post.Owner,
		Kind:       notices.KindWebFormLead,
		Subject:    fmt.Sprintf(systemtext.Copy("form.lead_notice", textlang.English), post.FormName),
		SystemText: &systemtext.Message{Subject: systemtext.Sentence("form.lead_notice", systemtext.Label(post.FormName))},
		DedupeKey:  notices.WebFormLeadKey(post.SourceKey),
		Target:     notices.Target{Type: post.RecordType, ID: post.RecordID},
	}
}
