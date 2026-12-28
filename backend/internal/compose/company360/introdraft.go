// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

// Asking a colleague for an introduction.
//
// The Contacts tab can already say that Sofia is the warmest way in to Philipp.
// This is the sentence that asks her, and it lives here because the facts it
// rests on — who can reach this contact, how warm, how recently — are this
// package's own reads under the caller's own scope. A separate package would
// have had to copy the route read, and a copied scope clause is one that stops
// agreeing with its original.
//
// A message to a COLLEAGUE, not to a counterparty. Every other draft in this
// tree writes outward, in the register a customer is owed; this asks somebody
// on our own side for a favour. Different register, different length, different
// ask — so it carries its own phrasing rather than bending the outward table
// into a shape it was not written for. The intro-path signal reached the same
// conclusion for the same reason.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/draftvoice"
	"github.com/margince/margince/backend/internal/compose/proposeroles"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// IntroRequest names the introduction being asked for.
type IntroRequest struct {
	// ContactID is the contact to be introduced TO, or nil for somebody at the
	// account the colleague has LinkedIn reach into.
	ContactID *ids.ContactID
	// Function narrows an ask with no contact to one function there.
	Function *commonapi.LinkedInReachFunction
	// ViaUserID is the colleague being asked.
	ViaUserID ids.UserID
	// DealID is the deal it is for, or the zero value for the account as a
	// whole — which is the honest shape when a rep is opening a conversation
	// rather than moving a transaction.
	DealID *ids.DealID
}

// introFacts is what one draft may say, and nothing else.
//
// Assembled before any model call and passed whole, so the deterministic floor
// and the model write from exactly the same facts. A floor that could state
// less than the model would make "which wrote this" a question about content
// rather than about phrasing.
type introFacts struct {
	// subjects are the contacts whose data the draft carries.
	subjects  []ids.UUID
	colleague string
	// greeting is the colleague's chosen greeting name, empty when they chose
	// none; colleagueGreeting decides what the draft actually opens with.
	greeting string
	contact  string
	title    string
	account  string
	deal     string
	// band is how warm the colleague's relationship is, in the vocabulary the
	// page already shows. Carried rather than recomputed: a second banding here
	// would let the draft claim a closeness the map does not draw.
	band string
	// lastAt is when they last spoke, or nil when nothing is recorded.
	lastAt *time.Time
	lang   textlang.Lang
}

// IntroRequestDraft writes the message asking a colleague for an introduction.
//
// It reads, and writes nothing at all — no draft row, no activity, no audit
// entry beyond the model call's own. What comes back is for the reader to send
// under their own name, from their own mail client.
func (s *Service) IntroRequestDraft(
	ctx context.Context, lane Completer, rules draftvoice.RulesReader, companyID ids.CompanyID, req IntroRequest,
) (commonapi.CompanyEmailDraft, error) {
	// It spends the workspace's model budget on prose the user sends under their
	// own name, so passportless automatic work may not ask for it.
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return commonapi.CompanyEmailDraft{}, err
	}
	// The colleague being asked is never the reader asking. The routes this
	// draft is written from rank everyone on our side who corresponds with the
	// contact, the reader included, so a client that offers its own reader as
	// the way in lands here — and what came back was a letter addressed to its
	// own sender, written at the workspace's expense. The same rule holds the
	// ask itself, in introductions.Store.Create.
	//
	// RequireHumanOrItsAgent above is what refuses a call with nobody behind it, so this
	// branch only answers whether the reader is also the colleague named.
	if asker, ok := principal.Actor(ctx); ok &&
		req.ViaUserID == ids.From[ids.UserKind](asker.UserID) {
		return commonapi.CompanyEmailDraft{}, fmt.Errorf(
			"an introduction is asked of somebody else: %w",
			apperrors.ErrInvalidArgument)
	}
	// The custom-field catalog BEFORE the transaction opens. It takes a
	// connection of its own, and a second connection inside somebody else's
	// transaction commits separately and can deadlock undetectably against a
	// lock that transaction holds. Coverage reads it the same way.
	active, err := s.contacts.ActiveCompanyColumns(ctx)
	if err != nil {
		return commonapi.CompanyEmailDraft{}, err
	}
	if req.ContactID == nil {
		return s.accountIntroDraft(ctx, companyID, active, req)
	}
	if req.Function != nil {
		return commonapi.CompanyEmailDraft{}, fmt.Errorf(
			"a function narrows an ask with no contact named, and this one names a contact: %w",
			apperrors.ErrInvalidArgument)
	}
	var facts introFacts
	err = database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		facts, err = s.introFactsFor(ctx, tx, companyID, active, req)
		return err
	})
	if err != nil {
		return commonapi.CompanyEmailDraft{}, err
	}
	// The contact being introduced TO. The draft's whole material is what this
	// product knows about them — their title, the account, how warm the
	// colleague's relationship with them is — so an erasure reaching that
	// contact must reach this call's payloads.
	return writeIntroRequest(ai.WithSubject(ctx, req.ContactID.Ref(), facts.contact),
		lane, rules, facts)
}

