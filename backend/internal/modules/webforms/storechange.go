// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webforms

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// UpdateInput carries the fields a form can change. Its sender cannot: a form
// that changes how it is admitted is a different form, with another address.
// Clear names the nullable fields the request set to null.
type UpdateInput struct {
	Name                 *string
	AllowedOrigins       *[]string
	SenderSecret         *string
	LeadOrigin           *string
	HandlingAutomationID *ids.UUID
	OwnerID              *ids.UUID
	ClaimTeamID          *ids.UUID
	ClaimantIDs          *[]ids.UUID
	ProductID            *ids.UUID
	FieldMap             *map[string]string
	ConsentRequired      *bool
	NotifyOwner          *bool
	ConsentPolicyVersion *string
	ConsentWording       *string
	PrivacyNotice        *string
	PrivacyNoticeURL     *string
	RedirectURL          *string
	SuccessMessage       *string
	State                *string
	Clear                []string
	IfVersion            *int64
}

// The web_form columns an update may clear, shared by the patch, the clear
// list and the audit image.
const (
	colLeadOrigin           = "lead_origin"
	colOwnerID              = "owner_id"
	colClaimTeamID          = "claim_team_id"
	colClaimantIDs          = "claimant_ids"
	colHandedOutUntil       = "handed_out_until"
	colHandlingAutomationID = "handling_automation_id"
	colHandlingCutoverAt    = "handling_cutover_at"
	colProductID            = "product_id"
	colConsentPolicyVersion = "consent_policy_version"
	colConsentWording       = "consent_wording"
	colPrivacyNotice        = "privacy_notice"
	colPrivacyNoticeURL     = "privacy_notice_url"
	colRedirectURL          = "redirect_url"
	colSuccessMessage       = "success_message"
)

func clearableColumns(f Form) map[string]storekit.Clearable {
	return map[string]storekit.Clearable{
		colLeadOrigin:           {Column: colLeadOrigin, Current: f.LeadOrigin},
		colOwnerID:              {Column: colOwnerID, Current: f.OwnerID},
		colClaimTeamID:          {Column: colClaimTeamID, Current: f.ClaimTeamID},
		colHandlingAutomationID: {Column: colHandlingAutomationID, Current: f.HandlingAutomationID},
		colProductID:            {Column: colProductID, Current: f.ProductID},
		colConsentPolicyVersion: {Column: colConsentPolicyVersion, Current: f.ConsentPolicyVersion},
		colConsentWording:       {Column: colConsentWording, Current: f.ConsentWording},
		colPrivacyNotice:        {Column: colPrivacyNotice, Current: f.PrivacyNotice},
		colPrivacyNoticeURL:     {Column: colPrivacyNoticeURL, Current: f.PrivacyNoticeURL},
		colRedirectURL:          {Column: colRedirectURL, Current: f.RedirectURL},
		colSuccessMessage:       {Column: colSuccessMessage, Current: f.SuccessMessage},
	}
}

// merged answers the form as it reads once this update applies. A rule that
// spans two fields is checked against that result, not against the patch.
func (in UpdateInput) merged(f Form) (Form, error) {
	if in.Name != nil {
		name, err := checkName(*in.Name)
		if err != nil {
			return Form{}, err
		}
		f.Name = name
	}
	if in.AllowedOrigins != nil {
		origins, err := normalizeOrigins(*in.AllowedOrigins)
		if err != nil {
			return Form{}, err
		}
		f.AllowedOrigins = origins
	}
	if in.NotifyOwner != nil {
		f.NotifyOwner = *in.NotifyOwner
	}
	assign(&f.LeadOrigin, in.LeadOrigin)
	assign(&f.OwnerID, in.OwnerID)
	assign(&f.ClaimTeamID, in.ClaimTeamID)
	if in.ClaimantIDs != nil {
		f.ClaimantIDs = distinct(*in.ClaimantIDs)
	}
	assign(&f.HandlingAutomationID, in.HandlingAutomationID)
	assign(&f.ProductID, in.ProductID)
	assign(&f.ConsentPolicyVersion, in.ConsentPolicyVersion)
	assign(&f.ConsentWording, in.ConsentWording)
	assign(&f.PrivacyNotice, in.PrivacyNotice)
	assign(&f.PrivacyNoticeURL, in.PrivacyNoticeURL)
	assign(&f.RedirectURL, in.RedirectURL)
	assign(&f.SuccessMessage, in.SuccessMessage)
	if in.FieldMap != nil {
		f.FieldMap = *in.FieldMap
	}
	if in.ConsentRequired != nil {
		f.ConsentRequired = *in.ConsentRequired
	}
	if in.State != nil {
		if *in.State != StateActive && *in.State != StatePaused {
			return Form{}, badInput("state", "must be active or paused")
		}
		f.State = *in.State
	}
	for _, field := range in.Clear {
		clearField(&f, field)
	}
	return f, in.check(f)
}

