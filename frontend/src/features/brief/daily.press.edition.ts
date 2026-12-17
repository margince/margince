// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { activityTimeOfDay } from "../../format/activitywhen";
import { formatNumber } from "../../format/format";
import type { Locale, PluralTranslator, Translator } from "../../i18n";
import { amountOf, dealStateWord } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { itemTitle } from "../../lib/worklistcopy";
import { byStart, started } from "./brief.schedule";
import type { DailyFront } from "./daily.model";
import { conciseDealName } from "./daily.pipeline";
import { foldedLeadText, leadsInHomeOrder } from "./homeleadrow";

/** A row of a printed column: its name, then one line under it. */
export type PressRow = readonly [title: string, detail: string];

export type PressColumn = Readonly<{
  title: string;
  empty: string;
  rows: readonly PressRow[];
}>;

export type PressTable = Readonly<{
  title: string;
  count: string;
  heads: readonly string[];
  rows: readonly (readonly string[])[];
}>;

/** Every word the printed edition carries, read from the screen's own data. */
export type PressEdition = Readonly<{
  name: string;
  date: string;
  edition: string;
  kicker: string;
  headline: string;
  dek: string;
  feature: Readonly<{ label: string; title: string; detail: string }>;
  columns: readonly PressColumn[];
  tables: readonly PressTable[];
  foot: string;
}>;

export type PressWords = Readonly<{
  t: Translator;
  plural: PluralTranslator;
  locale: Locale;
  zone: string;
  now: number;
  date: string;
  edition: string;
}>;

/** The front page lists this many rows a column; a longer list also gets a table. */
export const COLUMN_ROWS = 4;

const joined = (...parts: (string | undefined)[]) =>
  parts.filter(Boolean).join(" · ");

/** A masked amount is not printed at all, so the page never hints at it. */
function amountText(row: HomeDealRow, locale: Locale): string | undefined {
  const amount = amountOf(row, locale);
  return amount?.kind === "amount" ? amount.text : undefined;
}

function table(
  title: string,
  heads: readonly string[],
  rows: readonly (readonly string[])[],
  words: PressWords,
): PressTable[] {
  if (rows.length <= COLUMN_ROWS) return [];
  const count = words.plural("daily.press.records", rows.length, {
    count: formatNumber(rows.length, words.locale),
  });
  return [{ title, count, heads, rows }];
}

function leadColumn(
  data: HomeDeals,
  rows: readonly PressRow[],
  words: PressWords,
): PressColumn {
  const { t, plural, locale } = words;
  const { folded, dormant_count, waiting } = data.leads;
  const title = t("daily.page.leads");
  if (data.sections.leads.state !== "loaded")
    return { title, rows, empty: t("state.partial") };
  if (rows.length) return { title, rows, empty: "" };
  const summary: PressRow[] = [];
  if (folded) summary.push([foldedLeadText(folded, words), ""]);
  if (dormant_count)
    summary.push([
      plural("home.leads.dormant", dormant_count, {
        count: formatNumber(dormant_count, locale),
      }),
      "",
    ]);
  return {
    title,
    rows: summary,
    empty: t(
      waiting?.length ? "daily.drawer.empty.leads" : "daily.leads.empty",
    ),
  };
}

/**
 * The day's paper as plain words: the lead, the next meeting, four columns,
 * and a table for any list longer than its column. Nothing is printed that
 * the screen does not show.
 */
export function pressEdition(
  data: HomeDeals,
  front: DailyFront,
  words: PressWords,
): PressEdition {
  const { t, locale, zone, now } = words;
  const { advice } = front;
  const first = advice.state === "reviewed" ? advice.first : undefined;
  const upNext = advice.state === "reviewed" ? advice.upNext : [];
  const meetings = byStart([...data.meetings]);
  const clock = (item: (typeof meetings)[number]) =>
    item.due_at
      ? (activityTimeOfDay(
          item.due_at,
          item.occurred_precision,
          locale,
          zone,
        ) ?? "")
      : "";
  const next = meetings.find((item) => !started(item, now));
  const deals = [...data.deals].sort((a, b) => a.rank - b.rank);
  const leads = leadsInHomeOrder(data.leads.rows).map(
    (row): PressRow => [row.name, row.company ?? ""],
  );
  const noMeetings = t(
    data.sections.meetings.state === "loaded"
      ? "daily.week.none"
      : "state.partial",
  );
  const dealRows = deals.map((row) => [
    conciseDealName(row.name),
    row.company?.name ?? "",
    amountText(row, locale) ?? "–",
    dealStateWord(row, t),
  ]);
  return {
    name: t("daily.name"),
    date: words.date,
    edition: words.edition,
    kicker: first?.deal
      ? joined(
          first.deal.company?.name,
          conciseDealName(first.deal.name),
          amountText(first.deal, locale),
        )
      : (first?.lead?.name ?? ""),
    headline: first?.title ?? t("daily.priority.quiet"),
    dek: first?.more ?? "",
    feature: next
      ? {
          label: t("co.strip.nextMeeting"),
          title: itemTitle(next, t, locale),
          detail: clock(next),
        }
      : {
          label: t("daily.week.label"),
          title: noMeetings,
          detail: "",
        },
    columns: [
      {
        title: t("daily.upNext"),
        empty: t("daily.priority.quiet"),
        rows: upNext.map((rec) => [
          rec.title,
          rec.deal?.name ?? rec.lead?.name ?? "",
        ]),
      },
      {
        title: t("daily.week.label"),
        empty: noMeetings,
        rows: meetings.map((item) => [itemTitle(item, t, locale), clock(item)]),
      },
      {
        title: t("daily.page.deals"),
        empty: t(
          data.sections.deals.state === "loaded"
            ? "daily.deals.empty"
            : "state.partial",
        ),
        rows: deals.map((row) => [
          conciseDealName(row.name),
          joined(
            row.company?.name,
            amountText(row, locale),
            dealStateWord(row, t),
          ),
        ]),
      },
      leadColumn(data, leads, words),
    ],
    tables: [
      ...table(
        t("daily.page.deals"),
        [
          t("search.kind.deal"),
          t("company.name"),
          t("finance.col.amount"),
          t("history.field.status"),
        ],
        dealRows,
        words,
      ),
      ...table(
        t("daily.page.leads"),
        [t("contacts.name"), t("company.name")],
        leads,
        words,
      ),
    ],
    foot: joined(t("daily.name"), t("daily.press.copy")),
  };
}
