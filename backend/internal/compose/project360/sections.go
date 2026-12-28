// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package project360

// The record-shaped sections: the company, the phase history, the deals and
// the stakeholder seats. Each is one module store's transaction-taking read
// plus the carry onto the wire shape; the grant is the store's own.

import (
	"errors"
	"slices"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// readCompany names the company the project is for. A project whose
// company_id is masked — the caller may not read that company — is
// reported as an omission, not an empty header: the mask IS the refusal,
// and the company read would answer the same way if it were asked.
//
// The company's custom-field catalog is read here rather than with the
// other catalogs above the transaction: it takes company:read, and a
// caller holding project:read without it must get this section omitted, not
// the page refused. It opens a connection of its own for the moment it runs,
// which this page's transaction tolerates for one short catalog read.
func (a *assembly) readCompany() error {
	if a.out.Project.CompanyId == nil {
		if a.companyIsMasked() {
			return apperrors.ErrPermissionDenied
		}
		return nil
	}
	companyID := ids.From[ids.CompanyKind](ids.UUID(*a.out.Project.CompanyId))
	// The catalog comes from ABOVE the transaction, like the project's and the
	// deal's. Read here it opened a connection of its own while this one held
	// the page's transaction.
	company, err := a.svc.contacts.GetCompanyTx(a.ctx, a.tx, companyID, storekit.LiveOnly, a.cats.company)
	if err != nil {
		return err
	}
	a.out.Company = &projectsapi.Project360Company{
		Id:   company.Id,
		Name: company.DisplayName,
	}
	return nil
}

// companyIsMasked tells a customer the caller may not read from a project that
// has none: the store names company_id in masked_fields only for the first.
func (a *assembly) companyIsMasked() bool {
	return a.out.Project.MaskedFields != nil && slices.Contains(*a.out.Project.MaskedFields, "company_id")
}

// readPhaseHistory carries every transition and the fold over them. Its
// gate is the project grant, which the anchor already held, so the section
// is effectively always present; it is still listed in sections_omitted's
// vocabulary because the store gates it in its own right.
func (a *assembly) readPhaseHistory() error {
	history, err := a.svc.projects.ListProjectPhaseHistoryTx(a.ctx, a.tx, a.projectID)
	if err != nil {
		return err
	}
	linked := make([]ids.UUID, 0, len(history))
	for _, t := range history {
		if t.AuditLogID != nil {
			linked = append(linked, *t.AuditLogID)
		}
	}
	who, err := privacy.AuditAttributionsTx(a.ctx, a.tx, "project", a.projectID.UUID, linked)
	if err != nil {
		return err
	}
	dealNames, err := a.causeDealNames(history)
	if err != nil {
		return err
	}
	data := make([]projectsapi.Project360PhaseTransition, 0, len(history))
	for _, t := range history {
		row := projectsapi.Project360PhaseTransition{
			Id:        openapi_types.UUID(t.ID),
			FromPhase: t.FromPhase,
			ToPhase:   t.ToPhase,
			Reason:    t.Reason,
			Cause:     phaseCause(t.Cause, dealNames),
			ChangedAt: t.OccurredAt,
		}
		// No link, or an audit row that no longer resolves, leaves ChangedBy
		// unset: the move reads as unknown, never as the system.
		if t.AuditLogID != nil {
			if attribution, found := who[*t.AuditLogID]; found {
				row.ChangedBy = attribution.Wire()
			}
		}
		data = append(data, row)
	}
	durations := projects.FoldPhaseDurations(history, a.now)
	folded := make([]projectsapi.Project360PhaseDuration, 0, len(durations))
	for _, d := range durations {
		folded = append(folded, projectsapi.Project360PhaseDuration{
			Phase: d.Phase, Seconds: d.Seconds, Current: d.Current,
		})
	}
	a.out.PhaseHistory = &projectsapi.Project360PhaseHistory{Data: data, PhaseDurations: folded}
	return nil
}

// causeDealNames names the deals behind automatic moves, under the caller's deal
// grant and row scope. A caller without the deal grant keeps the history, with
// every such deal unnamed.
func (a *assembly) causeDealNames(history []projects.PhaseTransition) (map[ids.UUID]string, error) {
	var want []ids.UUID
	for _, t := range history {
		if t.Cause != nil {
			want = append(want, t.Cause.DealID)
		}
	}
	if len(want) == 0 {
		return map[ids.UUID]string{}, nil
	}
	names, err := a.svc.deals.DealNamesTx(a.ctx, a.tx, want)
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return map[ids.UUID]string{}, nil
	}
	return names, err
}

