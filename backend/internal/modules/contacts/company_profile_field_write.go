// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// ensureCompanyWritable is ensureCompanyReadable's write-side twin: same row-scope and
// existence hiding, plus the liveness the read deliberately does not require.
//
// The evidence of an archived company stays READABLE — that is the record of
// what was known when it was retired. Correcting it is a different act, and
// PATCH /companies/{id} refuses it. Both evidence writers gate here so the
// refusal does not depend on whether the corrected field happens to have a
// canonical column behind it.
func ensureCompanyWritable(ctx context.Context, tx pgx.Tx, id ids.CompanyID) error {
	return auth.EnsureWritableLive(ctx, tx, "company", id.UUID)
}

// canonicalCompanyColumn maps a profile field onto the company column that
// actually holds the value (ADR-0085 / A130). Where a mapping exists, THE
// COLUMN IS THE VALUE and the sidecar row is only its receipt — so a
// correction has to move both, or the header keeps showing what the user just
// corrected and the write is a lie about having been accepted (PO-AC-N-1).
//
// registered_address is deliberately absent: it is the registry address, a
// different fact from the operating address in the six address columns, and
// collapsing them was never intended. Everything else in the vocabulary has no
// column at all and lives only in the sidecar.
func canonicalCompanyColumn(field string) (string, bool) {
	switch field {
	case fieldDisplayName:
		return fieldDisplayName, true
	case fieldLegalName:
		return fieldLegalName, true
	case fieldIndustry:
		return fieldIndustry, true
	default:
		return "", false
	}
}

// Audit-image keys the two evidence sidecars share. A correction's before image
// is the machine's whole claim, so both sidecars write the same shape and each
// key is spelled once. auditKeySource, auditKeySourceURL and CompanySourceHuman
// already exist in company.go and are reused rather than respelled here.
const (
	auditKeyValue           = "value"
	auditKeyEvidenceSnippet = "evidence_snippet"
	auditKeyConfidence      = "confidence"
	auditKeyVerifiedAt      = "verified_at"
	auditKeyVerifiedBy      = "verified_by"
)

// evidenceRow is one sidecar row's before-image, and it is ONE type because a
// profile field and a fact carry the same claim: a value, who stands behind it,
// what the machine read to propose it, and whether a human has since agreed.
//
// They were two identical structs with two identical auditImage methods. The
// duplication was not merely repetitive — it let the two audit trails drift, and
// an audit trail that records a correction differently depending on which
// sidecar it touched is one nobody can query.
type evidenceRow struct {
	ID ids.UUID
	// Version is what an If-Match precondition is compared against. Read under
	// the row lock, which is what lets the comparison be a plain one: nothing
	// can move the version between this read and the patch, so the write needs
	// no CAS of its own to notice.
	Version         int64
	Value           string
	Source          string
	EvidenceSnippet *string
	SourceURL       *string
	Confidence      *float32
	VerifiedAt      *time.Time
	VerifiedBy      *ids.UUID
	// CapturedBy is WHO the row currently belongs to, and it is what the
	// enrichment upserts test (`captured_by NOT LIKE 'human:%'`) before they
	// overwrite a claim. A human verdict that moved `source` alone left this
	// naming the machine, so the next ordinary refresh reclaimed the row.
	CapturedBy string
	// Identity names WHICH claim this row was, in the sidecar's own terms — the
	// field a profile row holds, or the company, category, field and
	// value_key a fact is addressed by. Dead weight on a correction, whose row
	// survives to be looked up; load-bearing on a REMOVAL, where the audit
	// entry's entity_id is left pointing at a row that no longer exists.
	Identity map[string]any
}

// auditImage is the machine's whole claim, which is what a correction's BEFORE
// image has to be: the snippet, the source and the confidence survive the
// human's answer, so "what did it say before I fixed it" stays answerable
// (PO-AC-N-2).
func (r evidenceRow) auditImage() map[string]any {
	image := map[string]any{
		auditKeyValue: r.Value, auditKeySource: r.Source,
		auditKeyEvidenceSnippet: r.EvidenceSnippet, auditKeySourceURL: r.SourceURL,
		auditKeyConfidence: r.Confidence,
		auditKeyVerifiedAt: r.VerifiedAt, auditKeyVerifiedBy: r.VerifiedBy,
		auditKeyCapturedBy: r.CapturedBy,
	}
	// Merged rather than nested, so the claim's identity reads beside its value
	// exactly as every other before-image in this tree does. Load-bearing on a
	// REMOVAL: once the row is gone the audit entry's entity_id points at
	// nothing, and without this the trail cannot say what was taken away.
	maps.Copy(image, r.Identity)
	return image
}