func assign[T any](dst **T, v *T) {
	if v != nil {
		*dst = v
	}
}

func clearField(f *Form, field string) {
	switch field {
	case colLeadOrigin:
		f.LeadOrigin = nil
	case colOwnerID:
		f.OwnerID = nil
	case colClaimTeamID:
		f.ClaimTeamID = nil
	case colHandlingAutomationID:
		f.HandlingAutomationID = nil
	case colProductID:
		f.ProductID = nil
	case colConsentPolicyVersion:
		f.ConsentPolicyVersion = nil
	case colConsentWording:
		f.ConsentWording = nil
	case colPrivacyNotice:
		f.PrivacyNotice = nil
	case colPrivacyNoticeURL:
		f.PrivacyNoticeURL = nil
	case colRedirectURL:
		f.RedirectURL = nil
	case colSuccessMessage:
		f.SuccessMessage = nil
	}
}

func (in UpdateInput) check(f Form) error {
	switch {
	case in.AllowedOrigins != nil && f.Sender != SenderBrowser:
		return badInput("allowed_origins", "only a browser form takes posts by website")
	case f.Sender == SenderBrowser && len(f.AllowedOrigins) == 0:
		return badInput("allowed_origins", "a browser form needs the website it is posted from")
	case in.SenderSecret != nil && !builderSender(f.Sender):
		return badInput("sender_secret", "only a builder form takes a pasted secret; a server form rotates its own")
	case in.SenderSecret != nil && *in.SenderSecret == "":
		return badInput("sender_secret", "must not be empty")
	}
	if err := checkDestination(f.OwnerID, f.ClaimTeamID, f.ClaimantIDs); err != nil {
		return err
	}
	if err := checkPrivacyNotice(f.PrivacyNotice, f.PrivacyNoticeURL); err != nil {
		return err
	}
	return checkSettings(f.FieldMap, f.ConsentRequired, f.ConsentWording, f.RedirectURL, f.SuccessMessage, in.SenderSecret)
}

// UpdateForm changes a form under the optimistic-concurrency guard. A new
// builder secret replaces the stored one, and the old one is destroyed once
// the row no longer points at it.
func (s *Store) UpdateForm(ctx context.Context, id ids.UUID, in UpdateInput) (Form, error) {
	if err := auth.Require(ctx, rbacObject, principal.ActionUpdate); err != nil {
		return Form{}, err
	}
	if s.fence == nil {
		return s.writeFormUpdate(ctx, id, in)
	}
	var out Form
	err := s.fence.Within(ctx, id, func(bound context.Context) error {
		var err error
		out, err = s.writeFormUpdate(bound, id, in)
		return err
	})
	return out, err
}

func (s *Store) writeFormUpdate(ctx context.Context, id ids.UUID, in UpdateInput) (Form, error) {
	if err := refuseAgentSecret(ctx, in.SenderSecret != nil || slices.Contains(in.Clear, fieldSenderSecret)); err != nil {
		return Form{}, err
	}
	newRef, err := s.replacementSecret(ctx, id, in.SenderSecret)
	if err != nil {
		return Form{}, err
	}
	var out Form
	var replacedRef *string
	var claimants []ids.UUID
	if in.ClaimantIDs != nil {
		claimants = *in.ClaimantIDs
	}
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := s.holdRoles(ctx, tx, in.OwnerID, claimants); err != nil {
			return err
		}
		if err := auth.RefuseArchived(ctx, tx, "web_form", id); err != nil {
			return err
		}
		lock, err := storekit.LockRow(ctx, tx, "web_form", id, storekit.LiveOnly)
		if err != nil {
			return err
		}
		if err := storekit.EnsureIfMatch(ctx, tx, "web_form", id, in.IfVersion); err != nil {
			return err
		}
		current, err := scanForm(tx.QueryRow(ctx, "SELECT "+formColumns+" FROM web_form WHERE id = $1", id))
		if err != nil {
			return err
		}
		next, err := s.checkedFormUpdate(ctx, tx, id, in, current)
		if err != nil {
			return err
		}
		p := patchFor(current, next)
		if !sameID(current.HandlingAutomationID, next.HandlingAutomationID) {
			next.HandlingCutoverAt = new(s.now().UTC())
			p.Set(colHandlingCutoverAt, current.HandlingCutoverAt, next.HandlingCutoverAt)
		}
		if current.HandsOut() && !next.HandsOut() {
			// The posts it is compared with carry the database's clock.
			if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&next.HandedOutUntil); err != nil {
				return err
			}
			p.Set(colHandedOutUntil, current.HandedOutUntil, next.HandedOutUntil)
		}
		if err := storekit.ApplyClears(p, in.Clear, clearableColumns(current)); err != nil {
			return err
		}
		if newRef != nil {
			p.Set("secret_ref", current.SecretRef, newRef)
			replacedRef = current.SecretRef
		}
		if out = current; p.Empty() {
			return nil
		}
		if err := p.ApplyLocked(ctx, tx, lock); err != nil {
			return err
		}
		if err := retireSecret(ctx, tx, replacedRef, secretReplaced); err != nil {
			return err
		}
		if _, err := storekit.Audit(ctx, tx, "update", auditEntity, id, auditImage(current), auditImage(next)); err != nil {
			return err
		}
		out, err = scanForm(tx.QueryRow(ctx, "SELECT "+formColumns+" FROM web_form WHERE id = $1", id))
		return err
	})
	if err != nil {
		s.discardSecret(ctx, err, newRef, "web form secret update rolled back")
		return Form{}, err
	}
	s.dropSecret(ctx, replacedRef, secretReplaced)
	return out, nil
}

