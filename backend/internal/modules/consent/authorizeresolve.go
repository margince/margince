// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

// What a message IS, worked out from where it came from rather than from the
// label its sender put on it.
//
// The old model asked one question — which consent_purpose was named — and a
// purpose is a caller-supplied string. `transactional` was an unconditional
// allow, so any message that called itself operational was one. That is the
// escape hatch this file closes: a caller may CLAIM a category, and the engine
// decides which one the record actually supports.
//
// Resolution is separate from authorization on purpose. This file answers "what
// kind of message is this", and the validators answer "is there evidence for
// that kind". Keeping them apart is what lets a decision row record a claim the
// engine disagreed with, which is the disagreement the decision record exists to
// make visible.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/jurisdiction"
)

// resolution is what the engine concluded a message is, and why.
type resolution struct {
	// Category is what the message actually is, which may not be what the
	// caller claimed.
	Category commsauthz.Category
	// Basis is the lawful ground the category rests on when it is supported.
	Basis commsauthz.Basis
	// Supported reports whether the record bears the category out. False means
	// the decision is a review with Reason naming what is missing — never a
	// silent downgrade to something weaker that happens to be allowed.
	Supported bool
	// Reason is the code an unsupported resolution carries.
	Reason string
	// EvidenceChecked reports that this resolution went through validate, and
	// therefore through refuseUnreadableEvidence — the caller was shown to hold
	// the grants for every record they named.
	//
	// It gates what may be written to the decision row for the transmit phase
	// to re-read. The thread and live-deal arms answer BEFORE validate runs, so
	// a message allowed by one of them has evidence ids nobody has checked the
	// caller may see. Carrying those forward would hand them to the transmit
	// phase, which runs under the system principal — auth.Require returns nil
	// for it — and so would turn an unchecked id into an authorization the
	// sender could not have obtained themselves.
	EvidenceChecked bool
	// MarketingStopsBind says a broad marketing objection recorded at or after
	// RequestedAt binds this resolution. It is set on a quote that rests on a
	// recorded request alone, and RequestedAt is that request's date.
	MarketingStopsBind bool
	RequestedAt        time.Time
	// BasisMissing says the recipient's pack has no legitimate-interest basis
	// and the record holds no basis that pack accepts for this use.
	BasisMissing bool
	// ReadAsOffer says the authored words made an offer and nothing on record
	// carried it, so the verdict asks about marketing whatever was claimed.
	ReadAsOffer bool
}

// resolveCategory works out what this message is for one recipient.
//
// The ORDER is the rule, and it runs from strongest evidence to weakest:
//
//  1. A thread the subject started. If this recipient is on the anchor's
//     thread, the message is a reply whatever anyone claimed — the subject
//     wrote to us and has not withdrawn, and that is the strongest ground a
//     message can have. It is checked first so a rep who mislabels a reply
//     still gets a reply.
//  2. A live deal in the links. An opportunity the recipient is a stakeholder
//     on supports an unprompted follow-up.
//  3. The claimed category, where the claim is one the caller may make and the
//     evidence bears out.
//  4. The legacy purpose class, mapped conservatively.
//
// An authored offer (Evidence.AuthoredOffer) skips arm 1: a reply into a thread
// does not make a new offer correspondence. The live deal and a claim other than
// a reply are asked as usual, then a quote the subject asked for. Otherwise the
// message is marketing, and the consent verdict decides.
//
// Nothing here consults the caller's word before the record. A claim is
// evidence about intent and never about lawfulness, so it is checked against
// the tables rather than believed.
//
// WHERE THE ANCHOR AND LINKS COME FROM matters, because both admit a message on
// their own. They are not raw request fields by the time they reach here: the
// send path resolves them through SendOrigin.resolve, which reads the anchor
// with GetActivity under the caller's row scope and puts every named record
// through auth.EnsureLinkTarget — deliberately BEFORE the consent gate, so a
// caller naming a record they cannot see is refused there rather than reaching
// a gate that answers about recipients. A future caller that reaches this
// without that probe would be handing the engine unvalidated ids, and both
// supported arms would then be reachable by naming a stranger's deal.
// repliedIntoThisConversation asks the thread arm however the conversation is
// named in this phase.
//
// The anchor is preferred because it is what the caller pointed at. The thread
// key is the transmit phase's only handle: no anchor survives on
// communication_decision, and a reply allowed at staging that cannot be
// re-derived at transmit is parked rather than sent.
func (g *Gate) repliedIntoThisConversation(ctx context.Context, tx pgx.Tx, req commsauthz.Request, subject subjectRef) (bool, error) {
	if req.AnchorActivityID != (ids.UUID{}) {
		return repliesToTheSubject(ctx, tx, req.AnchorActivityID, subject)
	}
	return wroteIntoThread(ctx, tx, req.ThreadKey, subject)
}

