// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import {
  attentionReport,
  HEALTH_AT,
  overdueFinding,
  stoppedMailReport,
} from "../features/settings/systemhealth.fixtures";
import { decisionRow, proposal, wholeDecisions } from "./brief.fixtures";
import { defaultOperations } from "./operationsettings.fixtures";
import { jsonResponse, meRoute, type RouteMap } from "./story-utils";

export type HealthSessionAccess = "configure" | "diagnose" | "denied";

export function healthSessionRoutes(access: HealthSessionAccess): RouteMap {
  const admin = access === "configure";
  const jobs = access !== "denied";
  const routes: RouteMap = {
    "GET /me": meRoute(
      admin
        ? {
            job_health: ["read"],
            installation_settings: ["read", "update"],
            embedding_reindex: ["read", "update"],
            data_task: ["read"],
            ai_diagnostics: ["read"],
          }
        : jobs
          ? { job_health: ["read"] }
          : {},
      {
        roles: [admin ? "admin" : jobs ? "manager" : "rep"],
        seat: admin ? "full" : "read",
      },
    ),
    "GET /admin/system-health": () =>
      jsonResponse({
        ...stoppedMailReport,
        findings: jobs ? stoppedMailReport.findings : [],
        action_count: jobs ? stoppedMailReport.action_count : 0,
        assessment: jobs ? stoppedMailReport.assessment : "incomplete",
        complete: jobs && stoppedMailReport.complete,
        sources: stoppedMailReport.sources.map((source) =>
          admin || (jobs && source.permission === "job_health:read")
            ? source
            : {
                id: source.id,
                permission: source.permission,
                scope: source.scope,
                availability: "withheld",
                condition: "unknown",
                code: "permission_required",
              },
        ),
      }),
    "GET /admin/job-health": () =>
      jsonResponse({
        generated_at: attentionReport.generated_at,
        dead_window_hours: 24,
        kinds: [
          {
            kind: "capture_classify",
            queue: "default",
            fleet_wide: true,
            waiting: 0,
            running: 0,
            retrying: 0,
            dead: 12,
            discarded: 12,
            cancelled: 0,
            dead_recent: 12,

            condition: "unverified",
            condition_code: "queue_unverified",
            expectation_seconds: 3600,
          },
        ],
        recent_failures: [],
      }),
    "GET /admin/job-health/history": () =>
      jsonResponse({
        observed_at: attentionReport.generated_at,
        cutoff: attentionReport.generated_at,
        window_start: "2026-10-08T00:00:00Z",
        groups: [
          {
            kind: "capture_classify",
            state: "discarded",
            fleet_wide: true,
            count: 12,
            first_at: attentionReport.generated_at,
            latest_at: attentionReport.generated_at,
          },
        ],
        runs: Array.from({ length: 12 }, (_, i) => ({
          job_id: 4711 + i,
          kind: "capture_classify",
          state: "discarded",
          attempt: 3,
          max_attempts: 3,
          failed_at: HEALTH_AT,
          reason: "The AI provider is temporarily unavailable.",
          remedy:
            "Check provider access and availability before restarting the affected work.",
          failure_class: "provider_unavailable",
        })),
        has_more: false,
        population_may_have_changed: false,
        coverage: "retained_only",
      }),
    "GET /admin/capture-health": () =>
      jsonResponse({
        generated_at: HEALTH_AT,
        mailboxes: [],
        classifier: { pending: 0, unsure: 0, exhausted: 0 },
        held_meetings: { count: 0 },
        sweeps: [
          ...[
            "settled_thread_verdicts",
            "stranded_contacts",
            "filed_meeting_holds",
          ].map((sweep) => ({
            sweep,
            cadence_seconds: sweep === "settled_thread_verdicts" ? 600 : 86400,
            last_succeeded_at: HEALTH_AT,
            last_run: {
              outcome: "ok",
              finished_at: HEALTH_AT,
              processed: 4,
              cap_hit: false,
            },
          })),
        ],
      }),
    "GET /admin/extension-ingest-health": () =>
      jsonResponse({ generated_at: HEALTH_AT, window_days: 7, units: [] }),
    "GET /admin/automatic-work-health": () =>
      jsonResponse({
        generated_at: HEALTH_AT,
        days: 7,
        first_day: "2026-10-08",
        last_day: "2026-10-14",
        share_threshold: 0.1,
        small_sample_below: 10,
        kinds: [],
        colleagues: [],
        unattributed: 0,
      }),
    "GET /admin/recovery-health": () =>
      jsonResponse({
        generated_at: HEALTH_AT,
        recovery_target_seconds: 14400,
        data_loss_target_seconds: 3600,
        last_drill: {
          started_at: "2026-10-14T06:45:00Z",
          finished_at: HEALTH_AT,
          restored_to: "2026-10-14T06:05:00Z",
          outcome: "passed",
          operator: "Synthetic Operator",
          notes: "Demo restore verified.",
          recovery_seconds: 8100,
          data_loss_seconds: 2400,
          recovery_within_target: true,
          data_loss_within_target: true,
        },
      }),
    "GET /ai/provider-health": () =>
      jsonResponse({ providers: [], configured: [] }),
    "GET /admin/data-tasks": () => jsonResponse({ data: [], controls: [] }),
    "GET /embeddings/reindex/status": () =>
      jsonResponse({
        configured_identity: "demo/model@1024",
        populated_identity: "demo/model@1024",
        status: "idle",
        reindex_needed: false,
        entities_pending: 0,
        updated_at: HEALTH_AT,
      }),
    "GET /embeddings/reindex/identities": () =>
      jsonResponse({
        configured_identity: "demo/model@1024",
        populated_identity: "demo/model@1024",
        reindex_needed: false,
      }),
    "GET /installation/settings": () =>
      jsonResponse({ operations: defaultOperations }),
  };
  for (const key of Object.keys(routes)) {
    if (key === "GET /me") continue;
    const jobRead =
      key.startsWith("GET /admin/") && key !== "GET /admin/data-tasks";
    if (!admin && !(jobs && jobRead)) {
      routes[key] = () =>
        jsonResponse({ title: "Forbidden", status: 403 }, 403);
    }
  }
  return routes;
}

