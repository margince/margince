// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"fmt"
	"maps"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/recordmerge"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
	extdecl "github.com/margince/margince/backend/pkg/extension/privacy"
)

// MergeLead folds one open lead into another (ADR-0118/A169 §2: "merging two
// leads keeps the older record and carries provenance"). It is the ONE lead
// merge in the system — the review queue's merge disposition runs it. Which
// record survives is the reviewer's call (the queue names the winner); the
// survivor keeps what it holds and takes only what it lacks, the loser's
// timeline and consent move over, and the loser is archived with the pointer
// to where it went. A lead never merges into a contact here — promotion
// (ADR-0008 §4) is the only bridge.
func (s *Store) MergeLead(ctx context.Context, sourceID, targetID ids.LeadID) (crmcontracts.Lead, error) {
	if err := auth.Require(ctx, entityLead, principal.ActionUpdate); err != nil {
		return crmcontracts.Lead{}, err
	}
	if sourceID == targetID {
		return crmcontracts.Lead{}, &recordmerge.MergeSelfError{}
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return crmcontracts.Lead{}, err
	}
	var out crmcontracts.Lead
	err = s.tx(ctx, func(tx pgx.Tx) error {
		active, err := s.activeColumnsIn(ctx, tx, entityLead)
		if err != nil {
			return err
		}
		out, err = s.mergeLeadTx(ctx, tx, sourceID, targetID, active, by)
		return err
	})
	return out, err
}

// mergeLeadTx locks both ends, resolves them, moves the loser's references,
// fills the survivor's gaps, retires the loser and lands the write shape —
// all inside the caller's transaction, under the pair lock that keeps the
// survivor live until commit.
func (s *Store) mergeLeadTx(ctx context.Context, tx pgx.Tx, sourceID, targetID ids.LeadID, active []fieldcatalog.Column, by string) (crmcontracts.Lead, error) {
	// BEFORE LockPair, the order mergeContactTx gives the reason for.
	if err := lockStopsOrSkip(ctx, tx, s.stopCarrier,
		commsauthz.LeadStopSubject(sourceID),
		commsauthz.LeadStopSubject(targetID)); err != nil {
		return crmcontracts.Lead{}, err
	}
	company, err := lockLeadCompanyBeforeLead(ctx, tx, sourceID)
	if err != nil {
		return crmcontracts.Lead{}, err
	}
	if err := screenPairMerge(ctx, tx, entityLead, sourceID.UUID, targetID.UUID); err != nil {
		return crmcontracts.Lead{}, err
	}
	_, tgtLock, err := storekit.LockPair(ctx, tx, entityLead, sourceID.UUID, targetID.UUID)
	err = recordmerge.MissingIsConflict(err)
	if err != nil {
		return crmcontracts.Lead{}, err
	}
	if ctx, err = admitDuplicatePairMerge(ctx, tx, entityLead, sourceID.UUID, targetID.UUID); err != nil {
		return crmcontracts.Lead{}, err
	}
	if err := refuseWebsiteLeadNotYetTold(ctx, tx, sourceID.UUID, targetID.UUID); err != nil {
		return crmcontracts.Lead{}, err
	}
	if err := s.refuseMergeWithDependents(ctx, tx, extdecl.Lead, sourceID.UUID); err != nil {
		return crmcontracts.Lead{}, err
	}
	src, tgt, err := recordmerge.Pair(ctx, tx, entityLead, sourceID, targetID, nil, readLeadMergeState)
	if err != nil {
		return crmcontracts.Lead{}, err
	}
	if err := s.carryLeadToLeadTx(ctx, tx, sourceID, targetID, by); err != nil {
		return crmcontracts.Lead{}, err
	}
	if err := retireStaleCandidates(ctx, tx, sourceID); err != nil {
		return crmcontracts.Lead{}, err
	}
	// The loser retires BEFORE the survivor takes its keys: email is unique
	// among LIVE leads, so a fill that ran first would collide with the row
	// about to be archived.
	if err := recordmerge.ArchiveMergedAway(ctx, tx, entityLead, sourceID.UUID, targetID.UUID); err != nil {
		return crmcontracts.Lead{}, fmt.Errorf("retire merged-away lead: %w", err)
	}
	p := buildLeadSurvivorshipPatch(tgt, src)
	if err := carryLeadMarks(ctx, tx, p, sourceID, targetID); err != nil {
		return crmcontracts.Lead{}, err
	}
	if err := carryLeadCompanyLink(ctx, tx, p, tgt, src, company); err != nil {
		return crmcontracts.Lead{}, err
	}
	if !p.Empty() {
		if err := p.ApplyLocked(ctx, tx, tgtLock); err != nil {
			return crmcontracts.Lead{}, fmt.Errorf("apply lead survivorship fill: %w", err)
		}
	}
	if err := carryKeptProvenance(ctx, tx, entityLead, sourceID.UUID, targetID.UUID, p.After()); err != nil {
		return crmcontracts.Lead{}, err
	}
	auditID, err := storekit.Audit(ctx, tx, "merge", entityLead, sourceID.UUID,
		map[string]any{auditKeyMergedInto: nil},
		map[string]any{auditKeyMergedInto: targetID, auditKeyFilled: filledColumns(p.After())})
	if err != nil {
		return crmcontracts.Lead{}, fmt.Errorf("audit lead merge: %w", err)
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, sourceID.UUID, crmcontracts.PublicEventLeadMerged{
		MergedFromId: openapi_types.UUID(sourceID.UUID), MergedIntoId: openapi_types.UUID(targetID.UUID),
	}); err != nil {
		return crmcontracts.Lead{}, fmt.Errorf("emit lead.merged: %w", err)
	}
	before := map[string]any{auditKeyMergedFrom: nil}
	after := map[string]any{auditKeyMergedFrom: sourceID.UUID}
	maps.Copy(before, p.Before())
	maps.Copy(after, p.After())
	if _, err := storekit.Audit(ctx, tx, "merge", entityLead, targetID.UUID, before, after); err != nil {
		return crmcontracts.Lead{}, fmt.Errorf("audit lead merge on the survivor: %w", err)
	}
	// The survivor now holds the retired lead's activities and hand-set
	// factors, so its stored score is scored again from them.
	if err := recomputeLeadScoreTx(ctx, tx, targetID, time.Now().UTC()); err != nil {
		return crmcontracts.Lead{}, fmt.Errorf("score the surviving lead: %w", err)
	}
	out, err := readLead(ctx, tx, targetID, storekit.LiveOnly, active)
	if err != nil {
		return crmcontracts.Lead{}, fmt.Errorf("read surviving lead: %w", err)
	}
	return out, nil
}

