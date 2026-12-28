// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/adminadmit"
	"github.com/margince/margince/backend/internal/compose/footerhealth"
	"github.com/margince/margince/backend/internal/compose/healthrank"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	healthAvailable     = identityapi.HealthSourceAvailabilityAvailable
	healthWithheld      = identityapi.HealthSourceAvailabilityWithheld
	healthNotConfigured = identityapi.HealthSourceAvailabilityNotConfigured
	healthNotMonitored  = identityapi.HealthSourceAvailabilityNotMonitored
	healthUnobserved    = identityapi.HealthSourceAvailabilityUnknown
	healthReadFailed    = identityapi.HealthSourceAvailabilityFailed
	healthTechnical     = identityapi.HealthSourceConditionTechnical
	healthWaitingHuman  = identityapi.HealthSourceConditionWaitingHuman
	healthUnverified    = identityapi.HealthSourceConditionUnverified
	healthProcessing    = identityapi.HealthSourceConditionProcessing
	healthRetrying      = identityapi.HealthSourceConditionRetrying
	healthClear         = identityapi.HealthSourceConditionClear
	healthInformation   = identityapi.HealthSourceConditionInformation
	healthUnknown       = identityapi.HealthSourceConditionUnknown
	healthWorkspace     = identityapi.HealthSourceScopeWorkspace
	healthInstallation  = identityapi.HealthSourceScopeInstallation
	healthReadObject    = "job_health"
	healthDataTasks     = "data_task"
	healthSearchID      = string(identityapi.HealthActionDestinationSearch)
	healthUnplacedID    = "unplaced"
)

type healthRead struct {
	id, object string
	read       func(context.Context) (identityapi.HealthSource, []identityapi.HealthFinding, error)
}

