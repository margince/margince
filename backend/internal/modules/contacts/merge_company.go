// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The company half of the §1.3 merge (merge.go documents the
// shared collision-aware relink rules): beyond the shared machinery it
// re-homes the company hierarchy, deal/partner attributions, and the 1:1
// partner extension.

package contacts

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/recordmerge"
	"github.com/margince/margince/backend/internal/platform/sweepreach"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
	extdecl "github.com/margince/margince/backend/pkg/extension/privacy"
)

// MergeCompany merges company source→target and returns the
// survivor. The company half additionally re-homes the hierarchy (A's
// children become B's) and the deal/partner attributions.
func (s *Store) MergeCompany(ctx context.Context, sourceID, targetID ids.CompanyID, ifVersion *int64) (companiesapi.Company, error) {
	// Same rule, same reason as MergeContact: an omitted target_id is not caught
	// by the self-merge check and would answer not-found for a survivor the
	// caller never named.
	if err := httperr.RequireBodyID(targetIDField, targetID.UUID); err != nil {
		return companiesapi.Company{}, err
	}
	if err := auth.Require(ctx, "company", principal.ActionUpdate); err != nil {
		return companiesapi.Company{}, err
	}
	if sourceID == targetID {
		return companiesapi.Company{}, &recordmerge.MergeSelfError{}
	}

	var out companiesapi.Company
	err := s.tx(ctx, func(tx pgx.Tx) error {
		active, err := s.activeColumnsIn(ctx, tx, "company")
		if err != nil {
			return err
		}
		out, err = s.mergeCompanyTx(ctx, tx, sourceID, targetID, ifVersion, active)
		return err
	})
	return out, err
}

// mergeCompanyTx takes the name lock and the pair lock, refuses the
// anchor in either direction, relinks every association, fills the survivor's
// gaps and retires the source — all inside the CALLER's transaction.
//
// Split out so a caller that has already written something can commit that
// write and this merge together. The dedupe queue is the one that needs it: it
// marks a candidate 'merged' and then merges, and two transactions there leave
// a candidate claiming a merge that never happened (#1970).
func (s *Store) mergeCompanyTx(
	ctx context.Context, tx pgx.Tx, sourceID, targetID ids.CompanyID, ifVersion *int64, active []fieldcatalog.Column,
) (companiesapi.Company, error) {
	// A merge fills the survivor's legal_name from the record it retires
	// (fillCompanySurvivorship), so it is a name writer like any other and owes
	// the same two things: the name lock BEFORE any company row lock,
	// and a re-check afterwards. Taking it here rather than beside the fill
	// is what keeps the order — LockPair is next.
	if err := lockCompanyNameWrites(ctx, tx); err != nil {
		return companiesapi.Company{}, err
	}
	// The pair lock keeps BOTH endpoints held to commit: without it a
	// concurrent merge(target→elsewhere) archives the survivor
	// mid-merge and the relinked children point at a dead record.
	if err := screenPairMerge(ctx, tx, "company", sourceID.UUID, targetID.UUID); err != nil {
		return companiesapi.Company{}, err
	}
	_, tgtLock, err := storekit.LockPair(ctx, tx, "company", sourceID.UUID, targetID.UUID)
	err = recordmerge.MissingIsConflict(err)
	if err != nil {
		return companiesapi.Company{}, err
	}
	if ctx, err = admitDuplicatePairMerge(ctx, tx, entityCompany, sourceID.UUID, targetID.UUID); err != nil {
		return companiesapi.Company{}, err
	}
	src, tgt, err := recordmerge.Pair(ctx, tx, "company", sourceID, targetID, ifVersion, readCompanyMergeState)
	if err != nil {
		return companiesapi.Company{}, err
	}
	if err := refuseLiveIntoEndedPartner(ctx, tx, sourceID.UUID, targetID.UUID); err != nil {
		return companiesapi.Company{}, err
	}
	if err := companyMergeAllowed(ctx, tx, sourceID, targetID); err != nil {
		return companiesapi.Company{}, err
	}
	if err := s.refuseMergeWithDependents(ctx, tx, extdecl.Company, sourceID.UUID); err != nil {
		return companiesapi.Company{}, err
	}
	employersBefore, err := primaryEmployersOf(ctx, tx, sourceID)
	if err != nil {
		return companiesapi.Company{}, err
	}
	if s.companyReferenceCarrier != nil {
		if err := s.companyReferenceCarrier(ctx, tx, sourceID.UUID, targetID.UUID); err != nil {
			return companiesapi.Company{}, err
		}
	}
	targetIsPartner, err := relinkCompanyAssociations(ctx, tx, s.extensions.Reach(), sourceID, targetID)
	if err != nil {
		return companiesapi.Company{}, err
	}
	if err := s.carryGrantsTx(ctx, tx, "company", sourceID.UUID, targetID.UUID); err != nil {
		return companiesapi.Company{}, fmt.Errorf("carry the merged-away company's grants: %w", err)
	}
	if err := s.carrySignalResolutionsTx(ctx, tx, "company", sourceID.UUID, targetID.UUID); err != nil {
		return companiesapi.Company{}, fmt.Errorf("carry the signals resolved to the merged-away company: %w", err)
	}
	if err := recordmerge.ArchiveMergedAway(ctx, tx, "company", sourceID.UUID, targetID.UUID); err != nil {
		return companiesapi.Company{}, fmt.Errorf("retire merged-away company: %w", err)
	}
	filled, err := fillCompanySurvivorship(ctx, tx, src, tgt, targetIsPartner, tgtLock)
	if err != nil {
		return companiesapi.Company{}, err
	}
	out, err := finalizeCompanyMerge(ctx, tx, sourceID, targetID, filled, active)
	if err != nil {
		return companiesapi.Company{}, err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return companiesapi.Company{}, err
	}
	if err := fileMergedEmployerTwins(ctx, tx, employersBefore, by, s.consumerMailMatcher); err != nil {
		return companiesapi.Company{}, err
	}
	// A survivor that just inherited the retired record's legal name can now
	// be the twin of a THIRD company, and resolving one duplicate is no
	// reason to leave that one unfiled. Only when the name actually moved: a
	// merge that filled nothing renames nobody.
	//
	// It runs after finalizeCompanyMerge, which retires the source. Before it,
	// the source still reads as live AND holds the very name it has just
	// donated, so it scores 1.0, wins the ranked list, and the pair filed
	// names a row archived one statement later — a pair no human can ever
	// dispose of, because merging it answers AlreadyMerged and that reopens
	// it. The genuine third record is never reached, since the walk stops at
	// the first unfiled rival.
	if _, renamed := filled[fieldLegalName]; renamed {
		if err := recheckCompanyNameForDuplicates(ctx, tx, targetID, by); err != nil {
			return companiesapi.Company{}, err
		}
	}
	return out, nil
}