// checkedFormUpdate is the form after the update, once the caller may make the
// change and every record it names is one they may use.
func (s *Store) checkedFormUpdate(ctx context.Context, tx pgx.Tx, id ids.UUID, in UpdateInput, current Form) (Form, error) {
	next, err := in.merged(current)
	if err == nil {
		err = refuseAgentPromiseChange(ctx, current, next)
	}
	if err != nil {
		return next, err
	}
	if err := checkReferences(ctx, tx, in.LeadOrigin, in.OwnerID, in.ProductID); err != nil {
		return next, err
	}
	if err := s.checkClaimTeam(ctx, tx, in.ClaimTeamID); err != nil {
		return next, err
	}
	if err := s.checkLeadRights(ctx, tx, current, next); err != nil {
		return next, err
	}
	return next, checkHandlingPolicy(ctx, tx, id, current, next)
}

// replacementSecret seals a builder's new secret before the update's
// transaction opens. The vault writes through a connection of its own. Taking
// one while holding another is how a busy pool deadlocks.
func (s *Store) replacementSecret(ctx context.Context, id ids.UUID, pasted *string) (*string, error) {
	if pasted == nil {
		return nil, nil //nolint:nilnil // no secret pasted means no replacement, which is no failure
	}
	current, err := s.GetForm(ctx, id)
	if errors.Is(err, apperrors.ErrNotFound) {
		// The read sees live forms only; the update answers an archived one.
		return nil, s.db.Tx(ctx, func(tx pgx.Tx) error {
			if err := auth.RefuseArchived(ctx, tx, "web_form", id); err != nil {
				return err
			}
			return apperrors.ErrNotFound
		})
	}
	if err != nil {
		return nil, err
	}
	if !builderSender(current.Sender) || *pasted == "" {
		return nil, UpdateInput{SenderSecret: pasted}.check(current)
	}
	ref, _, err := s.storeSecret(ctx, current.Sender, pasted)
	return ref, err
}

// patchFor records every column the merge moved. The secret ref is set by the
// caller, because only it knows the new ref.
func patchFor(current, next Form) *storekit.Patch {
	p := storekit.NewPatch()
	p.Set("name", current.Name, next.Name)
	p.Set("allowed_origins", current.AllowedOrigins, next.AllowedOrigins)
	p.Set("field_map", current.FieldMap, next.FieldMap)
	p.Set("consent_required", current.ConsentRequired, next.ConsentRequired)
	p.Set("state", current.State, next.State)
	p.Set("notify_owner", current.NotifyOwner, next.NotifyOwner)
	p.Set(colClaimantIDs, current.ClaimantIDs, next.ClaimantIDs)
	for column, pair := range map[string][2]*string{
		colLeadOrigin:           {current.LeadOrigin, next.LeadOrigin},
		colConsentPolicyVersion: {current.ConsentPolicyVersion, next.ConsentPolicyVersion},
		colConsentWording:       {current.ConsentWording, next.ConsentWording},
		colPrivacyNotice:        {current.PrivacyNotice, next.PrivacyNotice},
		colPrivacyNoticeURL:     {current.PrivacyNoticeURL, next.PrivacyNoticeURL},
		colRedirectURL:          {current.RedirectURL, next.RedirectURL},
		colSuccessMessage:       {current.SuccessMessage, next.SuccessMessage},
	} {
		if pair[1] != nil {
			p.Set(column, pair[0], pair[1])
		}
	}
	if next.OwnerID != nil {
		p.Set(colOwnerID, current.OwnerID, next.OwnerID)
	}
	if next.ClaimTeamID != nil {
		p.Set(colClaimTeamID, current.ClaimTeamID, next.ClaimTeamID)
	}
	if next.HandlingAutomationID != nil {
		p.Set(colHandlingAutomationID, current.HandlingAutomationID, next.HandlingAutomationID)
	}
	if next.ProductID != nil {
		p.Set(colProductID, current.ProductID, next.ProductID)
	}
	return p
}