// ProfileFieldWriteInput carries a correction. Value is nil for a confirmation,
// which is the same act without a value change (PO-AC-N-3).
type ProfileFieldWriteInput struct {
	Value     *string
	IfVersion *int64
}

// UpdateCompanyProfileField states or corrects a profile field's value.
//
// A field with no row yet is created by the same call — see
// readProfileFieldRowForWrite for why originating a claim is a human act and
// why the confirm verb does not share the behaviour.
func (s *Store) UpdateCompanyProfileField(
	ctx context.Context, companyID ids.CompanyID, field string, in ProfileFieldWriteInput,
) (companiesapi.CompanyProfileField, error) {
	if in.Value == nil {
		return companiesapi.CompanyProfileField{}, fmt.Errorf(
			"a correction carries a value; use the confirm operation to agree without changing one: %w",
			apperrors.ErrConflict)
	}
	return s.writeProfileField(ctx, companyID, field, in)
}

// ConfirmCompanyProfileField records that a human read the claim and
// agreed. No value moves; the field goes from extracted to confirmed.
func (s *Store) ConfirmCompanyProfileField(
	ctx context.Context, companyID ids.CompanyID, field string, in ProfileFieldWriteInput,
) (companiesapi.CompanyProfileField, error) {
	in.Value = nil
	return s.writeProfileField(ctx, companyID, field, in)
}

// writeProfileField is the one path both verbs take, so the provenance flip,
// the canonical-column write, the audit image and the event cannot diverge
// between correcting and confirming.
//
// Held by: TestBothProfileFieldVerbsWriteThroughTheOnePath (backend/internal/modules/contacts/profilefieldonepath_test.go)
func (s *Store) writeProfileField(
	ctx context.Context, companyID ids.CompanyID, field string, in ProfileFieldWriteInput,
) (companiesapi.CompanyProfileField, error) {
	w := evidenceWrite[companiesapi.CompanyProfileField]{
		entity:     "company_profile_field",
		archived:   storekit.NoArchiveColumn,
		changedKey: field,
		value:      in.Value,
		ifVersion:  in.IfVersion,
		locate: func(ctx context.Context, tx pgx.Tx) (ids.UUID, bool, error) {
			return locateProfileFieldRowForWrite(ctx, tx, companyID, field, in.Value)
		},
		readLocked: readProfileFieldRowLocked,
		readAfter: func(ctx context.Context, tx pgx.Tx) (companiesapi.CompanyProfileField, error) {
			return readProfileFieldWire(ctx, tx, companyID, field)
		},
	}
	// The half that makes the correction real: a field with a column on the
	// company moves there too, or the header goes on showing the value the
	// human just corrected.
	if column, canonical := canonicalCompanyColumn(field); canonical && in.Value != nil {
		w.canonical = func(ctx context.Context, tx pgx.Tx) error {
			if column != fieldDisplayName {
				return writeCanonicalCompanyColumn(ctx, tx, companyID, column, *in.Value)
			}
			name, err := httperr.RequireNonBlank(fieldDisplayName, *in.Value)
			if err != nil {
				return err
			}
			// Read under the name lock every renamer takes, so the installation
			// follows only a name that moved and a resent one refuses no one.
			if err := lockCompanyNameWrites(ctx, tx); err != nil {
				return err
			}
			var current string
			if err := tx.QueryRow(ctx, `SELECT display_name FROM company WHERE id = $1`,
				companyID).Scan(&current); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("contacts: reading company %s before its name correction: %w", companyID, err)
			}
			if current != name {
				if err := httperr.RequireWithin(fieldDisplayName, name, values.TextLabelCharacters); err != nil {
					return err
				}
			}
			if err := writeCanonicalCompanyColumn(ctx, tx, companyID, column, name); err != nil {
				return err
			}
			if current == name {
				return nil
			}
			return s.followAnchorNameTx(ctx, tx, companyID)
		}
	}
	// A VAT number that just changed has not been checked. The consultation is
	// QUEUED rather than made here — it reaches a service that may be slow or
	// refuse, and a correction must not wait on either — and it is queued in
	// the same transaction as the write, so a rolled-back correction leaves no
	// job asking about a number the record does not hold.
	//
	// It rides the canonical hook because that hook is simply "the other thing
	// this write owes, inside its transaction", and register_vat has no column
	// of its own to compete for it.
	if field == fieldRegisterVat && in.Value != nil {
		w.canonical = func(ctx context.Context, tx pgx.Tx) error {
			return s.enqueueVatCheck(ctx, tx, companyID)
		}
	}
	return writeEvidence(ctx, s, companyID, w)
}

