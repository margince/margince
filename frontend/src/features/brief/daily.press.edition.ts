// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { activityTimeOfDay } from "../../format/activitywhen";
import { formatNumber } from "../../format/format";
import type { Locale, PluralTranslator, Translator } from "../../i18n";
import { amountOf, dealStateWord } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { itemTitle } from "../../lib/worklistcopy";
import { byStart, started } from "./brief.schedule";
import type { DailyAdvice, DailyFront } from "./daily.model";
import { conciseDealName } from "./daily.pipeline";
import { everySourceAnswered } from "./home.model";
import { foldedLeadText, leadsInHomeOrder } from "./homeleadrow";

type Section = HomeDeals["sections"]["deals"];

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

/** A section that did not answer whole is never printed as empty. */
const answered = (section: Section) => section.state === "loaded";

/**
 * What stands in the lead's place with no first recommendation. Only a whole,
 * current review may say there is nothing to do; any other state says what it is.
 */
function quietHeadline(
  advice: DailyAdvice,
  data: HomeDeals,
  t: Translator,
): string {
  if (!everySourceAnswered(data.sections)) return t("home.sentence.unread");
  if (advice.state === "pending") return t("homeReview.pending");
  if (advice.state !== "reviewed") return t("homeReview.unavailable");
  return advice.stale ? t("home.sentence.unread") : t("daily.priority.quiet");
}

/** The review's caveat under the lead, when it could not read everything. */
const reviewNote = (advice: DailyAdvice, t: Translator) =>
  advice.state === "reviewed" && advice.partial
    ? t("homeReview.partial")
    : undefined;

/**
 * The leads column lists the leads and those waiting on a reply. With none,
 * it prints what is later and what is parked, one line each. A read that
 * failed prints nothing as empty.
 */
function leadColumn(
  data: HomeDeals,
  listed: readonly PressRow[],
  words: PressWords,
): PressColumn {
  const { t, plural, locale } = words;
  const title = t("daily.page.leads");
  if (!answered(data.sections.leads))
    return { title, rows: [], empty: t("daily.press.unread") };
  if (listed.length) return { title, rows: listed, empty: "" };
  const { folded, dormant_count: dormant = 0 } = data.leads;
  const summary: PressRow[] = [];
  if (folded) summary.push([foldedLeadText(folded, words), ""]);
  if (dormant > 0)
    summary.push([
      plural("home.leads.dormant", dormant, {
        count: formatNumber(dormant, locale),
      }),
      "",
    ]);
  return { title, rows: summary, empty: t("daily.leads.empty") };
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
  const calendar = answered(data.sections.meetings);
  const noMeeting = !calendar
    ? t("daily.press.unread")
    : meetings.length > 0
      ? t("daily.press.noMoreMeetings")
      : t("daily.week.none");
  const deals = [...data.deals].sort((a, b) => a.rank - b.rank);
  const leads = leadsInHomeOrder(data.leads.rows).map(
    (row): PressRow => [row.name, row.company ?? ""],
  );
  const waiting = (data.leads.waiting ?? []).map(
    (lead): PressRow => [lead.name, t("home.lead.replySent")],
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
    headline: first?.title ?? quietHeadline(advice, data, t),
    dek: [first?.more, reviewNote(advice, t)].filter(Boolean).join(" "),
    feature: next
      ? {
          label: t("co.strip.nextMeeting"),
          title: itemTitle(next, t, locale),
          detail: clock(next),
        }
      : { label: t("daily.week.label"), title: noMeeting, detail: "" },
    columns: [
      {
        title: t("daily.upNext"),
        empty: quietHeadline(advice, data, t),
        rows: upNext.map((rec) => [
          rec.title,
          rec.deal?.name ?? rec.lead?.name ?? "",
        ]),
      },
      {
        title: t("daily.week.label"),
        empty: calendar ? t("daily.week.none") : t("daily.press.unread"),
        rows: meetings.map((item) => [itemTitle(item, t, locale), clock(item)]),
      },
      {
        title: t("daily.page.deals"),
        empty: answered(data.sections.deals)
          ? t("daily.deals.empty")
          : t("daily.press.unread"),
        rows: deals.map((row) => [
          conciseDealName(row.name),
          joined(
            row.company?.name,
            amountText(row, locale),
            dealStateWord(row, t),
          ),
        ]),
      },
      leadColumn(data, [...leads, ...waiting], words),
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