func (g *Gate) resolveCategory(ctx context.Context, tx pgx.Tx, req commsauthz.Request, subject subjectRef) (resolution, error) {
	if req.Evidence.AuthoredOffer {
		return g.resolveOffer(ctx, tx, req, subject)
	}
	replied, err := g.repliedIntoThisConversation(ctx, tx, req, subject)
	if err != nil {
		return resolution{}, err
	}
	if replied {
		return resolution{
			Category:  commsauthz.CategoryReplyToInbound,
			Basis:     commsauthz.BasisSubjectInitiatedCorrespondence,
			Supported: true,
		}, nil
	}
	copied, err := copiedOnThisMatter(ctx, tx, req, subject)
	if err != nil {
		return resolution{}, err
	}
	if copied {
		return resolution{
			Category:  commsauthz.CategoryReplyToInbound,
			Basis:     commsauthz.BasisLegitimateInterests,
			Supported: true,
		}, nil
	}
	if live, err := g.resolveLiveDeal(ctx, tx, req, subject); err != nil || live.Supported {
		return live, err
	}
	return g.resolveFromClaimAndPurpose(ctx, tx, req, subject)
}

// resolveLiveDeal is arm 2: a live deal the recipient is a stakeholder on.
func (g *Gate) resolveLiveDeal(ctx context.Context, tx pgx.Tx, req commsauthz.Request, subject subjectRef) (resolution, error) {
	live, err := requestedNegotiation(ctx, tx, req.Links, subject)
	if err != nil || !live {
		return resolution{}, err
	}
	return resolution{
		Category:  commsauthz.CategoryActiveDealFollowup,
		Basis:     commsauthz.BasisLegitimateInterests,
		Supported: true,
	}, nil
}

// resolveOffer resolves a message whose authored words make an offer, in the
// order resolveCategory names for one.
func (g *Gate) resolveOffer(ctx context.Context, tx pgx.Tx, req commsauthz.Request, subject subjectRef) (resolution, error) {
	if live, err := g.resolveLiveDeal(ctx, tx, req, subject); err != nil || live.Supported {
		return live, err
	}
	if req.Context != "" && req.Context != commsauthz.CategoryReplyToInbound {
		return g.resolveFromClaimAndPurpose(ctx, tx, req, subject)
	}
	quote, err := g.validate(ctx, tx, req, subject, commsauthz.CategoryPrecontractQuote, packRulesFor(subject.Country))
	if err != nil || quote.Supported {
		return quote, err
	}
	offer := resolutionForClass(ClassMarketing)
	offer.ReadAsOffer = true
	return offer, nil
}

// resolveFromClaimAndPurpose is the fallback when no thread and no live deal
// support the message: the caller's claim, then the legacy purpose.
//
// A claim the record does not bear out becomes a REVIEW naming what is missing,
// never a quiet downgrade to a weaker category that happens to be allowed. A
// rep who says "this is an invoice" and has no invoice should be told so; being
// silently re-labelled as marketing and refused for want of consent would send
// them looking in entirely the wrong place.
func (g *Gate) resolveFromClaimAndPurpose(ctx context.Context, tx pgx.Tx, req commsauthz.Request, subject subjectRef) (resolution, error) {
	if req.Context != "" {
		if !req.Context.Valid() {
			// A category outside the closed vocabulary. The send doors already
			// refuse one (activities/sendcontext.go), so reaching here means a
			// caller got past them or a stored claim predates a vocabulary
			// change — either way the engine knows nothing about it and says
			// so, rather than treating an unreadable claim as an ordinary
			// unevidenced one.
			return resolution{
				Category:  commsauthz.CategoryMarketing,
				Supported: false,
				Reason:    commsauthz.ReasonUnknownPurpose,
			}, nil
		}
		return g.validateFamily(ctx, tx, req, subject)
	}
	purpose, defined, err := purposeRowFor(ctx, tx, req.LegacyPurposeKey)
	if err != nil {
		return resolution{}, err
	}
	if !defined {
		return resolution{
			Category:  commsauthz.CategoryMarketing,
			Supported: false,
			Reason:    commsauthz.ReasonUnknownPurpose,
		}, nil
	}
	return resolutionForClass(purpose.Class), nil
}