// GetSystemHealth never starts work or probes while reporting operational state.
func (s Server) GetSystemHealth(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.HumanOrItsAgent() {
		httperr.Write(w, r, apperrors.ErrPermissionDenied)
		return
	}
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		httperr.Write(w, r, err)
		return
	}
	read, update := []principal.Action{principal.ActionRead}, []principal.Action{principal.ActionUpdate}
	if err := auth.RequireOneOf(ctx,
		auth.Check{Object: healthReadObject, Actions: read}, auth.Check{Object: healthDataTasks, Actions: read},
		auth.Check{Object: "embedding_reindex", Actions: read}, auth.Check{Object: "installation_settings", Actions: update},
	); err != nil {
		// The bare sentinel keeps the grants that open this page out of the answer.
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			err = apperrors.ErrPermissionDenied
		}
		httperr.Write(w, r, err)
		return
	}
	ctx, cancel := context.WithTimeout(ctx, adminadmit.ReadTimeout)
	defer cancel()
	out := composeHealth(ctx, s.healthReads(), utcNow)
	if s.originProbe != nil && auth.Allows(ctx, healthReadObject, principal.ActionRead) {
		origin := s.originProbe.Snapshot()
		out.PublicOrigin = &commonapi.PublicOriginStatus{Origin: origin.Origin, Reachable: origin.Reachable, CheckedAt: origin.CheckedAt}
		if origin.Detail != "" {
			out.PublicOrigin.Detail = &origin.Detail
		}
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

func composeHealth(ctx context.Context, reads []healthRead, now func() time.Time) identityapi.SystemHealth {
	out := identityapi.SystemHealth{
		GeneratedAt: now(), Assessment: identityapi.SystemHealthAssessmentChecked, Complete: true,
		Sources: []identityapi.HealthSource{}, Findings: []identityapi.HealthFinding{},
	}
	for _, result := range readHealthSources(ctx, reads) {
		source := result.source
		if source.Availability == healthWithheld {
			out.Sources = append(out.Sources, source)
			continue
		}
		source, findings := gradeHealthRead(ctx, result)
		out.Findings = append(out.Findings, findings...)
		if !healthSourceComplete(source) {
			out.Complete = false
		}
		if source.Condition == healthTechnical || source.Condition == healthUnverified || source.Condition == healthWaitingHuman {
			out.Assessment = identityapi.SystemHealthAssessmentAttention
		}
		out.Sources = append(out.Sources, source)
	}
	for _, finding := range out.Findings {
		if finding.RequiresAction {
			out.ActionCount++
		}
	}

	if len(out.Sources) == 0 || allHealthWithheld(out.Sources) {
		out.Complete = false
	}
	if out.ActionCount > 0 {
		out.Assessment = identityapi.SystemHealthAssessmentAttention
	}
	if !out.Complete && out.Assessment != identityapi.SystemHealthAssessmentAttention {
		out.Assessment = identityapi.SystemHealthAssessmentIncomplete
	}
	sort.SliceStable(out.Findings, func(i, j int) bool { return healthrank.FindingLess(out.Findings[i], out.Findings[j]) })
	return out
}

func gradeHealthRead(ctx context.Context, result healthReadResult) (identityapi.HealthSource, []identityapi.HealthFinding) {
	var source identityapi.HealthSource = result.source //nolint:staticcheck // QF1011: the Problem-code census needs the explicit carrier type.
	if result.err != nil {
		slog.ErrorContext(ctx, "system health source failed", "source", source.Id, "err", result.err)
		source.Availability, source.Code = healthReadFailed, "read_failed"
		finding := healthFinding(source, "read_failed", healthUnknown, 0, "items")
		finding.RequiresAction = true
		finding.Count, finding.Unit = nil, nil
		return source, []identityapi.HealthFinding{finding}
	}
	for _, finding := range result.findings {
		priority := healthrank.ConditionPriority(identityapi.HealthSourceCondition(finding.Condition))
		current := healthrank.ConditionPriority(source.Condition)
		if priority < current || (priority == current && finding.Code < source.Code) {
			source.Condition = identityapi.HealthSourceCondition(finding.Condition)
			source.Code = finding.Code
		}
	}
	return source, result.findings
}

func healthSourceComplete(source identityapi.HealthSource) bool {
	switch source.Availability {
	case healthNotConfigured, healthNotMonitored:
		return true
	case healthAvailable:
		return source.Condition != healthUnknown && source.Condition != ""
	default:
		return false
	}
}

func healthSource(id, object string) identityapi.HealthSource {
	return identityapi.HealthSource{Id: id, Permission: object + ":read", Scope: healthWorkspace, Availability: healthAvailable, Condition: healthUnknown, Code: string(healthUnknown)}
}

func healthFinding(source identityapi.HealthSource, code string, condition identityapi.HealthSourceCondition, count int, unit string) identityapi.HealthFinding {
	u := identityapi.HealthFindingUnit(unit)
	return identityapi.HealthFinding{
		Id: source.Id + ":" + code, Source: source.Id, Code: code,
		Condition: identityapi.HealthFindingCondition(condition), Count: &count, Unit: &u, Scope: identityapi.HealthFindingScope(source.Scope),
		ObservedAt: source.ObservedAt, WindowStart: source.WindowStart, WindowEnd: source.WindowEnd,
		Impact: "possible", Responsible: "operator", Recovery: source.Id, Urgency: 2,
		RequiresAction: condition == healthTechnical || condition == healthWaitingHuman || condition == healthUnverified,
		Action:         identityapi.HealthAction{Destination: "diagnostics", Available: true},
	}
}

func healthTx[T any](ctx context.Context, pool *pgxpool.Pool, read func(context.Context, pgx.Tx) (T, error)) (T, error) {
	var out T
	err := database.WithTx(ctx, pool, func(tx pgx.Tx) error { var err error; out, err = read(ctx, tx); return err })
	return out, err
}

func (s Server) healthReads() []healthRead {
	return []healthRead{
		{"jobs", healthReadObject, s.jobsSummary},
		{"capture", healthReadObject, s.captureSummary},
		{"intake", healthReadObject, s.intakeSummary},
		{"recovery", healthReadObject, s.recoverySummary},
		{"automatic", healthReadObject, s.automaticSummary},
		{"receipts", healthReadObject, s.receiptsSummary},
		{healthSearchID, "embedding_reindex", s.searchSummary},
		{"updates", healthDataTasks, s.updatesSummary},
		{"providers", "ai_diagnostics", s.providersSummary},
		{healthUnplacedID, "ai_diagnostics", s.unplacedSummary},
		{footerhealth.SourceID, footerhealth.Object, s.footerSummary},
	}
}

type healthReadResult struct {
	source   identityapi.HealthSource
	findings []identityapi.HealthFinding
	err      error
}

func readHealthSources(ctx context.Context, reads []healthRead) []healthReadResult {
	results := make([]healthReadResult, len(reads))
	var pending sync.WaitGroup
	for i, read := range reads {
		source := healthSource(read.id, read.object)
		results[i].source = source
		if !auth.Allows(ctx, read.object, principal.ActionRead) {
			source.Availability, source.Code = healthWithheld, string(healthWithheld)
			results[i].source = source
			continue
		}
		pending.Go(func() {
			source, findings, err := read.read(ctx)
			if err == nil {
				results[i].source = source
			}
			results[i].findings, results[i].err = findings, err
		})
	}
	pending.Wait()
	return results
}

func allHealthWithheld(sources []identityapi.HealthSource) bool {
	for _, source := range sources {
		if source.Availability != healthWithheld {
			return false
		}
	}
	return true
}
