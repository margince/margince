// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What kind of work a row is. The drawer's lists and the full Worklist group by it.

import type { components } from "../api/schema";
import type { MessageKey } from "../i18n/en";
import type { HomeDealRow } from "./homedeals";
import { valueFor } from "./labelfor";
import { allowsReplyClock } from "./leadassessment";
import type { WorklistItem } from "./worklisttypes";
import { viewOfCategory } from "./worklistviews";

type HomeLeadRow = components["schemas"]["HomeLeadRow"];

/** One piece of work as the lists hold it. The drawer's queue entries are this. */
export type WorkEntry =
  | Readonly<{ kind: "deal"; deal: HomeDealRow }>
  | Readonly<{ kind: "lead"; lead: HomeLeadRow }>
  | Readonly<{ kind: "other"; item: WorklistItem }>;

/** The kinds, in the order Today lists them. */
export const WORK_KINDS = [
  "reply",
  "deals",
  "decisions",
  "meetings",
  "tasks",
  "follow",
  "leads",
  "upkeep",
] as const;

export type WorkKind = (typeof WORK_KINDS)[number];

export const WORK_KIND_LABEL: Readonly<Record<WorkKind, MessageKey>> = {
  reply: "workKind.reply",
  deals: "workKind.deals",
  decisions: "workKind.decisions",
  meetings: "workKind.meetings",
  tasks: "workKind.tasks",
  follow: "workKind.follow",
  leads: "workKind.leads",
  upkeep: "workKind.upkeep",
};

// One row per contract value, so tsc refuses a source with no kind.
const SOURCE_KIND: Readonly<Record<WorklistItem["source"], WorkKind>> = {
  customer_waiting: "reply",
  lead_response: "reply",
  deal_at_risk: "deals",
  brief_item: "deals",
  approval: "decisions",
  contact_case: "decisions",
  deal_suggestion: "decisions",
  dedupe_candidate: "decisions",
  domain_question: "decisions",
  introduction_request: "decisions",
  recipient_suggestion: "decisions",
  tag_suggestion: "decisions",
  meeting: "meetings",
  meeting_follow_up: "meetings",
  meeting_outcome: "meetings",
  conversation_claim: "tasks",
  task: "tasks",
  weekly_commitment: "tasks",
  awaiting_reply: "follow",
  ai_work_health: "upkeep",
  automation_run: "upkeep",
  batch: "upkeep",
  booking_health: "upkeep",
  bounce: "upkeep",
  capture_health: "upkeep",
  dsr: "upkeep",
  failed_approval: "upkeep",
  notice: "upkeep",
  notice_case: "upkeep",
  relationship_decay: "upkeep",
  undelivered: "upkeep",
};

/**
 * The lead wrote and nobody has answered: a first message, or one after ours.
 * A bounce or a pitch waits for no reply.
 */
export const leadAwaitsReply = (lead: HomeLeadRow): boolean =>
  (lead.state === "reply_due" ||
    (lead.state === "answered" && lead.wrote_again === true)) &&
  allowsReplyClock(lead);

export function itemKind(item: WorklistItem): WorkKind {
  // The server files a group of decisions under their category, not its source.
  if (viewOfCategory(item.category) === "decisions") return "decisions";
  // A task made from a customer's message or a website inquiry.
  if (item.source === "task" && item.consequence === "buyer_waits")
    return "reply";
  return valueFor(SOURCE_KIND, item.source, "upkeep");
}

export function workKind(entry: WorkEntry): WorkKind {
  switch (entry.kind) {
    case "deal":
      return "deals";
    case "lead":
      return leadAwaitsReply(entry.lead) ? "reply" : "leads";
    case "other":
      return itemKind(entry.item);
  }
}
