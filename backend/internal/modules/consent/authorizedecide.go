// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

// Turning a resolution into a decision: what the engine concluded the message
// is, and whether that alone permits it.
//
// Split from authorizetransmit.go for the file-length ceiling, and the seam is
// the honest one — that file answers "who is this recipient and what stops
// them", and this one answers "what is this message and does the record carry
// it". The two are asked in order and are separate questions.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// resolveAndRecord answers the half of the question that rests on evidence, for
// EITHER subject kind, and writes the ground down when it holds.
//
// Shared by the contact arm and the lead arm because it is one invariant: a
// category borne out by the record allows on that ground, and the ground is
// recorded before the send relies on it. Two spellings of that would be two
// answers, and the lead one is the copy that would rot — leads reach this code
// far less often than contacts do.
//
// The returned resolution's Supported reports whether it settled. When it did
// not, the caller asks its own subject kind's grant, which is the only part
// that differs. A contact's is VerdictForRecipient and a lead's is
// grantedForLead, and each reads a column the other's query does not.
func (g *Gate) resolveAndRecord(ctx context.Context, tx pgx.Tx, req commsauthz.Request, subject subjectRef, phase commsauthz.Phase, stops []liveStop) (resolution, error) {
	res, err := g.resolveCategory(ctx, tx, req, subject)
	if err != nil {
		return resolution{}, err
	}
	if !res.Supported {
		return res, nil
	}
	if res, err = settlePackBasisTx(ctx, tx, subject, res); err != nil {
		return resolution{}, err
	}
	// The ground goes on the record BEFORE the message is permitted on it.
	// A basis written afterwards would be describing a send that already
	// happened, and one never written at all is the gap that made the
	// subject-access export answer "we relied on nothing".
	// RECORDED AT STAGING ONLY, and the phase is why. A basis is scoped
	// to the conversation it was earned on, and that scope comes from the
	// anchor — which communication_decision does not store, so the transmit
	// phase cannot recover it. A transmit-phase write would therefore be an
	// UNSCOPED row matching every other unscoped one, collapsing the thread
	// separation staging established. Transmit still re-checks the
	// evidence; what it does not do is write a second, weaker record of it.
	// NOT WHILE A SUPPRESSION BINDS THIS MESSAGE. A basis row asserts we hold a
	// lawful ground to write to this contact; writing one about somebody whose
	// processing is restricted is itself processing, and it lands in their own
	// Art. 15 export as a claim made after they said stop. The category is
	// still resolved — the decision row records what the message was — but the
	// ground is not written down.
	//
	// BINDS, not merely stands. This asked whether the subject held any live
	// stop at all, which is a different question: an objection to marketing
	// does not reach an invoice, and the invoice goes out lawfully with no
	// record of the ground it went out on. Their own Art. 15 export then
	// answered "we relied on nothing" for a send that was in fact lawful —
	// the exact gap the paragraph above says this write exists to close.
	//
	// res.Category is what the decision resolves to on every path that reaches
	// here: the supported arm sets d.Resolved from it whether it allows,
	// contradicts, or finds a withdrawal. So this is the same test
	// applySuppression will apply to the same message, asked once earlier.
	//
	// NIL PURPOSE, and not because one is merely unavailable yet: this write
	// is reached only on the SUPPORTED arm, and every supported arm returns
	// above legacyVerdictFor without consulting a purpose key at all. A send
	// resolved on a thread or a live deal has no purpose for a narrow stop to
	// match, so nil is the purpose it will still have when applySuppression
	// asks — the same answer, not a guess standing in for one.
	if phase == commsauthz.PhaseStaging && !suppressionBindsAny(stops, res.Category, nil) &&
		!objectionBindsResolution(res, stops) {
		// The validator read the named deal without a lock. Holding it here makes
		// an archive wait until the basis that rests on it commits.
		if req.Evidence.DealID != (ids.UUID{}) {
			if err := auth.EnsureLinkTarget(ctx, tx, "deal", req.Evidence.DealID); err != nil {
				return resolution{}, err
			}
		}
		if err := recordBasis(ctx, tx, subject, res, req, packRulesFor(subject.Country)); err != nil {
			return resolution{}, err
		}
	}
	return res, nil
}

