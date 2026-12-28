// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// What the EU register said about a company's VAT ID, and the receipt for
// having asked.
//
// The profile field holds the number a page stated. This holds what happened
// when somebody checked it: the answer, the date, and — when the installation
// consulted under its own VAT number — the consultation number VIES issues as
// proof. That receipt is the whole reason the check is stored rather than
// performed and forgotten: it is what a business shows to say it verified its
// counterpart before treating a supply as intra-community.
//
// One row per company, replaced on re-check. The history of checks is the audit
// log's, which every write here also writes.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// VatCheckStatus is what the register answered.
type VatCheckStatus string

// The three things a consultation can conclude. Valid and invalid are answers
// ABOUT the number; unavailable is the register declining to answer, and is a
// fact about the lookup rather than about the company.
const (
	VatCheckValid       VatCheckStatus = "valid"
	VatCheckInvalid     VatCheckStatus = "invalid"
	VatCheckUnavailable VatCheckStatus = "unavailable"
)

// The audit-image keys for a VAT check. The before and after images must
// describe the same shape, or a reader diffing them sees changes that did not
// happen — so both build from these constants rather than from literals.
const (
	auditKeyVatNumber          = "vat_number"
	auditKeyVatStatus          = "vat_status"
	auditKeyVatConsultationNum = "vat_consultation_number"
	auditKeyVatRegisteredName  = "vat_registered_name"
	// The address and the date belong in the image for the same reason the
	// receipt does: the row keeps only the CURRENT consultation, so what a
	// re-check overwrote is reconstructable from the audit trail or from
	// nowhere. A receipt without the date it was issued proves nothing.
	auditKeyVatRegisteredAddr = "vat_registered_address"
	auditKeyVatCheckedAt      = "vat_checked_at"
	// The key that tells a contact's request apart from the consultation it
	// caused. Both rows name the same company and the same number; only
	// this says which one was somebody pressing a button.
	auditKeyVatRequested = "vat_requested"
)

// VatCheck is one company's current VAT standing.
type VatCheck struct {
	CompanyID ids.CompanyID
	// Number is the VAT ID AS CONSULTED. It is kept beside the answer because a
	// profile field edited afterwards must not silently inherit this proof: a
	// receipt names the number it was issued for.
	Number string
	Status VatCheckStatus
	// ConsultationNumber is VIES's receipt, empty when it issued none.
	ConsultationNumber string
	RegisteredName     string
	RegisteredAddress  string
	CheckedAt          time.Time
	// RecordedAt is when THIS INSTALLATION wrote the row, on its own clock.
	// Separate from CheckedAt because VIES answers with a date and no time, so
	// two consultations on one day carry the same CheckedAt: anything asking
	// "has a new answer landed" has to read this one or it never sees a
	// same-day re-check.
	RecordedAt time.Time
}

// ErrVatCheckNotRecorded says this company's VAT ID has never been consulted.
// Distinct from a check that came back invalid: one is an absence of evidence,
// the other is evidence.
var ErrVatCheckNotRecorded = errors.New("contacts: no VAT check is recorded for this company")

// ErrNoVatNumberStated says there is nothing to consult about. It is separate
// from ErrVatCheckNotRecorded because they ask different things of the reader:
// one has never been checked and can be, this one has no number to check and
// needs somebody to type one. Both answer 404, and a client that showed the
// same sentence for both would send a contact to look for a button that is not
// the one they need.
var ErrNoVatNumberStated = errors.New("contacts: this company states no VAT number")

// ErrNoVatRegisterConfigured says this deployment consults nothing, so there is
// no button for an operator to press twice — the thing to change is the
// installation's configuration, not the record.
var ErrNoVatRegisterConfigured = errors.New("contacts: this installation consults no VAT register")

