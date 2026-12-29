// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

// Which country's rules bind one send, chosen by two separate selectors.
//
// Marketing rules (consent or an exception, the advertising ceiling, the
// advertising label, the objection route) follow the recipient's country. Data
// protection (who the controller is, who answers about the data, request
// deadlines) follows the country of the sending legal entity. The lawful basis
// a message needs answers to both laws, and the stricter wins. The recipient's
// law reaches them where they are. The sender's binds the sender wherever the
// recipient is. Each recipient of a message is put to the selectors on their own.
//
// A recipient's country comes from the record, unless the sender stated or
// cleared it for this one message. An email domain, the sender's country or
// the most permissive pack never stands in for it. A recipient with no usable
// country, or one whose country no pack covers, gets the baseline: no pack
// obligations. Marketing still needs
// consent, which the verdict asks everywhere. The send path adds the
// unsubscribe surface whatever the country.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/employment"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/jurisdiction"
	"github.com/margince/margince/backend/internal/shared/ports/messagingrules"
)

// CountrySource names the record a recipient's country was read from.
type CountrySource string

// The sources, in the order the selector asks them.
const (
	// CountryFromSender is a country the sender stated for this message.
	CountryFromSender CountrySource = "sender_override"
	// CountryClearedBySender is a country the sender removed for this message:
	// the baseline, even when the record states one.
	CountryClearedBySender CountrySource = "sender_cleared"
	// CountryFromContactAddress is the contact's own postal address.
	CountryFromContactAddress CountrySource = "contact_address"
	// CountryFromEmployerAddress is the address of the contact's current
	// primary employer.
	CountryFromEmployerAddress CountrySource = "employer_address"
	// CountryFromLeadCompany is the address of the company a lead is filed
	// under.
	CountryFromLeadCompany CountrySource = "lead_company_address"
)

// statedCountry is the sender's statement about one recipient, if any. A
// stated code that is not a country is no statement, so the record answers.
func statedCountry(overrides []commsauthz.CountryOverride, r connector.Recipient) (RecipientCountry, bool) {
	if r.Channel != nil {
		return RecipientCountry{}, false
	}
	stated, ok := commsauthz.CountryOverrideFor(overrides, r.Email)
	if !ok {
		return RecipientCountry{}, false
	}
	return statedCountryOf(stated)
}

// statedCountryOf reads one statement, whoever it is about.
func statedCountryOf(stated commsauthz.CountryOverride) (RecipientCountry, bool) {
	if stated.Cleared() {
		return RecipientCountry{Source: CountryClearedBySender}, true
	}
	code := jurisdiction.Code(strings.ToLower(strings.TrimSpace(stated.Country)))
	if code.Validate() != nil {
		return RecipientCountry{}, false
	}
	return RecipientCountry{Code: code, Source: CountryFromSender}, true
}

// recipientCountryStated is the marketing selector for an address on a
// message: the sender's statement first, then the record.
func recipientCountryStated(ctx context.Context, tx pgx.Tx, r connector.Recipient, overrides []commsauthz.CountryOverride) (RecipientCountry, error) {
	if stated, ok := statedCountry(overrides, r); ok {
		return stated, nil
	}
	return recipientCountryOf(ctx, tx, r)
}

// RecipientCountry is the marketing selector's answer for one recipient. The
// zero value means the record states no usable country.
type RecipientCountry struct {
	Code   jurisdiction.Code
	Source CountrySource
	// Sender is the data-protection country of the legal entity the message
	// goes out for. Its pack's data-protection rules bind beside Code's. Empty
	// where no send is being judged, and then only the recipient's pack binds.
	Sender jurisdiction.Code
}

// dataProtectionCodes are the countries whose data-protection rules bind a
// message to this recipient: their own, then the sender's when it differs.
// applicableRules folds them into the stricter answer for the lawful basis and
// the evidence windows.
func (c RecipientCountry) dataProtectionCodes() []jurisdiction.Code {
	codes := []jurisdiction.Code{c.Code}
	if c.Sender != "" && c.Sender != c.Code {
		codes = append(codes, c.Sender)
	}
	return codes
}

