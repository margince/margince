// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The lead half of the capture Sink: a captured prospect never becomes a
// contact or company directly (ADR-0008 — leads graduate, raw capture does
// not mint clean-core rows), and a collision with a live lead from another
// source stages a merge proposal instead of folding the two together.

package capture

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/database/textbounds"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// captureLead lands one lead behind the suppression and dedupe guards.
// A collision with a live lead from another source writes nothing in
// this transaction: it returns the incumbent's ref plus the collision
// (the incumbent's id and the captured fields) for the caller to stage
// after commit.
func (s *Sink) captureLead(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields LeadFields) (datasource.EntityRef, *ids.LeadID, json.RawMessage, error) {
	// Provider payloads carry whitespace and arbitrary case; every downstream
	// email comparison (suppression, dedupe, the DB lower()) assumes a trimmed,
	// lowercased address.
	//
	// Lowercased HERE rather than left to the SQL, because the address also
	// leaves this path in the dedupe payload, and the merge proposal's rejection
	// memory is keyed on it. Two syncs of one upstream record differing only in
	// case collide with the same lead — `email = lower($1)` — so an identity
	// carrying the raw spelling would read them as two questions and forget a
	// refusal the first time a provider changed its capitalisation.
	fields.Email = correspondence.Fold(fields.Email)
	fields = fittedLeadFields(fields)
	// The A13 resurrection guard: an erased subject's address
	// refuses re-capture — deletion sticks. The natural key, not
	// the address, names the skip (the log must not re-store PII).
	//
	// An address is the only identifier this path can be given: LeadFields
	// carries no channel identity, because a channel identity is a
	// contact-resolution key and a lead is not a contact (ADR-0008 — leads
	// graduate). So the channel twin of this probe has nothing to guard here; it
	// guards the path a channel record does take: Sink.Upsert's own transaction
	// (sinkchannel.go), under the account's advisory lock, with contacts's
	// EnsureChannelCounterparty probing again after that commit.
	//
	// Note the "natural key names the skip" rule above holds for THIS path only:
	// a mail natural key is a message-id, whereas a channel record's embeds the
	// account id itself, so the channel refusal names no identifier at all.
	if fields.Email != "" {
		if err := storekit.RefuseErasedEmail(ctx, tx, "email", fields.Email); err != nil {
			if _, erased := errors.AsType[*storekit.ErasedIdentifierError](err); erased {
				return datasource.EntityRef{}, nil, nil, fmt.Errorf("capture: %s/%s matches the erasure suppression list: %w",
					rec.NaturalKey.SourceSystem, rec.NaturalKey.SourceID, connector.ErrSkip)
			}
			return datasource.EntityRef{}, nil, nil, err
		}
		// Somebody who is already a contact is not made a lead as well. The
		// contact is the answer, and its owner is told after the commit. Only a
		// caller who may create the lead is given that answer.
		if err := auth.Require(ctx, capturedLeadObject, principal.ActionCreate); err != nil {
			return datasource.EntityRef{}, nil, nil, err
		}
		holders, err := storekit.LockIdentityHolders(ctx, tx, storekit.IdentityKeys{Emails: []string{fields.Email}})
		if err != nil {
			return datasource.EntityRef{}, nil, nil, err
		}
		if len(holders.Contacts) > 0 {
			return datasource.EntityRef{Type: datasource.EntityContact, ID: holders.Contacts[0].UUID}, nil, nil, nil
		}
		existing, captured, err := s.findLeadCollision(ctx, tx, rec, fields)
		if err != nil {
			return datasource.EntityRef{}, nil, nil, err
		}
		if existing != nil {
			return datasource.EntityRef{Type: datasource.EntityLead, ID: existing.UUID}, existing, captured, nil
		}
	}
	id, created, err := s.upsertLead(ctx, tx, rec, fields)
	if err != nil {
		return datasource.EntityRef{}, nil, nil, err
	}
	ref := datasource.EntityRef{Type: datasource.EntityLead, ID: id.UUID}
	if !created {
		return ref, nil, nil, nil
	}
	auditID, err := storekit.Audit(ctx, tx, "create", "lead", id.UUID, nil, fields)
	if err != nil {
		return datasource.EntityRef{}, nil, nil, err
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, leadCreatedCapturePayload(rec.NaturalKey.SourceSystem)); err != nil {
		return datasource.EntityRef{}, nil, nil, err
	}
	return ref, nil, nil, nil
}

// fittedLeadFields cuts the captured name, company and title to their columns'
// limits: a provider's text nobody can shorten must not fail the capture.
func fittedLeadFields(fields LeadFields) LeadFields {
	fields.FullName = textbounds.Fit("public.lead.full_name", fields.FullName)
	fields.CompanyName = textbounds.Fit("public.lead.company_name", fields.CompanyName)
	fields.Title = textbounds.Fit("public.lead.title", fields.Title)
	return fields
}

