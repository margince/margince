// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The extraction accept-write (RD-T10): persisting a staged extraction's
// grounded fields onto the attachment's deal, with one audited timeline
// note per field. This is compose orchestration, not a single module's
// handler (the coldstart-accept precedent): activities owns the
// attachment gate and the notes, deals owns the deal write — no module
// may own that flow alone (ADR-0054 §3, a module never imports a
// sibling). The gate stack, in order: the attachment resolves under the
// caller's parent-visibility gate (invisible/missing → 404), only a
// deal-scoped attachment has a deal to write (422 unsupported_entity_type),
// the caller holds deal update (403), and every requested key must name a
// GROUNDED field inside the closed deal-writable allowlist — any refusal
// is whole-request, zero writes.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	attachmentsapi "github.com/margince/margince/backend/internal/contracts/attachments"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/extraction"
)

// extractionExecutorID is the reader agent a chat text it read is written by,
// for the user who confirmed it.
const extractionExecutorID = "agent:attachment-extractor"

// extractionNoteActor writes the evidence note of a field accepted as
// extracted. The note records the accept the human made, so it is the
// system's bookkeeping on the human's behalf. Accepting needs the deal grant
// and no activity grant, as it always did.
const extractionNoteActor = "system:extraction_accept"

// extractionAcceptSource marks the notes as this operation's effect —
// greppable next to attachment_access_request, never mistakable for a
// hand-authored note.
const extractionAcceptSource = "attachment_extraction_accept"

// The closed deal-writable allowlist, spelled once: the four scalar deal
// columns that are plain document facts. setAcceptedDealField's switch is
// the single consumer deciding what may land.
const (
	acceptFieldName          = "name"
	acceptFieldAmountMinor   = "amount_minor"
	acceptFieldCurrency      = "currency"
	acceptFieldExpectedClose = "expected_close_date"
)

// acceptDealEntity is the RBAC object and activity-link entity type of
// the one record kind this flow writes.
const acceptDealEntity = "deal"

// extractionIDField is the field a refusal about the named reading points at.
const extractionIDField = "extraction_id"

// refusalRequired is the code of a refusal naming what the caller left out.
const refusalRequired = "required"

// ExtractionAccept executes acceptAttachmentExtraction: resolve the
// reading the human was shown, validate the whole request against what
// THAT reading grounded, write the deal once, then audit per field.
type ExtractionAccept struct {
	pool        *pgxpool.Pool
	attachments *activities.Store
	deals       *deals.Store
}

// NewExtractionAccept wires the engine over the shared pool.
func NewExtractionAccept(pool *pgxpool.Pool) *ExtractionAccept {
	return &ExtractionAccept{
		pool:        pool,
		attachments: activities.NewStore(InstallationDB(pool)),
		deals:       deals.NewStore(InstallationDB(pool), DealsInstallation()),
	}
}