// carryLeadToLeadTx moves everything the merged-away lead holds onto the
// survivor. Its activities, consent, open work and memberships are contacts'
// tables. Its stops, overrides and consent links are consent's, so a port
// carries them (stopcarry.go, overridecarry.go, satellitecarry.go).
func (s *Store) carryLeadToLeadTx(ctx context.Context, tx pgx.Tx, sourceID, targetID ids.LeadID, by string) error {
	if err := carryLeadActivitiesToLead(ctx, tx, sourceID, targetID); err != nil {
		return err
	}
	if err := carryLeadConsentToLead(ctx, tx, sourceID, targetID, by); err != nil {
		return err
	}
	from, to := commsauthz.LeadStopSubject(sourceID), commsauthz.LeadStopSubject(targetID)
	if err := s.carryStopsTx(ctx, tx, from, to); err != nil {
		return fmt.Errorf("carry the merged-away lead's stops: %w", err)
	}
	if err := s.carryOverridesTx(ctx, tx, from, to); err != nil {
		return fmt.Errorf("carry the merged-away lead's send overrides: %w", err)
	}
	if err := s.carryConsentSatellitesTx(ctx, tx, from, to); err != nil {
		return fmt.Errorf("carry the merged-away lead's consent links: %w", err)
	}
	if err := carryLeadWorkToLead(ctx, tx, sourceID, targetID); err != nil {
		return err
	}
	if err := s.carryInitiativePlacesTx(ctx, tx, sourceID, targetID); err != nil {
		return fmt.Errorf("carry the merged-away lead's initiative places: %w", err)
	}
	if err := s.carryGrantsTx(ctx, tx, entityLead, sourceID.UUID, targetID.UUID); err != nil {
		return fmt.Errorf("carry the merged-away lead's grants: %w", err)
	}
	// The polymorphic references, which carry no foreign key naming a lead and
	// so cannot be found by one.
	//
	// The contact and company merges have always called this. The lead merge
	// did not. So six kinds of row stayed where no read returns them: drafts,
	// verdicts, notices, attachments, commitments and signals.
	if err := recordmerge.MoveKindIDRows(ctx, tx, s.extensions.Reach(), entityLead, sourceID.UUID, targetID.UUID); err != nil {
		return fmt.Errorf("carry the merged-away lead's references by kind and id: %w", err)
	}
	return recordmerge.RelinkMemberships(ctx, tx, entityLead, sourceID.UUID, targetID.UUID)
}

