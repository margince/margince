// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/mailidentity"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const signatureFileArg = "file"

var (
	completionSubject = regexp.MustCompile(`(?i)^(completed|abgeschlossen|terminé|completado|concluído|completato|voltooid|hoàn tất|đã hoàn thành|完了|已完成)\s*[:：]`)
	signatureWords    = regexp.MustCompile(`[\pL\pM\pN]+`)
	signatureDate     = regexp.MustCompile(`(?:^|[^\pL\pN])(?:(?:19|20)[0-9]{2}[-._ ]?(?:0[1-9]|1[0-2])[-._ ]?(?:0[1-9]|[12][0-9]|3[01])|(?:0[1-9]|[12][0-9]|3[01])[-._ ](?:0[1-9]|1[0-2])[-._ ](?:19|20)[0-9]{2})(?:$|[^\pL\pN])`)
	signatureVersion  = regexp.MustCompile(`(?:^|[^\pL\pN])(?:v|ver|version|rev)[ ._-]*[0-9]+(?:\.[0-9]+)*(?:$|[^\pL\pN])`)
	revision          = regexp.MustCompile(`^(?:draft|redline|signed|final|completed|docusign|rev|version)$`)
)

func signatureKey(name string) string {
	stem := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
	// Keep project numbers distinct even when the drafts share a customer.
	stem = signatureDate.ReplaceAllString(stem, " ")
	stem = signatureVersion.ReplaceAllString(stem, " ")
	words := signatureWords.FindAllString(stem, -1)
	var kept []string
	specific := false
	for _, word := range words {
		if revision.MatchString(word) {
			continue
		}
		kept = append(kept, word)
		switch word {
		case "order", "form", "template", "quote", "proposal", "draft", "terms", "nda", "agreement", contractTable, "mutual", "sow", "non", "disclosure", "confidentiality", "document", "service", "services", "msa", "the", "of", "and":
		case "employment", "employmentcontract", "payroll", "salary", "offerletter", "arbeitsvertrag":
			return ""
		default:
			specific = specific || len([]rune(word)) >= 3 && strings.ContainsFunc(word, unicode.IsLetter)
		}
	}
	if !specific || len(kept) < 2 {
		return ""
	}
	return strings.Join(kept, " ")
}

type signaturePlan struct {
	source, deal       ids.UUID
	drafts             []ids.UUID
	checksum, day, key string
}