// Accept runs the full gate stack, then the write phase.
func (a *ExtractionAccept) Accept(ctx context.Context, attachmentID ids.UUID, req attachmentsapi.AcceptExtractionRequest) (attachmentsapi.AttachmentExtractionAcceptResponse, error) {
	var zero attachmentsapi.AttachmentExtractionAcceptResponse

	// The same parent-visibility gate as every other attachment op: an
	// invisible or missing parent answers 404, existence-hiding.
	att, err := a.attachments.GetAttachmentMeta(ctx, attachmentID)
	if err != nil {
		return zero, err
	}
	if att.EntityType != commonapi.AttachmentEntityTypeDeal {
		return zero, &UnsupportedEntityTypeError{EntityType: string(att.EntityType)}
	}
	// Deal-update authority gates the whole flow, before the extractor
	// runs or any validation answer discloses what the extraction grounds.
	// Row-scope visibility was the meta gate's (the parent walk), and the
	// deals store re-asserts it inside its own write transaction.
	if err := auth.Require(ctx, acceptDealEntity, principal.ActionUpdate); err != nil {
		return zero, err
	}
	if anyAcceptedFieldEdited(req) {
		// An edited field's note is the human's own authored activity
		// (captured_by human:<uid>), so their activity grant is part of the
		// gate stack — checked before the deal write, never discovered
		// after it committed.
		if err := auth.Require(ctx, "activity", principal.ActionCreate); err != nil {
			return zero, err
		}
	}
	// The STORED reading the caller NAMES (RD-AC-N-5). Two things are load-bearing
	// here. Re-reading the document would validate the human's choice against an
	// answer they were never shown — two readings of one document are not
	// guaranteed to agree, and the one that disagreed is what would land on the
	// deal, carrying an audit note quoting evidence nobody saw. And resolving
	// "the newest reading" instead of the named one would let a reading somebody
	// else started between the display and the click do the same thing more
	// quietly.
	readID, err := acceptedReadingID(req)
	if err != nil {
		return zero, err
	}
	read, err := a.attachments.GetExtractionRead(ctx, attachmentID, readID)
	if err != nil {
		return zero, err
	}
	// Only a deal-facts reading holds values a deal can take.
	if read.Question != activities.ExtractionQuestionDealFacts {
		return zero, &ExtractionAcceptError{
			Field: extractionIDField, Code: "not_deal_facts",
			Message: "extraction_id names a reading that was not read for deal facts",
		}
	}
	accepted, patch, err := buildExtractionAcceptPatch(req, groundedExtractionFields(read.Fields))
	if err != nil {
		return zero, err
	}

	// ONE partial update carries every accepted field. IfVersion stays
	// nil: the operation carries no If-Match, and the store's unguarded
	// mode is its own sanctioned shape (row-locked last-write-wins) — the
	// house spelling of poc-1's "version 0". The store re-checks
	// visibility and every deal invariant (money pair, INV-CLOSE-PAST)
	// inside its transaction; a refusal there rolls the whole write back
	// (deal AND notes — same tx) before any note exists.
	dealID := ids.From[ids.DealKind](ids.UUID(att.EntityId))
	// Where a custom-field catalog read would belong if this path needed one:
	// above the transaction, never inside it — the read opens one of its own,
	// and the write below holds a connection for as long as the deal update and
	// every per-field note take. It needs none. setAcceptedDealField's switch
	// refuses a cf_* key outright, so the patch carries core columns only, and
	// the audit image is the patch rather than the row — an unwired catalog
	// widens no diff and drops no value here.
	active, err := a.deals.ActiveDealColumns(ctx)
	if err != nil {
		return zero, err
	}
	err = database.WithTx(ctx, a.pool, func(tx pgx.Tx) error {
		if err := a.deals.ApplyDealUpdateTx(ctx, tx, dealID, patch, active); err != nil {
			return err
		}
		return a.auditAcceptedFieldsTx(ctx, tx, ids.UUID(att.EntityId), accepted)
	})
	if err != nil {
		return zero, err
	}

	out := attachmentsapi.AttachmentExtractionAcceptResponse{
		DealId:   att.EntityId,
		Accepted: make([]attachmentsapi.AcceptedExtractionField, 0, len(accepted)),
	}
	for _, f := range accepted {
		out.Accepted = append(out.Accepted, attachmentsapi.AcceptedExtractionField{
			Field:      f.Field,
			Value:      f.Value,
			Provenance: f.Provenance,
		})
	}
	return out, nil
}

// auditAcceptedFieldsTx writes one timeline note per accepted field, linked to
// the deal, in the deal update's own transaction.
func (a *ExtractionAccept) auditAcceptedFieldsTx(ctx context.Context, tx pgx.Tx, dealID ids.UUID, accepted []acceptedExtractionField) error {
	human, ok := principal.Actor(ctx)
	if !ok {
		return errors.New("compose: extraction accept reached the audit step without an acting principal")
	}
	execCtx := principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalSystem, ID: extractionNoteActor, UserID: human.UserID, OnBehalfOf: human.UserID,
	})
	var err error
	for _, f := range accepted {
		noteCtx := execCtx
		if f.Edited {
			noteCtx = ctx
		}
		subject := fmt.Sprintf(systemtext.Copy("extraction.accepted", textlang.English), f.Field)
		body := f.SourceQuote
		_, _, err = a.attachments.LogActivityTx(noteCtx, tx, activities.LogActivityInput{
			SystemText: &systemtext.Message{Subject: systemtext.Sentence("extraction.accepted", systemtext.Text(f.Field)), Body: systemtext.Prose(systemtext.Quote, "")},
			Kind:       string(commonapi.ActivityKindNote),
			Subject:    &subject,
			Body:       &body,
			Links:      []activities.ActivityLinkInput{{EntityType: acceptDealEntity, EntityID: dealID}},
			Source:     extractionAcceptSource,
		})
		if err != nil {
			return fmt.Errorf("audit note for accepted field %s: %w", f.Field, err)
		}
	}
	return nil
}

