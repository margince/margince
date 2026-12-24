// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

// The per-section carries behind project360Result. Each is a rename from
// the contract row to the surface's row: no filtering, no judging beyond
// what the page already decided.

import (
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func project360Project(p projectsapi.Project) Project360Project {
	out := Project360Project{
		ProjectID:     ids.UUID(p.Id),
		Name:          p.Name,
		Key:           orBlank(p.Key),
		ClosedReason:  orBlank(p.ClosedReason),
		Description:   orBlank(p.Description),
		CompanyID:     (*ids.UUID)(p.CompanyId),
		OwnerID:       (*ids.UUID)(p.OwnerId),
		StartedAt:     dateTime(p.StartedAt),
		TargetEndDate: dateTime(p.TargetEndDate),
		EndedAt:       dateTime(p.EndedAt),
	}
	if p.Phase != nil {
		out.Phase = string(*p.Phase)
	}
	return out
}

func project360History(h projectsapi.Project360PhaseHistory) *Project360PhaseHistory {
	out := &Project360PhaseHistory{
		Transitions: make([]Project360Transition, 0, len(h.Data)),
		Durations:   make([]Project360PhaseDuration, 0, len(h.PhaseDurations)),
	}
	for _, t := range h.Data {
		out.Transitions = append(out.Transitions, Project360Transition{
			FromPhase: orBlank(t.FromPhase),
			ToPhase:   t.ToPhase,
			Reason:    orBlank(t.Reason),
			Cause:     project360Cause(t.Cause),
			ChangedAt: t.ChangedAt,
			ChangedBy: project360Attribution(t.ChangedBy),
		})
	}
	for _, d := range h.PhaseDurations {
		out.Durations = append(out.Durations, Project360PhaseDuration{
			Phase: d.Phase, Seconds: d.Seconds, Current: d.Current,
		})
	}
	return out
}

func project360Cause(c *projectsapi.Project360PhaseCause) *Project360Cause {
	if c == nil {
		return nil
	}
	out := &Project360Cause{Kind: string(c.Kind), DealName: orBlank(c.DealName)}
	if c.DealId != nil {
		id := ids.UUID(*c.DealId)
		out.DealID = &id
	}
	return out
}

func project360Attribution(a *commonapi.PrincipalAttribution) *Project360Attribution {
	if a == nil {
		return nil
	}
	return &Project360Attribution{
		ActorType:      string(a.ActorType),
		ActorID:        a.ActorId,
		ActorName:      orBlank(a.ActorName),
		OnBehalfOfName: orBlank(a.OnBehalfOfName),
		AgentClient:    orBlank(a.AgentClient),
	}
}

func project360Deals(rows []commonapi.Deal) []HandoffDeal {
	out := make([]HandoffDeal, 0, len(rows))
	for _, d := range rows {
		out = append(out, HandoffDeal{
			DealID: ids.UUID(d.Id), Name: d.Name, Status: string(d.Status),
			AmountMinor: d.AmountMinor, Currency: d.Currency,
		})
	}
	return out
}

func project360Stakeholders(rows []projectsapi.Project360Stakeholder) []HandoffStakeholder {
	out := make([]HandoffStakeholder, 0, len(rows))
	for _, s := range rows {
		out = append(out, HandoffStakeholder{
			ContactID: ids.UUID(s.ContactId), Name: orBlank(s.ContactName), Role: orBlank(s.Role),
		})
	}
	return out
}

func project360Contracts(rows []commonapi.Contract) []Project360Contract {
	out := make([]Project360Contract, 0, len(rows))
	for _, c := range rows {
		item := Project360Contract{
			ContractID:     ids.UUID(c.Id),
			Title:          c.Title,
			ContractNumber: orBlank(c.ContractNumber),
			ValueMinor:     c.ValueMinor,
			Currency:       orBlank(c.Currency),
			StartsOn:       dateTime(c.StartsOn),
			EndsOn:         dateTime(c.EndsOn),
		}
		if c.Status != nil {
			item.Status = string(*c.Status)
		}
		if c.UnderContract != nil {
			item.UnderContract = *c.UnderContract
		}
		if c.TermState != nil {
			item.TermState = string(*c.TermState)
		}
		out = append(out, item)
	}
	return out
}

func project360Documents(rows []commonapi.Attachment) []Project360Document {
	out := make([]Project360Document, 0, len(rows))
	for _, a := range rows {
		item := Project360Document{
			AttachmentID: ids.UUID(a.Id), Filename: a.Filename, Title: orBlank(a.Title), CreatedAt: a.CreatedAt,
		}
		if a.Category != nil {
			item.Category = string(*a.Category)
		}
		if a.DocState != nil {
			item.DocState = string(*a.DocState)
		}
		out = append(out, item)
	}
	return out
}

// project360Commitments judges each open task against the page's own as_of,
// through the same carry review_commitments uses, so a promise reads the same
// state on both surfaces.
func project360Commitments(rows []projectsapi.Project360Commitment, asOf time.Time) []CommitmentItem {
	out := make([]CommitmentItem, 0, len(rows))
	for _, c := range rows {
		// The project page reads open TASKS, so every row here is task-sourced.
		// Naming that rather than leaving it blank is what lets a reader tell
		// this answer apart from one that also carries extracted commitments.
		taskID := ids.UUID(c.ActivityId)
		promise := OpenCommitment{
			Source: CommitmentFromTask, TaskID: &taskID,
			Subject: c.Subject, DueAt: c.DueAt, Overdue: &c.Overdue,
			AssigneeID: (*ids.UUID)(c.AssigneeId), AssigneeName: orBlank(c.AssigneeName),
		}
		out = append(out, promise.wire(asOf, nil))
	}
	return out
}

func project360Activities(rows []commonapi.Activity, writerSide ActivityWriterSide) []Project360Activity {
	out := make([]Project360Activity, 0, len(rows))
	for _, a := range rows {
		out = append(out, Project360Activity{
			ActivityID: ids.UUID(a.Id), Kind: string(a.Kind), Subject: orBlank(a.Subject), OccurredAt: a.OccurredAt,
			Direction: writerSide(a),
		})
	}
	return out
}

func project360Rollups(r projectsapi.Project360Rollups) *Project360Rollups {
	out := &Project360Rollups{
		Currency:        orBlank(r.OpenDealValue.Currency),
		OpenCommitments: r.OpenCommitments,
		LastActivityAt:  r.LastActivityAt,
		ActivityCount:   r.ActivityCount,
	}
	out.OpenDealValueMinor = r.OpenDealValue.AmountMinor
	out.WonDealValueMinor = r.WonDealValue.AmountMinor
	out.OpenDealsUnpriced = r.OpenDealsUnpriced
	out.WonDealsUnpriced = r.WonDealsUnpriced
	return out
}

func orBlank(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func dateTime(d *openapi_types.Date) *time.Time {
	if d == nil {
		return nil
	}
	return &d.Time
}