// writeCanonicalCompanyColumn moves the value the sidecar was only describing.
//
// A correction here IS a company edit, so it owes the record everything
// UpdateCompany owes it — the same four obligations, or a correction
// becomes a back door that reaches the same columns with fewer rules:
//
//   - LIVE ONLY. PATCH /companies/{id} refuses an archived record; without
//     the same filter, correcting its display_name through the receipt would
//     rewrite a record the ordinary path says is gone.
//   - THE VERSION MOVES, so another editor holding the company's If-Match
//     is told the row changed under them. trg_company_updated does that
//     for any UPDATE on the row, which is why nothing here sets it.
//   - name_source = 'human', FOR A DISPLAY-NAME CORRECTION ONLY. A human naming
//     the company is the top of the provenance lattice (ADR-0072/A118), and
//     left unstamped the next enrichment run overwrites the correction as
//     though no one had made it. The column describes display_name's
//     provenance and nothing else, so a legal-name correction must not stamp
//     it: that would claim a human authored a display name nobody touched, and
//     PromoteCompanyNameTx (which promotes only while it still reads 'domain')
//     would refuse that company its real name forever. The rule is not local
//     to this writer: UpdateCompany stamps 'human' only when display_name
//     actually moved, and the cold-start create declines the value outright,
//     reserving it in its own comment for a human's naming.
//   - THE RENAME RECHECK RUNS. A new name can collide with an existing company,
//     and the duplicate queue only learns about it if this asks. Either name
//     can collide, so either name pays for it.
func writeCanonicalCompanyColumn(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, column, value string,
) error {
	// Two questions, and they are not one: which corrections write a NAME (both
	// of them, and each owes the lock and the re-check), and which correction
	// authors the name whose provenance name_source records (display_name
	// alone). One flag cannot answer both without stamping a provenance onto a
	// display name nobody touched.
	nameWrite := column == fieldDisplayName || column == fieldLegalName
	authoredDisplayName := column == fieldDisplayName
	if nameWrite {
		// Workspace-wide, and taken before the row write for the ordering rule
		// on lockCompanyNameWrites. Only a rename pays for it.
		if err := lockCompanyNameWrites(ctx, tx); err != nil {
			return err
		}
	}
	// The column name comes from canonicalCompanyColumn's closed switch, never from
	// caller input, so the interpolation cannot carry anything a request chose.
	// name_source rides the same statement rather than a second UPDATE: one
	// write, so the value and its provenance cannot land apart.
	nameSource := ""
	if authoredDisplayName {
		// Only when the name MOVES. Every right-hand side in an UPDATE sees the
		// old row, so this compares what is stored against what is being
		// written — no read, still one statement.
		//
		// Re-sending the same name is not authoring it, and 'human' is a door
		// that does not reopen: once the lattice reads human-authored no
		// automated source may correct the name again. A write that merely
		// echoed the name it read — an agent round-tripping a record, a form
		// resaving an untouched field — froze a provisional domain-derived name
		// for good, with nothing in the record saying a contact never chose it.
		nameSource = `, name_source = CASE WHEN display_name IS DISTINCT FROM $2
		                                   THEN 'human' ELSE name_source END`
	}
	tag, err := tx.Exec(ctx,
		`UPDATE company SET `+column+` = $2`+nameSource+`
		  WHERE id = $1 AND archived_at IS NULL`, companyID, value)
	if err != nil {
		return fmt.Errorf("write canonical company column: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.ErrNotFound
	}
	if !nameWrite {
		return nil
	}
	editor, err := storekit.CapturedBy(ctx)
	if err != nil {
		return err
	}
	return recheckCompanyNameForDuplicates(ctx, tx, companyID, editor)
}

// readProfileFieldRowForWrite locates the row a write is about to patch, and
// for a CORRECTION creates it first when the field has none.
//
// A correction is a contact stating what the company's VAT number or registry
// address IS, and most of this vocabulary is never proposed by a machine: a
// crawl reads a legal notice or it reads nothing, so a rep who knows the number
// had no way to record it and the field stayed empty forever. Creating here
// rather than in a second writer keeps one path: the same audit before-image,
// the same event, and the same canonical hook that queues the VAT consultation.
//
// A CONFIRMATION still reads 404 on an absent field, which is why this takes
// the value rather than a bare flag. Agreeing with a claim nobody made is not
// an act the product has, and inventing an empty row to agree with would record
// a human verdict on a value no one ever proposed.
func locateProfileFieldRowForWrite(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, field string, value *string,
) (ids.UUID, bool, error) {
	id, err := profileFieldRowID(ctx, tx, companyID, field)
	if !errors.Is(err, apperrors.ErrNotFound) || value == nil {
		return id, false, err
	}
	// A contact stating a fact for the first time is a human act, and only a
	// human's. An agent reaching this arm would MINT a legal-identity claim on
	// a company nothing was ever read about, and writeEvidence then stamps
	// verified_by with the user who granted the agent — a human verification of
	// a value that human never saw. Correcting a claim that already exists stays
	// open to an agent, because there the machine's proposal is what it answers.
	if err := requireHumanOrigination(ctx); err != nil {
		return ids.UUID{}, false, err
	}
	if err := insertHumanProfileField(ctx, tx, companyID, field); err != nil {
		return ids.UUID{}, false, err
	}
	created, err := profileFieldRowID(ctx, tx, companyID, field)
	return created, true, err
}

// profileFieldRowID names the row a write is about, and nothing else about it.
//
// Only the id, because a value read here would be read BEFORE the lock: the row
// can change between this statement and the patch, and a before-image taken
// from it would describe a state the write never replaced. What this resolves
// is the row's ADDRESS — (company_id, field) is unique — and the one race left
// is the row being deleted, which the lock answers with not-found.
func profileFieldRowID(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, field string,
) (ids.UUID, error) {
	var id ids.UUID
	err := tx.QueryRow(ctx,
		`SELECT id FROM company_profile_field WHERE company_id = $1 AND field = $2`,
		companyID, field).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.UUID{}, apperrors.ErrNotFound
	}
	if err != nil {
		return ids.UUID{}, fmt.Errorf("locate company profile field: %w", err)
	}
	return id, nil
}

