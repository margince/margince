// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import type { Translator } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { valueFor } from "./labelfor";

type Status = components["schemas"]["LeadAssessmentStatus"];
type Assessed = Pick<
  components["schemas"]["Lead"],
  "assessment_status" | "assessment_reason"
>;

const copy = {
  dormant: ["lead.assessment.dormant", "lead.assessment.dormantWhy"],
  prospect: ["lead.assessment.prospect", "lead.assessment.prospectWhy"],
  review: ["lead.assessment.review", "lead.assessment.reviewWhy"],
  waiting: ["lead.assessment.waiting", "lead.assessment.waitingWhy"],
  delivery_failed: ["lead.assessment.failed", "lead.assessment.failedWhy"],
  automatic_reply: [
    "lead.assessment.automatic",
    "lead.assessment.automaticWhy",
  ],
} as const satisfies Record<Status, readonly [MessageKey, MessageKey]>;

export function leadAssessment(lead: Assessed, t: Translator) {
  const status = lead.assessment_status;
  const words = status && valueFor(copy, status, undefined);
  if (!words) return undefined;
  const [label, reason] = words;
  const tone: "danger" | "neutral" =
    status === "delivery_failed" ? "danger" : "neutral";
  return {
    word: t(label),
    driver: lead.assessment_reason?.trim() || t(reason),
    tone,
  };
}

// A stale first-reply clock can survive a reply, a bounce or a quiet import.
export function allowsReplyClock(lead: Assessed) {
  return !lead.assessment_status || lead.assessment_status === "review";
}