func envelopeFiles(ctx context.Context, tx pgx.Tx, mail ids.UUID) ([]ids.UUID, error) {
	var sender, subject string
	err := tx.QueryRow(ctx, `SELECT coalesce(counterparty_email,''),coalesce(subject,'') FROM activity a
 WHERE id=@mail AND kind='email' AND direction='inbound' AND inbound_sender_authenticated
 AND restricted_at IS NULL AND archived_at IS NULL `+auth.AudienceWorkspaceOnly("a")+` FOR SHARE OF a`, pgx.StrictNamedArgs{IdentityKindMail: mail}).Scan(&sender, &subject)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil || !mailidentity.SignatureSender(sender) || !completionSubject.MatchString(strings.TrimSpace(subject)) {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id FROM attachment WHERE entity_type='activity' AND entity_id=@mail AND archived_at IS NULL
 AND NOT bytes_withheld AND content_type='application/pdf' AND lower(filename) LIKE '%.pdf' AND checksum<>'' ORDER BY id FOR SHARE`, pgx.StrictNamedArgs{IdentityKindMail: mail})
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}

func matchSignature(ctx context.Context, tx pgx.Tx, mail, source ids.UUID) (signaturePlan, error) {
	plan := signaturePlan{source: source}
	var name string
	var at time.Time
	err := tx.QueryRow(ctx, `SELECT f.filename,f.checksum,a.occurred_at FROM attachment f JOIN activity a ON f.entity_id=a.id
 WHERE f.id=@file AND f.archived_at IS NULL AND a.archived_at IS NULL AND a.restricted_at IS NULL AND NOT f.bytes_withheld`, pgx.StrictNamedArgs{signatureFileArg: source}).Scan(&name, &plan.checksum, &at)
	if err != nil {
		return signaturePlan{}, err
	}
	plan.key = signatureKey(name)
	if plan.key == "" {
		return signaturePlan{}, nil
	}
	plan.day = at.UTC().Format(time.DateOnly)
	rows, err := tx.Query(ctx, `SELECT d.id,f.id,f.filename,d.name,EXISTS(SELECT 1 FROM activity_link envelope WHERE envelope.activity_id=@mail AND envelope.deal_id=d.id) FROM attachment f
 LEFT JOIN activity a ON f.entity_type='activity' AND a.id=f.entity_id AND a.kind='email' AND a.archived_at IS NULL AND a.restricted_at IS NULL `+auth.AudienceWorkspaceOnly("a")+`
 LEFT JOIN activity_link l ON l.activity_id=a.id AND l.deal_id IS NOT NULL
 JOIN deal d ON d.id=CASE WHEN f.entity_type='deal' THEN f.entity_id ELSE l.deal_id END
 WHERE d.status='open' AND d.archived_at IS NULL AND f.archived_at IS NULL AND f.id<>@source
 AND f.url IS NULL AND NOT f.bytes_withheld AND NOT f.stored_for_send
 AND lower(f.filename) LIKE @word ORDER BY d.id,f.id`, pgx.StrictNamedArgs{IdentityKindMail: mail, fieldSource: source, "word": "%" + strings.Fields(plan.key)[0] + "%"})
	if err != nil {
		return signaturePlan{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var deal, file ids.UUID
		var draft, title string
		var linked bool
		if err := rows.Scan(&deal, &file, &draft, &title, &linked); err != nil {
			return signaturePlan{}, err
		}
		if signatureKey(draft) != plan.key {
			continue
		}
		if !plan.deal.IsZero() && plan.deal != deal {
			return signaturePlan{}, nil
		}
		if !linked && !mentionsDeal(plan.key, title) {
			return signaturePlan{}, nil
		}
		plan.deal = deal
		plan.drafts = append(plan.drafts, file)
	}
	return plan, rows.Err()
}

// FileCompletedEnvelope copies only a matched PDF. The original message, its
// links, access codes and other attachments remain under their own audience.
func (s *Store) FileCompletedEnvelope(ctx context.Context, mail ids.UUID) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	var plans []signaturePlan
	err := s.tx(ctx, func(tx pgx.Tx) error {
		files, err := envelopeFiles(ctx, tx, mail)
		if err != nil {
			return err
		}
		for _, file := range files {
			plan, err := matchSignature(ctx, tx, mail, file)
			if err != nil {
				return err
			}
			if plan.deal.IsZero() {
				continue
			}
			var seen bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM attachment WHERE entity_type='deal' AND entity_id=@deal AND checksum=@hash AND (archived_at IS NOT NULL OR signed_on IS NOT NULL))`, pgx.StrictNamedArgs{linkEntityDeal: plan.deal, "hash": plan.checksum}).Scan(&seen); err != nil {
				return err
			}
			if !seen {
				plans = append(plans, plan)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, plan := range plans {
		if err := s.fileSignature(ctx, mail, plan); err != nil {
			return err
		}
	}
	return nil
}

func signatureCategory(key string) string {
	if strings.Contains(" "+key+" ", " nda ") {
		return "legal"
	}
	return contractTable
}

func (s *Store) fileSignature(ctx context.Context, mail ids.UUID, plan signaturePlan) error {
	copyFile, err := s.CopyFile(ctx, plan.source)
	if err != nil {
		return err
	}
	used := false
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if err := auth.LockSubjectLive(ctx, tx, linkEntityDeal, plan.deal); err != nil {
			return err
		}
		var id ids.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM deal WHERE id=@deal AND status='open' AND archived_at IS NULL FOR UPDATE`, pgx.StrictNamedArgs{linkEntityDeal: plan.deal}).Scan(&id); err != nil {
			return err
		}
		files, err := envelopeFiles(ctx, tx, mail)
		if err != nil || !slices.Contains(files, plan.source) {
			return err
		}
		current, err := matchSignature(ctx, tx, mail, plan.source)
		if err != nil || current.deal != plan.deal || current.checksum != copyFile.checksum {
			return err
		}
		var archived bool
		err = tx.QueryRow(ctx, `SELECT id,archived_at IS NOT NULL FROM attachment WHERE entity_type='deal' AND entity_id=@deal AND checksum=@hash
 ORDER BY archived_at IS NULL DESC,created_at,id LIMIT 1 FOR UPDATE`, pgx.StrictNamedArgs{linkEntityDeal: id, "hash": current.checksum}).Scan(&id, &archived)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			copyFile.file.Category = signatureCategory(current.key)
			copyFile.file.Title = nil
			id, err = FileCopyTx(ctx, tx, copyFile, linkEntityDeal, current.deal)
			if err != nil {
				return err
			}
			used = true
		case err != nil || archived:
			return err
		}
		return recordSignature(ctx, tx, id, mail, current)
	})
	if !used || err != nil {
		return errors.Join(err, s.DiscardFileCopy(ctx, copyFile))
	}
	return err
}

func markSignature(ctx context.Context, tx pgx.Tx, id, mail ids.UUID, day string) error {
	lock, kind, err := lockChangeableAttachment(ctx, tx, id)
	if err != nil {
		return err
	}
	before, err := readAttachment(ctx, tx, id)
	if err != nil || before.SignedOn != nil {
		return err
	}
	var edited bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM audit_log WHERE entity_type='attachment' AND entity_id=@file AND action='update' AND after ? 'doc_state')`, pgx.StrictNamedArgs{signatureFileArg: id}).Scan(&edited); err != nil {
		return err
	}
	patch := storekit.NewPatch()
	if day != "" {
		patch.Set("signed_on", nil, day)
	}
	if !edited {
		state := "superseded"
		if day != "" {
			state = "final"
		}
		patch.Set("doc_state", before.DocState, state)
	}
	if patch.Empty() {
		return nil
	}
	if err := patch.ApplyLocked(ctx, tx, lock); err != nil {
		return err
	}
	patch.After()["source_activity_id"] = mail
	return announceAttachmentUpdate(ctx, tx, id, kind, before, patch)
}

