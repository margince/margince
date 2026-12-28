// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	ratesapi "github.com/margince/margince/backend/internal/contracts/rates"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// WithPriceSync wires the engine behind the refresh route and /ai/price-sync.
func (h Handlers) WithPriceSync(sync *PriceSync) Handlers {
	h.priceSync = sync
	return h
}

// priceSyncReady admits a user or their agent to a wired engine, answering the request itself otherwise.
func (h Handlers) priceSyncReady(w http.ResponseWriter, r *http.Request) bool {
	if err := auth.RequireHumanOrItsAgent(r.Context()); err != nil {
		httperr.Write(w, r, err)
		return false
	}
	if h.priceSync == nil {
		httperr.NotImplemented(w, r, "model price sync")
		return false
	}
	return true
}

// RefreshAiModelRates runs the price sync now and reports what it did per provider.
func (h Handlers) RefreshAiModelRates(w http.ResponseWriter, r *http.Request) {
	if !h.priceSyncReady(w, r) {
		return
	}
	report, err := h.priceSync.Run(r.Context(), PriceSyncManual)
	if err != nil {
		writeRateErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, toContractRefreshReport(report))
}

// GetAiPriceSync implements (GET /ai/price-sync).
func (h Handlers) GetAiPriceSync(w http.ResponseWriter, r *http.Request) {
	if !h.priceSyncReady(w, r) {
		return
	}
	state, err := h.priceSync.State(r.Context())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := toContractPriceSync(state)
	out.Locks = h.settingLocks(r.Context(), PriceSyncSettings)
	httperr.WriteJSON(w, http.StatusOK, out)
}

// ReplaceAiPriceSync implements (PUT /ai/price-sync).
func (h Handlers) ReplaceAiPriceSync(w http.ResponseWriter, r *http.Request) {
	if !h.priceSyncReady(w, r) {
		return
	}
	// A pointer, because an omitted switch must be refused rather than read as off.
	var req struct {
		AutoSync *bool `json:"auto_sync"`
	}
	if !httperr.Decode(w, r, &req) {
		return
	}
	if req.AutoSync == nil {
		httperr.Write(w, r, httperr.Validation("auto_sync", "required", "auto_sync is required"))
		return
	}
	state, err := h.priceSync.SetAutoSync(r.Context(), *req.AutoSync)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := toContractPriceSync(state)
	out.Locks = h.settingLocks(r.Context(), PriceSyncSettings)
	httperr.WriteJSON(w, http.StatusOK, out)
}

func toContractPriceSync(s PriceSyncState) ratesapi.AiPriceSync {
	out := ratesapi.AiPriceSync{AutoSync: s.AutoSync}
	if s.LastRun != nil {
		out.LastRun = &ratesapi.AiPriceSyncRun{
			RanAt: s.LastRun.RanAt, Trigger: ratesapi.AiPriceSyncRunTrigger(s.LastRun.Trigger),
			Report: toContractRefreshReport(s.LastRun.Report),
		}
	}
	return out
}

func toContractRefreshReport(report RateRefreshReport) ratesapi.AiModelRateRefreshReport {
	out := ratesapi.AiModelRateRefreshReport{Providers: make([]ratesapi.AiModelRateProviderRefresh, 0, len(report.Providers))}
	for _, p := range report.Providers {
		out.Providers = append(out.Providers, ratesapi.AiModelRateProviderRefresh{
			Provider: p.Provider, Outcome: string(p.Outcome),
			Updated: p.Updated, Unchanged: p.Unchanged, Added: p.Added, Kept: p.Kept,
			Models: p.Models, Unlisted: p.Unlisted, Review: &p.Review,
		})
	}
	return out
}

// WithLocks binds what reports the settings a boot source sets.
func (h Handlers) WithLocks(locks func(ctx context.Context, surface []config.Any) *[]commonapi.SettingLock) Handlers {
	h.locks = locks
	return h
}

// settingLocks are the locks among surface, the settings one response carries.
func (h Handlers) settingLocks(ctx context.Context, surface ...config.Any) *[]commonapi.SettingLock {
	if h.locks == nil {
		return nil
	}
	return h.locks(ctx, surface)
}
