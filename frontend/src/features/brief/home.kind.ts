// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import type { MessageKey } from "../../i18n/en";

type WorklistItem = components["schemas"]["WorklistItem"];

const KIND_WORD: Partial<Record<WorklistItem["source"], MessageKey>> = {
  task: "home.kind.task",
  approval: "home.kind.decision",
  meeting: "home.kind.meeting",
  meeting_outcome: "home.kind.meeting",
  meeting_follow_up: "home.kind.meeting",
};

export const kindWord = (item: WorklistItem): MessageKey =>
  KIND_WORD[item.source] ?? "home.kind.other";
