// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import {
  summaryFieldsLine,
  summarySentence,
} from "../design-system/approvalsummary";
import type { Translator } from "../i18n";
import { summaryWords } from "../lib/approvalpreviewfields";
import { displayedSubject } from "../lib/systemdisplay";

type NotificationItem = components["schemas"]["NotificationItem"];

/**
 * What a notice is headed with.
 *
 * An approval notice carries the staged change's summary as its subject, and
 * the summary taken apart beside it. The sentence heads the row and the field
 * values are the detail, worded as the approval card words them. A notice
 * written before the parts were kept is headed by its whole subject.
 */
export function noticeHeadline(
  notice: Pick<
    NotificationItem,
    "kind" | "subject" | "body" | "summary_parts" | "system_display" | "origin"
  >,
  t: Translator,
): { headline: string; detail?: string; replacesBody?: true } {
  const move =
    notice.kind === "automation" ? notice.origin?.stage_change : undefined;
  if (move?.to_name) {
    return stageMoveHeadline(notice, move.to_name, move.from_name, t);
  }
  if (notice.kind !== "approval_pending") {
    return { headline: displayedSubject(notice) ?? notice.subject };
  }
  const headline =
    notice.system_display?.subject ??
    summarySentence({
      summary: notice.subject,
      summary_parts: notice.summary_parts,
    }) ??
    t("notifications.class.approval_pending.label");
  const detail = summaryFieldsLine(notice.summary_parts, summaryWords(t));
  return detail ? { headline, detail } : { headline };
}

// The server words a stage move whole. Older rows kept the bare deal name and
// an "A → B" body, so their sentence is built here. The detail names the stage
// it left, so a known one drops the body.
function stageMoveHeadline(
  notice: Pick<
    NotificationItem,
    "subject" | "body" | "system_display" | "origin"
  >,
  to: string,
  from: string | undefined,
  t: Translator,
): { headline: string; detail?: string; replacesBody?: true } {
  const subject = displayedSubject(notice) ?? notice.subject;
  const legacy = from !== undefined && notice.body === `${from} → ${to}`;
  const headline = legacy
    ? t("notifications.stageMoved", { deal: subject, stage: to })
    : subject;
  const actor =
    notice.origin?.actor_type === "human"
      ? notice.origin.actor_name
      : undefined;
  const detail = [
    actor ? t("notifications.stageMovedBy", { name: actor }) : undefined,
    from ? t("notifications.stageMovedFrom", { stage: from }) : undefined,
  ]
    .filter((part) => part !== undefined)
    .join(" · ");
  return {
    headline,
    ...(detail ? { detail } : {}),
    ...(from === undefined ? {} : { replacesBody: true as const }),
  };
}