// phaseCause carries a move's cause onto the wire. A deal the caller may not see,
// or one that is gone, leaves both its id and its name null.
func phaseCause(cause *projects.PhaseCause, dealNames map[ids.UUID]string) *projectsapi.Project360PhaseCause {
	if cause == nil {
		return nil
	}
	out := &projectsapi.Project360PhaseCause{Kind: projectsapi.Project360PhaseCauseKind(cause.Kind)}
	if name, visible := dealNames[cause.DealID]; visible {
		id := openapi_types.UUID(cause.DealID)
		out.DealId, out.DealName = &id, &name
	}
	return out
}

// readDeals is the deal list narrowed to the project, every status: which
// of them counts as sold is the reader's judgement, and a filter here would
// hide the open pursuit from someone who has to know it is still running.
func (a *assembly) readDeals() error {
	limit := sectionLimit
	rows, page, err := a.svc.deals.ListDealsTx(a.ctx, a.tx, deals.ListDealsInput{
		ProjectID: &a.projectID, Limit: &limit,
	}, a.cats.deal)
	if err != nil {
		return err
	}
	a.out.Deals = &struct {
		Data []commonapi.Deal   `json:"data"`
		Page commonapi.PageInfo `json:"page"`
	}{Data: rows, Page: page.PageInfo()}
	return nil
}

// readStakeholders reads the seats through the relationship list, so the
// edge's own visibility rule applies, and names each contact under the
// contact grant. A caller holding the edge grant but not the contact grant
// still sees the seats — the role is the field a handover is judged on —
// with the names withheld, which the contract spells as a null name.
func (a *assembly) readStakeholders() error {
	limit := sectionLimit
	kind := contacts.ProjectStakeholderKind
	edges, page, err := a.svc.contacts.ListRelationshipsTx(a.ctx, a.tx, contacts.ListRelationshipsInput{
		Kind: &kind, ProjectID: &a.projectID, Limit: &limit,
	})
	if err != nil {
		return err
	}
	seated := make([]ids.ContactID, 0, len(edges))
	for _, e := range edges {
		if e.ContactID != nil {
			seated = append(seated, *e.ContactID)
		}
	}
	names, err := a.svc.contacts.ContactNamesTx(a.ctx, a.tx, seated)
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		names = map[ids.UUID]string{}
	} else if err != nil {
		return err
	}
	data := make([]projectsapi.Project360Stakeholder, 0, len(edges))
	for _, e := range edges {
		if e.ContactID == nil {
			continue
		}
		seat := projectsapi.Project360Stakeholder{
			RelationshipId: openapi_types.UUID(e.ID),
			ContactId:      openapi_types.UUID(e.ContactID.UUID),
			Role:           e.Role,
		}
		if name, known := names[e.ContactID.UUID]; known {
			seat.ContactName = &name
		}
		data = append(data, seat)
	}
	a.out.Stakeholders = &struct {
		Data []projectsapi.Project360Stakeholder `json:"data"`
		Page commonapi.PageInfo                  `json:"page"`
	}{Data: data, Page: page.PageInfo()}
	return nil
}

// readHealth answers how the project is going now: the newest judgement
// nothing has corrected.
//
// Absent `current` means nobody has judged it, which the page must not render
// as "on track" — a project judged and found healthy and a project nobody has
// looked at are different states, and the second is the one worth chasing.
//
// It rides the project grant the anchor read already held: a judgement about a
// record is a fact about that record, gated exactly as the record is.
func (a *assembly) readHealth() error {
	current, err := a.svc.projects.CurrentHealthTx(a.ctx, a.tx, a.projectID)
	if err != nil {
		return err
	}
	a.out.Health = &projectsapi.Project360Health{Current: current}
	return nil
}
