// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

// The AIRT-WIRE-1 transport slice: GET /ai/usage serves the meter's
// day × task × tier aggregates plus the budget band and, per ADR-0067
// (price-on-read), each task line's estimated cost — priced at read
// time from the workspace's ai_model_rate sheet, never computed by the
// router/meter/adapters. A task line with no matching rate for any of
// its window's calls omits cost_est_minor rather than reporting a
// fabricated 0 (global constraint: cost is transparency, never a gate).

import (
	"context"
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// maxUsageWindowDays bounds one report request: the aggregation is
// unpaginated, so an unbounded window would let a single call scan the
// whole metering history. A year covers every UI view.
const maxUsageWindowDays = 366

// usageWindowRefusal is the refusal a usage window earns, or nil. The report
// and the summary both aggregate every metered call in it, so both take one
// rule: in order, and no wider than maxUsageWindowDays.
func usageWindowRefusal(from, to time.Time) *httperr.DetailedError {
	if to.Before(from) {
		const detail = "`from` must not be after `to`."
		return &httperr.DetailedError{
			Status: http.StatusUnprocessableEntity, Code: "window_inverted", Detail: detail,
			Fields: []httperr.FieldError{{Field: "from", Code: "window_inverted", Message: detail}},
		}
	}
	if to.Sub(from) > maxUsageWindowDays*24*time.Hour {
		const detail = "The usage window is capped at 366 days — narrow `from`/`to`."
		return &httperr.DetailedError{
			Status: http.StatusUnprocessableEntity, Code: "window_too_wide", Detail: detail,
			Fields: []httperr.FieldError{{Field: "to", Code: "window_too_wide", Message: detail}},
		}
	}
	return nil
}

// GetAiUsage reports calls, tokens and costs on the same UTC dates.
func (h Handlers) GetAiUsage(w http.ResponseWriter, r *http.Request, params crmcontracts.GetAiUsageParams) {
	from, to := h.meter.UsageWindow()
	if params.From != nil {
		from = params.From.Time
	}
	if params.To != nil {
		to = params.To.Time
	}
	if refusal := usageWindowRefusal(from, to); refusal != nil {
		httperr.Write(w, r, refusal)
		return
	}
	days, budget, err := h.meter.UsageReport(r.Context(), h.budget, h.rates, from, to)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	decisions, err := h.calls.DecisionSummaries(r.Context(), from, to)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := wireAiUsage(days, budget)
	out.Decisions = wireDecisionSummaries(decisions)
	httperr.WriteJSON(w, http.StatusOK, out)
}

// wireDecisionSummaries maps the decision summary onto the wire, always as a
// present list: a window with no consultation is an empty one, never an absent
// field a reader would take for a server that predates it.
func wireDecisionSummaries(summaries []DecisionSummary) *[]crmcontracts.AiDecisionSummary {
	out := make([]crmcontracts.AiDecisionSummary, 0, len(summaries))
	for _, s := range summaries {
		out = append(out, crmcontracts.AiDecisionSummary{
			Task: s.Task, Asked: s.Asked, Decided: s.Decided, Fallbacks: s.Fallbacks,
		})
	}
	return &out
}

// aiUsage type aliases: the generated schema nests anonymous structs,
// so the mapping names them once here.
type aiUsageDay = struct {
	Date  openapi_types.Date `json:"date"`
	Tasks []aiUsageTask      `json:"tasks"`
}

type aiUsageTask = struct {
	CachedHits   *int `json:"cached_hits,omitempty"`
	Calls        int  `json:"calls"`
	CostEstMinor *int `json:"cost_est_minor,omitempty"`

	// Task capture_classify, enrich, summarize, …
	Task            string  `json:"task"`
	TaskDisplayName *string `json:"task_display_name,omitempty"`

	// TaskSummary What the task does, in plain words, for a reader deciding what it costs.
	TaskSummary *string `json:"task_summary,omitempty"`

	// Tier local_small, cheap_cloud, premium, frontier, local_large.
	Tier          string `json:"tier"`
	TokensIn      int    `json:"tokens_in"`
	TokensOut     int    `json:"tokens_out"`
	UnpricedCalls *int   `json:"unpriced_calls,omitempty" minimum:"0"`
}

// microUSDPerMinor converts ADR-0067's micro-USD price grain to wire
// minor units (USD cents): 1 cent = $0.01 = 1e4 micro-USD.
const microUSDPerMinor = 10_000

func wireAiUsage(days []DayUsage, budget BudgetStatus) crmcontracts.AiUsage {
	out := crmcontracts.AiUsage{Days: make([]aiUsageDay, 0, len(days))}
	for _, day := range days {
		wireDay := aiUsageDay{
			Date:  openapi_types.Date{Time: day.Day},
			Tasks: make([]aiUsageTask, 0, len(day.Tasks)),
		}
		for _, task := range day.Tasks {
			cached := task.CachedHits
			name, summary := taskLabel(Task(task.Task))
			if name == "" {
				name = task.Task
			}
			wireTask := aiUsageTask{
				Task:            task.Task,
				TaskDisplayName: &name,
				TaskSummary:     optionalSummary(summary),
				Tier:            task.Tier,
				Calls:           task.Calls,
				CachedHits:      &cached,
				TokensIn:        task.TokensIn,
				TokensOut:       task.TokensOut,
			}
			if minor, priced := lineCostMinor(task); priced {
				wireTask.CostEstMinor = &minor
			}
			// The count travels with the figure it qualifies. Without it a
			// reader cannot tell a whole dollar total from one that is short
			// by some number of calls, and the two look identical: both are a
			// number, and the partial one is always the smaller. Under-reported
			// spend is the direction nobody investigates.
			if task.UnpricedCalls > 0 {
				unpriced := int(task.UnpricedCalls)
				wireTask.UnpricedCalls = &unpriced
			}
			wireDay.Tasks = append(wireDay.Tasks, wireTask)
		}
		out.Days = append(out.Days, wireDay)
	}
	out.Budget.MonthlyTokens = int(budget.MonthlyTokens)
	out.Budget.SpentTokens = int(budget.SpentTokens)
	out.Budget.Band = crmcontracts.AiUsageBudgetBand(budget.Band)
	currency := usageCurrency
	out.Budget.Currency = &currency
	return out
}

// usageCurrency is what every cost_est_minor is denominated in: the rate sheet
// prices in micro-USD and microUSDPerMinor converts to cents.
const usageCurrency = "USD"

// lineCostMinor is one report line's cost_est_minor, and whether the line
// carries one. A line whose every call lacks a rate carries none, since a 0
// there would claim the calls were free. A line with any priced cost carries
// it, as a real if partial total.
func lineCostMinor(line TaskUsage) (int, bool) {
	if line.CostEstMicroUSD > 0 || line.UnpricedCalls == 0 {
		return int(line.CostEstMicroUSD / microUSDPerMinor), true
	}
	return 0, false
}

// GetAiUsageSummary implements (GET /ai/usage/summary).
//
// The window is the report's, defaulted and refused the same way.
//
// So the figure a surface shows beside a named month totals that month.
func (h Handlers) GetAiUsageSummary(
	w http.ResponseWriter, r *http.Request, params crmcontracts.GetAiUsageSummaryParams,
) {
	from, to := h.meter.UsageWindow()
	if params.From != nil {
		from = params.From.Time
	}
	if params.To != nil {
		to = params.To.Time
	}
	if refusal := usageWindowRefusal(from, to); refusal != nil {
		httperr.Write(w, r, refusal)
		return
	}
	spend, err := h.meter.SpendOver(r.Context(), h.rates, from, to)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := crmcontracts.AiUsageSummary{Currency: usageCurrency, ComputedAt: spend.ComputedAt}
	if spend.Priced {
		minor := spend.Minor
		out.CostEstMinor = &minor
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// GetAiHealth implements (GET /ai/health).
//
// Beside the usage handler because both are the same operator's view of the
// model lanes — what they cost, and whether they are answering — and both are
// admitted through the same automation-config grant.
func (h Handlers) GetAiHealth(w http.ResponseWriter, r *http.Request) {
	var bound map[Tier][]ModelRef
	if h.boundModels != nil {
		bound = h.boundModels()
	}
	rungs, err := h.meter.RungHealthReport(r.Context(), bound)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := crmcontracts.AiHealth{
		WindowHours: int(HealthWindow / time.Hour),
		Rungs:       make([]crmcontracts.AiRungHealth, 0, len(rungs)),
	}
	for _, rung := range rungs {
		out.Rungs = append(out.Rungs, toContractRungHealth(rung))
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// WithBoundModels counts each lane's health against the model bound reads
// it serves now.
func (h Handlers) WithBoundModels(bound func() map[Tier][]ModelRef) Handlers {
	h.boundModels = bound
	return h
}

// WithTaskRouter includes providers that share a tier name with another model.
func (h Handlers) WithTaskRouter(router *Router) Handlers {
	h = h.WithBoundModels(func() map[Tier][]ModelRef { return router.binding().healthModels() })
	h.boundProviders = func() []string { return router.binding().providers() }
	h.ladderOf = router.TaskOrder
	return h
}

// WithRoutingSettings grades the model a provider switched a step to against
// the stored routing settings.
func (h Handlers) WithRoutingSettings(cfg *config.Config) Handlers {
	h.routing = func(ctx context.Context) (RoutingConfig, error) { return config.StoredVal(ctx, cfg, Routing) }
	return h
}

func (h Handlers) taskOrder(task Task) []Tier {
	if h.ladderOf == nil {
		return TaskLadder(task)
	}
	return h.ladderOf(task)
}

// GetAiProviderHealth implements (GET /ai/provider-health).
//
// Admitted by the same grant as GetAiHealth. It reads the in-process book
// merged with the status other processes shared, not ai_call, so it needs no
// database and still answers for this process alone when the shared store is
// unreachable.
func (h Handlers) GetAiProviderHealth(w http.ResponseWriter, r *http.Request) {
	if err := auth.Require(r.Context(), "ai_diagnostics", principal.ActionRead); err != nil {
		httperr.Write(w, r, err)
		return
	}
	out, err := h.ReadProviderHealth(r.Context())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// ReadProviderHealth shares recorded provider faults without testing credentials or calling providers.
func (h Handlers) ReadProviderHealth(ctx context.Context) (crmcontracts.AiProviderHealth, error) {
	if err := auth.Require(ctx, "ai_diagnostics", principal.ActionRead); err != nil {
		return crmcontracts.AiProviderHealth{}, err
	}
	entries := h.providers.report(ctx)
	out := crmcontracts.AiProviderHealth{
		Providers:  make([]crmcontracts.AiProviderHealthEntry, 0, len(entries)),
		Configured: h.configuredProviders(),
	}
	for _, e := range entries {
		wire := crmcontracts.AiProviderHealthEntry{
			Provider: e.Provider,
			Health:   crmcontracts.AiProviderHealthEntryHealth(e.Status.Health),
			Since:    e.Status.Since,
		}
		if !e.Status.RetryAfter.IsZero() {
			retry := e.Status.RetryAfter
			wire.RetryAfter = &retry
		}
		out.Providers = append(out.Providers, wire)
	}
	return out, nil
}

// PassIfAnswered marks the System health source as passing when a model bound
// now has answered recently. Otherwise it leaves the source as it is.
func (h Handlers) PassIfAnswered(ctx context.Context, source *crmcontracts.HealthSource) error {
	if h.meter == nil || h.boundModels == nil {
		return nil
	}
	answered, err := h.meter.LastAnswer(ctx, h.boundModels())
	if err != nil || answered.IsZero() {
		return err
	}
	source.Availability = crmcontracts.HealthSourceAvailabilityAvailable
	source.Condition = crmcontracts.HealthSourceConditionClear
	source.Code, source.ObservedAt = "providers_answered", &answered
	return nil
}

// configuredProviders names every provider the lanes bind now. Read from the
// same bindings as the lane health, so a rebind moves both answers together.
func (h Handlers) configuredProviders() []string {
	if h.boundProviders != nil {
		return h.boundProviders()
	}
	if h.boundModels == nil {
		return []string{}
	}
	return laneProviders(h.boundModels())
}

// toContractRungHealth maps one rung onto the wire.
//
// The empty sentinel becomes an absent field rather than an empty string: a
// rung that reported no error is not a rung whose error was blank.
func toContractRungHealth(r RungHealth) crmcontracts.AiRungHealth {
	out := crmcontracts.AiRungHealth{
		Tier:            r.Tier,
		Healthy:         r.Healthy(),
		Calls:           r.Calls,
		Failures:        r.Failures,
		MedianLatencyMs: r.MedianLatencyMs,
	}
	if r.LastSentinel != "" {
		out.LastSentinel = &r.LastSentinel
	}
	out.LastCallAt = r.LastCallAt
	return out
}

// optionalSummary leaves the field off for a task with nothing to say rather
// than sending an empty sentence.
func optionalSummary(summary string) *string {
	if summary == "" {
		return nil
	}
	return &summary
}
