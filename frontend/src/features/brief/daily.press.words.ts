// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { formatNumber } from "../../format/format";
import type { PluralTranslator, Translator } from "../../i18n";
import { amountOf, type RowWords } from "../../lib/homedealrow";
import type { HomeDealRow, HomeSectionState } from "../../lib/homedeals";
import type { HomeDone } from "../../lib/homedone";
import type { Viewer } from "../../lib/worklistcopy";
import type { shownPayments } from "./brief.payments";
import type { useCalendarRange } from "./daily.week.range";
import { type Currency, currencyOf } from "./home.model";

/** The reader's words, clocks and seat: what every printed line is made from. */
export type PressWords = RowWords &
  Readonly<{
    plural: PluralTranslator;
    companyZone: string;
    viewer: Viewer | undefined;
    /** Admins and ops see the system issues on Home, so only their copy names them. */
    operator: boolean;
    date: string;
    edition: string;
  }>;

/** What Home reads beside its main answer, as it stood when the press started. */
export type PressReads = Readonly<{
  range: ReturnType<typeof useCalendarRange>;
  /** Undefined when Home shows no such section; `data` is missing after a failed read. */
  done: Readonly<{ data: HomeDone | undefined; stale: boolean }> | undefined;
  /** Undefined when Home shows no such section; "unread" when the press gave up on it. */
  payments: ReturnType<typeof shownPayments> | "unread";
}>;

/** One printed item: its title and figure, then its lines, each left out when empty. */
export type PressStory = Readonly<{
  title: string;
  aside?: string;
  meta?: string;
  text?: string;
  quote?: string;
  facts?: readonly string[];
}>;

export type PressGroup = Readonly<{
  title?: string;
  stories: readonly PressStory[];
}>;

export type SectionKey =
  | "meetings"
  | "next"
  | "deals"
  | "done"
  | "moved"
  | "payments"
  | "leads"
  | "other";

/** One section of the inner pages. `foot` holds its totals and what was not read. */
export type PressSection = Readonly<{
  key: SectionKey;
  title: string;
  groups: readonly PressGroup[];
  foot: readonly string[];
}>;

type Part = string | false | null | undefined;

export const joined = (...parts: Part[]): string =>
  parts.filter(Boolean).join(" · ");

export const lines = (...parts: Part[]): string[] =>
  parts.filter((part): part is string => !!part);

/** A masked amount is not printed at all, so the page never hints at it. */
export function amountText(
  row: HomeDealRow,
  words: PressWords,
): string | undefined {
  const amount = amountOf(row, words.locale);
  return amount?.kind === "amount" ? amount.text : undefined;
}

export const count = (n: number, words: PressWords) =>
  formatNumber(n, words.locale);

/** How whole a section's answer is, on the rule its place on Home reads it by. */
export const currency = (
  section: HomeSectionState,
  rows: number,
  stale: boolean,
): Currency =>
  currencyOf(section, rows, { pending: false, refreshFailed: stale });

/** What a section says when its answer is old, cut or missing. */
export function caveat(state: Currency, t: Translator): string | undefined {
  if (state === "failed") return t("daily.press.unread");
  if (state === "last_checked") return t("state.stale");
  return state === "partial" ? t("state.partial") : undefined;
}

/** A section with nothing in it and nothing to admit is left out of the paper. */
export const printed = (section: PressSection): PressSection[] =>
  section.foot.length || section.groups.some((group) => group.stories.length)
    ? [
        {
          ...section,
          groups: section.groups.filter((group) => group.stories.length),
        },
      ]
    : [];