// claimFamilies are the categories one answer in the composer stands for. The
// first of each is the broad answer a rep gives: "they asked for it" or
// "existing customer". Which narrower category the record bears out is the
// engine's to find. A narrow claim never widens: an invoice claim with no
// invoice stays an unsupported invoice claim.
var claimFamilies = [][]commsauthz.Category{
	{commsauthz.CategoryRequestedFollowup, commsauthz.CategoryPrecontractQuote},
	{commsauthz.CategoryCustomerService, commsauthz.CategoryInvoiceOrPayment, commsauthz.CategoryContractNotice, commsauthz.CategoryAccountNotice},
}

// validateFamily validates the claim, then, for a broad claim, each narrower
// member of its family in order, and answers the first the record bears out.
// With none, it answers the claim's own refusal, so the review names what the
// rep claimed.
func (g *Gate) validateFamily(ctx context.Context, tx pgx.Tx, req commsauthz.Request, subject subjectRef) (resolution, error) {
	rules := packRulesFor(subject.Country)
	claimed, err := g.validate(ctx, tx, req, subject, req.Context, rules)
	if err != nil || claimed.Supported {
		return claimed, err
	}
	for _, narrower := range narrowerThan(req.Context) {
		found, err := g.validate(ctx, tx, req, subject, narrower, rules)
		if err != nil || found.Supported {
			return found, err
		}
	}
	return claimed, nil
}

// narrowerThan answers the narrower members of the family a broad claim heads,
// and nothing for any other claim.
func narrowerThan(claim commsauthz.Category) []commsauthz.Category {
	for _, family := range claimFamilies {
		if family[0] == claim {
			return family[1:]
		}
	}
	return nil
}

// resolutionForClass maps the legacy purpose class conservatively.
//
// The transactional class is the one that changes meaning here. It used to be
// an unconditional allow — the escape hatch — and it now resolves to an
// account notice that is NOT supported: an operational claim with no invoice,
// contract or account event behind it is precisely the shape the old model
// could not tell from a cold sales mail. Marking it unsupported records the
// disagreement AND refuses under the shipped posture, which is the point: an
// unproven claim must not select a category.
func resolutionForClass(class Class) resolution {
	switch class {
	case ClassBusinessCorrespondence:
		// The class says correspondence and no thread was found, so what
		// supports it is a qualifying event the verdict path reads. Left
		// unsupported here so the evidence answer comes from one place.
		return resolution{
			Category:  commsauthz.CategoryReplyToInbound,
			Basis:     commsauthz.BasisSubjectInitiatedCorrespondence,
			Supported: false,
			Reason:    commsauthz.ReasonNoEvidence,
		}
	case ClassTransactional:
		return resolution{
			Category:  commsauthz.CategoryAccountNotice,
			Basis:     commsauthz.BasisContract,
			Supported: false,
			Reason:    commsauthz.ReasonLegacyTransactionalUnevidenced,
		}
	default:
		return resolution{
			Category:  commsauthz.CategoryMarketing,
			Basis:     commsauthz.BasisConsent,
			Supported: false,
			Reason:    commsauthz.ReasonNoMarketingConsent,
		}
	}
}

