// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import type { PluralBase } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { CAPTURE_CONCERNS } from "../../lib/captureconcern";

type Source = components["schemas"]["HealthSource"];
type Finding = components["schemas"]["HealthFinding"];

export const healthScopes: Readonly<Record<Finding["scope"], MessageKey>> = {
  workspace: "health.workspaceScope",
  shared: "health.sharedScope",
  installation: "settings.scope.installation",
};

export const healthSourceLabels: Readonly<Record<string, MessageKey>> = {
  jobs: "health.source.jobs",
  capture: "health.source.capture",
  intake: "health.source.intake",
  providers: "health.source.providers",
  search: "health.source.search",
  updates: "health.source.updates",
  recovery: "health.source.recovery",
  automatic: "health.source.automatic",
  receipts: "health.source.receipts",
  unplaced: "health.source.unplaced",
  footer: "health.source.footer",
};
export const healthCodes: Readonly<Record<string, MessageKey>> = {
  queue_checked: "health.code.queue_checked",
  queue_processing: "health.code.queue_processing",
  queue_overdue: "health.code.queue_overdue",
  queue_unverified: "health.code.queue_unverified",
  queue_retrying: "health.code.queue_retrying",
  queue_expectation_unknown: "health.code.queue_expectation_unknown",
  capture_thread_processing: "health.code.capture_thread_processing",
  capture_thread_uncertain: "health.code.capture_thread_uncertain",
  capture_connection_reauth_required: CAPTURE_CONCERNS.reauth_required,
  capture_connection_connection_error: CAPTURE_CONCERNS.connection_error,
  capture_connection_sync_failing: CAPTURE_CONCERNS.sync_failing,
  capture_connection_backfill_failed: CAPTURE_CONCERNS.backfill_failed,
  capture_connection_sync_stalled: CAPTURE_CONCERNS.sync_stalled,
  capture_connection_notes_grant_missing: CAPTURE_CONCERNS.notes_grant_missing,
  capture_connection_notes_account_mismatch:
    CAPTURE_CONCERNS.notes_account_mismatch,
  capture_connection_capture_silent: CAPTURE_CONCERNS.capture_silent,
  messaging_token_refused: "health.code.messaging_token_refused",
  messaging_stopped: "health.code.messaging_stopped",
  messaging_permission_missing: "health.code.messaging_permission_missing",
  messaging_deliveries_refused: "health.code.messaging_deliveries_refused",
  messaging_filing_failed: "health.code.messaging_filing_failed",
  messaging_awaiting_approval: "health.code.messaging_awaiting_approval",
  messaging_polling_stopped: "health.code.messaging_polling_stopped",
  messaging_token_expiring: "health.code.messaging_token_expiring",
  capture_checked: "health.code.capture_checked",
  capture_processing: "health.code.capture_processing",
  capture_uncertain: "health.code.capture_uncertain",
  capture_exhausted: "health.code.capture_exhausted",
  capture_owner_review: "health.code.capture_owner_review",
  capture_unread: "health.code.capture_unread",
  capture_held: "health.code.capture_held",
  capture_repair_unverified: "health.code.capture_repair_unverified",
  intake_no_refusals: "health.code.intake_no_refusals",
  intake_refused: "health.code.intake_refused",
  providers_answered: "health.code.providers_answered",
  providers_unobserved: "health.code.providers_unobserved",
  providers_not_configured: "health.code.providers_not_configured",
  providers_blocked: "health.code.providers_blocked",
  search_checked: "health.code.search_checked",
  search_unverified: "health.code.search_unverified",
  search_processing: "health.code.search_processing",
  search_reindex: "health.code.search_reindex",
  search_not_configured: "health.code.search_not_configured",
  updates_checked: "health.code.updates_checked",
  updates_processing: "health.code.updates_processing",
  updates_failed: "health.code.updates_failed",
  updates_retrying: "health.code.updates_retrying",
  updates_review: "health.code.updates_review",
  updates_action: "health.code.updates_action",
  recovery_missing: "health.code.recovery_missing",
  recovery_verified: "health.code.recovery_verified",
  recovery_unverified: "health.code.recovery_unverified",
  automatic_checked: "health.code.automatic_checked",
  automatic_routing: "health.code.automatic_routing",
  receipts_sent: "health.code.receipts_sent",
  receipts_missed: "health.code.receipts_missed",
  unplaced_none: "health.code.unplaced_none",
  unplaced_counted: "health.code.unplaced_counted",
  zone_unresolved: "health.code.zone_unresolved",
  footer_complete: "health.code.footer_complete",
  footer_incomplete: "health.code.footer_incomplete",
  withheld: "health.withheld",
  read_failed: "health.failed",
  unknown: "health.unknown",
};
export const healthAvailability: Record<Source["availability"], MessageKey> = {
  available: "health.availability.available",
  unknown: "health.unknown",
  stale: "health.stale",
  failed: "health.failed",
  withheld: "health.withheld",
  not_configured: "systemHealth.notSetUp",
  not_monitored: "health.notMonitored",
};
export const healthConditions: Record<Source["condition"], MessageKey> = {
  clear: "health.condition.clear",
  processing: "health.condition.processing",
  retrying: "health.condition.retrying",
  waiting_human: "health.condition.waiting_human",
  technical: "health.condition.technical",
  unverified: "health.condition.unverified",
  recovered: "health.condition.recovered",
  information: "health.condition.information",
  unknown: "health.unknown",
};
export const healthResponsible: Record<Finding["responsible"], MessageKey> = {
  you: "health.responsible.you",
  mailbox_owner: "health.responsible.mailbox_owner",
  administrator: "health.responsible.administrator",
  operator: "health.responsible.operator",
};
export const healthRecovery: Readonly<Record<string, MessageKey>> = {
  jobs: "health.recovery.jobs",
  capture: "health.recovery.capture",
  messaging: "health.recovery.messaging",
  intake: "health.recovery.intake",
  providers: "health.recovery.providers",
  search: "health.recovery.search",
  updates: "health.recovery.updates",
  recovery: "health.recovery.recovery",
  automatic: "health.recovery.automatic",
  receipts: "health.recovery.receipts",
  zone: "health.recovery.zone",
  footer: "health.recovery.footer",
};

