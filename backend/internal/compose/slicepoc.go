// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/jobs"
)

// featureSlice is one feature a plan can include. Core (CRM, MCP, webhooks,
// web forms, imports) is always served; the others are served only when the
// deployment names them in MARGINCE_SLICES. An unset variable serves them all.
type featureSlice string

const (
	sliceCore      featureSlice = "core"
	sliceEmail     featureSlice = "email"
	sliceAI        featureSlice = "ai"
	sliceEnrich    featureSlice = "enrich"
	sliceInsights  featureSlice = "insights"
	sliceChannels  featureSlice = "channels"
	sliceDealRooms featureSlice = "dealrooms"
	sliceFinance   featureSlice = "finance"
)

// kindSlices names the slice of every job kind outside Core.
var kindSlices = map[string]featureSlice{
	"account_scan":                    sliceAI,
	"agent_scheduler":                 sliceAI,
	"capture_auto_enrich_sweep":       sliceEnrich,
	"finance_sync_sweep":              sliceFinance,
	"finance_sync":                    sliceFinance,
	"capture_backfill_reconcile":      sliceEmail,
	"capture_backfill":                sliceEmail,
	"capture_history_narrowing":       sliceEmail,
	"capture_classify":                sliceEmail,
	"owed_verdict":                    sliceEmail,
	"capture_counterparty_verdict":    sliceEmail,
	"capture_confidentiality_verdict": sliceEmail,
	"capture_trace_sweep":             sliceEmail,
	"chat_clarification_sweep":        sliceChannels,
	"channel_credential_reap":         sliceChannels,
	"captured_deal_refile":            sliceEmail,
	"captured_deal_refile_sweep":      sliceEmail,
	"brief_generate":                  sliceAI,
	"weekly_review_generate":          sliceInsights,
	"capture_enrich":                  sliceEnrich,
	"capture_sync":                    sliceEmail,
	"assurance_sweep":                 sliceInsights,
	"assurance_run":                   sliceInsights,
	"assurance_deal_rescan":           sliceInsights,
	"comms_send_email":                sliceEmail,
	"comms_authz_disagreement":        sliceEmail,
	"comms_scheduled_send_recovery":   sliceEmail,
	"comms_controller_payload_sweep":  sliceEmail,
	"comms_scheduled_send":            sliceEmail,
	"embed_drift_sweep":               sliceAI,
	"knowledge_ingest":                sliceAI,
	"embed_reindex":                   sliceAI,
	"forecast_snapshot_sweep":         sliceInsights,
	"meeting_profile_retract_sweep":   sliceEmail,
	"transcript_audience_sweep":       sliceAI,
	"initiative_enrolment_sweep":      sliceInsights,
	"report_schedule_sweep":           sliceInsights,
	"risk_verdict_sweep":              sliceInsights,
	"gmail_sync":                      sliceEmail,
	"gmail_watch_renew":               sliceEmail,
	"gmail_watch_renew_connection":    sliceEmail,
	"graph_watch_renew":               sliceEmail,
	"graph_watch_renew_connection":    sliceEmail,
	"graph_edge_reconcile":            sliceEmail,
	"agent_task_retention":            sliceAI,
	"ai_activity_reconcile":           sliceAI,
	"ai_activity_retention":           sliceAI,
	"mail_draft_retention":            sliceEmail,
	"evidence_authorship":             sliceEmail,
	"linkedin_rematch":                sliceEmail,
	"company_name_promotion":          sliceEmail,
	"participant_backfill":            sliceEmail,
	"capture_part_slim":               sliceEmail,
	"provider_run_submit":             sliceEnrich,
	"employment_import_sweep":         sliceEnrich,
	"provider_run_poll_sweep":         sliceEnrich,
	"provider_lookup_sweep":           sliceEnrich,
	"project_health_scan":             sliceAI,
	"tag_scout":                       sliceAI,
	"site_deep_read":                  sliceEnrich,
	"check_company_vat":               sliceEnrich,
	"geocode_company":                 sliceEnrich,
	"geocode_backfill":                sliceEnrich,
	"technical_enrich_company":        sliceEnrich,
	"technical_enrich_backfill":       sliceEnrich,
	"transcript_propose":              sliceAI,
	"home_advice_rewrite":             sliceAI,
	"home_advice_catchup":             sliceAI,
	"stage_evidence_read":             sliceAI,
	"stage_evidence_reread":           sliceAI,
	"document_extract":                sliceAI,
	"chat_link_flush":                 sliceChannels,
	"chat_pull":                       sliceChannels,
	"chat_pull_sweep":                 sliceChannels,
	"telegram_ingest":                 sliceChannels,
	"zalo_oa_ingest":                  sliceChannels,
	"zalo_token_renew":                sliceChannels,
	"whatsapp_ingest":                 sliceChannels,
	"telegram_poll":                   sliceChannels,
	"telegram_poll_sweep":             sliceChannels,
	"voice_build":                     sliceAI,
	"ai_budget_resume":                sliceAI,
	"ai_price_sync_sweep":             sliceAI,
	"voice_build_retry":               sliceAI,
	"meeting_delivery":                sliceEmail,
	"meeting_delivery_wake":           sliceEmail,
}