// leadCreatedCapturePayload builds the lead.created event for the
// capture auto-create path — the one emit site (of the event's two)
// that names an originating source system; the direct-create path
// (contacts/lead.go) sets no fields at all.
func leadCreatedCapturePayload(sourceSystem string) crmcontracts.PublicEventLeadCreated {
	return crmcontracts.PublicEventLeadCreated{SourceSystem: &sourceSystem}
}

func (s *Sink) upsertLead(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields LeadFields) (ids.LeadID, bool, error) {
	if err := auth.Require(ctx, capturedLeadObject, principal.ActionCreate); err != nil {
		return ids.LeadID{}, false, err
	}
	var id ids.LeadID
	// Owned by the human behind the connector, like a captured contact: an
	// ownerless lead is nobody's to change, and the connector's own replay is
	// a write — a lead it could not write back to would be one it created and
	// then could never resume.
	//
	// A source that declines ownership is saying it has no replay to protect
	// and no assignment to make; LeadFields.Unowned carries the reason.
	owner := storekit.OwnerOrActor(ctx)
	if fields.Unowned {
		owner = nil
	}
	score, recordScore := 0, func(context.Context, pgx.Tx, ids.LeadID) error { return nil }
	if s.scoreLead != nil {
		var err error
		if score, recordScore, err = s.scoreLead(ctx, tx, fields.Title, fields.Origin); err != nil {
			return ids.LeadID{}, false, fmt.Errorf("capture: score new lead: %w", err)
		}
	}
	// arrival_owner_id and arrival_origin repeat owner_id and origin, because a
	// captured lead arrives at created_at. They keep its attribution after a
	// reassignment or an edit. An empty arrival_origin says it arrived with none.
	err := tx.QueryRow(ctx, `
		INSERT INTO lead (full_name, email, company_name, title, source_system, source_id, source, captured_by, owner_id,
		                  origin, origin_detail, score, email_domain_folded, arrival_owner_id, arrival_origin)
		VALUES (NULLIF($1, ''), NULLIF(lower($2), ''), NULLIF($3, ''), NULLIF($4, ''), $5, $6, $7, $8, $9,
		        (SELECT key FROM lead_origin WHERE key = $10 AND active), NULLIF($11, ''), $12, $13, $9,
		        COALESCE((SELECT key FROM lead_origin WHERE key = $10 AND active), ''))
		ON CONFLICT (source_system, source_id) WHERE source_system IS NOT NULL AND source_id IS NOT NULL
		DO NOTHING
		RETURNING id`,
		fields.FullName, fields.Email, fields.CompanyName, fields.Title,
		rec.NaturalKey.SourceSystem, rec.NaturalKey.SourceID, captureSource(rec), rec.CapturedBy,
		owner, fields.Origin, textcut.Runes(fields.OriginDetail, values.MaxLeadOriginDetailRunes), score,
		owndomain.StoredOfAddress(fields.Email)).Scan(&id)
	if err == nil {
		if err := recordScore(ctx, tx, id); err != nil {
			return ids.LeadID{}, false, fmt.Errorf("capture: score history for new lead: %w", err)
		}
		var stamps []storekit.FieldStamp
		for _, f := range []struct{ field, value string }{
			{"full_name", fields.FullName},
			{"email", fields.Email},
			{"company_name", fields.CompanyName},
			{"title", fields.Title},
		} {
			if f.value != "" {
				stamps = append(stamps, storekit.FieldStamp{Field: f.field})
			}
		}
		if err := storekit.StampFields(ctx, tx, "lead", id.UUID, captureSource(rec), rec.CapturedBy, stamps); err != nil {
			return ids.LeadID{}, false, err
		}
		return id, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ids.LeadID{}, false, fmt.Errorf("capture: lead upsert: %w", err)
	}
	// Replay: the natural key already landed. Returning a record is a read, so
	// the row scope binds here too — ownership can move after the first
	// capture, and a replay must not hand back a lead the caller lost sight of.
	err = tx.QueryRow(ctx,
		`SELECT id FROM lead WHERE source_system = $1 AND source_id = $2`,
		rec.NaturalKey.SourceSystem, rec.NaturalKey.SourceID).Scan(&id)
	if err != nil {
		return ids.LeadID{}, false, fmt.Errorf("capture: lead replay lookup: %w", err)
	}
	// The WRITE probe: a replay resumes this lead's capture, so the connector
	// needs the authority its granting human would need to edit the row. Both
	// refusals are the same skip — a lead they cannot see and a lead they hold
	// only a `read` share of are equally not the connector's to fold onto, and
	// the difference between 404 and 403 is a distinction for a caller, which a
	// sweep does not have.
	// A source that declined ownership gets a READ probe instead of a write one.
	//
	// EnsureWritable refuses an unowned row on purpose — it is nobody's to
	// change until somebody claims it — so asking it here would fail every
	// replay of exactly the rows this source creates. There is nothing to
	// resume in any case: the row already carries what the natural key says,
	// and this path folds no new field onto it. What still has to hold is that
	// the caller may SEE the lead, which is what the replay hands back.
	probe := auth.EnsureWritable
	if fields.Unowned {
		probe = auth.EnsureVisibleLive
	}
	if err := probe(ctx, tx, "lead", id.UUID); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) || errors.Is(err, apperrors.ErrPermissionDenied) {
			return ids.LeadID{}, false, skipInvisibleIncumbent(rec, "lead")
		}
		return ids.LeadID{}, false, err
	}
	return id, false, nil
}