// acceptedReadingID names an omitted extraction_id instead of letting it
// through as the zero UUID.
func acceptedReadingID(req attachmentsapi.AcceptExtractionRequest) (ids.UUID, error) {
	id := ids.UUID(req.ExtractionId)
	if id == (ids.UUID{}) {
		return ids.UUID{}, &ExtractionAcceptError{
			Field: extractionIDField, Code: refusalRequired,
			Message: "extraction_id must name the reading these values were read from",
		}
	}
	return id, nil
}

// acceptedExtractionField is one validated field on its way onto the
// deal, carrying everything the note and the response need.
type acceptedExtractionField struct {
	Field       string
	Value       string
	SourceQuote string
	Provenance  attachmentsapi.AcceptedExtractionFieldProvenance
	Edited      bool
}

// groundedExtractionFields indexes the extractor's grounded fields by
// name. Omitted entries stay out: they carry no value to accept, so a key
// naming one refuses as not_grounded exactly like a key never extracted.
func groundedExtractionFields(fields []extraction.ExtractedField) map[string]extraction.ExtractedField {
	grounded := make(map[string]extraction.ExtractedField, len(fields))
	for _, f := range fields {
		if !f.Omitted {
			grounded[f.Field] = f
		}
	}
	return grounded
}

// A refused key must leave every other field unchanged.
func buildExtractionAcceptPatch(req attachmentsapi.AcceptExtractionRequest, grounded map[string]extraction.ExtractedField) ([]acceptedExtractionField, deals.UpdateDealInput, error) {
	if len(req.FieldKeys) == 0 {
		return nil, deals.UpdateDealInput{}, &ExtractionAcceptError{
			Field: "field_keys", Code: refusalRequired,
			Message: "field_keys must name at least one grounded field",
		}
	}
	var patch deals.UpdateDealInput
	accepted := make([]acceptedExtractionField, 0, len(req.FieldKeys))
	seen := make(map[string]bool, len(req.FieldKeys))
	for i, key := range req.FieldKeys {
		if seen[key] {
			continue
		}
		seen[key] = true
		g, ok := grounded[key]
		if !ok {
			return nil, deals.UpdateDealInput{}, &ExtractionAcceptError{
				Field: fmt.Sprintf("field_keys[%d]", i), Code: "not_grounded",
				Message: key + " is not grounded in this attachment's extraction; only evidence-backed fields can be accepted",
			}
		}
		field := acceptedExtractionField{
			Field:       key,
			Value:       g.Value,
			SourceQuote: g.SourceQuote,
			Provenance:  attachmentsapi.AcceptedExtractionFieldProvenanceAiExtracted,
		}
		if req.Edits != nil {
			if raw, edited := (*req.Edits)[key]; edited {
				value, err := editedFieldValue(key, raw)
				if err != nil {
					return nil, deals.UpdateDealInput{}, err
				}
				field.Value = value
				field.Provenance = attachmentsapi.AcceptedExtractionFieldProvenanceHuman
				field.Edited = true
			}
		}
		if err := setAcceptedDealField(&patch, i, field); err != nil {
			return nil, deals.UpdateDealInput{}, err
		}
		accepted = append(accepted, field)
	}
	if err := refuseUnpairedAmount(seen); err != nil {
		return nil, deals.UpdateDealInput{}, err
	}
	return accepted, patch, nil
}

// refuseUnpairedAmount keeps the two halves of a money figure together on the
// way onto the deal, exactly as the reading kept them together on the way out.
// Currency fixes the scale of a minor-unit amount. Applying a euro figure to a yen
// deal without its currency would silently multiply the price by a hundred.
func refuseUnpairedAmount(seen map[string]bool) error {
	if seen[acceptFieldAmountMinor] == seen[acceptFieldCurrency] {
		return nil
	}
	missing, present := acceptFieldCurrency, acceptFieldAmountMinor
	if seen[acceptFieldCurrency] {
		missing, present = acceptFieldAmountMinor, acceptFieldCurrency
	}
	return &ExtractionAcceptError{
		Field: "field_keys", Code: "amount_currency_pair",
		Message: "accepting " + present + " without " + missing +
			" would scale a figure by a currency this reading did not ground; accept both or neither",
	}
}