// objectionBindsResolution reports whether a broad marketing objection binds a
// resolution that asked for it (resolution.MarketingStopsBind). It binds when
// it is no older than the request the quote rests on: the contact opted out
// after asking. A request recorded after the objection carries the quote. A
// narrow objection names a marketing purpose, which a quote does not have.
func objectionBindsResolution(res resolution, stops []liveStop) bool {
	if !res.MarketingStopsBind {
		return false
	}
	for _, s := range stops {
		if s.Kind == commsauthz.ReasonObjection && s.PurposeID == nil &&
			!s.RecordedAt.Before(res.RequestedAt) {
			return true
		}
	}
	return false
}

// denyByObjection is the refusal objectionBindsResolution asks for. The
// suppression is the objection. The reason says it came after the request, so
// the send screen asks the rep to confirm with the contact first.
func denyByObjection(d commsauthz.Decision, res resolution) commsauthz.Decision {
	d.Resolved = res.Category
	d.Verdict = commsauthz.VerdictDeny
	d.ReasonCode = commsauthz.ReasonOptedOutAfterRequest
	d.Suppression = commsauthz.ReasonObjection
	return d
}

// allowOn stamps a decision with a resolution the record bore out.
//
// This is the arm the old model had no way to reach: a reply to a thread the
// subject started needed no consent row, and the purpose gate had no way to
// know it was a reply.
func allowOn(d commsauthz.Decision, res resolution) commsauthz.Decision {
	d.Resolved = res.Category
	d.Verdict = commsauthz.VerdictAllow
	d.ReasonCode = commsauthz.ReasonAllowed
	d.Basis = res.Basis
	d.LawfulBasisMissing = res.BasisMissing
	return d
}

// contradictsClaim answers whether the caller named a category the record does
// not bear out.
//
// ONE spelling, because the two paths that ask it would otherwise be two
// answers to one question — and the first fix here proved that: the guard lived
// on the legacy path alone, so a message whose thread or live deal resolved a
// category the caller had not claimed went through with the claim never put to
// anything. An empty claim is not a contradiction: naming nothing is how a
// caller says the record should decide.
func contradictsClaim(claimed, resolved commsauthz.Category) bool {
	return claimed != "" && claimed != resolved
}

// claimYieldsToEvidence reports whether a claim the evidence contradicts gives
// way to that evidence. Every claim does except marketing. A "requested
// follow-up" written from the recipient's own open deal is sent as the deal
// follow-up, and the claim stays in Requested. A marketing claim never yields:
// an objection to marketing binds the category the sender named.
func claimYieldsToEvidence(claimed commsauthz.Category) bool {
	return claimed != commsauthz.CategoryMarketing
}

// putClaimToEvidence puts the caller's claim to the category the evidence
// resolved. A contradicted claim is kept in Requested; denied is true when the
// claim does not yield. The contact and the lead arm both call it, so a
// marketing claim binds a lead as it binds a contact.
func putClaimToEvidence(d commsauthz.Decision, claimed, resolved commsauthz.Category) (commsauthz.Decision, bool) {
	if !contradictsClaim(claimed, resolved) {
		return d, false
	}
	d.Requested = claimed
	if claimYieldsToEvidence(claimed) {
		return d, false
	}
	return denyContradiction(d, resolved), true
}

// unsupportedClaimAwaitsAnswer reports whether an unsupported claim is a
// question for the sender rather than a purpose nothing defines. That holds when
// the claim is in the vocabulary and the caller named no legacy purpose key.
// Both subject arms ask it, so a lead and a contact get the same answer.
func unsupportedClaimAwaitsAnswer(claimed commsauthz.Category, purposeKey string) bool {
	return purposeKey == "" && claimed != "" && claimed.Valid()
}

// denyContradiction is the refusal both paths give, with Resolved carrying the
// RECORD's reading rather than the claim. An unproven claim must never reach
// that column: it selects the rollout mode and decides whether the advertising
// ceiling is counted, so a caller who set it would hold both
// (TestAnUnsupportedClaimIsRecordedButNeverResolvedTo). The claim is already in
// Requested, so the row still says what was asked for, what the record read,
// and that the two disagree.
func denyContradiction(d commsauthz.Decision, resolved commsauthz.Category) commsauthz.Decision {
	d.Resolved = resolved
	d.Verdict = commsauthz.VerdictDeny
	d.ReasonCode = commsauthz.ReasonClaimContradictsResolution
	return d
}

