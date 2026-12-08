// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The dossier's claim-and-close half: the worker takes a queued read with
// BeginSiteRead (siteread.go), then reports its outcome here in ONE guarded
// UPDATE. Split from the dossier's lifecycle for size, and along the seam
// that already exists — everything in this file is the terminal write and
// the report it records.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// SiteReadClaim is what BeginSiteRead's CAS hands the worker: the claimed
// dossier's own identity, so the crawl derives from the row, not the job.
type SiteReadClaim struct {
	CompanyID   *ids.UUID
	TargetKind  string
	SeedURL     string
	RequestedBy string
	// ClaimedAt is the lease this attempt holds: the started_at its own CAS
	// stamped, which is the value the reclaim predicate reads to decide the
	// read is abandoned. Every claim stamps a fresh one and a reclaim can only
	// happen once the previous lease has lapsed, so the lease is per-attempt
	// identity — how a write reserved for the CURRENT holder tells an attempt
	// that still holds the read from one whose read was handed on.
	ClaimedAt time.Time
}

// FinishSiteReadInput is the worker's completed crawl report.
type FinishSiteReadInput struct {
	Status string // done | partial | failed | cancelled
	// ClaimedAt reserves this terminal write for the attempt that HOLDS the
	// read: the lease BeginSiteRead handed it (SiteReadClaim.ClaimedAt). Set
	// it and the CAS matches started_at as well as running, so a worker whose
	// job was reclaimed after its deadline cannot record ITS pages, facts and
	// legal entities over the attempt that now owns the dossier. Running alone
	// never distinguished the two, because a reclaim puts a running row back
	// into running under a new attempt.
	//
	// Nil closes whatever attempt holds the read, and the paths that record no
	// FINDINGS pass nil deliberately: a failure and a cancellation say only
	// that this read is over, and both must be able to close a dossier however
	// it was claimed — a panic recovered at the job boundary may not have
	// claimed at all, and a read nobody wants any more should not survive
	// because the worker that abandoned it lost a race. What they must not do
	// is stand in for a report, which is why the finding-carrying writes
	// present the lease and these do not.
	ClaimedAt *time.Time
	// StatusCode and StatusDetail diagnose a FAILED read: the closed code an
	// operator groups by, and the one sentence they read. Both are required
	// when Status is "failed" and forbidden otherwise — a read that worked has
	// nothing to diagnose, and a failure with neither is the state this pair
	// exists to end.
	//
	// Distinct from StoppedReason, whose vocabulary is only budget/page_cap/
	// byte_cap/deadline: that says why a crawl stopped EARLY having read
	// pages, which is not why one failed to read any.
	StatusCode   string
	StatusDetail string
	// NextAttemptAt schedules another try. Set for causes that commonly clear
	// on their own — bot protection, a 5xx, a timeout — and nil for the ones
	// that will not, so a domain is not re-crawled forever over a 404.
	NextAttemptAt *time.Time
	Pages         []SiteReadPage
	Skipped       []SiteReadSkip
	StoppedReason *string
	FactCount     int
	ProposalIDs   []ids.UUID
	ProfileFields []DeepReadField
	Facts         []DeepReadFact
	Contacts      []SiteReadContact
	LegalEntities []SiteReadLegalEntity
	Warnings      []string
	ProposalHash  string
}

// The failure codes, named so callers cite the vocabulary instead of repeating
// its spellings. Every one appears in the site_read_outcome_shape CHECK.
const (
	SiteReadFailureBotBlocked   = "bot_blocked"
	SiteReadFailureServerError  = "http_server_error"
	SiteReadFailureTimeout      = "timeout"
	SiteReadFailureClientError  = "http_client_error"
	SiteReadFailureDNS          = "dns"
	SiteReadFailureTLS          = "tls"
	SiteReadFailureRobots       = "robots_disallowed"
	SiteReadFailureUnreadable   = "unreadable"
	SiteReadFailureInternal     = "internal"
	SiteReadFailureStaleReclaim = "stale_reclaim"
	SiteReadFailureNoAIModel    = "ai_not_configured"
)