// requireHumanOrigination refuses an agent the arm that creates a claim.
//
// The refusal is the pre-existing 404: before this change every write to an
// absent field answered not-found, so an agent sees exactly what it saw before
// and no route it relied on changed behaviour.
func requireHumanOrigination(ctx context.Context) error {
	actor, ok := principal.Actor(ctx)
	if !ok || !strings.HasPrefix(actor.ID, principal.HumanIDPrefix) {
		return apperrors.ErrNotFound
	}
	return nil
}

// insertHumanProfileField creates the empty row a first statement then fills.
//
// The value is deliberately NOT written here: writeEvidence's guarded patch is
// what sets it, so the created row travels the same audit and event path as any
// other write to this table. source='human' with no snippet is what satisfies
// company_profile_site_evidence, which binds only site_read rows.
//
// THIS IS NOT writeCompanyFields (companyform.go), which also upserts a human
// profile-field row, and the two stay apart deliberately. That one writes the
// INSTALLATION'S OWN company from its form: it sets confidence 1, deletes the
// row on an empty value, and writes no audit, event or canonical column, because
// the form owns the whole record and commits its own. This path writes a claim
// about SOMEONE ELSE'S company, where each field is separately evidenced and
// separately answerable, so it owes the audit before-image, the event and the
// VAT consultation that a form save does not.
func insertHumanProfileField(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, field string,
) error {
	capturedBy, err := storekit.CapturedBy(ctx)
	if err != nil {
		return err
	}
	// ON CONFLICT DO NOTHING because this write takes no lock that would order
	// two writers. auth.EnsureWritableLive checks scope and liveness, and
	// LockSubjectLive, which holds the company's row, is not on this path.
	// Two statements of the same empty field both reach the insert.
	// The loser would fail on the evidence key. DO NOTHING lets it fall through
	// to the re-read below and patch the row the winner created.
	//
	// NOT held by a test. TestRepsStatingTheSameFieldAtOnceAllSucceed drives
	// eight concurrent writers and passes with this clause removed, so it does
	// not prove the clause — the collision window is real but that test does not
	// reach it. Said plainly rather than left as a claim a reader would trust.
	if _, err := tx.Exec(ctx, `
		INSERT INTO field_provenance
		       (object_type, object_id, field_name, value, source, captured_by)
		VALUES ('company', $1, $2, '', 'human', $3)
		ON CONFLICT (object_type, object_id, field_name, value_key) WHERE value IS NOT NULL DO NOTHING`,
		companyID, field, capturedBy); err != nil {
		return fmt.Errorf("create company profile field: %w", err)
	}
	return nil
}