// readLeadMergeState reads one end of a lead merge: the live lead, or — for
// an archived one — where it went, so the caller can say "already merged
// into X" rather than a bare not-found. Only an OPEN lead merges: a promoted
// or disqualified lead is archived and answers not-found here, which is the
// right refusal — its story is told by the promotion or the disqualification.
func readLeadMergeState(ctx context.Context, tx pgx.Tx, id ids.LeadID) (crmcontracts.Lead, *ids.UUID, error) {
	lead, err := readLead(ctx, tx, id, storekit.IncludeArchived, nil)
	if err != nil {
		return crmcontracts.Lead{}, nil, err
	}
	if lead.ArchivedAt == nil {
		return lead, nil, nil
	}
	var mergedInto *ids.UUID
	if err := tx.QueryRow(ctx, `SELECT merged_into_id FROM lead WHERE id = $1`, id).Scan(&mergedInto); err != nil {
		return crmcontracts.Lead{}, nil, fmt.Errorf("read lead merge pointer: %w", err)
	}
	return crmcontracts.Lead{}, mergedInto, apperrors.ErrNotFound
}

// buildLeadSurvivorshipPatch folds the loser's values onto the survivor
// fill-only: the survivor never loses what it holds. The exact keys move too
// — an address the loser had and the survivor lacks is the strongest thing
// the pair shares, and leaving it on an archived row would let a third
// capture of the same contact land as a fresh lead.
func buildLeadSurvivorshipPatch(target, source crmcontracts.Lead) *storekit.Patch {
	p := storekit.NewPatch()
	fillString(p, "title", target.Title, source.Title)
	fillString(p, leadCompanyColumn, target.CompanyName, source.CompanyName)
	fillString(p, "candidate_company_key", target.CandidateCompanyKey, source.CandidateCompanyKey)
	fillString(p, leadIndustryField, (*string)(target.Industry), (*string)(source.Industry))
	fillString(p, "linkedin_url", target.LinkedinUrl, source.LinkedinUrl)
	if target.Email == nil && source.Email != nil {
		p.Set(leadEmailColumn, nil, string(*source.Email))
	}
	if target.OwnerId == nil && source.OwnerId != nil {
		p.Set(ownerIDColumn, nil, ids.UUID(*source.OwnerId))
	}
	return p
}

// carryLeadActivitiesToLead moves the loser's timeline onto the survivor.
// A row the survivor already links is dropped rather than duplicated
// (uq_activity_link would refuse it).
func carryLeadActivitiesToLead(ctx context.Context, tx pgx.Tx, sourceID, targetID ids.LeadID) error {
	if _, err := tx.Exec(ctx, `
		DELETE FROM activity_link a
		WHERE a.lead_id = $1 AND EXISTS (
		  SELECT 1 FROM activity_link b
		  WHERE b.activity_id = a.activity_id AND b.entity_type = 'lead' AND b.lead_id = $2)`,
		sourceID, targetID); err != nil {
		return fmt.Errorf("drop already-linked lead activities: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE activity_link SET lead_id = $2 WHERE lead_id = $1`, sourceID, targetID); err != nil {
		return fmt.Errorf("carry lead activities: %w", err)
	}
	return nil
}

// carryLeadConsentToLead carries the merged-away lead's consent onto the
// surviving lead (consentcarry.go). A lead merge re-homes the proof rows with
// the state: the delivery gate reads the double-opt-in proof off the live
// lead, so a grant that moved while its confirmation stayed on the archived
// row would be a grant nobody can act on.
func carryLeadConsentToLead(ctx context.Context, tx pgx.Tx, sourceID, targetID ids.LeadID, by string) error {
	return carryConsent(ctx, tx, consentCarryLeadMerge, sourceID.UUID, targetID.UUID, by)
}

// retireStaleCandidates archives every OTHER open pair naming the loser: its
// endpoint is gone, so the pair can no longer be decided, and a queue row
// that can only fail on merge is worse than none. Archived, not disposed —
// nobody judged those pairs, and the row survives as the pair-unique fact.
func retireStaleCandidates(ctx context.Context, tx pgx.Tx, loser ids.LeadID) error {
	rows, err := tx.Query(ctx, `
		SELECT id FROM dedupe_candidate
		WHERE entity_type = 'lead' AND disposition = 'open' AND archived_at IS NULL
		  AND (left_lead_id = $1 OR right_lead_id = $1)`, loser)
	if err != nil {
		return fmt.Errorf("retire stale lead candidates: %w", err)
	}
	stale, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return fmt.Errorf("retire stale lead candidates: %w", err)
	}
	for _, id := range stale {
		if _, err := archiveDedupeCandidateTx(ctx, tx, id, archiveReasonEndpointMerged,
			map[string]any{auditKeyEntityType: entityLead}); err != nil {
			return err
		}
	}
	return nil
}