// Known reports whether the record stated a country.
func (c RecipientCountry) Known() bool { return c.Code != "" }

// ruleSubject is the record a recipient resolved to. The zero value is a
// recipient no single record answers for.
type ruleSubject struct {
	Kind string
	ID   string
}

// applicableRules is the one door to a jurisdiction's messaging rules. It takes
// codes the selectors below already chose, and answers ok=false for the
// baseline: no code, or codes no compiled-in pack declares.
func applicableRules(codes ...jurisdiction.Code) (messagingrules.Rules, messagingrules.Applied, bool) {
	named := make([]jurisdiction.Code, 0, len(codes))
	for _, code := range codes {
		if code != "" {
			named = append(named, code)
		}
	}
	if len(named) == 0 {
		return messagingrules.Rules{}, messagingrules.Applied{}, false
	}
	return messagingrules.Strictest(named...)
}

// subjectOfRecipient names the contact behind a recipient, else the lead. An
// address two contacts share answers no subject: the country of either one
// would be a guess about the other.
func subjectOfRecipient(ctx context.Context, tx pgx.Tx, r connector.Recipient) (ruleSubject, error) {
	contactID, found, err := resolveContact(ctx, tx, r)
	if err != nil {
		if errors.Is(err, apperrors.ErrConsentNotGranted) {
			return ruleSubject{}, nil
		}
		return ruleSubject{}, err
	}
	if found {
		return ruleSubject{Kind: entityContact, ID: contactID}, nil
	}
	leadID, found, err := resolveLead(ctx, tx, r)
	if err != nil || !found {
		return ruleSubject{}, err
	}
	return ruleSubject{Kind: entityLead, ID: leadID}, nil
}

// resolveRecipientCountries resolves every recipient's country once, before any of
// them is decided. The cap lock, the verdict, the cap count and the recorded
// stamp all read this one answer. So a record edited mid-send cannot make one
// step judge under a pack another step did not.
func (s *Store) resolveRecipientCountries(ctx context.Context, tx pgx.Tx, recipients []connector.Recipient, requestFor func(connector.Recipient) commsauthz.Request) ([]RecipientCountry, error) {
	out := make([]RecipientCountry, 0, len(recipients))
	for _, r := range recipients {
		country, err := s.recipientRequestCountry(ctx, tx, r, requestFor(r))
		if err != nil {
			return nil, err
		}
		out = append(out, country)
	}
	return out, nil
}

// recipientCountryOf is the marketing selector for an address.
func recipientCountryOf(ctx context.Context, tx pgx.Tx, r connector.Recipient) (RecipientCountry, error) {
	who, err := subjectOfRecipient(ctx, tx, r)
	if err != nil {
		return RecipientCountry{}, err
	}
	return recipientCountryTx(ctx, tx, who)
}

// recipientCountryTx is the marketing selector: the first usable country the
// subject's own record states. A lead and a contact take the same route, each
// through the record it has.
func recipientCountryTx(ctx context.Context, tx pgx.Tx, who ruleSubject) (RecipientCountry, error) {
	var candidates []RecipientCountry
	var err error
	switch who.Kind {
	case entityContact:
		candidates, err = contactCountryCandidates(ctx, tx, who.ID)
	case entityLead:
		candidates, err = leadCountryCandidates(ctx, tx, who.ID)
	default:
		return RecipientCountry{}, nil
	}
	if err != nil {
		return RecipientCountry{}, err
	}
	return firstUsableCountry(candidates), nil
}

// firstUsableCountry takes the first candidate whose value is a country code.
// A free-text country an older import stored ("Germany") is skipped, not
// mapped. Reading a name as a code is a guess this selector does not make.
func firstUsableCountry(candidates []RecipientCountry) RecipientCountry {
	for _, c := range candidates {
		code := jurisdiction.Code(strings.ToLower(strings.TrimSpace(string(c.Code))))
		if code.Validate() == nil {
			return RecipientCountry{Code: code, Source: c.Source}
		}
	}
	return RecipientCountry{}
}