// SiteReadFailureCodes is the closed vocabulary a failed read is diagnosed
// with, and the retry policy that goes with each. True means the cause commonly
// clears on its own, so another attempt is worth scheduling.
//
// It mirrors that CHECK, which is the authority. This map lets a wrong value
// fail as a Go error naming the field. A constraint violation three layers
// down is one no operator can act on.
var SiteReadFailureCodes = map[string]bool{
	SiteReadFailureBotBlocked:  true,  // 403/429 from an edge or bot protection
	SiteReadFailureServerError: true,  // 5xx — the site's own fault, usually transient
	SiteReadFailureTimeout:     true,  // the site did not answer in time
	SiteReadFailureClientError: false, // 404 and friends: the page is simply not there
	SiteReadFailureDNS:         false, // the name does not resolve
	SiteReadFailureTLS:         false, // the certificate does not verify
	SiteReadFailureRobots:      false, // the site's own answer, not a failure to retry
	SiteReadFailureUnreadable:  false, // fetched, but nothing readable came back
	SiteReadFailureInternal:    false, // our bug, not the site's — fix it, don't retry
	SiteReadFailureNoAIModel:   false, // waits for an admin to connect a model
	// stale_reclaim is written by the triage sweep (RetireStaleTriageRead), not
	// by a crawl: a read that stopped reporting is retired so the DOMAIN can be
	// asked again. The domain's own disposition carries that retry, so the
	// dossier itself needs none.
	SiteReadFailureStaleReclaim: false,
}

// validateSiteReadOutcome enforces the shape the outcome CHECK requires, at the
// boundary where the caller can still be told which field is wrong.
func validateSiteReadOutcome(in FinishSiteReadInput) error {
	if in.Status != siteReadStatusFailed {
		if in.StatusCode != "" || in.StatusDetail != "" || in.NextAttemptAt != nil {
			return fmt.Errorf(
				"contacts: a %s site read carries no diagnosis (status_code/status_detail/next_attempt_at are for a failure)",
				in.Status)
		}
		return nil
	}
	if _, known := SiteReadFailureCodes[in.StatusCode]; !known {
		return fmt.Errorf("contacts: %q is not a site-read failure code", in.StatusCode)
	}
	if in.StatusDetail == "" {
		return errors.New("contacts: a failed site read needs a status_detail a human can act on")
	}
	return nil
}

// The dossier's statuses (site_read.status). failed is the one terminal status
// that carries a diagnosis; deferred is the one that carries a retry time.
const (
	siteReadStatusQueued    = "queued"
	siteReadStatusRunning   = "running"
	siteReadStatusDeferred  = "deferred"
	siteReadStatusDone      = "done"
	siteReadStatusPartial   = "partial"
	siteReadStatusFailed    = "failed"
	siteReadStatusCancelled = "cancelled"
)

// Why a crawl stopped EARLY having read pages (site_read.stopped_reason).
const (
	siteReadStopBudget   = "budget"
	siteReadStopPageCap  = "page_cap"
	siteReadStopByteCap  = "byte_cap"
	siteReadStopDeadline = "deadline"
)

// SiteReadPartialExtractionWarning is the caveat a read carries when part of
// its extraction fan-out died with evidence already in hand.
//
// Exported because it is written on one side of a seam and read on the other:
// the deep-read worker puts it in FinishSiteReadInput.Warnings, and
// stoppedAtOwnCeiling looks for it to tell a crawl that merely filled its page
// budget from one that also lost a lane. It is one constant rather than the
// same sentence twice, so a reworded caveat cannot quietly turn every such
// read healthy — the failure a second copy would cause is silent.
const SiteReadPartialExtractionWarning = "Some pages could not be extracted; the grounded findings that completed are still available."