// readProfileFieldRowLocked reads the machine's whole claim, under the lock the
// writer already holds on this row. By id, because the lock is by id: looking
// the row up again by (company_id, field) would be reading a row the lock does
// not name.
func readProfileFieldRowLocked(ctx context.Context, tx pgx.Tx, id ids.UUID) (evidenceRow, error) {
	r := evidenceRow{ID: id}
	err := tx.QueryRow(ctx, `
		SELECT version, value, source, evidence_snippet, source_url, confidence, verified_at, verified_by, captured_by
		  FROM company_profile_field
		 WHERE id = $1`,
		id,
	).Scan(&r.Version, &r.Value, &r.Source, &r.EvidenceSnippet, &r.SourceURL, &r.Confidence,
		&r.VerifiedAt, &r.VerifiedBy, &r.CapturedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, apperrors.ErrNotFound
	}
	if err != nil {
		return r, fmt.Errorf("read company profile field: %w", err)
	}
	return r, nil
}

func readProfileFieldWire(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, field string,
) (companiesapi.CompanyProfileField, error) {
	var (
		pf           companiesapi.CompanyProfileField
		rowID        ids.UUID
		fieldV, srcV string
	)
	args := []any{companyID, field}
	citation, err := profileFieldCitationSQL(ctx, func(v any) int { args = append(args, v); return len(args) })
	if err != nil {
		return pf, err
	}
	err = tx.QueryRow(ctx, `
		SELECT f.id, f.field, f.value, f.source, f.captured_by, f.evidence_snippet,
		       f.source_url, f.confidence, f.retrieved_at, f.verified_at, f.verified_by,
		       f.updated_at, f.version, `+citation+`
		  FROM company_profile_field f
		  LEFT JOIN activity cited ON cited.id = f.source_activity_id
		 WHERE f.company_id = $1 AND f.field = $2`,
		args...,
	).Scan(&rowID, &fieldV, &pf.Value, &srcV, &pf.CapturedBy, &pf.EvidenceSnippet, &pf.SourceUrl,
		&pf.Confidence, &pf.RetrievedAt, &pf.VerifiedAt, &pf.VerifiedBy, &pf.UpdatedAt, &pf.Version,
		&pf.SourceActivityId, &pf.SourceOccurredAt, &pf.SourceOccurredPrecision)
	if err != nil {
		return pf, fmt.Errorf("re-read company profile field: %w", err)
	}
	// The row's own identity, on the write path as on the read path: a client
	// that just corrected a value holds the record a later sentence will cite,
	// and a response without it forces a second list read to find the id.
	id := openapi_types.UUID(rowID)
	pf.Id = &id
	pf.Field = companiesapi.CompanyProfileFieldField(fieldV)
	pf.Source = companiesapi.CompanyProfileFieldSource(srcV)
	return pf, nil
}