// VatCheckEnqueue hands the consultation to whatever runs jobs, inside the
// caller's transaction.
//
// Nil-safe by contract: a deployment that checks no VAT numbers passes nil, the
// number still writes, and no job is queued. Same shape as GeocodeEnqueue, and
// for the same reason — the number is what the page stated; the verification is
// what this installation can offer.
//
// requested distinguishes a consultation a CONTACT asked for from one a write
// earned. Both queue the same job on the same shared rate; they differ in what
// the worker does when the stored answer already names this number — a write
// leaves it alone, a contact's request asks again.
type VatCheckEnqueue func(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, requested bool) error

// enqueueVatCheck queues the consultation a VAT-number write earns, on the
// caller's transaction so the job and the number commit together.
func (s *Store) enqueueVatCheck(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID) error {
	if s.vatCheckEnqueue == nil {
		return nil
	}
	return s.vatCheckEnqueue(ctx, tx, companyID, false)
}

// vatRecheckCooldown is how long a contact's request stands as the answer before
// another one is worth spending.
//
// The register is a shared public service and the installation consults it on
// one worker: a button with no floor under it is how an installation gets
// blocked for everybody. Short enough that a rep who has just fixed a number at
// the registry can act on it within a coffee, long enough that a double-click or
// an impatient second press costs nothing.
const vatRecheckCooldown = 5 * time.Minute

// RequestVatCheck queues the consultation a contact asked for.
//
// The two refusals are different facts and stay apart: a company that states no
// number has nothing to consult (ErrVatCheckNotRecorded, so the reader is told
// to enter one), and a company consulted moments ago is being asked too often
// (ErrBudgetExceeded → 429, so the reader is told to wait rather than that
// something is wrong).
func (s *Store) RequestVatCheck(ctx context.Context, companyID ids.CompanyID) error {
	// A consultation spends the installation's shared rate and writes a receipt
	// onto the record, so it takes the same authority as any other change to
	// that record rather than mere read access.
	if err := auth.Require(ctx, entityCompany, principal.ActionUpdate); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureWritableLive(ctx, tx, entityCompany, companyID.UUID); err != nil {
			return err
		}
		var number string
		var tooSoon bool
		// The floor is measured against UPDATED_AT, not checked_at, and the two
		// are different clocks on purpose. checked_at is the REGISTER's date,
		// because that is what the receipt attests to — and VIES answers with a
		// date, no time, which parses to midnight. A cooldown on that column
		// would expire at 00:05 on the day of the check and admit every request
		// for the rest of it. updated_at is when this installation wrote the
		// row, stamped by the same Postgres clock this compares against, so a
		// drifted container clock cannot move the floor either.
		const read = `
			SELECT btrim(f.value),
			       c.updated_at IS NOT NULL AND c.updated_at > now() - $2::interval
			  FROM company_profile_field f
			  LEFT JOIN company_vat_check c ON c.company_id = f.company_id
			 WHERE f.company_id = $1 AND f.field = 'register_vat'`
		err := tx.QueryRow(ctx, read, companyID.UUID, vatRecheckCooldown.String()).Scan(&number, &tooSoon)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && number == "") {
			return ErrNoVatNumberStated
		}
		if err != nil {
			return fmt.Errorf("contacts: reading the VAT number to request a check for: %w", err)
		}
		if tooSoon {
			return fmt.Errorf(
				"this number was consulted less than %s ago: %w",
				vatRecheckCooldown, apperrors.ErrBudgetExceeded)
		}
		if s.vatCheckEnqueue == nil {
			// This deployment consults no register. Refusing is what keeps the
			// button honest: queueing into a lane nothing reads would answer the
			// reader with a promise the installation cannot keep.
			return ErrNoVatRegisterConfigured
		}
		if err := s.vatCheckEnqueue(ctx, tx, companyID, true); err != nil {
			return err
		}
		// WHO asked is recorded here, because it is recordable nowhere else.
		// The worker runs under a confined system principal — it must, since it
		// reaches rows on nobody's behalf — so the receipt it later writes says
		// system:vatcheck whatever prompted it. Without this row, "a contact
		// spent a consultation on this company" is answerable from nothing.
		//
		// AuditEvent rather than Audit: a request is an occurrence, not a
		// change to a prior state, and Audit refuses an update carrying no
		// before-image. No event follows it — the record has not changed yet,
		// and announcing a question as a change would tell every subscriber
		// something happened that has not.
		_, err = storekit.AuditEvent(ctx, tx, "update", entityCompany, companyID.UUID,
			map[string]any{auditKeyVatNumber: number, auditKeyVatRequested: true})
		return err
	})
}