// carryLeadMarks fills what the patch alone cannot read from the two leads: the
// contact one was worked from, and how long the visitor has waited.
func carryLeadMarks(ctx context.Context, tx pgx.Tx, p *storekit.Patch, sourceID, targetID ids.LeadID) error {
	if err := carryWorkedFromContact(ctx, tx, p, sourceID, targetID); err != nil {
		return err
	}
	return carryResponseClock(ctx, tx, p, sourceID, targetID)
}

// carryWorkedFromContact hands the survivor the contact the loser was worked
// from, when the survivor has none. Read off the rows rather than the wire
// leads, which withhold a contact the caller cannot open.
func carryWorkedFromContact(ctx context.Context, tx pgx.Tx, p *storekit.Patch, sourceID, targetID ids.LeadID) error {
	source, err := workedFromContact(ctx, tx, sourceID)
	if err != nil {
		return err
	}
	target, err := workedFromContact(ctx, tx, targetID)
	if err != nil || target != nil || source == nil {
		return err
	}
	p.Set("from_contact_id", nil, source.UUID)
	return nil
}

// carryResponseClock makes the survivor as old as the older of the two leads, and
// keeps the reminder and the first reply of the merged-away one. Its messages
// and reminders move along. So the survivor is reminded of once, and its reply
// is timed from the visitor's first message.
func carryResponseClock(ctx context.Context, tx pgx.Tx, p *storekit.Patch, sourceID, targetID ids.LeadID) error {
	var made, hadMade time.Time
	var breached, hadBreached, answered, hadAnswered *time.Time
	var by, hadBy *ids.UUID
	err := tx.QueryRow(ctx, `
		SELECT source.created_at, source.sla_breached_at, source.first_response_at, source.first_response_marked_by,
		       target.created_at, target.sla_breached_at, target.first_response_at, target.first_response_marked_by
		  FROM lead source, lead target WHERE source.id = $1 AND target.id = $2`,
		sourceID, targetID).Scan(&made, &breached, &answered, &by, &hadMade, &hadBreached, &hadAnswered, &hadBy)
	if err != nil {
		return fmt.Errorf("read the response clocks of two leads: %w", err)
	}
	if made.Before(hadMade) {
		p.Set(createdAtColumn, hadMade, made)
	}
	if breached != nil && hadBreached == nil {
		p.Set(slaBreachedColumn, nil, *breached)
	}
	if answered != nil && (hadAnswered == nil || answered.Before(*hadAnswered)) {
		p.Set(firstResponseColumn, hadAnswered, *answered)
		if by != nil || hadBy != nil {
			p.Set(firstResponseMarkedByColumn, hadBy, by)
		}
	}
	return nil
}

// lockedCompany is the company a lead merge locked before its leads, and
// whether it was live then.
type lockedCompany struct {
	id   *ids.CompanyID
	live bool
}

// lockLeadCompanyBeforeLead locks the company the loser is linked to before any
// lead row, the order a company merge takes when it moves linked leads.
func lockLeadCompanyBeforeLead(ctx context.Context, tx pgx.Tx, sourceID ids.LeadID) (lockedCompany, error) {
	company, err := leadLinkedCompany(ctx, tx, sourceID)
	if err != nil || company == nil {
		return lockedCompany{}, err
	}
	live, err := companyIsLive(ctx, tx, *company)
	if err != nil {
		return lockedCompany{}, err
	}
	return lockedCompany{id: company, live: live}, nil
}

// carryLeadCompanyLink gives the survivor the loser's company link, fill-only.
// It does so only when the survivor has none and its name or domain still
// names that company. A loser relinked since the lock answers a conflict.
func carryLeadCompanyLink(ctx context.Context, tx pgx.Tx, p *storekit.Patch, target, source crmcontracts.Lead, locked lockedCompany) error {
	sourceCompany, err := leadLinkedCompany(ctx, tx, ids.From[ids.LeadKind](ids.UUID(source.Id)))
	if err != nil {
		return err
	}
	if !sameCompany(sourceCompany, locked.id) {
		return apperrors.ErrConflict
	}
	targetCompany, err := leadLinkedCompany(ctx, tx, ids.From[ids.LeadKind](ids.UUID(target.Id)))
	if err != nil {
		return err
	}
	if targetCompany != nil || locked.id == nil || !locked.live {
		return nil
	}
	name := target.CompanyName
	if name == nil {
		name = source.CompanyName
	}
	key := target.CandidateCompanyKey
	if key == nil {
		key = source.CandidateCompanyKey
	}
	named, err := namesCompany(ctx, tx, *locked.id, name, key)
	if err != nil || !named {
		return err
	}
	p.Set(leadCompanyIDColumn, nil, locked.id.UUID)
	return nil
}