// stagedClaims recovers what each recipient's message was CLAIMED to be, so
// the transmit phase can re-ask the same question.
//
// The transmit request carries no anchor, no links and no claimed context — the
// dispatcher holds a delivery row, not the compose window that produced it. So
// the staging decisions are read back, and they are read back PER RECIPIENT:
// AuthorizeStagingTx writes one row each, and one message can be several things
// at once. A single row taken for the whole delivery would judge every
// recipient by whichever one the query happened to return.
//
// Only the CLAIM and the EVIDENCE POINTERS are carried forward, never the
// engine's earlier resolution. Carrying the resolution would let a message ride
// an answer the record no longer supports — a thread can be archived and a deal
// can close while a delivery waits in the queue — and it would carry one
// recipient's answer onto another's.
//
// The evidence is a different thing from the resolution: an invoice id is a
// question to ask again, not an answer to reuse, and every check that ran at
// staging runs again here against the record as it is now. Without it the
// document validators arrive at transmit with a zero id and refuse a message
// they had supported minutes earlier. See authorizeevidencecarry.go.
func stagedClaims(ctx context.Context, tx pgx.Tx, deliveryID ids.UUID) (map[string]stagedClaim, error) {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT ON (recipient_address) recipient_address, requested_category, evidence,
		       legal_entity_id, purpose_key, data_protection_country
		  FROM communication_decision
		 WHERE delivery_id = $1 AND phase = 'staging'
		 -- id, not decided_at: every row of one staging transaction carries the
		 -- SAME now(), so ordering by time is a tie the planner breaks however
		 -- it likes. uuidv7 is monotonic, so this names the newest row.
		 ORDER BY recipient_address, id DESC`, deliveryID)
	if err != nil {
		return nil, fmt.Errorf("consent: read what this delivery was staged as: %w", err)
	}
	defer rows.Close()

	claims := map[string]stagedClaim{}
	for rows.Next() {
		var address string
		var claimed, purposeKey *string
		var evidence []byte
		var entity *ids.UUID
		var out stagedClaim
		if err := rows.Scan(&address, &claimed, &evidence, &entity, &purposeKey, &out.dataProtection); err != nil {
			return nil, fmt.Errorf("consent: read what this delivery was staged as: %w", err)
		}
		if claimed != nil {
			out.category = commsauthz.Category(*claimed)
		}
		out.evidence = evidenceFrom(evidence, address)
		out.sender = stagedSenderFrom(evidence)
		if entity != nil {
			out.entity = *entity
		}
		if purposeKey != nil {
			out.purposeKey = *purposeKey
		}
		claims[address] = out
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("consent: read what this delivery was staged as: %w", err)
	}
	return claims, nil
}

// stagedRequestFor is the question to ask about ONE recipient at transmit.
//
// A recipient with no staged claim gets none: the purpose key is all there is,
// which is exactly what the engine had before resolution existed. That is the
// right answer for a delivery staged before this code shipped, and it refuses
// nothing that used to send.
//
// The thread key and the links both come from the delivery rather than the
// claim, because they describe the message and not one recipient of it.
func stagedRequestFor(req commsauthz.TransmitRequest, r connector.Recipient, claims map[string]stagedClaim, threadKey string, links []ids.UUID) commsauthz.Request {
	staged := stagedClaimOf(claims, r)
	// The purpose staging judged, held against the delivery's own key: two
	// keys that disagree reach CanonicalPurpose and are refused there.
	purposeKey, deliveryKey := staged.purposeKey, ""
	if purposeKey == "" {
		purposeKey = req.PurposeKey
	} else {
		deliveryKey = req.PurposeKey
	}
	return commsauthz.Request{
		Recipients:       []connector.Recipient{r},
		DeliveryID:       req.DeliveryID,
		Addressees:       len(req.Recipients),
		Context:          staged.category,
		LegacyPurposeKey: purposeKey,
		MarketingPurpose: deliveryKey,
		SendingEntity:    staged.entity,
		// The records this recipient's message was staged on. Re-validated
		// here, never trusted: a voided invoice or an ended employment refuses
		// at transmit exactly as it would have at staging.
		Evidence: staged.evidence,
		// The conversation, carried from the delivery row. Without it the thread
		// arm cannot run at transmit and a reply authorized at staging parks.
		ThreadKey: threadKey,
		// The records this message is filed under, carried the same way.
		// Without it the live-deal arm can never fire at transmit, and a
		// message resolved through a staked deal rather than a thread parks
		// the moment it reaches the ladder.
		Links:   links,
		Subject: req.Subject,
		Body:    req.Body,
	}
}

// deliveryThreadKey reads the conversation a delivery's activity belongs to,
// so the transmit phase can name it without communication_decision having to
// store an anchor of its own.
//
// Read off the ACTIVITY rather than comms_outbound.thread_key: that column is
// populated when a mail message stages, but comms_outbound_shape forces it
// NULL for a channel delivery (1788759372 — the same migration that keeps
// channel_provider off activity_participant, for the identical reason: an
// account id is only unique within its provider, and duplicating a fact the
// activity already carries is one more place for it to drift). Reading
// comms_outbound.thread_key directly therefore answered mail correctly and
// silently starved every channel reply of thread evidence at transmit — the
// exact "stages clean, parks at send" shape closing the purpose-key escape
// hatch was supposed to fix, just moved one phase later.
//
// A reply on a new topic is filed under its own key, and its delivery names the
// message it answers. That message's current key is the conversation staging
// asked about, so transmit asks it too, after any merge.
func deliveryThreadKey(ctx context.Context, tx pgx.Tx, deliveryID ids.UUID) (string, error) {
	var key *string
	err := tx.QueryRow(ctx, `
		SELECT coalesce(answered.thread_key, a.thread_key)
		  FROM comms_outbound o
		  JOIN activity a ON a.id = o.activity_id
		  LEFT JOIN activity answered ON answered.id = o.answers_activity_id
		 WHERE o.id = $1 AND `+auth.ActivityExternalEvidenceClause("a"), deliveryID).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		// The delivery (or its activity) is gone, or the activity is held under
		// a statutory retention restriction. Either way, not this function's
		// answer to give: the caller asks the evidence question with no
		// thread, which refuses rather than reading a hold this transaction
		// runs under the system principal specifically to avoid bypassing.
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("consent: read the delivery's thread: %w", err)
	}
	if key == nil {
		return "", nil
	}
	return *key, nil
}

// deliveryLinks reads the deal ids the delivery's activity is filed under —
// the transmit-phase twin of deliveryThreadKey, and for the same reason:
// TransmitRequest carries no Links of its own (the dispatcher holds a
// delivery row, not the compose window that produced it), so without this the
// live-deal arm can never fire at transmit and every reply resolved through a
// staked deal rather than a thread parks the moment it reaches the ladder.
// activity_link is read directly rather than carried on comms_outbound
// (deliveryThreadKey's column) because it is already the one place the links
// live — a copy here would be a second place for the set to drift from the
// activity's own.
//
// Only deal ids: liveDealInLinks is what reads Request.Links, and a deal id
// is the only shape it asks about.
func deliveryLinks(ctx context.Context, tx pgx.Tx, deliveryID ids.UUID) ([]ids.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT l.deal_id
		  FROM comms_outbound o
		  JOIN activity a ON a.id = o.activity_id
		  JOIN activity_link l ON l.activity_id = o.activity_id AND l.deal_id IS NOT NULL
		 WHERE o.id = $1 AND `+auth.ActivityExternalEvidenceClause("a"), deliveryID)
	if err != nil {
		return nil, fmt.Errorf("consent: read the delivery's linked records: %w", err)
	}
	return storekit.ScanUUIDColumn(rows, "consent: read the delivery's linked records")
}

// stagedClaim is what one recipient's staging decision said.
//
// The category only: communication_decision records no anchor, so the transmit
// phase cannot recover which message this one answers. That is why the basis is
// written at STAGING, where the anchor is still in hand — see recordBasis's
// caller.
type stagedClaim struct {
	// evidence is the ids the message was staged on, re-asked at transmit.
	evidence commsauthz.Evidence
	category commsauthz.Category
	// entity and purposeKey are what staging decided the message for.
	entity     ids.UUID
	purposeKey string
	// dataProtection is the country the staged footer was rendered under.
	dataProtection *string
	// sender is the sending entity's country staging judged under, empty for
	// a row staged before it was recorded.
	sender jurisdiction.Code
}