// pathSlices names the slice of each API prefix outside Core.
var pathSlices = []struct {
	prefix string
	slice  featureSlice
}{
	{"/v1/capture/", sliceEmail}, {"/v1/connectors", sliceEmail}, {"/v1/shared-mailboxes", sliceEmail},
	{"/v1/digest", sliceEmail}, {"/v1/mail-drafts", sliceEmail},
	{"/v1/ai/", sliceAI}, {"/v1/coldstart", sliceAI}, {"/v1/rewrites", sliceAI}, {"/v1/knowledge/", sliceAI},
	{"/v1/voice-profiles", sliceAI}, {"/v1/brief", sliceAI}, {"/v1/magic", sliceAI}, {"/v1/assistant/", sliceAI},
	{"/v1/me/ai-activity", sliceAI}, {"/v1/embeddings/", sliceAI}, {"/v1/filters/propose", sliceAI},
	{"/v1/provider-connections", sliceEnrich}, {"/v1/company/site-reads", sliceEnrich},
	{"/v1/integrations/settings", sliceEnrich}, {"/v1/employment-import/", sliceEnrich},
	{"/v1/analytics/", sliceInsights}, {"/v1/forecast", sliceInsights}, {"/v1/reports/", sliceInsights},
	{"/v1/commissions", sliceInsights}, {"/v1/weekly-plans/", sliceInsights}, {"/v1/weekly-reviews", sliceInsights},
	{"/v1/admin/reporting", sliceInsights},
	{"/v1/channel-", sliceChannels}, {"/v1/messenger", sliceChannels}, {"/v1/integrations/dispact", sliceChannels},
	{"/v1/me/chat-identities", sliceChannels},
	{"/v1/deal-rooms", sliceDealRooms}, {"/v1/public/rooms", sliceDealRooms}, {"/v1/legal-reviews", sliceDealRooms},
	{"/v1/finance/", sliceFinance},
}

// servedSlices reads the deployment's slice list once per process.
var servedSlices = sync.OnceValue(func() map[featureSlice]bool {
	raw := strings.TrimSpace(os.Getenv("MARGINCE_SLICES"))
	if raw == "" {
		return nil
	}
	served := map[featureSlice]bool{sliceCore: true}
	for _, name := range strings.Split(raw, ",") {
		served[featureSlice(strings.TrimSpace(name))] = true
	}
	return served
})

func sliceServed(s featureSlice) bool {
	served := servedSlices()
	return served == nil || s == sliceCore || s == "" || served[s]
}

func kindServed(kind string) bool { return sliceServed(kindSlices[kind]) }

// gateSlices answers 404 for the routes of a slice the deployment does not serve.
func gateSlices(next http.Handler) http.Handler {
	if servedSlices() == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, p := range pathSlices {
			if strings.HasPrefix(r.URL.Path, p.prefix) && !sliceServed(p.slice) {
				http.NotFound(w, r)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// neverSchedule keeps an unserved slice's pass registered but never due.
type neverSchedule struct{}

func (neverSchedule) Next(current time.Time) time.Time { return current.AddDate(100, 0, 0) }

// sliceBound is the worker a kind runs under the deployment's slices.
func sliceBound[T river.JobArgs](kind string, w jobs.WorkOnly[T]) jobs.WorkOnly[T] {
	switch {
	case !kindServed(kind):
		return unservedWorker[T]{}
	case servedSlices() != nil:
		return planBoundWorker[T]{work: w}
	}
	return w
}

// unservedWorker completes a job of an unserved slice without doing its work.
type unservedWorker[T river.JobArgs] struct{}

func (unservedWorker[T]) Work(context.Context, *river.Job[T]) error { return nil }

// planBoundWorker ends a served job that asked for a feature outside the plan.
// Retrying cannot help: the plan, not the moment, said no.
type planBoundWorker[T river.JobArgs] struct{ work jobs.WorkOnly[T] }

func (w planBoundWorker[T]) Work(ctx context.Context, job *river.Job[T]) error {
	err := w.work.Work(ctx, job)
	if errors.Is(err, ai.ErrNotInPlan) {
		return river.JobCancel(err)
	}
	return err
}