// statesAVatNumber reports whether an accepted set of read-back fields carries
// a VAT ID with a value — the condition that earns a consultation.
func statesAVatNumber(fields []ColdStartFieldInput) bool {
	for _, f := range fields {
		if f.Field == fieldRegisterVat && strings.TrimSpace(f.Value) != "" {
			return true
		}
	}
	return false
}

// VatNumberForCheck answers the number this company states, and whether asking
// about it is worth a consultation.
//
// ok is false when the company states no number, or when the number it states
// has already been consulted — the worker does not need to tell those apart,
// because both mean "do not ask". A CORRECTED number is worth asking about
// again: the stored check names the number it was issued for, so a number that
// no longer matches it has never been checked.
func (s *Store) VatNumberForCheck(ctx context.Context, company ids.CompanyID) (string, bool, error) {
	if err := auth.Require(ctx, entityCompany, principal.ActionRead); err != nil {
		return "", false, err
	}
	var number string
	var worth bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureVisible(ctx, tx, entityCompany, company.UUID); err != nil {
			return err
		}
		// Worth asking when the number has never been consulted, when it has
		// CHANGED since it was, or when the last consultation got no answer.
		//
		// The comparison is on the trimmed value, because that is what was
		// consulted: an extracted field holding " DE123456789 " is the same
		// number as the stored one, and treating it as different would spend
		// another consultation on every enqueue forever.
		//
		// An `unavailable` row is a register that declined, not a verdict, so
		// it must not silence the number for good — a later read asks again.
		// A verdict that has gone stale is a different question, and one this
		// lane deliberately does not answer: nothing re-reads a website on a
		// schedule either.
		const read = `
			SELECT f.value,
			       c.company_id IS NULL
			       OR btrim(c.vat_number) IS DISTINCT FROM btrim(f.value)
			       OR c.status = 'unavailable'
			  FROM company_profile_field f
			  LEFT JOIN company_vat_check c ON c.company_id = f.company_id
			 WHERE f.company_id = $1 AND f.field = 'register_vat'`
		err := tx.QueryRow(ctx, read, company.UUID).Scan(&number, &worth)
		if errors.Is(err, pgx.ErrNoRows) {
			// The company states no VAT number. Not an error: most do not.
			return nil
		}
		return err
	})
	if err != nil {
		return "", false, fmt.Errorf("contacts: reading the VAT number to check: %w", err)
	}
	return strings.TrimSpace(number), worth && strings.TrimSpace(number) != "", nil
}

// RequesterVatNumber answers this installation's own VAT ID, the number a
// register consultation is made under. It is empty when no user or their agent
// has stated or confirmed one. A number only the website reader proposed is not
// this installation's legal identity. Asking under a wrong one would file
// somebody else's name on the receipt.
func (s *Store) RequesterVatNumber(ctx context.Context) (string, error) {
	if err := auth.Require(ctx, entityCompany, principal.ActionRead); err != nil {
		return "", err
	}
	var number string
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var company ids.UUID
		err := tx.QueryRow(ctx, `
			SELECT f.company_id, btrim(f.value)
			  FROM company_profile_field f
			  JOIN company o ON o.id = f.company_id
			 WHERE o.is_anchor AND o.archived_at IS NULL
			   AND f.field = 'register_vat'
			   AND (f.source = 'human' OR f.verified_at IS NOT NULL
			        OR (f.source = 'agent' AND `+storekit.StampForAUserSQL("f.captured_by")+`))`).Scan(&company, &number)
		if errors.Is(err, pgx.ErrNoRows) {
			// No trusted number: the consultation still runs, without a receipt.
			return nil
		}
		if err != nil {
			return err
		}
		return auth.EnsureVisible(ctx, tx, entityCompany, company)
	})
	if err != nil {
		return "", fmt.Errorf("contacts: reading this installation's own VAT number: %w", err)
	}
	return number, nil
}

