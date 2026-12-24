// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webforms

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// defaultLeadOrigin is the lead_origin a form names when its admin chose none.
const defaultLeadOrigin = "website"

// Store owns web_form. vault is nil on an installation with no secret store:
// browser forms still work, and every signed sender is refused at create.
type Store struct {
	db       *database.DB
	vault    keyvault.Vault
	log      *slog.Logger
	now      func() time.Time
	fence    HandlingFence
	settings InquirySettings
	mayClaim MayClaimLeads
}

// NewStore wires the forms table over the workspace database.
func NewStore(db *database.DB, log *slog.Logger) *Store {
	return &Store{db: db, log: log, now: time.Now}
}

// WithVault binds the secret store signed senders keep their secret in.
func (s *Store) WithVault(vault keyvault.Vault) *Store {
	clone := *s
	clone.vault = vault
	return &clone
}

// SecretsAvailable reports whether a signed sender can be configured here.
func (s *Store) SecretsAvailable() bool { return s.vault != nil }

// CreateInput is a new form as an admin describes it. The key, the captured
// by and a server form's secret are minted here, never sent.
type CreateInput struct {
	Name                 string
	Sender               string
	AllowedOrigins       []string
	SenderSecret         *string
	LeadOrigin           *string
	OwnerID              *ids.UUID
	ClaimTeamID          *ids.UUID
	ClaimantIDs          []ids.UUID
	ProductID            *ids.UUID
	FieldMap             map[string]string
	ConsentRequired      bool
	NotifyOwner          bool
	ConsentPolicyVersion *string
	ConsentWording       *string
	PrivacyNotice        *string
	PrivacyNoticeURL     *string
	RedirectURL          *string
	SuccessMessage       *string
}

func (in *CreateInput) normalize() error {
	name, err := checkName(in.Name)
	if err != nil {
		return err
	}
	in.Name = name
	if err := checkSender(in.Sender); err != nil {
		return err
	}
	if in.AllowedOrigins, err = normalizeOrigins(in.AllowedOrigins); err != nil {
		return err
	}
	switch {
	case in.Sender == SenderBrowser && len(in.AllowedOrigins) == 0:
		return badInput("allowed_origins", "a browser form needs the website it is posted from")
	case in.Sender != SenderBrowser && len(in.AllowedOrigins) > 0:
		return badInput("allowed_origins", "only a browser form takes posts by website; a %s form is admitted by its signature", in.Sender)
	case !builderSender(in.Sender) && in.SenderSecret != nil:
		return badInput("sender_secret", "only a builder form takes a pasted secret")
	}
	if in.LeadOrigin == nil {
		origin := defaultLeadOrigin
		in.LeadOrigin = &origin
	}
	in.ClaimantIDs = distinct(in.ClaimantIDs)
	if err := checkDestination(in.OwnerID, in.ClaimTeamID, in.ClaimantIDs); err != nil {
		return err
	}
	if err := checkPrivacyNotice(in.PrivacyNotice, in.PrivacyNoticeURL); err != nil {
		return err
	}
	return checkSettings(in.FieldMap, in.ConsentRequired, in.ConsentWording, in.RedirectURL, in.SuccessMessage, in.SenderSecret)
}

func checkSettings(fieldMap map[string]string, consentRequired bool, wording, redirect, success, secret *string) error {
	if err := checkFieldMap(fieldMap); err != nil {
		return err
	}
	if err := checkConsent(consentRequired, wording); err != nil {
		return err
	}
	if err := checkRedirect(redirect); err != nil {
		return err
	}
	if err := checkBounded(colSuccessMessage, success, maxSuccessMessage); err != nil {
		return err
	}
	return checkSenderSecret(secret)
}

// CreateForm registers a form. It answers the signing secret it minted, if any,
// and never to an agent. That is the only time the secret leaves the vault.
func (s *Store) CreateForm(ctx context.Context, in CreateInput) (Form, string, error) {
	if err := auth.Require(ctx, rbacObject, principal.ActionCreate); err != nil {
		return Form{}, "", err
	}
	// Before normalize, so an agent hears 403 for what stays with its user, not a
	// 422 about the same field.
	if err := refuseAgentSecret(ctx, in.SenderSecret != nil); err != nil {
		return Form{}, "", err
	}
	if err := refuseAgentPromiseChange(ctx, Form{}, in.promises()); err != nil {
		return Form{}, "", err
	}
	if err := in.normalize(); err != nil {
		return Form{}, "", err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return Form{}, "", err
	}
	key, err := mintFormKey()
	if err != nil {
		return Form{}, "", err
	}
	ref, minted, err := s.storeSecret(ctx, in.Sender, in.SenderSecret)
	if err != nil {
		return Form{}, "", err
	}
	var out Form
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := s.holdRoles(ctx, tx, in.OwnerID, in.ClaimantIDs); err != nil {
			return err
		}
		if err := checkReferences(ctx, tx, in.LeadOrigin, in.OwnerID, in.ProductID); err != nil {
			return err
		}
		if err := s.checkClaimTeam(ctx, tx, in.ClaimTeamID); err != nil {
			return err
		}
		if err := s.checkLeadRights(ctx, tx, Form{}, Form{OwnerID: in.OwnerID, ClaimantIDs: in.ClaimantIDs}); err != nil {
			return err
		}
		if in.FieldMap == nil {
			in.FieldMap = map[string]string{}
		}
		args := []any{
			in.Name, key, in.Sender, in.AllowedOrigins, ref, in.LeadOrigin, in.OwnerID, in.ProductID,
			in.FieldMap, in.ConsentRequired, in.ConsentPolicyVersion, in.ConsentWording, in.PrivacyNotice,
			in.PrivacyNoticeURL, in.RedirectURL, in.SuccessMessage, by, in.NotifyOwner, in.ClaimTeamID, in.ClaimantIDs,
		}
		row := tx.QueryRow(ctx, `
			INSERT INTO web_form (name, form_key, sender, allowed_origins, secret_ref, lead_origin, owner_id,
			  product_id, field_map, consent_required, consent_policy_version, consent_wording, privacy_notice,
			  privacy_notice_url, redirect_url, success_message, captured_by, notify_owner, claim_team_id, claimant_ids)
			VALUES (`+storekit.Placeholders(args)+`)
			RETURNING `+formColumns, args...)
		if out, err = scanForm(row); err != nil {
			return err
		}
		_, err = storekit.Audit(ctx, tx, "create", auditEntity, out.ID, nil, auditImage(out))
		return err
	})
	if err != nil {
		s.discardSecret(ctx, err, ref, "web form create rolled back")
		return Form{}, "", err
	}
	return out, secretForCaller(ctx, minted), nil
}