export const healthImpacts: Readonly<Record<string, MessageKey>> = {
  jobs: "health.impact.jobs",
  capture: "health.impact.capture",
  intake: "health.impact.intake",
  providers: "health.impact.providers",
  search: "health.impact.search",
  updates: "health.impact.updates",
  recovery: "health.impact.recovery",
  automatic: "health.impact.automatic",
  receipts: "health.impact.receipts",
};

export function diagnosticSummary(
  capability: string,
  code: string,
  observedAt: string | undefined,
  runIDs: readonly number[] = [],
): string {
  return JSON.stringify({
    capability,
    condition_code: code,
    observed_at: observedAt,
    run_ids: runIDs,
  });
}

export const healthMeasures: Readonly<
  Record<NonNullable<Finding["unit"]>, PluralBase>
> = {
  runs: "health.measure.runs",
  threads: "health.measure.threads",
  mailboxes: "health.measure.mailboxes",
  records: "health.measure.records",
  updates: "health.measure.updates",
  items: "health.measure.items",
  messages: "health.measure.messages",
};

export const footerDetails: Readonly<
  Record<NonNullable<Finding["footer_gap"]>["missing"][number], MessageKey>
> = {
  controller_identity: "health.footerDetail.controller_identity",
  privacy_contact: "health.footerDetail.privacy_contact",
  objection_route: "health.footerDetail.objection_route",
  advertiser_contact: "health.footerDetail.advertiser_contact",
  advertisement: "health.footerDetail.advertisement",
  entity_name: "health.footerDetail.entity_name",
};