// relinkCompanyAssociations moves every association off the merged-away company
// onto the survivor — domains (demoting a duplicate primary), relationship
// edges, activity/list/tag rows, and the deal/hierarchy/partner references
// — and reports whether the survivor ends up holding a partner row.
func relinkCompanyAssociations(ctx context.Context, tx pgx.Tx, reached sweepreach.Set, sourceID, targetID ids.CompanyID) (bool, error) {
	if _, err := relinkDemotingPrimary(ctx, tx,
		`UPDATE company_domain a SET company_id = @target, is_primary = `+mergeDomainPrimary+` WHERE `+mergeCompanyDomainSource,
		sourceID.UUID, targetID.UUID); err != nil {
		return false, fmt.Errorf("relink domains: %w", err)
	}
	if err := storekit.OwnCompanyDomainsChanged(ctx, tx, sourceID.UUID, targetID.UUID); err != nil {
		return false, err
	}
	if err := relinkCompanyEdges(ctx, tx, sourceID, targetID); err != nil {
		return false, fmt.Errorf("relink relationships: %w", err)
	}
	if _, err := recordmerge.RelinkLinkRows(ctx, tx, "company", sourceID.UUID, targetID.UUID); err != nil {
		return false, fmt.Errorf("relink activity/list/tag rows: %w", err)
	}
	// The survivor ends up with the UNION of both companies' relationship
	// types. These are child ROWS, so survivorship on the company row
	// cannot move them — they have to be re-homed here, beside the domains.
	if err := moveCompanyRelationshipTypes(ctx, tx, sourceID, targetID); err != nil {
		return false, err
	}
	return absorbCompanyReferences(ctx, tx, reached, sourceID, targetID)
}

