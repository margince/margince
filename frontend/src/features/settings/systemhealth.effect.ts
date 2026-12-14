// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import type { MessageKey } from "../../i18n/en";

import { healthImpacts } from "./systemhealth.copy";

type Finding = components["schemas"]["HealthFinding"];
const effects: Readonly<Record<string, MessageKey>> = {
  queue_overdue: "health.effect.jobs",
  queue_unverified: "health.effect.jobs",
  capture_uncertain: "health.effect.senderReview",
  capture_exhausted: "health.effect.senderReview",
  capture_owner_review: "health.effect.senderReview",
  capture_thread_uncertain: "health.effect.heldMail",
  capture_unread: "health.effect.unreadMail",
  capture_repair_unverified: "health.effect.captureRepair",
  messaging_token_refused: "health.effect.messaging",
  messaging_stopped: "health.effect.messaging",
  messaging_permission_missing: "health.effect.messaging",
  messaging_deliveries_refused: "health.effect.messaging",
  messaging_filing_failed: "health.effect.messaging",
  messaging_awaiting_approval: "health.effect.messaging",
  messaging_polling_stopped: "health.effect.messaging",
  messaging_token_expiring: "health.effect.messagingExpiring",
  intake_refused: "health.effect.intake",
  providers_blocked: "health.effect.providers",
  search_reindex: "health.effect.search",
  updates_failed: "health.effect.updates",
  updates_review: "health.effect.updates",
  updates_action: "health.effect.updatesAction",
  recovery_unverified: "health.effect.recovery",
  automatic_routing: "health.effect.automatic",
  receipts_missed: "health.effect.receipts",
  zone_unresolved: "health.effect.zone",
  footer_incomplete: "health.effect.footer",
  read_failed: "health.effect.readFailed",
};

export function findingEffectKey(finding: Finding): MessageKey {
  if (
    finding.source === "jobs" &&
    !finding.job_kinds_truncated &&
    finding.job_kinds?.length === 1 &&
    finding.job_kinds[0] === "capture_classify"
  )
    return "health.effect.mailSorting";
  if (
    finding.source === "jobs" &&
    !finding.job_kinds_truncated &&
    finding.job_kinds?.length === 1 &&
    finding.job_kinds[0] === "technical_enrich_company"
  )
    return "health.effect.companyTechnical";
  return effects[finding.code] ?? "health.effect.unknown";
}

export function findingNextStepKey(finding: Finding): MessageKey {
  if (finding.code === "read_failed") return "health.readFailedNext";
  if (finding.code === "capture_unread") return "health.unreadNext";
  if (finding.code === "zone_unresolved") return "health.zoneNext";
  if (finding.code === "footer_incomplete") return "health.footerNext";
  if (finding.responsible === "mailbox_owner") return "health.ownerHandoff";
  if (finding.code === "messaging_filing_failed")
    return "health.messagingFilingNext";
  if (finding.action.destination === "messaging_accounts")
    return "health.messagingNext";
  if (finding.code === "queue_unverified") return "health.stoppedNext";
  return healthImpacts[finding.source] ?? "health.operatorHandoff";
}