export function healthSenderReviewRoutes(): {
  routes: RouteMap;
  remaining: () => number;
} {
  let verdict: components["schemas"]["Approval"]["status"] = "pending";
  const subject = proposal("health-sender", "Add Alex Buyer to Contacts", {
    kind: "capture_counterparty",
    requested_decider_id: "00000000-0000-4000-8000-000000000001",
    proposed_change: {
      display_name: "Alex Buyer",
      email: "buyer@example.test",
      domain: "example.test",
    },
    evidence: [],
  });
  const decide = () => {
    verdict = "approved";
    return jsonResponse({ ...subject, status: "approved" });
  };
  return {
    remaining: () => (verdict === "pending" ? 1 : 0),
    routes: {
      "GET /worklist/handled": () =>
        jsonResponse({ as_of: HEALTH_AT, receipts: [], truncated: false }),
      "GET /worklist": () => {
        const count = verdict === "pending" ? 1 : 0;
        const day: components["schemas"]["Worklist"] = {
          as_of: HEALTH_AT,
          scope: "mine",
          scope_options: ["mine"],
          view: "decisions",
          summary: { urgent: 0, due: 0, lower_priority: count, total: count },
          queue:
            verdict !== "pending"
              ? []
              : [
                  {
                    ...decisionRow(subject.id, false),
                    title: subject.summary ?? undefined,
                  },
                ],
          counts: [wholeDecisions(count)],
          sources_unavailable: [],
          reach: [],
          readings: {
            changed_since_brief: 0,
            revenue_at_risk_minor: null,
            buyer_replies: 0,
            prospecting: 0,
            review: count,
            more_available: false,
          },
        };
        return jsonResponse(day);
      },
      "GET /approvals/health-sender": () =>
        jsonResponse({ ...subject, status: verdict }),
      "POST /approvals/health-sender/approve": decide,
      "POST /approvals/health-sender/reject": () => {
        verdict = "rejected";
        return jsonResponse({ ...subject, status: "rejected" });
      },
      "GET /users/names": () =>
        jsonResponse({
          data: [{ id: subject.requested_decider_id, display_name: "Alex" }],
        }),
    },
  };
}

// The overview with two owners holding sender decisions, answered the way the
// server would while one of them is decided.
export function healthResolutionRoutes(): RouteMap {
  const reviews = healthSenderReviewRoutes();
  const senderFinding: components["schemas"]["HealthFinding"] = {
    ...overdueFinding,
    id: "capture:capture_uncertain",
    source: "capture",
    code: "capture_uncertain",
    condition: "waiting_human",
    urgency: 1,
    responsible: "mailbox_owner",
    count: 2,
    unit: "records",
    job_kinds: undefined,
  };
  return {
    ...healthSessionRoutes("configure"),
    ...reviews.routes,
    "GET /admin/system-health": () =>
      jsonResponse({
        ...stoppedMailReport,
        action_count: 2,
        findings: [
          ...stoppedMailReport.findings,
          { ...senderFinding, count: reviews.remaining() + 1 },
        ],
        sources: stoppedMailReport.sources.map((source) =>
          source.id === "capture"
            ? {
                ...source,
                condition: "waiting_human",
                code: "capture_uncertain",
              }
            : source,
        ),
      }),
    "GET /admin/capture-health": () =>
      jsonResponse({
        generated_at: stoppedMailReport.generated_at,
        mailboxes: [],
        sweeps: [],
        connection_concerns: [],
        classifier: {
          pending: 0,
          unsure: reviews.remaining() + 1,
          exhausted: 0,
        },
        held_meetings: { count: 0 },
        owner_reviews: [
          {
            user_id: "00000000-0000-4000-8000-000000000001",
            display_name: "Alex",
            sender_decisions: reviews.remaining(),
            thread_decisions: 0,
          },
          {
            user_id: "00000000-0000-4000-8000-000000000002",
            display_name: "Maya",
            sender_decisions: 1,
            thread_decisions: 0,
          },
        ],
      }),
  };
}