// DealDocumentsTx shares the reader’s transaction and access checks across deals.
func DealDocumentsTx(ctx context.Context, tx pgx.Tx, deals []ids.UUID) (map[ids.UUID][]homereview.DealDocument, error) {
	if err := auth.Require(ctx, linkEntityDeal, principal.ActionRead); err != nil {
		return nil, err
	}
	visible, err := auth.VisibleSubset(ctx, tx, linkEntityDeal, deals)
	if err != nil {
		return nil, err
	}
	var allowed []ids.UUID
	for _, id := range deals {
		if visible[id] {
			allowed = append(allowed, id)
		}
	}
	out := map[ids.UUID][]homereview.DealDocument{}
	if len(allowed) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `WITH listed AS (
 SELECT at.id,at.entity_id,at.supersedes_id,at.filename,at.signed_on,at.doc_state,at.created_at
 FROM attachment at
 WHERE at.entity_type='deal' AND at.entity_id=ANY(@deals) AND at.archived_at IS NULL
 AND NOT at.bytes_withheld AND at.url IS NULL AND NOT at.stored_for_send
 AND NOT `+hiddenDealFile("at.entity_id")+`
)
 SELECT f.entity_id,f.id,COALESCE(previous.id::text,''),f.filename,COALESCE(to_char(f.signed_on,'YYYY-MM-DD'),''),f.doc_state
 FROM listed f LEFT JOIN listed previous ON previous.id=f.supersedes_id AND previous.entity_id=f.entity_id
 ORDER BY f.signed_on DESC NULLS LAST,CASE WHEN f.signed_on IS NULL THEN f.created_at END DESC,f.id`, pgx.StrictNamedArgs{"deals": allowed})
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.UUID
		var file homereview.DealDocument
		if err := rows.Scan(&id, &file.Version, &file.Replaces, &file.Name, &file.SignedOn, &file.State); err != nil {
			return nil, err
		}
		out[id] = append(out[id], file)
	}
	return out, rows.Err()
}

// SignedDealFiles limits evidence to documents the caller may read.
func (s *Store) SignedDealFiles(ctx context.Context, deal ids.UUID) ([]string, error) {
	var files []string
	err := s.tx(ctx, func(tx pgx.Tx) error {
		byDeal, err := DealDocumentsTx(ctx, tx, []ids.UUID{deal})
		for _, file := range byDeal[deal] {
			if file.SignedOn != "" {
				files = append(files, file.Name+" ("+file.SignedOn+")")
			}
		}
		return err
	})
	return files, err
}

func recordSignature(ctx context.Context, tx pgx.Tx, id, mail ids.UUID, current signaturePlan) error {
	if err := markSignature(ctx, tx, id, mail, current.day); err != nil {
		return err
	}
	for _, draft := range current.drafts {
		if draft != id {
			if err := markSignature(ctx, tx, draft, mail, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

func mentionsDeal(key, title string) bool {
	for _, word := range signatureWords.FindAllString(strings.ToLower(title), -1) {
		if len([]rune(word)) >= 3 && signatureKey("nda "+word) != "" && slices.Contains(strings.Fields(key), word) {
			return true
		}
	}
	return false
}
