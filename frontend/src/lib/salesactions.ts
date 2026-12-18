// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import type { MessageKey } from "../i18n/en";
import { valueFor } from "./labelfor";
import type { WORKLIST_KINDS } from "./worklistkinds.gen";

type Move = components["schemas"]["WorklistMove"];
type Item = components["schemas"]["WorklistItem"];
type Intent = NonNullable<Move["intent"]>;
type Panel =
  | "conversation"
  | "coordinate"
  | "appointment"
  | "work"
  | "decision";

export const salesActions = {
  reply: { panel: "conversation", label: "worklist.verb.draft_reply_now" },
  follow_up: {
    panel: "conversation",
    label: "worklist.verb.draft_follow_up_now",
  },
  new_email: { panel: "conversation", label: "compose.newEmail" },
  coordinate: { panel: "coordinate", label: "worklist.manager.reassign" },
  call: { panel: "appointment", label: "record.verb.call" },
  meeting: { panel: "appointment", label: "worklist.verb.open_meeting_brief" },
  complete: { panel: "work", label: "tasks.complete" },
  decide: { panel: "decision", label: "worklist.verb.decide" },
} as const satisfies Record<Intent, { panel: Panel; label: MessageKey }>;

// A kind selects the presentation for an older row. Only the permitted
// verbs and targets on that row authorize anything inside it.
const taskPanels = {
  reply: "conversation",
  reach_out: "conversation",
  meet: "appointment",
  review: "work",
  decide: "decision",
  do: "work",
} as const satisfies Record<components["schemas"]["TaskType"], Panel>;

export function taskPanel(type: components["schemas"]["TaskType"]) {
  return valueFor(taskPanels, type, undefined);
}

const panels = {
  ai_work_health: "specialist",
  approval: "decision",
  automation_run: "specialist",
  awaiting_reply: "conversation",
  batch: "specialist",
  booking_health: "specialist",
  bounce: "decision",
  brief_item: "specialist",
  capture_health: "specialist",
  contact_case: "decision",
  conversation_claim: "decision",
  customer_waiting: "conversation",
  deal_at_risk: "work",
  deal_suggestion: "decision",
  dedupe_candidate: "decision",
  domain_question: "decision",
  dsr: "specialist",
  failed_approval: "specialist",
  introduction_request: "coordinate",
  lead_response: "conversation",
  meeting: "appointment",
  meeting_follow_up: "conversation",
  meeting_outcome: "appointment",
  notice: "specialist",
  notice_case: "specialist",
  recipient_suggestion: "decision",
  relationship_decay: "conversation",
  tag_suggestion: "decision",
  task: "work",
  undelivered: "decision",
  weekly_commitment: "work",
} as const satisfies Record<keyof typeof WORKLIST_KINDS, Panel | "specialist">;

export function salesAction(intent: Intent) {
  return valueFor(salesActions, intent, undefined);
}

export function panelFor(item: Item) {
  const fallback = valueFor(panels, item.source, undefined);
  if (!fallback || fallback === "specialist" || item.batch) return fallback;
  if (item.move?.intent) return salesAction(item.move.intent)?.panel;
  if (item.source === "task" && item.task_type)
    return taskPanel(item.task_type);
  return fallback;
}

export function conversationLabel(intent: Move["intent"], outbound: boolean) {
  if (intent === "new_email") return salesActions.new_email.label;
  return salesActions[
    intent === "follow_up" || (!intent && outbound) ? "follow_up" : "reply"
  ].label;
}

export function threadMove(move: Move) {
  return (
    move.intent === undefined ||
    move.intent === "reply" ||
    move.intent === "follow_up"
  );
}