// setAcceptedDealField coerces one accepted value onto its UpdateDealInput
// slot.
func setAcceptedDealField(patch *deals.UpdateDealInput, position int, field acceptedExtractionField) error {
	switch field.Field {
	case acceptFieldName:
		name := field.Value
		patch.Name = &name
	case acceptFieldAmountMinor:
		amount, err := strconv.ParseInt(field.Value, 10, 64)
		if err != nil {
			return &ExtractionAcceptError{
				Field: fmt.Sprintf("field_keys[%d]", position), Code: "invalid_integer",
				Message: "amount_minor must be an integer amount in minor units",
			}
		}
		patch.AmountMinor = &amount
	case acceptFieldCurrency:
		// values.RequireAssignableCurrency is the one spelling of a settable ISO-4217 code; its ParseError already
		// carries the field and machine code the wire mapping expects.
		if err := values.RequireAssignableCurrency(field.Value); err != nil {
			return err
		}
		currency := field.Value
		patch.Currency = &currency
	case documentMonths, documentBilling:
		value, ok := coerceDocumentValue(field.Field, field.Value)
		if !ok {
			return &ExtractionAcceptError{Field: field.Field, Code: "invalid_billing", Message: "Choose a whole number of months and one-time or monthly billing."}
		}
		if field.Field == documentMonths {
			months, err := strconv.Atoi(value)
			if err != nil {
				return err
			}
			patch.BillingMonths = &months
		} else {
			patch.BillingModel = &value
		}
	case documentStart, acceptFieldExpectedClose:
		day, err := time.Parse("2006-01-02", field.Value)
		if err != nil || !datasource.InstantInRange(day) {
			return &ExtractionAcceptError{
				Field: fmt.Sprintf("field_keys[%d]", position), Code: "invalid_date", Message: field.Field + " must be a YYYY-MM-DD calendar date",
			}
		}
		if field.Field == documentStart {
			patch.WorkStartsOn = &day
		} else {
			patch.ExpectedClose = &day
		}
	default:
		return &ExtractionAcceptError{
			Field: fmt.Sprintf("field_keys[%d]", position), Code: "not_deal_writable",
			Message: field.Field + " is not a field an extraction may write onto a deal",
		}
	}
	return nil
}

// editedFieldValue narrows one edits value (additionalProperties: true on
// the wire) to the string every extraction value is: a JSON string rides
// as-is, a JSON number is formatted (an amount edit arrives as a number
// naturally); anything else cannot name a deal scalar.
//
//craft:ignore naked-any the edits map is the contract's additionalProperties seam; this function is the narrowing point
func editedFieldValue(key string, raw any) (string, error) {
	switch v := raw.(type) {
	case string:
		return v, nil
	case float64:
		// A JSON number decodes into a float64, which stops representing
		// consecutive integers past 2^53: 9007199254740993 arrives as
		// ...992 and formats into a perfectly valid, silently wrong amount.
		// Money is the one field this path writes, so an edit that cannot
		// survive the decode is refused rather than rounded — and the message
		// names the way through, which is to send it as a string.
		if v != math.Trunc(v) || math.Abs(v) > maxExactJSONInteger {
			return "", &ExtractionAcceptError{
				Field: "edits." + key, Code: "invalid_edit_value",
				Message: "an edited number must be a whole number this size can carry exactly; send a larger one as a string",
			}
		}
		return strconv.FormatFloat(v, 'f', -1, 64), nil
	default:
		return "", &ExtractionAcceptError{
			Field: "edits." + key, Code: "invalid_edit_value",
			Message: "an edited value must be a string or a number",
		}
	}
}

// maxExactJSONInteger is the largest integer a float64 — and therefore a JSON
// number — represents without a neighbour rounding onto it.
const maxExactJSONInteger = 1 << 53

// anyAcceptedFieldEdited reports whether any requested key carries an
// edit — those notes are the human's own authored activities, so their
// activity grant joins the gate stack.
func anyAcceptedFieldEdited(req attachmentsapi.AcceptExtractionRequest) bool {
	if req.Edits == nil {
		return false
	}
	for _, key := range req.FieldKeys {
		if _, ok := (*req.Edits)[key]; ok {
			return true
		}
	}
	return false
}
