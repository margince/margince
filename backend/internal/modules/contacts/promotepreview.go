// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// PreviewLeadPromotion uses the promotion ladder and withholds contacts the caller cannot change.
func (s *Store) PreviewLeadPromotion(ctx context.Context, id ids.LeadID) (leadsapi.PromoteLeadPreview, error) {
	return s.PreviewLeadPromotionWithOptions(ctx, id, PromotionPreviewOptions{})
}

// PreviewLeadPromotionWithOptions withholds hidden matches and ineligible deal choices.
func (s *Store) PreviewLeadPromotionWithOptions(ctx context.Context, id ids.LeadID, options PromotionPreviewOptions) (leadsapi.PromoteLeadPreview, error) {
	if err := auth.Require(ctx, leadEntity, principal.ActionRead); err != nil {
		return leadsapi.PromoteLeadPreview{}, err
	}
	out := leadsapi.PromoteLeadPreview{Outcome: leadsapi.PromoteLeadPreviewOutcomePromoteLeadPreviewOutcomeCreate}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		active, err := s.activeColumnsIn(ctx, tx, contactEntity)
		if err != nil {
			return err
		}
		if err := auth.EnsureVisible(ctx, tx, leadEntity, id.UUID); err != nil {
			return err
		}
		// A decision read: the lead's core columns are what the ladder
		// consumes; custom columns play no part.
		lead, err := readLead(ctx, tx, id, storekit.IncludeArchived, nil)
		if err != nil {
			return fmt.Errorf("read lead before preview: %w", err)
		}
		if lead.Status == commonapi.LeadStatusPromoted {
			e := &AlreadyPromotedError{}
			if lead.PromotedContactId != nil {
				e.ContactID = ids.From[ids.ContactKind](ids.UUID(*lead.PromotedContactId))
			}
			return e
		}
		if lead.ArchivedAt != nil {
			// Disqualified: nothing promotion could do, so nothing to preview.
			return apperrors.ErrConflict
		}
		// The promotion refuses a lead nothing names, so the preview says so
		// too. Answering "will create" and then refusing the act is worse than
		// refusing outright, because the answer is what a human read and
		// agreed to before pressing the button.
		if leadIdentityName(lead) == "" {
			return &PromoteNeedsIdentityError{}
		}
		_, typed, _, err := s.promotionEmployer(ctx, tx, lead, false)
		if err != nil {
			return err
		}
		if typed != "" {
			out.TypedCompany = &typed
		}
		match, err := s.previewTarget(ctx, tx, lead)
		if err != nil {
			return err
		}
		if err := s.promotionDealsPreview(ctx, tx, lead, options, match, &out); err != nil {
			return err
		}
		return promotionContactMatch(ctx, tx, match, active, &out)
	})
	return out, err
}

// previewTarget is the read half of promoteTarget: the same candidate the
// promotion would resolve, through the same ladder, so the preview and the
// promotion cannot disagree about who the lead already is.
//
// Held by: TestTheLadderCandidateIsDerivedInOnePlace (backend/internal/modules/contacts/onederivation_test.go)
func (s *Store) previewTarget(ctx context.Context, tx pgx.Tx, lead commonapi.Lead) (ContactResolution, error) {
	candidate, err := s.leadContactCandidate(ctx, tx, lead)
	if err != nil {
		return ContactResolution{}, err
	}
	return DedupeContact(ctx, tx, candidate)
}

// leadIdentityName is what a lead is called, worked out once: its own name if
// it has one, otherwise the email address that is the only other thing naming
// it, and the empty string when it has neither.
//
// The promotion's identity guard and the ladder candidate both read it here.
// A guard that decides "this lead has an identity" one way while the candidate
// works the name out another way admits exactly the leads it meant to refuse:
// `FullName != nil` is true of a full_name that is PRESENT and EMPTY, which is
// not a name, and such a lead reaches the ladder carrying nothing to match on.
//
// The name is trimmed for the reason the address is (values.ParseEmail):
// padding is not identity, and a contact stored under a padded name is a contact
// the next search does not find.
func leadIdentityName(lead commonapi.Lead) string {
	if name := strings.TrimSpace(optional.OrEmpty(lead.FullName)); name != "" {
		return name
	}
	if lead.Email != nil {
		return string(*lead.Email)
	}
	return ""
}

// leadContactCandidate turns a lead into the candidate the §1.3 ladder matches
// on. The preview and the promotion take it from here rather than each
// assembling one, because "the same candidate" is a promise about the
// DERIVATION and not about the struct: two literals with the same fields still
// disagree when the names fed into them are worked out differently, and the
// preview would then name a contact the promotion does not land on.
//
// A lead reaching here can carry a full_name that is present and empty, which
// is not the same as absent — the identity check upstream refuses only a lead
// with neither field, so an empty name with no email survives it. The email is
// therefore read through its own nil check rather than on the strength of that
// check having passed.
func (s *Store) leadContactCandidate(ctx context.Context, tx pgx.Tx, lead commonapi.Lead) (ContactCandidate, error) {
	name := leadIdentityName(lead)
	var emails []string
	if lead.Email != nil {
		emails = []string{string(*lead.Email)}
	}
	consumerMail, err := s.consumerMailMatcher(ctx, tx)
	if err != nil {
		return ContactCandidate{}, err
	}
	// QueueNameCollisions, because a promotion creates. Exact adoption stays
	// the exact lane's alone: a review match never lands the lead on a contact.
	return ContactCandidate{FullName: name, Emails: emails, ConsumerMail: consumerMail, QueueNameCollisions: true}, nil
}

func promotionContactMatch(ctx context.Context, tx pgx.Tx, match ContactResolution, active []fieldcatalog.Column, out *leadsapi.PromoteLeadPreview) error {
	if match.Decision != DecisionExactCollision {
		return nil
	}
	out.Outcome = leadsapi.PromoteLeadPreviewOutcomePromoteLeadPreviewOutcomeMerge
	grantErr := auth.Require(ctx, contactEntity, principal.ActionRead)
	if grantErr != nil && !errors.Is(grantErr, apperrors.ErrPermissionDenied) {
		return grantErr
	}
	writable, err := auth.WritableBy(ctx, tx, contactEntity, match.ContactID.UUID)
	if err != nil {
		return err
	}
	if grantErr != nil || !writable {
		withheld := true
		out.ContactWithheld = &withheld
		return nil //nolint:nilerr // A withheld match is a valid preview, not a failed qualification.
	}
	contact, err := readContact(ctx, tx, match.ContactID, storekit.LiveOnly, active)
	if err != nil {
		return fmt.Errorf("read merge-target contact: %w", err)
	}
	out.Contact = &contact
	return nil
}
