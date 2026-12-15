// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import type { MessageKey } from "../../i18n/en";
import { noticeKindLabel } from "../../lib/noticekind";
import { viewOfCategory } from "../../lib/worklistviews";

type WorklistItem = components["schemas"]["WorklistItem"];

const KIND_WORD: Partial<Record<WorklistItem["source"], MessageKey>> = {
  task: "home.kind.task",
  approval: "home.kind.decision",
  meeting: "home.kind.meeting",
  meeting_outcome: "home.kind.meeting",
  meeting_follow_up: "home.kind.meeting",
  contact_case: "home.kind.duplicates",
  dedupe_candidate: "home.kind.duplicates",
};

/** The kicker's word for a piece of other work: what it is, never a bare "Other" when the row says more. A notice reads as its family, the word the bell prints. */
export function kindWord(item: WorklistItem): MessageKey {
  if (item.source === "notice") {
    return noticeKindLabel(item.kind ?? "", item.notice_origin);
  }
  if (item.source === "batch" && item.batch?.key === "held_draft") {
    return "home.kind.drafts";
  }
  const word = KIND_WORD[item.source];
  if (word) return word;
  if (item.category === "system") return "home.kind.notice";
  return viewOfCategory(item.category) === "decisions"
    ? "home.kind.decision"
    : "home.kind.other";
}