// secretForCaller withholds a minted secret from an agent, whose answer would put
// it in a model transcript. Its user sees a new one through RotateSecret instead.
func secretForCaller(ctx context.Context, minted string) string {
	if actingAgent(ctx) {
		return ""
	}
	return minted
}

// promises is what a new form would promise a visitor and where it takes posts
// from. An agent leaves that part of a form to its user.
func (in CreateInput) promises() Form {
	return Form{
		AllowedOrigins: in.AllowedOrigins, ConsentRequired: in.ConsentRequired,
		ConsentWording: in.ConsentWording, ConsentPolicyVersion: in.ConsentPolicyVersion,
		PrivacyNotice: in.PrivacyNotice, PrivacyNoticeURL: in.PrivacyNoticeURL,
	}
}

// checkReferences refuses a lead origin, owner or product the lead writer would
// refuse. The writer is the installation, so any colleague who may own a new
// record qualifies, not only those inside the configurer's own scope.
// A misconfigured form then fails when it is saved, not on a visitor's post.
func checkReferences(ctx context.Context, tx pgx.Tx, origin *string, owner, product *ids.UUID) error {
	if origin != nil {
		var known bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM lead_origin WHERE key = $1 AND active)`, *origin).Scan(&known); err != nil {
			return err
		}
		if !known {
			return badInput(colLeadOrigin, "%q is not an active lead origin; list them at /v1/lead-origins", *origin)
		}
	}
	if product != nil {
		var live bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM product WHERE id = $1 AND archived_at IS NULL)`, *product).Scan(&live); err != nil {
			return err
		}
		if !live {
			return badInput(colProductID, "%s is not a live product; list them at /v1/products", *product)
		}
	}
	if owner != nil {
		return auth.EnsureNewRecordOwner(ctx, tx, *owner)
	}
	return nil
}

// auditImage is what the audit row records of a form: its configuration,
// never a secret or its ref.
func auditImage(f Form) map[string]any {
	return map[string]any{
		"name": f.Name, "sender": f.Sender, "allowed_origins": f.AllowedOrigins,
		colLeadOrigin: f.LeadOrigin, colOwnerID: f.OwnerID, colClaimTeamID: f.ClaimTeamID, colClaimantIDs: f.ClaimantIDs, colProductID: f.ProductID, "field_map": f.FieldMap,
		colHandlingAutomationID: f.HandlingAutomationID, colHandlingCutoverAt: f.HandlingCutoverAt,
		"consent_required": f.ConsentRequired, "notify_owner": f.NotifyOwner, colConsentPolicyVersion: f.ConsentPolicyVersion,
		colConsentWording: f.ConsentWording,
		colPrivacyNotice:  f.PrivacyNotice, colPrivacyNoticeURL: f.PrivacyNoticeURL,
		colRedirectURL: f.RedirectURL, "state": f.State,
	}
}

// ListForms answers the workspace's forms, newest first.
func (s *Store) ListForms(ctx context.Context, archived storekit.ArchivedFilter) ([]Form, error) {
	if err := auth.Require(ctx, rbacObject, principal.ActionRead); err != nil {
		return nil, err
	}
	where := " WHERE archived_at IS NULL"
	if archived == storekit.IncludeArchived {
		where = ""
	}
	out := []Form{}
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+formColumns+" FROM web_form"+where+" ORDER BY created_at DESC, id DESC")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			f, err := scanForm(rows)
			if err != nil {
				return err
			}
			out = append(out, f)
		}
		return rows.Err()
	})
	return out, err
}

// GetForm answers one live form; an archived or absent one is ErrNotFound.
func (s *Store) GetForm(ctx context.Context, id ids.UUID) (Form, error) {
	if err := auth.Require(ctx, rbacObject, principal.ActionRead); err != nil {
		return Form{}, err
	}
	var out Form
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = scanForm(tx.QueryRow(ctx, "SELECT "+formColumns+" FROM web_form WHERE id = $1 AND archived_at IS NULL", id))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Form{}, apperrors.ErrNotFound
	}
	return out, err
}

// notePost stamps when a form last landed a post, at most once a minute. It is
// a read model, like a passport's last use, so it writes no audit row or event.
// The post has landed already, so a stamp that fails is logged, not refused.
func (s *Store) notePost(ctx context.Context, form ids.UUID) {
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO web_form_last_post (form_id, last_post_at) VALUES ($1, now())
			ON CONFLICT (form_id) DO UPDATE SET last_post_at = excluded.last_post_at
			 WHERE web_form_last_post.last_post_at < excluded.last_post_at - interval '1 minute'`, form)
		return err
	})
	if err != nil {
		s.log.WarnContext(ctx, "webforms: the form's last post was not stamped", "form", form, "err", err)
	}
}
