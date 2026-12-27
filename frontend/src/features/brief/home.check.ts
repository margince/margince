// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Translator } from "../../i18n";
import { looksLikeEmail } from "../../lib/emailshape";
import { readersOwn } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";

function mentions(text: string, name: string) {
  const at = text.indexOf(name);
  return (
    at >= 0 &&
    !/[\p{L}\p{N}]/u.test((text[at - 1] ?? "") + (text[at + name.length] ?? ""))
  );
}

// A task has its own owner. Falling back to the deal owner could address the wrong colleague.
export function colleague(row: HomeDealRow) {
  const source = row.source;
  const task = source.kind === "task" || source.activity_kind === "task";
  const who = task
    ? { id: source.task_assignee_id, name: source.task_assignee }
    : (row.colleague?.answering ??
      (readersOwn(row) ? row.colleague?.last_contact?.by : undefined));
  return who?.id &&
    who.name?.trim() &&
    !looksLikeEmail(who.name) &&
    (task || mentions(row.sentence.text, who.name.trim()))
    ? { id: who.id, name: who.name.trim() }
    : undefined;
}

export function checkLabel(row: HomeDealRow, t: Translator) {
  const who = colleague(row);
  return who
    ? t("daily.check.with", { name: who.name })
    : t("task.next.reviewDeal");
}