// findLeadCollision looks for a LIVE lead already carrying this address from a
// DIFFERENT source. That is a collision, not a second row: the caller stages a
// merge proposal after the transaction commits rather than folding the two
// together here. A replay of the same natural key is not a collision — the
// idempotent upsert path handles it.
// The probe itself is storekit's, shared with the direct-create path: the two
// lead write shapes answer a claimed identity differently — that path refuses
// with the incumbent's id, this one stages a merge for a human — but they must
// not disagree about what "already claimed" means.
func (s *Sink) findLeadCollision(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields LeadFields) (*ids.LeadID, json.RawMessage, error) {
	existing, found, err := storekit.LiveLeadByEmail(ctx, tx, fields.Email, &storekit.LeadSourceKey{
		SourceSystem: rec.NaturalKey.SourceSystem,
		SourceID:     rec.NaturalKey.SourceID,
	})
	if err != nil {
		return nil, nil, err
	}
	if !found {
		return nil, nil, nil
	}
	// An incumbent outside the granting human's row scope is not the
	// connector's to resolve: it can be neither merged into nor ignored in
	// favour of a second row, so the record is skipped and the address stays
	// where a human with the scope to see both can act on it.
	if err := auth.EnsureVisible(ctx, tx, "lead", existing.UUID); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return nil, nil, skipInvisibleIncumbent(rec, "lead")
		}
		return nil, nil, err
	}
	current, err := incumbentLeadFields(ctx, tx, existing)
	if err != nil {
		return nil, nil, err
	}
	current.LeadFields = fields
	captured, err := json.Marshal(current)
	if err != nil {
		return nil, nil, err
	}
	return &existing, captured, nil
}

// leadCollisionPayload is what the card carries: the fields the message knew,
// and what the incumbent lead already holds for the ones a fold could fill.
//
// The captured half is LeadFields embedded, so it keeps that struct's own
// tagless spelling — those keys are on disk in every pending row, and the
// accept folds from them (compose decodes them by Go field name).
//
// The current half exists because the rule is that an occupied field keeps
// what it has. Without it the approver is shown four captured values with no
// way to tell which of them accepting will silently drop, and a card whose
// answer is invisible is the reason this one was worth a human's time and was
// not getting it.
type leadCollisionPayload struct {
	LeadFields
	CurrentFullName    string `json:"current_full_name"`
	CurrentCompanyName string `json:"current_company_name"`
	CurrentTitle       string `json:"current_title"`
}

// incumbentLeadFields reads the collided-with lead's own values for the fields
// a fold could fill.
//
// Frozen at staging time, like the target label beside it: the lead can change
// before anyone opens the inbox, and the accept re-decides under a row lock
// against whatever is true then (contacts.FillEmptyLeadFieldsTx). So the card
// states what was true when it was written, which is what every staged diff in
// this product claims and no more.
//
// The email is deliberately not among them. It is the address the collision was
// found ON, so the incumbent necessarily has one and the fold never touches it.
func incumbentLeadFields(ctx context.Context, tx pgx.Tx, id ids.LeadID) (leadCollisionPayload, error) {
	// The OBJECT gate, here rather than inherited from the caller.
	//
	// captureLead returns on the collision path BEFORE it reaches upsertLead,
	// which is where the create grant is asked — so this branch passes through
	// no lead object gate at all, and EnsureVisible below answers only the row
	// question. A read is what this does, so read is what it asks.
	if err := auth.Require(ctx, "lead", principal.ActionRead); err != nil {
		return leadCollisionPayload{}, err
	}
	var current leadCollisionPayload
	if err := tx.QueryRow(ctx,
		`SELECT coalesce(full_name, ''), coalesce(company_name, ''), coalesce(title, '')
		   FROM lead WHERE id = $1`, id).
		Scan(&current.CurrentFullName, &current.CurrentCompanyName, &current.CurrentTitle); err != nil {
		return leadCollisionPayload{}, fmt.Errorf("capture: reading the collided-with lead: %w", err)
	}
	return current, nil
}