// fillCompanySurvivorship folds the merged-away company's fields into the survivor
// where the survivor is blank, and — when the survivor gained the 1:1 partner
// extension — asserts the 'partner' relationship type that is the other half
// of the invariant (ADR-0079 amending ADR-0032 §Decision 2). It returns the
// applied after-image for the merge audit.
//
// A merged-away partner would otherwise leave the survivor holding the
// extension row with nothing saying it is a partner, which is exactly the
// half-state the enforced invariant exists to make impossible.
//
//gate:parent-version-door
func fillCompanySurvivorship(ctx context.Context, tx pgx.Tx, src, tgt companiesapi.Company, targetIsPartner bool, tgtLock storekit.RowLock) (map[string]any, error) {
	p := buildCompanySurvivorshipPatch(tgt, src)
	if targetIsPartner {
		if _, err := ensureCompanyRelationshipType(ctx, tx, ids.CompanyID{UUID: ids.UUID(tgt.Id)},
			relationshipTypePartner, "system", "system:merge"); err != nil {
			return nil, err
		}
	}
	if !p.Empty() {
		if err := p.ApplyLocked(ctx, tx, tgtLock); err != nil {
			return nil, fmt.Errorf("apply survivorship fill: %w", err)
		}
	} else if err := storekit.TouchLocked(ctx, tx, tgtLock); err != nil {
		return nil, fmt.Errorf("move the survivor's version: %w", err)
	}
	// An inherited value arrives with its author still attached. Without this
	// the survivor holds a sentence that field_provenance says nobody wrote, and
	// the next site read replaces it. The retired record's author is carried,
	// not the contact running the merge: a merge moves a value, it authors none.
	if err := carryFieldAuthors(ctx, tx,
		ids.CompanyID{UUID: ids.UUID(src.Id)}, ids.CompanyID{UUID: ids.UUID(tgt.Id)}, p.After()); err != nil {
		return nil, err
	}
	return p.After(), nil
}

// finalizeCompanyMerge retires the merged-away company and records the merge on the
// write shape — audit row plus company.merged event in the one
// transaction — then returns the reloaded survivor.
func finalizeCompanyMerge(ctx context.Context, tx pgx.Tx, sourceID, targetID ids.CompanyID, filled map[string]any, active []fieldcatalog.Column) (companiesapi.Company, error) {
	auditID, err := storekit.Audit(ctx, tx, "merge", "company", sourceID.UUID,
		map[string]any{auditKeyMergedInto: nil},
		map[string]any{auditKeyMergedInto: targetID, auditKeyFilled: filledColumns(filled)})
	if err != nil {
		return companiesapi.Company{}, fmt.Errorf("audit company merge: %w", err)
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, sourceID.UUID, eventsapi.PublicEventCompanyMerged{
		MergedFromId: openapi_types.UUID(sourceID.UUID),
		MergedIntoId: openapi_types.UUID(targetID.UUID),
	}); err != nil {
		return companiesapi.Company{}, fmt.Errorf("emit company.merged: %w", err)
	}
	before := map[string]any{auditKeyMergedFrom: nil}
	after := map[string]any{auditKeyMergedFrom: sourceID.UUID}
	maps.Copy(before, heldNothing(filled))
	maps.Copy(after, filled)
	if _, err := storekit.Audit(ctx, tx, "merge", "company", targetID.UUID, before, after); err != nil {
		return companiesapi.Company{}, fmt.Errorf("audit company merge on the survivor: %w", err)
	}
	out, err := readCompany(ctx, tx, targetID, storekit.LiveOnly, active)
	if err != nil {
		return companiesapi.Company{}, fmt.Errorf("read surviving company: %w", err)
	}
	return out, nil
}

