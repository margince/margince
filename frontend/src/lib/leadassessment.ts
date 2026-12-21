// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import type { Translator } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { valueFor } from "./labelfor";

type Status = components["schemas"]["LeadAssessmentStatus"];
type Assessed = Pick<
  components["schemas"]["Lead"],
  "assessment_status" | "assessment_reason" | "lead_intent" | "reply_due"
>;

const intentLabels = {
  buyer: "lead.intent.buyer",
  non_sales: "lead.intent.nonSales",
  vendor: "lead.intent.vendor",
  recruitment: "lead.intent.recruitment",
  spam: "lead.intent.spam",
  prospect: "lead.assessment.prospect",
  unclear: "lead.intent.unclear",
} as const satisfies Record<components["schemas"]["LeadIntent"], MessageKey>;

export function isLeadNotice(lead: Assessed) {
  return (
    lead.assessment_status === "automatic_reply" ||
    lead.assessment_status === "delivery_failed"
  );
}

// A saved score can still credit a reply after the live evidence has ruled it out.
export function unconfirmedReplyScore(
  lead: components["schemas"]["Lead"],
  factors?: readonly components["schemas"]["LeadScoreFactor"][],
) {
  return (
    isLeadNotice(lead) &&
    !lead.qualification_evidence &&
    (lead.score_reason === "reply" ||
      factors?.some((f) => f.factor === "reply"))
  );
}

export function nonBuyer(lead: Assessed) {
  return (
    lead.lead_intent === "non_sales" ||
    lead.lead_intent === "vendor" ||
    lead.lead_intent === "recruitment" ||
    lead.lead_intent === "spam"
  );
}

export function missingAssessment(lead: Assessed) {
  return (
    !lead.lead_intent &&
    !lead.assessment_reason?.trim() &&
    (!lead.assessment_status || lead.assessment_status === "review")
  );
}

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
  if (lead.reply_due && allowsReplyClock(lead)) {
    return {
      word: t("lead.replyDue"),
      driver: lead.assessment_reason?.trim() || t("lead.replyDueWhy"),
      tone: "neutral" as const,
    };
  }
  const intent =
    !isLeadNotice(lead) &&
    lead.lead_intent &&
    valueFor(intentLabels, lead.lead_intent, undefined);
  const status = lead.assessment_status ?? (intent ? "review" : undefined);
  const words = status && valueFor(copy, status, undefined);
  if (!words) return undefined;
  const [label, reason] = words;
  const tone: "danger" | "neutral" =
    status === "delivery_failed" ? "danger" : "neutral";
  const word = intent && status === "review" ? intent : label;
  const driver = lead.assessment_reason?.trim() || t(reason);
  return {
    word: t(word),
    driver:
      intent && intent !== word ? [t(intent), driver].join(" · ") : driver,
    tone,
  };
}

// A stale first-reply clock can survive a reply, a bounce or a quiet import.
export function allowsReplyClock(lead: Assessed) {
  return (
    !nonBuyer(lead) &&
    (!lead.assessment_status || lead.assessment_status === "review")
  );
}
