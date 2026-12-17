// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Translator } from "../../i18n";
import { looksLikeEmail } from "../../lib/emailshape";
import { readersOwn } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";

// A named colleague in the evidence can disambiguate a check. Never address mail from prose.
function mentions(text: string, name: string) {
  const at = text.indexOf(name);
  return (
    at >= 0 &&
    !/[\p{L}\p{N}]/u.test((text[at - 1] ?? "") + (text[at + name.length] ?? ""))
  );
}

export function colleague(row: HomeDealRow) {
  const c = row.colleague;
  if (!c || row.sentence.made_by !== "model") return undefined;
  const matches = [c.answering, c.holder?.by, c.last_contact?.by].filter(
    (p) =>
      p?.id &&
      p.name.trim() &&
      !looksLikeEmail(p.name) &&
      mentions(row.sentence.text, p.name),
  );
  return matches.every((p) => p?.id === matches[0]?.id)
    ? matches[0]
    : undefined;
}

// A planning suggestion may accompany a private check without joining today's queue.
export function planningCheck(row: HomeDealRow) {
  return (
    readersOwn(row) &&
    !row.pause_ends_at &&
    !row.counts_for_today &&
    row.state === "review" &&
    row.action?.kind === "create_task" &&
    Boolean(colleague(row))
  );
}

export function checkLabel(row: HomeDealRow, t: Translator) {
  const who = colleague(row);
  return who
    ? t("daily.check.with", { name: who.name })
    : t("daily.check.private");
}