// RecordVatCheck stores what the register answered about a company's VAT ID.
//
// It is an UPDATE gate rather than a create: the row is a fact about the
// company, so writing it is changing the company's record and takes
// the same authority. A caller who may not write the company may not attach a
// verification to it either.
func (s *Store) RecordVatCheck(ctx context.Context, check VatCheck) error {
	if err := auth.Require(ctx, entityCompany, principal.ActionUpdate); err != nil {
		return err
	}
	number := strings.TrimSpace(check.Number)
	if number == "" {
		return errors.New("contacts: a VAT check names no number")
	}
	if check.Status != VatCheckValid && check.Status != VatCheckInvalid && check.Status != VatCheckUnavailable {
		return fmt.Errorf("contacts: %q is not a VAT check status", check.Status)
	}
	// A consultation number beside "the service did not answer" would be a
	// receipt for a check that did not happen. The schema refuses it too; this
	// says so in a sentence rather than as a constraint violation.
	if check.Status == VatCheckUnavailable && strings.TrimSpace(check.ConsultationNumber) != "" {
		return errors.New("contacts: an unavailable VAT lookup carries no consultation number")
	}

	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := ensureCompanyWritable(ctx, tx, check.CompanyID); err != nil {
			return err
		}
		before, err := readVatCheckTx(ctx, tx, check.CompanyID)
		if err != nil && !errors.Is(err, ErrVatCheckNotRecorded) {
			return err
		}
		// The authenticated principal, never anything the caller supplied: a
		// check run by the ingestion worker is the system's, one a rep asked
		// for is theirs, and the row must say which.
		writer, byErr := storekit.CapturedBy(ctx)
		if byErr != nil {
			return byErr
		}
		if err := upsertVatCheckTx(ctx, tx, check, writer); err != nil {
			return err
		}
		after := map[string]any{
			auditKeyVatNumber:          number,
			auditKeyVatStatus:          string(check.Status),
			auditKeyVatConsultationNum: check.ConsultationNumber,
			auditKeyVatRegisteredName:  check.RegisteredName,
			auditKeyVatRegisteredAddr:  check.RegisteredAddress,
			auditKeyVatCheckedAt:       check.CheckedAt,
		}
		// A first check REPLACES nothing: there was no answer, no receipt and
		// no register name. A later one moved all three, and says what they
		// were — which is the question a re-check raises, because a number that
		// was valid and now is not is the finding.
		// Two doors, and they are not interchangeable: Audit refuses a nil
		// before-image outright, because an update claiming to have moved
		// something from nowhere is the shape that hides a lost prior state.
		var auditID ids.UUID
		var auditErr error
		if prior := vatCheckPriorImage(before, errors.Is(err, ErrVatCheckNotRecorded)); prior == nil {
			auditID, auditErr = storekit.AuditEvent(ctx, tx, "update", entityCompany,
				check.CompanyID.UUID, after)
		} else {
			auditID, auditErr = storekit.Audit(ctx, tx, "update", entityCompany,
				check.CompanyID.UUID, prior, after)
		}
		if auditErr != nil {
			return auditErr
		}
		// The company now says something it did not before — whether its
		// stated VAT ID is real — so the fact is announced like any other
		// change to the record, under the verb the closed catalog already has
		// for it. A subscriber that mirrors companies needs to learn a number
		// went bad exactly as much as it needs to learn a name changed.
		//
		// The VERDICT travels and the receipt does not. A subscriber acts on
		// whether the number is real; the consultation number is evidence this
		// installation holds for its own filings, and putting it on the bus
		// would copy it to every mirror that ever subscribed.
		return storekit.EmitEvent(ctx, tx, auditID, check.CompanyID.UUID,
			eventsapi.PublicEventCompanyUpdated{
				ChangedFields: map[string]any{auditKeyVatStatus: string(check.Status)},
			})
	})
}