// introFactsFor assembles the draft's material under the caller's own scope.
func (s *Service) introFactsFor(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID,
	active contacts.CustomColumns, req IntroRequest,
) (introFacts, error) {
	// The account first, and its refusal is the whole read's: a caller who
	// cannot open the company has no business drafting about its contacts.
	company, err := s.contacts.GetCompanyTx(ctx, tx, companyID, storekit.LiveOnly, active)
	if err != nil {
		return introFacts{}, err
	}
	identity, err := contactIdentity(ctx, tx, companyID, []ids.ContactID{*req.ContactID})
	if err != nil {
		return introFacts{}, err
	}
	who, known := identity[*req.ContactID]
	if !known {
		// Not on this account, or not one this caller may see. The two answer
		// the same, because telling them apart would confirm the contact exists.
		return introFacts{}, apperrors.ErrNotFound
	}
	route, err := s.introRoute(ctx, tx, req)
	if err != nil {
		return introFacts{}, err
	}
	greeting, err := colleagueGreetingName(ctx, tx, req.ViaUserID)
	if err != nil {
		return introFacts{}, err
	}
	facts := introFacts{
		subjects:  []ids.UUID{req.ContactID.UUID},
		colleague: route.DisplayName,
		greeting:  greeting,
		contact:   who.fullName,
		title:     titleOf(who),
		account:   company.DisplayName,
		band:      string(route.StrengthBucket),
		lastAt:    route.LastInteractionAt,
	}
	if req.DealID != nil {
		name, err := s.introDealName(ctx, tx, companyID, *req.DealID)
		if err != nil {
			return introFacts{}, err
		}
		facts.deal = name
	}
	// The CORRESPONDENCE decides the language, not the names. Record names are
	// not prose — "Brandt GmbH" and "Retrofit 2026" detect as nothing at all,
	// so a German account was being asked in English. What the contact actually
	// wrote is the signal every other draft here uses, and this read already
	// has it: the same authorship-bound messages the role reading quotes.
	said, err := ownWords(ctx, tx, companyID, []ids.ContactID{*req.ContactID}, s.now().UTC())
	if err != nil {
		return introFacts{}, err
	}
	facts.lang = textlang.Detect(correspondenceOf(said[req.ContactID.UUID]))
	return facts, nil
}

// introRoute is the colleague's recorded relationship with the contact.
//
// A route is REQUIRED, not decorative. Asking somebody with no relationship to
// trade on is a favour they cannot do, and a draft claiming one would describe
// a closeness the account's own page does not show — which is exactly the
// sentence a reader would forward and be embarrassed by.
func (s *Service) introRoute(
	ctx context.Context, tx pgx.Tx, req IntroRequest,
) (companiesapi.Company360Route, error) {
	may, err := mayReadRoutes(ctx)
	if err != nil {
		return companiesapi.Company360Route{}, err
	}
	if !may {
		// Without the activity grant a caller cannot learn who can reach this
		// contact, and a draft naming a colleague would disclose exactly that.
		return companiesapi.Company360Route{}, apperrors.ErrPermissionDenied
	}
	routes, err := contactRoutes(ctx, tx, []ids.UUID{req.ContactID.UUID}, s.now().UTC())
	if err != nil {
		return companiesapi.Company360Route{}, err
	}
	for _, route := range routes[req.ContactID.UUID].Top {
		if ids.UUID(route.UserId) == req.ViaUserID.UUID {
			return route, nil
		}
	}
	return companiesapi.Company360Route{}, apperrors.ErrNotFound
}

