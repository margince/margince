// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import type { MessageKey } from "../i18n/en";

type NoticeOrigin = components["schemas"]["NoticeOrigin"];

/** What a notice is about, in the few words a reader scans a list by. */
export type NoticeFamily =
  | "approval"
  | "teamLink"
  | "stageMove"
  | "automation"
  | "leadDeadline"
  | "websiteLead"
  | "customerChat"
  | "booking"
  | "projectHealth"
  | "mailCapture"
  | "nudge"
  | "dealNews"
  | "privacy"
  | "access"
  | "task"
  | "meeting"
  | "overnight"
  | "system";

const FAMILY_BY_KIND: Readonly<Record<string, NoticeFamily>> = {
  approval_pending: "approval",
  meeting_team_request: "teamLink",
  lead_sla: "leadDeadline",
  website_lead: "websiteLead",
  chat_reply_assigned: "customerChat",
  booking_made: "booking",
  booking_moved: "booking",
  booking_canceled: "booking",
  project_health_ai: "projectHealth",
  capture_backlog_stalled: "mailCapture",
  capture_threads_unchecked: "mailCapture",
  buyer_activity: "dealNews",
  privacy_review_required: "privacy",
  optout_receipt_missed: "privacy",
  task_work: "access",
  task_taken: "task",
  meeting_invitation_attention: "meeting",
  overnight_stopped: "overnight",
};

// Not a switch on every kind: the contract says such a client breaks when a
// flow raises one more. An unknown kind reads as a system notice.
export function noticeFamily(
  kind: string,
  origin?: Pick<NoticeOrigin, "stage_change">,
): NoticeFamily {
  if (kind === "automation") {
    return origin?.stage_change ? "stageMove" : "automation";
  }
  if (kind.startsWith("coach_")) return "nudge";
  if (
    kind.startsWith("ownership_request_") ||
    kind.startsWith("edit_access_") ||
    kind.startsWith("mail_share_")
  )
    return "access";
  return FAMILY_BY_KIND[kind] ?? "system";
}

const FAMILY_LABEL: Readonly<Record<NoticeFamily, MessageKey>> = {
  approval: "notifications.kind.approval",
  teamLink: "notifications.kind.teamLink",
  stageMove: "notifications.kind.stageMove",
  automation: "notifications.kind.automation",
  leadDeadline: "notifications.kind.leadDeadline",
  websiteLead: "notifications.kind.websiteLead",
  customerChat: "notifications.kind.customerChat",
  booking: "notifications.kind.booking",
  projectHealth: "notifications.kind.projectHealth",
  mailCapture: "notifications.kind.mailCapture",
  nudge: "notifications.kind.nudge",
  dealNews: "notifications.kind.dealNews",
  privacy: "notifications.kind.privacy",
  access: "notifications.kind.access",
  task: "notifications.kind.task",
  meeting: "notifications.kind.meeting",
  overnight: "notifications.kind.overnight",
  system: "notifications.kind.system",
};

/** The kind word the bell and the Worklist both print beside a notice. */
export function noticeKindLabel(
  kind: string,
  origin?: Pick<NoticeOrigin, "stage_change">,
): MessageKey {
  return FAMILY_LABEL[noticeFamily(kind, origin)];
}

// Kinds whose notice reports that something stopped or did not go out.
const FAILURE_KINDS: ReadonlySet<string> = new Set([
  "automation_failed",
  "capture_backlog_stalled",
  "data_task_failed",
  "meeting_invitation_attention",
  "optout_receipt_missed",
  "overnight_stopped",
  "vcard_staging_failed",
]);

export function noticeReportsFailure(kind: string): boolean {
  return FAILURE_KINDS.has(kind);
}

// The mark follows `counted`, so the marks a reader sees add up to the badge:
// an unread line of a muted class draws quiet.
export function drawsUnread(
  notice: Pick<components["schemas"]["NotificationItem"], "counted">,
): boolean {
  return notice.counted;
}