// FinishSiteRead records the crawl's outcome in one guarded UPDATE from
// running to a terminal status. No auth.Require, same as BeginSiteRead:
// the worker runs under the job's workspace context, not a human
// principal — the gate ran at StartSiteRead. A read that is not running
// (already finished, or never begun) is ErrNotFound.
func (s *Store) FinishSiteRead(ctx context.Context, readID ids.UUID, in FinishSiteReadInput) error {
	if !finishedSiteReadStatuses[in.Status] {
		return fmt.Errorf("contacts: %q is not a terminal site-read status (done|partial|failed|cancelled)", in.Status)
	}
	if in.StoppedReason != nil && !siteReadStopReasons[*in.StoppedReason] {
		return fmt.Errorf("contacts: %q is not a site-read stop reason (budget|page_cap|byte_cap|deadline)", *in.StoppedReason)
	}
	if err := validateSiteReadOutcome(in); err != nil {
		return err
	}
	pages, err := marshalSiteReadList(in.Pages)
	if err != nil {
		return fmt.Errorf("contacts: site-read pages: %w", err)
	}
	skipped, err := marshalSiteReadList(in.Skipped)
	if err != nil {
		return fmt.Errorf("contacts: site-read skips: %w", err)
	}
	profileFields, err := marshalSiteReadList(in.ProfileFields)
	if err != nil {
		return fmt.Errorf("contacts: site-read profile fields: %w", err)
	}
	facts, err := marshalSiteReadList(in.Facts)
	if err != nil {
		return fmt.Errorf("contacts: site-read facts: %w", err)
	}
	contacts, err := marshalSiteReadList(in.Contacts)
	if err != nil {
		return fmt.Errorf("contacts: site-read contacts: %w", err)
	}
	entities, err := marshalSiteReadList(in.LegalEntities)
	if err != nil {
		return fmt.Errorf("contacts: site-read legal entities: %w", err)
	}
	warnings, err := marshalSiteReadList(in.Warnings)
	if err != nil {
		return fmt.Errorf("contacts: site-read warnings: %w", err)
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		finished, err := scanSiteRead(tx.QueryRow(ctx, `
			UPDATE site_read
			SET status = $2, pages = $3, skipped = $4, stopped_reason = $5,
			    fact_count = $6, profile_fields = $7, facts = $8,
			    contacts = $9, warnings = $10, proposal_hash = $11,
			    legal_entities = $13,
			    status_code = NULLIF($14, ''), status_detail = NULLIF($15, ''),
			    next_attempt_at = $16,
			    draft_version = draft_version + 1, pages_read = $12, phase = NULL,
			    finished_at = now(), updated_at = now()
			WHERE id = $1 AND status = 'running'
			  AND ($17::timestamptz IS NULL OR started_at = $17)
			RETURNING `+siteReadColumns,
			readID, in.Status, pages, skipped, in.StoppedReason, in.FactCount,
			profileFields, facts, contacts, warnings, in.ProposalHash, len(in.Pages), entities,
			in.StatusCode, in.StatusDetail, in.NextAttemptAt, in.ClaimedAt))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("finish site read: %w", err)
		}
		stored, err := storeSiteReadProposals(ctx, tx, readID, in.ProposalIDs)
		if err != nil {
			return err
		}
		finished.ProposalIDs = stored
		return logSiteReadActivity(ctx, tx, finished, 0)
	})
}

// storeSiteReadProposals replaces the approvals a dossier lists with proposals,
// keeping their order; a repeated id keeps its first place, and the list kept
// is returned. The caller holds the site_read row lock, so two writers never
// interleave their lists.
//
// Until a migration drops it, proposal_ids is what the read proposals data
// task copies into the keyed rows, so it is kept equal to them.
func storeSiteReadProposals(ctx context.Context, tx pgx.Tx, readID ids.UUID, proposals []ids.UUID) ([]ids.UUID, error) {
	kept := storekit.FirstOccurrences(proposals)
	legacy, err := storekit.ColumnPresent(ctx, tx, "site_read", "proposal_ids")
	if err != nil {
		return nil, err
	}
	if legacy {
		if _, err := tx.Exec(ctx, `UPDATE site_read SET proposal_ids = $2 WHERE id = $1`, readID, kept); err != nil {
			return nil, fmt.Errorf("store the site read's proposal list: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM site_read_proposal WHERE site_read_id = $1`, readID); err != nil {
		return nil, fmt.Errorf("clear the site read's proposals: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO site_read_proposal (site_read_id, approval_id, position)
		SELECT $1, staged.approval_id, staged.n FROM unnest($2::uuid[]) WITH ORDINALITY AS staged(approval_id, n)`,
		readID, kept); err != nil {
		return nil, fmt.Errorf("store the site read's proposals: %w", err)
	}
	return kept, nil
}