// vatCheckPriorImage is what the audit row records this check as having
// replaced, or nil when it replaced nothing.
//
// A first consultation moved nothing: there was no verdict, no receipt and no
// register name. A later one moved all three, and what they WERE is the
// question a re-check raises — a number that was valid and now is not is the
// finding this lane exists for.
//
//craft:ignore naked-any an audit image is jsonb, and storekit.Audit takes exactly this shape
func vatCheckPriorImage(before VatCheck, first bool) map[string]any {
	if first {
		return nil
	}
	return map[string]any{
		auditKeyVatNumber:          before.Number,
		auditKeyVatStatus:          string(before.Status),
		auditKeyVatConsultationNum: before.ConsultationNumber,
		auditKeyVatRegisteredName:  before.RegisteredName,
		auditKeyVatRegisteredAddr:  before.RegisteredAddress,
		auditKeyVatCheckedAt:       before.CheckedAt,
	}
}

// VatCheckFor reads a company's current VAT standing.
func (s *Store) VatCheckFor(ctx context.Context, company ids.CompanyID) (VatCheck, error) {
	if err := auth.Require(ctx, entityCompany, principal.ActionRead); err != nil {
		return VatCheck{}, err
	}
	var found VatCheck
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		// A read carries the row-scope gate: a company this caller cannot see
		// must not disclose its verification either, and 404 keeps existence
		// hidden.
		if err := auth.EnsureVisible(ctx, tx, entityCompany, company.UUID); err != nil {
			return err
		}
		var readErr error
		found, readErr = readVatCheckTx(ctx, tx, company)
		return readErr
	})
	return found, err
}

// upsertVatCheckTx writes the current standing, replacing any prior one.
func upsertVatCheckTx(ctx context.Context, tx pgx.Tx, check VatCheck, capturedBy string) error {
	const write = `
		INSERT INTO company_vat_check
		    (company_id, vat_number, status, consultation_number,
		     registered_name, registered_address, checked_at, captured_by)
		VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), $7, $8)
		ON CONFLICT (company_id) DO UPDATE SET
		    vat_number = EXCLUDED.vat_number,
		    status = EXCLUDED.status,
		    consultation_number = EXCLUDED.consultation_number,
		    registered_name = EXCLUDED.registered_name,
		    registered_address = EXCLUDED.registered_address,
		    checked_at = EXCLUDED.checked_at,
		    captured_by = EXCLUDED.captured_by,
		    version = company_vat_check.version + 1,
		    updated_at = now()`
	_, err := tx.Exec(ctx, write,
		check.CompanyID.UUID, strings.TrimSpace(check.Number), string(check.Status),
		strings.TrimSpace(check.ConsultationNumber), strings.TrimSpace(check.RegisteredName),
		strings.TrimSpace(check.RegisteredAddress), check.CheckedAt, capturedBy)
	if err != nil {
		return fmt.Errorf("contacts: recording the VAT check: %w", err)
	}
	return nil
}

// readVatCheckTx reads the standing on the caller's transaction.
func readVatCheckTx(ctx context.Context, tx pgx.Tx, company ids.CompanyID) (VatCheck, error) {
	const read = `
		SELECT vat_number, status, COALESCE(consultation_number, ''),
		       COALESCE(registered_name, ''), COALESCE(registered_address, ''),
		       checked_at, updated_at
		  FROM company_vat_check
		 WHERE company_id = $1`
	found := VatCheck{CompanyID: company}
	var status string
	err := tx.QueryRow(ctx, read, company.UUID).Scan(&found.Number, &status,
		&found.ConsultationNumber, &found.RegisteredName, &found.RegisteredAddress,
		&found.CheckedAt, &found.RecordedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return VatCheck{}, ErrVatCheckNotRecorded
	}
	if err != nil {
		return VatCheck{}, fmt.Errorf("contacts: reading the VAT check: %w", err)
	}
	found.Status = VatCheckStatus(status)
	return found, nil
}
