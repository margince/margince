// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { formatNumber } from "../../format/format";
import type { Locale, PluralTranslator, Translator } from "../../i18n";
import type { DailyAdvice, NextRow } from "./daily.model";

/** The short headline as the title, and the reason after it as the rest. */
export function reviewWords(why: string, headline: string | undefined) {
  const title = headline?.trim();
  if (!title) return { title: why, more: "" };
  // A lead explanation can end with the same next step as its headline.
  const rest = why.slice(title.length);
  const more =
    why.startsWith(title) && /^(?:[.!?]?(?:\s|$))/u.test(rest)
      ? rest.replace(/^[.!?]?\s*/u, "")
      : why.endsWith(` ${title}`)
        ? why.slice(0, -title.length).trim()
        : why;
  return { title, more };
}

export function reviewSummary(
  advice: DailyAdvice,
  t: Translator,
  plural: PluralTranslator,
  locale: Locale,
) {
  if (advice.state !== "reviewed" || !advice.first || advice.first.live)
    return "";
  if (advice.upNext.some((rec) => rec.live)) return t("daily.review.title");
  const picks = [advice.first, ...advice.upNext].filter(
    (rec) => !rec.priorityOnly,
  );
  if (!picks.length) return t("daily.review.saved");
  const actions = picks.filter((rec) => rec.action === "act").length;
  const checks = picks.length - actions;
  return [
    t("daily.review.title"),
    actions &&
      plural("daily.review.actions", actions, {
        count: formatNumber(actions, locale),
      }),
    checks &&
      plural("daily.review.checks", checks, {
        count: formatNumber(checks, locale),
      }),
  ]
    .filter(Boolean)
    .join(" · ");
}

// Only a cited email can take the place of a deal preview. A live task owns its own thread.
export function reviewEmail(rec: NextRow) {
  const deal = rec.deal;
  const source = deal?.source;
  if (
    rec.kind === "deal" &&
    rec.action === "act" &&
    !deal?.action &&
    !deal?.private_check &&
    !deal?.pause_ends_at &&
    !source?.delivery_issue &&
    source?.activity_kind === "email" &&
    source.ref?.type === "activity"
  )
    return source.ref.id;
}