// absorbCompanyReferences re-homes everything beyond the relationship and
// link tables that points at the source company — deal attributions, the
// company hierarchy, the 1:1 partner extension, and the merge redirect
// chain — and reports whether the survivor ends up holding a partner
// row (the A41 classification invariant needs to know).
func absorbCompanyReferences(ctx context.Context, tx pgx.Tx, reached sweepreach.Set, sourceID, targetID ids.CompanyID) (bool, error) {
	for _, stmt := range []string{
		// The project moves FIRST, and the order is load-bearing: the
		// deal_project_same_company trigger is INITIALLY IMMEDIATE, so moving a
		// deal while its project still points at the dissolved company fires it
		// mid-merge. A project's anchor is NOT NULL ... ON DELETE RESTRICT
		// and so cannot stay behind either (PROJ-LIFE-4) — leaving it is
		// what turns a healthy deal un-editable over a mismatch nobody made.
		// The legacy anchor column, kept in step so a downgrade reads something
		// sane; the live answer is the edge below.
		`UPDATE project SET company_id = $2 WHERE company_id = $1`,
		`UPDATE deal SET company_id = $2 WHERE company_id = $1`,
		`UPDATE deal SET partner_company_id = $2 WHERE partner_company_id = $1`,
	} {
		if _, err := tx.Exec(ctx, stmt, sourceID, targetID); err != nil {
			return false, fmt.Errorf("repoint project and deal attributions: %w", err)
		}
	}

	// Hierarchy: if the survivor sits under the source, lift it to the
	// source's parent first — otherwise absorbing the source's
	// children would make B its own ancestor.
	if _, err := tx.Exec(ctx, `
		UPDATE company SET parent_company_id =
		  (SELECT parent_company_id FROM company WHERE id = $1)
		WHERE id = $2 AND parent_company_id = $1`, sourceID, targetID); err != nil {
		return false, fmt.Errorf("lift survivor out of source hierarchy: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE company SET parent_company_id = $2 WHERE parent_company_id = $1`,
		sourceID, targetID); err != nil {
		return false, fmt.Errorf("re-parent child companies: %w", err)
	}

	// The 1:1 partner extension moves only into a vacancy; when both
	// records carry program state the survivor's stands and the
	// source's rides its archived company untouched (recoverable, never
	// silently blended).
	//
	// THE MOVE IS UNFILTERED AND THE VERDICT IS NOT. A retired row still
	// occupies the 1:1 slot, so the vacancy check has to see it or two rows
	// would land on one company — but carrying it over says nothing about
	// whether the survivor runs a partner programme. Typed from the row's mere
	// existence, the survivor carries `partner` while its own partner endpoint
	// answers 404, which is the half-state the relationship-type invariant
	// exists to make impossible.
	//
	// Both arms read liveness the way GetPartner reads it. The moved row is
	// judged from RETURNING rather than re-read: this statement's SELECT sees
	// the pre-update snapshot, so a row it just moved is not on the target yet,
	// and the second arm is the row the target already had.
	var targetIsPartner bool
	if err := tx.QueryRow(ctx, `
		WITH moved AS (
		  UPDATE partner SET company_id = $2
		  WHERE company_id = $1
		    AND NOT EXISTS (SELECT 1 FROM partner WHERE company_id = $2)
		  RETURNING archived_at)
		SELECT EXISTS (SELECT 1 FROM moved WHERE `+livePartnerSQL("")+`)
		    OR EXISTS (SELECT 1 FROM partner
		                WHERE company_id = $2 AND `+livePartnerSQL("")+`)`,
		sourceID, targetID).Scan(&targetIsPartner); err != nil {
		return false, fmt.Errorf("move partner extension: %w", err)
	}
	// Earlier merged-away rows repoint too: the redirect chain stays
	// one hop deep, so following merged_into_id always lands live.
	if _, err := tx.Exec(ctx,
		`UPDATE company SET merged_into_id = $2 WHERE merged_into_id = $1`,
		sourceID, targetID); err != nil {
		return false, fmt.Errorf("repoint earlier merges: %w", err)
	}
	// Everything else that names the merged-away company: the enrichment it
	// accumulated, the money owed against it, the jobs reading it, and the
	// per-reader rows. mergerelink_company.go carries them, and
	// companyfkcoverage proves none was forgotten.
	if err := relinkCompanySatellites(ctx, tx, reached, sourceID, targetID); err != nil {
		return false, err
	}
	return targetIsPartner, nil
}

// readCompanyMergeState loads one end of a company merge: a live row
// returns itself; an archived one returns its redirect pointer (nil when
// it was plain-archived, not merged).
func readCompanyMergeState(ctx context.Context, tx pgx.Tx, id ids.CompanyID) (companiesapi.Company, *ids.UUID, error) {
	// A merge-state read feeds the resolution decision, never the wire —
	// core columns suffice.
	o, err := readCompanyRow(ctx, tx, id, storekit.IncludeArchived, nil)
	if err != nil {
		return companiesapi.Company{}, nil, err
	}
	if o.ArchivedAt == nil {
		return o, nil, nil
	}
	return companiesapi.Company{}, (*ids.UUID)(o.MergedIntoId), apperrors.ErrNotFound
}

// liveProjectEdge is the ONE spelling of "this company carries live work".
//
// Read through the EDGES, not project.company_id: that column stopped
// being written when a project became work several companies do together, so a
// guard reading it would let a merge through that joins two companies both
// genuinely carrying projects.
//
// Shared by the refusal below and by the read the duplicates lane makes before
// offering a Merge button. Two spellings would drift, and the way they would
// show it is a button that is offered and then refuses.
//
// Held by: TestTheCardAndTheMergeAgreeOnWhoCarriesProjects
// (backend/internal/compose/integration/projectmerge_integration_test.go)
const liveProjectEdge = `FROM relationship c
		  JOIN project p ON p.id = c.project_id AND p.archived_at IS NULL
		 WHERE c.kind = '` + ProjectCompanyKind + `' AND c.archived_at IS NULL`

// refuseWhenBothCarryProjects enforces PROJ-LIFE-4's ask. Two companies
// that each hold live bodies of work may, once merged, be running the same
// one twice or two genuinely different ones — and nothing in the data says
// which. Combining them silently would leave a human to find the duplicates
// later, so the merge stops and names them instead. The refusal is
// actionable and reversible: archive or re-anchor one side, then merge.
//
// Only live projects count. An archived project is a grouping already ended,
// and it relinks with everything else.
// The DECISION is unscoped and the NAMING is not, and the split is the whole
// point: work the caller cannot see must still block the merge, or a rep
// would quietly combine two companies whose projects another team owns. But
// naming a project is a read of it, so the refusal lists only the ones this
// caller may already see and counts the rest.
func refuseWhenBothCarryProjects(ctx context.Context, tx pgx.Tx, sourceID, targetID ids.CompanyID) error {
	// Naming a project is a read of it, and the merge entry point checks only
	// company.update — nothing on this path has asked for project.read.
	// Row scope no longer narrows a project (no own/team arm in platform/auth
	// tableclass.go, and migration 1787320003 narrowed project.visibility to
	// 'workspace'), but the OBJECT grant is a separate gate and a seat can
	// hold company.update with no sight of a project at all. So the
	// naming asks for the grant it actually needs, and a caller without it is
	// still refused the merge — on counts, which say the work exists without
	// saying whose it is or what it is called.
	mayName := auth.Allows(ctx, "project", principal.ActionRead)

	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	sourcePos, targetPos := arg(sourceID), arg(targetID)
	// Read through the EDGES, not project.company_id: that column stopped
	// being written when a project became work several companies do together,
	// so a guard reading it would let a merge through that joins two companies
	// both genuinely carrying projects.
	rows, err := tx.Query(ctx, storekit.SQLf(`
		SELECT c.company_id, p.name
		  `+liveProjectEdge+`
		   AND c.company_id IN ($%d, $%d)
		 ORDER BY c.company_id, p.name`, sourcePos, targetPos), args...)
	if err != nil {
		return fmt.Errorf("read projects on both merge endpoints: %w", err)
	}
	defer rows.Close()

	var refusal BothCompaniesCarryProjectsError
	for rows.Next() {
		var company ids.UUID
		var name string
		if err := rows.Scan(&company, &name); err != nil {
			return err
		}
		side, names := &refusal.TargetCount, &refusal.Target
		if company == sourceID.UUID {
			side, names = &refusal.SourceCount, &refusal.Source
		}
		*side++
		if mayName {
			*names = append(*names, name)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if refusal.SourceCount > 0 && refusal.TargetCount > 0 {
		return &refusal
	}
	return nil
}

// BothCompaniesCarryProjectsError maps to 409: the merge needs a human to
// say whether the two sets of work are the same body of work or two.
// Source and Target name only the projects the caller may see; the counts
// cover every live project on each side, visible or not. A caller with no
// sight of either side still learns the merge is blocked and why, without
// learning what another team is working on.
type BothCompaniesCarryProjectsError struct {
	Source      []string
	Target      []string
	SourceCount int
	TargetCount int
}

func (e *BothCompaniesCarryProjectsError) Error() string {
	return "both companies have live projects (" +
		mergeSideSummary(e.Source, e.SourceCount) + " and " + mergeSideSummary(e.Target, e.TargetCount) +
		"); archive or re-anchor one side before merging, so the merge does not guess whether they are the same work"
}

// mergeSideSummary names what the caller may see and acknowledges the rest
// WITHOUT counting it. "Other work is live here" is as actionable as a number
// — either way the answer is to archive or re-anchor a side — but a number is
// a census: repeat the merge against every company you can reach and the
// refusals tell you how much hidden work each one carries, and how that
// changes week to week. The caller's own side is theirs to count; the other
// side's total is not something this refusal needs to settle.
func mergeSideSummary(names []string, total int) string {
	switch {
	case len(names) == 0:
		return "work you cannot see"
	case len(names) == total:
		return strings.Join(names, ", ")
	default:
		return strings.Join(names, ", ") + ", and other work you cannot see"
	}
}
