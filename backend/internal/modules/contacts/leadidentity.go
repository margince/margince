// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// A lead's exact identity keys and what a create does when one is already
// claimed. ADR-0008 keeps leads out of contact matching, so these keys — a live
// email address and a LinkedIn profile URL — are the whole of lead dedupe, and
// each refusal is the 409 contract with the incumbent's id.
//
// The QUESTION is storekit's (LiveLeadByEmail / LiveLeadByLinkedInURL), shared
// with the captured-lead write shape in the capture module; only the ANSWER
// differs between the two, and it lives here.

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// DuplicateLeadError carries the live lead already holding an email
// (uq_lead_email_dedupe → 409, features/01 §6.2).
type DuplicateLeadError struct {
	Email      string
	ExistingID ids.LeadID
}

func (e *DuplicateLeadError) Error() string { return "lead with email " + e.Email + " already exists" }

// Is maps the claim onto the shared conflict sentinel, so every caller that
// only cares that the create was refused keeps working unchanged.
func (e *DuplicateLeadError) Is(target error) bool { return target == apperrors.ErrConflict }

// DuplicateLeadLinkedInError is the same 409 contract on the LinkedIn key
// (E12.11): one profile URL, one lead.
type DuplicateLeadLinkedInError struct {
	URL        string
	ExistingID ids.LeadID
}

func (e *DuplicateLeadLinkedInError) Error() string {
	return "lead with linkedin url " + e.URL + " already exists"
}

// Is maps the claim onto the shared conflict sentinel, so every caller that
// only cares that the create was refused keeps working unchanged.
func (e *DuplicateLeadLinkedInError) Is(target error) bool { return target == apperrors.ErrConflict }

// ensureLeadEmailUnclaimed answers the live-email dedupe probe with the
// contract's 409, disclosing the existing id only when the caller could
// read that row.
func ensureLeadEmailUnclaimed(ctx context.Context, tx pgx.Tx, email *string) error {
	if email == nil {
		return nil
	}
	existing, found, err := storekit.LiveLeadByEmail(ctx, tx, *email, nil)
	if err != nil || !found {
		return err
	}
	named, err := nameableLead(ctx, tx, existing)
	if err != nil {
		return err
	}
	return &DuplicateLeadError{Email: *email, ExistingID: named}
}

// lockLeadLinkedInIdentity takes the LinkedIn write identity BEFORE either
// probe reads.
//
// The LinkedIn key has no unique index to fall back on — idx_lead_linkedin is
// deliberately non-UNIQUE, because a workspace may already hold duplicates from
// before this refusal existed and merging those is a human decision — so the
// advisory lock is the whole race guard, not a nicety.
//
// Only this key is locked; the email key needs no lock because
// uq_lead_email_dedupe decides its race and leadUniqueViolation maps the
// violation back to the same 409. The lock is still taken before BOTH probes:
// two creates sharing an address AND a profile would otherwise interleave
// between the two probes and each report whichever key it happened to lose,
// answering `duplicate_email` on one run and `duplicate_linkedin_url` on the
// next.
func lockLeadLinkedInIdentity(ctx context.Context, tx pgx.Tx, url *string) error {
	if url == nil {
		return nil
	}
	return storekit.LockWriteIdentity(ctx, tx, "lead_linkedin", *url)
}

// ensureLeadLinkedInUnclaimed is the same refusal on the OTHER exact key a
// lead carries. A profile URL names one human as firmly as an address does,
// and the probe that answers it existed while nothing called it — so two
// imports of the same contact under different addresses each minted a lead.
func ensureLeadLinkedInUnclaimed(ctx context.Context, tx pgx.Tx, url *string) error {
	if url == nil {
		return nil
	}
	existing, found, err := storekit.LiveLeadByLinkedInURL(ctx, tx, *url, nil)
	if err != nil || !found {
		return err
	}
	named, err := nameableLead(ctx, tx, existing)
	if err != nil {
		return err
	}
	return &DuplicateLeadLinkedInError{URL: *url, ExistingID: named}
}

// nameableLead is the lead a duplicate refusal may name: the incumbent when the
// caller could read it, and the zero id otherwise, so the 409 never discloses a
// lead outside their sight. It decides nothing about the row being written.
func nameableLead(ctx context.Context, tx pgx.Tx, existing ids.LeadID) (ids.LeadID, error) {
	visible, err := auth.VisibleTo(ctx, tx, "lead", existing.UUID)
	if err != nil || !visible {
		return ids.LeadID{}, err
	}
	return existing, nil
}

// workedFromContact is the contact a lead row was worked from, or nil. Read off
// the row: the wire lead withholds a contact its reader cannot open, and the
// writers that need the link must see it either way.
func workedFromContact(ctx context.Context, tx pgx.Tx, leadID ids.LeadID) (*ids.ContactID, error) {
	var contact *ids.ContactID
	if err := tx.QueryRow(ctx, `SELECT from_contact_id FROM lead WHERE id = $1`, leadID).Scan(&contact); err != nil {
		return nil, fmt.Errorf("read the contact a lead was worked from: %w", err)
	}
	return contact, nil
}

// refuseErasedLeadEmail asks the erasure list about an address the update
// gives the lead. The address it already holds is not asked about again.
func refuseErasedLeadEmail(ctx context.Context, tx pgx.Tx, current commonapi.Lead, in UpdateLeadInput) error {
	if in.Email == nil {
		return nil
	}
	if current.Email != nil && strings.EqualFold(string(*current.Email), strings.TrimSpace(*in.Email)) {
		return nil
	}
	return storekit.RefuseErasedEmail(ctx, tx, leadEmailColumn, *in.Email)
}

// hasLeadIdentity reports whether a lead names someone: a row with none of
// these fields could never be recognised, worked or matched.
func hasLeadIdentity(in CreateLeadInput) bool {
	for _, field := range []*string{in.FullName, in.Email, in.Phone, in.LinkedInURL, in.CompanyName} {
		if field != nil && strings.TrimSpace(*field) != "" {
			return true
		}
	}
	return false
}