// decideResolved answers about a contact once nothing suppresses them: what the
// record says this message is, and whether that is supported.
//
// The resolution decides the CATEGORY and the legacy verdict decides the
// PERMISSION, and both are recorded. Keeping them separate is what makes the
// engine measurable: a row can say "this is a reply, and the old gate refused
// it", which is exactly the disagreement a rollout needs to see before anybody
// flips a mode.
//
// Also returns the send's own resolved PURPOSE, for applySuppression: nil on
// the evidence arms below (a thread or a live deal names a category, never a
// purpose key), and set once legacyVerdictFor has read one off the record.
func (g *Gate) decideResolved(ctx context.Context, tx pgx.Tx, req commsauthz.Request, subject subjectRef, d commsauthz.Decision, phase commsauthz.Phase, stops []liveStop) (commsauthz.Decision, *ids.UUID, error) {
	res, err := g.resolveAndRecord(ctx, tx, req, subject, phase, stops)
	if err != nil {
		return commsauthz.Decision{}, nil, err
	}
	d = withCheckedEvidence(d, req, res)
	if res.Supported {
		// The claim first, because the record bearing out a category is not the
		// same as the caller having named it. A sender who says "this is
		// marketing" about a thread the subject replied into is asking for two
		// things at once, and the withdrawal read below would be asked about
		// reply_to_inbound — so a live objection to direct marketing would
		// never be put to a message its own sender called marketing.
		var denied bool
		d, denied = putClaimToEvidence(d, req.Context, res.Category)
		if denied {
			return d, nil, nil
		}
		if objectionBindsResolution(res, stops) {
			return denyByObjection(d, res), nil, nil
		}
		// The record bears the category out — and the subject may still have
		// said stop. The evidence arms never read contact_consent, so this is
		// the only place a withdrawal is put to them.
		stopped, err := withdrawalCovers(ctx, tx, subject, res.Category)
		if err != nil {
			return commsauthz.Decision{}, nil, err
		}
		if stopped {
			d.Resolved = res.Category
			d.Verdict = commsauthz.VerdictDeny
			d.ReasonCode = commsauthz.ReasonConsentWithdrawn
			return d, nil, nil
		}
		return allowOn(d, res), nil, nil
	}
	// AN UNSUPPORTED CLAIM IS RECORDED, NEVER RESOLVED TO.
	//
	// Resolved steers two things that decide whether mail goes out: which
	// rollout mode applies (Effective reads modeFor(d.Resolved)) and whether
	// the jurisdiction's advertising ceiling is counted at all
	// (applyFrequencyCap returns early unless Resolved is marketing). Letting
	// an unproven claim set it would hand a caller both — a marketing send
	// claiming active_deal_followup would skip the ceiling, and its decision
	// row would then not count against the next send either, degrading the
	// ceiling for that address permanently.
	//
	// So the claim goes to Requested, which is exactly the column that exists
	// to record what somebody asked for, and Resolved stays with what the
	// engine itself worked out.
	//
	// TWO GUARDS HOLD THIS, and either alone is sufficient: not assigning here,
	// and legacyVerdictFor assigning Resolved from the purpose class below.
	// Said out loud because a mutation check on either one PASSES — the other
	// covers it — so a reader who deletes one sees a green suite and concludes
	// it was redundant. Only reverting both together fails
	// TestAnUnsupportedClaimIsRecordedButNeverResolvedTo, which is what that
	// test's own comment records.
	d.Requested = res.Category
	claimed, purposeKey, err := verdictQuestion(ctx, tx, req, res)
	if err != nil {
		return commsauthz.Decision{}, nil, err
	}
	return g.legacyVerdictFor(ctx, tx, subject.ID, subject.Country, purposeKey, claimed, res, d, stops, req, phase)
}