// contactCountrySQL reads the two countries the selector weighs for the
// contacts that filter admits. The single read and the batch read share it.
func contactCountrySQL(filter string) string {
	// uq_rel_current_primary_employer allows one current primary employer per
	// contact, so the subquery answers at most one row.
	return `
		SELECT c.id, c.address_country,
		       (SELECT co.address_country
		          FROM relationship r
		          JOIN company co ON co.id = r.company_id AND co.archived_at IS NULL
		         WHERE r.contact_id = c.id AND r.kind = 'employment' AND r.archived_at IS NULL
		           AND ` + employment.CurrentPrimarySQL("r") + `)
		  FROM contact c
		 WHERE ` + filter
}

func contactCountryOf(own, employer *string) RecipientCountry {
	return firstUsableCountry(countryCandidates(
		RecipientCountry{Code: codeOf(own), Source: CountryFromContactAddress},
		RecipientCountry{Code: codeOf(employer), Source: CountryFromEmployerAddress},
	))
}

func contactCountryCandidates(ctx context.Context, tx pgx.Tx, contactID string) ([]RecipientCountry, error) {
	var id ids.UUID
	var own, employer *string
	err := tx.QueryRow(ctx, contactCountrySQL(`c.id = $1`), contactID).Scan(&id, &own, &employer)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("consent: reading the recipient's country: %w", err)
	}
	return countryCandidates(
		RecipientCountry{Code: codeOf(own), Source: CountryFromContactAddress},
		RecipientCountry{Code: codeOf(employer), Source: CountryFromEmployerAddress},
	), nil
}

func leadCountryCandidates(ctx context.Context, tx pgx.Tx, leadID string) ([]RecipientCountry, error) {
	var company *string
	err := tx.QueryRow(ctx, `
		SELECT co.address_country
		  FROM lead l
		  JOIN company co ON co.id = l.company_id AND co.archived_at IS NULL
		 WHERE l.id = $1`, leadID).Scan(&company)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("consent: reading the recipient's country: %w", err)
	}
	return countryCandidates(RecipientCountry{Code: codeOf(company), Source: CountryFromLeadCompany}), nil
}

func countryCandidates(all ...RecipientCountry) []RecipientCountry {
	out := make([]RecipientCountry, 0, len(all))
	for _, c := range all {
		if c.Code != "" {
			out = append(out, c)
		}
	}
	return out
}

func codeOf(column *string) jurisdiction.Code {
	if column == nil {
		return ""
	}
	return jurisdiction.Code(*column)
}

// dataProtectionCountryTx is the data-protection selector: the jurisdiction of
// the legal entity the message goes out for. The default entity, a further
// entity with none, and the zero entity take the installation's country.
//
// That fallback reads installation.country, which is MachineryApplied: this runs
// under whatever principal is sending, and a rep or a worker holds no
// settings-read grant (backend/gates/machineryapplied_test.go).
func (s *Store) dataProtectionCountryTx(ctx context.Context, tx pgx.Tx, entity ids.UUID) (jurisdiction.Code, error) {
	facts, err := sendingEntityFactsTx(ctx, tx, entity)
	if err != nil {
		return "", err
	}
	return s.dataProtectionCountryOf(ctx, tx, facts)
}

func (s *Store) dataProtectionCountryOf(ctx context.Context, tx pgx.Tx, entity sendingEntityFacts) (jurisdiction.Code, error) {
	if entity.further() && entity.jurisdiction != "" {
		return jurisdiction.Code(entity.jurisdiction), nil
	}
	return s.defaultEntityCountry(ctx, tx)
}

// dataProtectionStamp is the country a decision records beside its marketing
// ruleset. A decision that names no entity records none rather than a guess.
func (s *Store) dataProtectionStamp(ctx context.Context, tx pgx.Tx, entity ids.UUID) (*string, error) {
	if entity.IsZero() {
		return nil, nil //nolint:nilnil // a NULL stamp is the answer for a decision with no entity
	}
	code, err := s.dataProtectionCountryTx(ctx, tx, entity)
	return optional.NonEmpty(string(code)), err
}