// RotateSecret mints a new secret for a form whose secret this installation
// makes, and answers it once. The old one stops verifying the moment this commits.
func (s *Store) RotateSecret(ctx context.Context, id ids.UUID) (Form, string, error) {
	if err := auth.Require(ctx, rbacObject, principal.ActionUpdate); err != nil {
		return Form{}, "", err
	}
	current, err := s.GetForm(ctx, id)
	if err != nil {
		return Form{}, "", err
	}
	if !MintsSecret(current.Sender, nil) {
		return Form{}, "", badInput("sender", "a %s form signs with the secret %s issues; paste its new one as sender_secret", current.Sender, current.Sender)
	}
	newRef, secret, err := s.storeSecret(ctx, current.Sender, nil)
	if err != nil {
		return Form{}, "", err
	}
	var out Form
	var oldRef *string
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			WITH old AS (SELECT secret_ref FROM web_form WHERE id = $1 AND archived_at IS NULL FOR UPDATE)
			UPDATE web_form w SET secret_ref = $2 FROM old WHERE w.id = $1
			RETURNING old.secret_ref`, id, newRef).Scan(&oldRef)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		} else if err != nil {
			return err
		}
		if err := retireSecret(ctx, tx, oldRef, secretRotated); err != nil {
			return err
		}
		if _, err := storekit.AuditEvent(ctx, tx, "update", auditEntity, id, map[string]any{"signing_secret_rotated": true}); err != nil {
			return err
		}
		out, err = scanForm(tx.QueryRow(ctx, "SELECT "+formColumns+" FROM web_form WHERE id = $1", id))
		return err
	})
	if err != nil {
		s.discardSecret(ctx, err, newRef, "web form rotation rolled back")
		return Form{}, "", err
	}
	s.dropSecret(ctx, oldRef, secretRotated)
	return out, secret, nil
}

// ArchiveForm retires a form: its address answers 404 and its handling plan is
// switched off. Its secret is destroyed, since nothing can verify against it again.
func (s *Store) ArchiveForm(ctx context.Context, id ids.UUID) (Form, error) {
	if err := auth.Require(ctx, rbacObject, principal.ActionDelete); err != nil {
		return Form{}, err
	}
	if s.fence == nil {
		return s.retireForm(ctx, id)
	}
	var out Form
	err := s.fence.Within(ctx, id, func(bound context.Context) error {
		var err error
		out, err = s.retireForm(bound, id)
		return err
	})
	return out, err
}

func (s *Store) retireForm(ctx context.Context, id ids.UUID) (Form, error) {
	if err := auth.Require(ctx, rbacObject, principal.ActionDelete); err != nil {
		return Form{}, err
	}
	var out Form
	var repeated bool
	err := database.WithWriteTx(ctx, s.db.Pool(), func(bound context.Context) error {
		err := s.db.Tx(bound, func(tx pgx.Tx) error {
			var err error
			if repeated, err = auth.ArchivedAlready(bound, tx, "web_form", id); err != nil || repeated {
				if err == nil {
					out, err = scanForm(tx.QueryRow(bound, "SELECT "+formColumns+" FROM web_form WHERE id = $1", id))
				}
				return err
			}
			out, err = scanForm(tx.QueryRow(bound,
				"UPDATE web_form SET archived_at = now() WHERE id = $1 AND archived_at IS NULL RETURNING "+formColumns, id))
			if errors.Is(err, pgx.ErrNoRows) {
				return apperrors.ErrNotFound
			} else if err != nil {
				return err
			}
			if err := retireSecret(bound, tx, out.SecretRef, formArchived); err != nil {
				return err
			}
			_, err = storekit.Audit(bound, tx, "archive", auditEntity, id, nil, nil)
			return err
		})
		if err != nil || repeated || out.HandlingAutomationID == nil || s.settings == nil {
			return err
		}
		return s.settings.SwitchOff(bound, *out.HandlingAutomationID)
	})
	if err != nil || repeated {
		return out, err
	}
	s.dropSecret(ctx, out.SecretRef, formArchived)
	return out, nil
}

const fieldSenderSecret = "sender_secret"