// colleagueGreetingName reads the name the colleague chose to be greeted by,
// "" when they chose none. The route read above has already found them a live
// member this caller may name.
func colleagueGreetingName(ctx context.Context, tx pgx.Tx, colleague ids.UserID) (string, error) {
	var greeting *string
	if err := tx.QueryRow(ctx,
		`SELECT greeting_name FROM app_user WHERE id = $1`, colleague,
	).Scan(&greeting); err != nil {
		return "", fmt.Errorf("company360: reading the colleague's greeting name: %w", err)
	}
	if greeting == nil {
		return "", nil
	}
	return *greeting, nil
}

// introDealName reads the deal the introduction is for, refusing one this
// caller cannot see or that is no longer open.
func (s *Service) introDealName(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, dealID ids.DealID,
) (string, error) {
	// The refusal STANDS. A caller who named a deal and cannot read it is not
	// asking for an account-wide introduction: silently dropping the deal
	// returns 200 with a draft about the wrong subject, which the rep then
	// sends to a colleague believing it says what they asked for. An ABSENT
	// deal_id is the account-wide case, and the contract says so.
	open, err := s.visibleOpenDeals(ctx, tx, companyID)
	if err != nil {
		return "", err
	}
	for _, candidate := range open {
		if ids.UUID(candidate.DealId) == dealID.UUID {
			return candidate.Name, nil
		}
	}
	return "", apperrors.ErrNotFound
}

// wireIntroRequest turns the draft into the shape the composer reads.
func wireIntroRequest(
	draft introDraft, by commonapi.WrittenBy, facts introFacts,
) commonapi.CompanyEmailDraft {
	aiWritten := by == commonapi.WrittenByModel
	out := commonapi.CompanyEmailDraft{
		Subject: draft.subject,
		Body:    draft.body,
		// No `to`. The reader sends this from their own mail client, and
		// putting a colleague's address on a payload nothing sends would
		// disclose it for no purpose the draft has.
		GeneratedBy: by,
		AiGenerated: &aiWritten,
		Reasoning:   introReasons(facts),
	}
	out.AiDisclosure = draftfloor.AIProvenanceNoticeFor(aiWritten, facts.lang)
	return out
}

// introReasons names what the draft was written FROM, in the reader's own
// words rather than the model's.
//
// Deterministic on both paths, because they are facts about the route rather
// than claims the model made: a reader checking why the draft says what it says
// is owed the same answer whichever writer produced the prose.
func introReasons(facts introFacts) []commonapi.AccountDraftReason {
	out := []commonapi.AccountDraftReason{{
		Kind:  commonapi.AccountDraftReasonKindRelationship,
		Label: fmt.Sprintf("%s knows %s (%s)", facts.colleague, facts.contact, facts.band),
	}}
	if facts.deal != "" {
		out = append(out, commonapi.AccountDraftReason{
			Kind:  commonapi.AccountDraftReasonKindDeal,
			Label: facts.deal,
		})
	}
	return out
}

// correspondenceOf folds a contact's own messages into the text a language
// detector reads.
//
// Subjects and bodies together, newest first, which is what the contact-side
// draft folds for the same question. A detector fed record names instead
// answers Unknown for almost every account, and the ask goes out in the wrong
// language to a colleague who reads the right one every day.
func correspondenceOf(said []proposeroles.Message) string {
	var text strings.Builder
	for _, message := range said {
		text.WriteString(message.Subject + "\n" + message.Body + "\n\n")
	}
	return text.String()
}