// verdictQuestion is the claim and purpose key an unsupported resolution puts
// to the consent verdict. An offer is asked as marketing. Its purpose counts
// only when it is a marketing one, because a correspondence key would let the
// verdict allow the offer on a recent exchange.
func verdictQuestion(ctx context.Context, tx pgx.Tx, req commsauthz.Request, res resolution) (commsauthz.Category, string, error) {
	if !res.ReadAsOffer {
		return req.Context, req.LegacyPurposeKey, nil
	}
	purpose, defined, err := purposeRowFor(ctx, tx, req.LegacyPurposeKey)
	if err != nil || !defined || purpose.Class != ClassMarketing {
		return commsauthz.CategoryMarketing, "", err
	}
	return commsauthz.CategoryMarketing, req.LegacyPurposeKey, nil
}

// legacyVerdictFor answers on the old purpose model when the record supports no
// category on its own.
//
// It calls VerdictForRecipient rather than reimplementing the class model. So
// the engine, the legacy transmit gate and the guard endpoint answer with one
// body of code (verdictFor). A second implementation
// here would be a second answer, and the one that stopped matching would look
// exactly like the one that still did.
//
// Also returns the purpose this send resolved to, once defined below: the
// caller's suppression re-check needs it to tell a narrow row that binds this
// purpose from one that binds some OTHER marketing purpose, which
// suppressionBinds cannot do from the category alone.
func (g *Gate) legacyVerdictFor(ctx context.Context, tx pgx.Tx, contactID string, country RecipientCountry, purposeKey string, claimed commsauthz.Category, res resolution, d commsauthz.Decision, stops []liveStop, req commsauthz.Request, phase commsauthz.Phase) (commsauthz.Decision, *ids.UUID, error) {
	if unsupportedClaimAwaitsAnswer(claimed, purposeKey) {
		d.Verdict = commsauthz.VerdictReview
		d.ReasonCode = res.Reason
		return d, nil, nil
	}
	purpose, defined, err := purposeRowFor(ctx, tx, purposeKey)
	if err != nil {
		return commsauthz.Decision{}, nil, err
	}
	if !defined {
		d.Verdict = commsauthz.VerdictDeny
		d.ReasonCode = commsauthz.ReasonUnknownPurpose
		// No purpose was resolved at all — not even a wrong one — so nothing
		// downstream may narrow a suppression to it.
		return d, nil, nil
	}
	// Parsed once here rather than deferred to the caller: every return below
	// this point has a purpose ON THE RECORD, whatever the verdict on it turns
	// out to be — a send denied for contradicting its own purpose still named
	// one, and applySuppression's job is to ask about THAT send, not to redo
	// the resolution.
	purposeID, err := ids.Parse(purpose.ID)
	if err != nil {
		return commsauthz.Decision{}, nil, fmt.Errorf("consent: the resolved purpose is not an id: %w", err)
	}
	// The engine's OWN reading of what this message is, derived from the
	// purpose row rather than from anything a caller said.
	//
	// The second of the two guards named in decideResolved: this assignment
	// alone would correct a claim that reached Resolved, and not assigning
	// there alone would keep it out. Neither is redundant — they fail in
	// different directions, and a decision that never reaches this function
	// (the supported arm) is covered only by the first.
	fromPurpose := resolutionForClass(purpose.Class).Category

	// A CLAIM AND A PURPOSE THAT DISAGREE ARE REFUSED, never reconciled.
	//
	// The caller said what this message IS and named a purpose key meaning
	// something else. Taking the purpose's reading is not a conservative
	// fallback, it is a downgrade the caller did not ask for and cannot see: a
	// send claiming `marketing` under the `business_correspondence` key
	// resolved to reply_to_inbound, which the correspondence arm authorizes on
	// any recent exchange with that contact — not evidence that THIS message is
	// a reply to anything. The message then went out as correspondence
	// carrying promotional content.
	//
	// And it went out past the subject. An Art. 21 objection binds
	// CategoryMarketing and is tested against Resolved, so a message remapped
	// to reply_to_inbound was never put to it: the stop was recorded, appeared
	// in the subject's own export, and did not stop the mail.
	//
	// Resolved still takes the PURPOSE'S reading, not the claim. An unproven
	// claim must never reach that column — it selects the rollout mode and
	// decides whether the advertising ceiling is counted, so a caller who set
	// it would hold both (TestAnUnsupportedClaimIsRecordedButNeverResolvedTo).
	// The claim is already in Requested, which is the column that exists for
	// it, so the row still says both things: what was asked for, what it would
	// have been read as, and that the two disagree.
	d.Resolved = fromPurpose
	if contradictsClaim(claimed, fromPurpose) {
		return denyContradiction(d, fromPurpose), &purposeID, nil
	}

	w := packRulesFor(country)
	marketing := w.marketingContext(req.SendingEntity).sentBy(req.SendingMember, req.Addressees == 1)
	now := time.Now()
	verdict, err := VerdictForRecipient(ctx, tx, contactID, d.Recipient.Email, purpose, now.Add(-w.reply), now, marketing)
	if err != nil {
		return commsauthz.Decision{}, nil, err
	}
	switch verdict.State {
	case VerdictAllowed:
		// THE TRANSACTIONAL CLASS DOES NOT CARRY ITSELF ON THE SEND PATH.
		//
		// The verdict allows ClassTransactional unconditionally. Art 6(1)(b)
		// makes the contract the basis, and the guard endpoint has to say so
		// about a contact who has an invoice coming. But that answer is about a
		// contact, and this function is about a message. We are here only
		// because resolveCategory found nothing supporting this one (no thread,
		// no live deal, no accepted claim). resolutionForClass already said so
		// with legacy_transactional_unevidenced.
		//
		// Taking the allow anyway is what let any message calling itself
		// operational become one, on nothing but the purpose key. The lead arm
		// closed this hole already (TestALeadTakesNoAuthorityFromATransactionalPurpose);
		// this is the same hole for contacts, and the reason code is the one the
		// resolution had picked before the legacy gate overrode it.
		//
		// The guard endpoint and the legacy gate keep the verdict's answer. An
		// invoice with real evidence resolves as supported and returns from
		// decideResolved's supported arm, never reaching here.
		if purpose.Class == ClassTransactional {
			d.Verdict = commsauthz.VerdictReview
			d.ReasonCode = commsauthz.ReasonLegacyTransactionalUnevidenced
			break
		}
		// A basis this call DERIVED is written down before the send relies on
		// it (Art. 5(2)). The engine is the only authority now, so it is the
		// only thing left that can make that record: grantedForRecipient used
		// to stamp here, and nothing calls it on the send path any more.
		// Not while a suppression BINDS, for recordBasis's reason and with its
		// correction: the stamp writes a consent_qualifying_event asserting a
		// ground to correspond, and a stop that does not reach this category —
		// or reaches marketing but names another purpose — is not a reason to
		// leave that ground unrecorded. fromPurpose is the category this arm
		// resolves to and purposeID the purpose it resolved through, so the
		// test is the one applySuppression will apply.
		if phase == commsauthz.PhaseStaging {
			if err := stampDerivedBasis(ctx, tx, contactID, verdict,
				suppressionBindsAny(stops, fromPurpose, &purposeID)); err != nil {
				return commsauthz.Decision{}, nil, err
			}
		}
		d.Verdict = commsauthz.VerdictAllow
		d.ReasonCode = commsauthz.ReasonAllowed
		d.Basis = basisForClass(purpose.Class)
		if verdict.ExistingCustomer != nil {
			d.Basis = commsauthz.BasisExistingCustomerException
			d.ExistingCustomer = verdict.ExistingCustomer
		}
		// No lawful-basis value names "allowed until refused", so the row
		// records none and its reason code says why the send was allowed.
		if verdict.ReasonCode == ReasonOptOutAllowed {
			d.Basis, d.ReasonCode = "", commsauthz.ReasonOptOutAllowed
		}
	case VerdictBlocked:
		d.Verdict = commsauthz.VerdictDeny
		d.ReasonCode = blockedReasonCode(verdict)
	default:
		// The resolution's own reason, not a blanket "no marketing consent".
		// An unevidenced operational claim and an unconsented marketing send
		// are different problems with different fixes, and a reader who is
		// told the wrong one goes looking in the wrong place.
		d.Verdict = commsauthz.VerdictReview
		d.ReasonCode = res.Reason
	}
	return d, &purposeID, nil
}

func withCheckedEvidence(d commsauthz.Decision, req commsauthz.Request, res resolution) commsauthz.Decision {
	// Unchecked record IDs must not acquire the worker's broader read scope.
	if res.EvidenceChecked {
		d.Evidence = req.Evidence
	}
	return d
}
