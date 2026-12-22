// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { formatMoneyWhole } from "../../format/format";
import { formatDayMonth } from "../../format/format.dates";
import type { Locale, Translator } from "../../i18n";
import { recordRoute } from "../../lib/entity";
import { amountOf, dealHref } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { valueFor } from "../../lib/labelfor";
import { routeHash } from "../../lib/router";

export type Milestone = NonNullable<HomeDeals["progress"]>[number];

export const newestFirst = (progress: readonly Milestone[]) =>
  progress
    .flatMap(withWords)
    .sort((a, b) => Date.parse(b.occurred_at) - Date.parse(a.occurred_at));

/**
 * The amount a milestone may show: the value the deal had at the milestone,
 * as the server sent it when visible. A deal still on Home shows one only
 * while its Home row permits an amount, so a masked row stays without one.
 */
export function milestoneAmount(
  milestone: Milestone,
  row: HomeDealRow | undefined,
  locale: Locale,
  recordedOnly = false,
): string | undefined {
  const permitted = row ? amountOf(row, locale) : undefined;
  if (row && permitted?.kind !== "amount") return undefined;
  if (milestone.amount_minor != null && milestone.currency) {
    return formatMoneyWhole(milestone.amount_minor, milestone.currency, locale);
  }
  // A step told in the trail keeps the amount of its own moment, or none.
  if (recordedOnly) return undefined;
  return permitted?.kind === "amount" ? permitted.text : undefined;
}

/**
 * The record a milestone is about: its name, amount and link, all from the
 * Home answer. A record the reader may not read comes without a name and is
 * named by its kind. So no milestone sends a read of its own.
 */
function milestoneRecord(
  milestone: Milestone,
  data: HomeDeals | undefined,
  locale: Locale,
) {
  const id = milestone.record_id;
  if (milestone.record_type !== "deal") {
    const lead = data?.leads.rows.find((l) => l.id === id);
    const route = recordRoute("lead", id);
    return {
      name: lead?.name ?? milestone.record_name,
      href: route ? routeHash(route) : undefined,
    };
  }
  const row = data?.deals.find((d) => d.id === id);
  return {
    name: row?.name ?? milestone.record_name,
    amount: milestoneAmount(milestone, row, locale),
    href: dealHref({ id }),
  };
}

/** Each kind's words: the win line's outcome, and the recap's kind. */
const WORDS = {
  advanced: { outcome: "daily.win.advanced", kind: "daily.moved.advanced" },
  won: { outcome: "daily.win.won", kind: "daily.moved.won" },
  qualified: { outcome: "daily.win.qualified", kind: "daily.moved.qualified" },
} as const;

export type Known = Milestone & { words: (typeof WORDS)[keyof typeof WORDS] };

/** A kind this build has no words for is left out rather than named as another. */
const withWords = (milestone: Milestone): Known[] => {
  const words = valueFor(WORDS, milestone.kind, undefined);
  return words ? [{ ...milestone, words }] : [];
};

/** The milestone as one sentence, its outcome set apart. */
function headline(milestone: Known, name: string | undefined, t: Translator) {
  const outcome = t(milestone.words.outcome);
  const unnamed =
    milestone.record_type === "lead" ? "daily.win.lead" : "daily.win.deal";
  return { name: name ?? t(unnamed), outcome };
}

/** The stages a deal moved between, when the server named both. */
export const stagesOf = (milestone: Milestone, t: Translator) =>
  milestone.from_stage && milestone.to_stage
    ? t("daily.win.stages", {
        from: milestone.from_stage,
        to: milestone.to_stage,
      })
    : undefined;

/** A milestone in words: its record, what became of it, and the facts beside it. */
export function milestoneWords(
  milestone: Known,
  data: HomeDeals | undefined,
  {
    t,
    locale,
    zone,
  }: Readonly<{ t: Translator; locale: Locale; zone: string }>,
) {
  const record = milestoneRecord(milestone, data, locale);
  const stages = stagesOf(milestone, t);
  const kind = t(milestone.words.kind);
  return {
    ...headline(milestone, record.name, t),
    href: record.href,
    amount: record.amount,
    when: formatDayMonth(milestone.occurred_at, locale, zone),
    stages,
    step: milestone.kind === "advanced" ? (stages ?? kind) : kind,
  };
}

/**
 * Every milestone the Home answer holds for this record, oldest first: what
 * happened, when, and between which stages. It is the evidence the server
 * verified and nothing more, so it never says why a step happened.
 */
export function milestoneTrail(
  milestone: Milestone,
  progress: readonly Milestone[],
): readonly Known[] {
  return progress
    .filter((step) => step.record_id === milestone.record_id)
    .flatMap(withWords)
    .sort((a, b) => Date.parse(a.occurred_at) - Date.parse(b.occurred_at));
}
