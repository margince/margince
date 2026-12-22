// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { calendarDay } from "../../format/calendarday";
import { dateTileParts } from "../../format/datetile";
import { formatDateTime, formatTimeOfDay } from "../../format/format.dates";
import { dealStateWord, sourceText } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { itemTitle } from "../../lib/worklistcopy";
import { byStart, started } from "./brief.schedule";
import { sceneOf } from "./daily.art";
import { itemKicker, leadKicker } from "./daily.kicker";
import { quietCards } from "./daily.leads";
import { milestoneWords } from "./daily.milestone";
import {
  type DailyFront,
  isClearDay,
  nextRows,
  preparedText,
  quietWords,
  type Recommendation,
} from "./daily.model";
import { conciseDealName } from "./daily.pipeline";
import {
  dealsSection,
  leadsSection,
  meetingClock,
  meetingsSection,
  nextSection,
  otherSection,
  probabilityText,
} from "./daily.press.sections";
import { doneSection, movedSection, paymentsSection } from "./daily.press.side";
import {
  amountText,
  count,
  joined,
  lines,
  type PressReads,
  type PressSection,
  type PressWords,
  printed,
  type SectionKey,
} from "./daily.press.words";
import { adviceNotes } from "./daily.priority";
import type { Scene } from "./daily.scenes";
import {
  type CalendarDay,
  type CalendarMeeting,
  calendarClearToday,
  calendarDays,
  diaryNote,
  startOf,
} from "./daily.week.range";
import { printedMilestone } from "./daily.win";
import { foldedLeadText, leadsInHomeOrder } from "./homeleadrow";

/** A row of a front-page column: its name, then one line under it. */
export type PressRow = readonly [title: string, detail: string];

/** A front-page column: the first rows of a section, and the section it opens. */
export type PressColumn = Readonly<{
  title: string;
  empty: string;
  rows: readonly PressRow[];
  section: SectionKey;
}>;

/** One day of the week strip: the meeting it names and how many more it holds. */
export type PressDay = Readonly<{
  weekday: string;
  day: string;
  today: boolean;
  clock?: string;
  title?: string;
  more?: string;
}>;

export type PressFront = Readonly<{
  days: readonly PressDay[];
  daysNote?: string;
  milestone?: Readonly<{
    scene: Scene;
    name: string;
    outcome: string;
    proof: string;
  }>;
  label: string;
  kicker: string;
  headline: string;
  dek: string;
  /** What the lead stands on: its source, and what the review could not say. */
  notes: readonly string[];
  feature: Readonly<{ label: string; title: string; detail: string }>;
  facts: readonly (readonly [term: string, value: string])[];
  columns: readonly PressColumn[];
}>;

/** Every word the printed edition carries, read from the screen's own data. */
export type PressEdition = Readonly<{
  name: string;
  date: string;
  edition: string;
  prepared: string;
  front: PressFront;
  sections: readonly PressSection[];
  foot: string;
  /** The page a front-page column goes on at, known only once the pages are drawn. */
  turn: (page: number) => string;
  /** The head of a section on the pages after its first. */
  continued: (title: string) => string;
}>;

/** A section that did not answer whole is never printed as empty. */
const answered = (section: HomeDeals["sections"]["deals"]) =>
  section.state === "loaded";

const dealOf = (rec: Recommendation) =>
  rec.deal ?? (rec.entry?.kind === "deal" ? rec.entry.deal : undefined);

/** The record the lead story is about, in the words of its kicker on Home. */
function kickerText(rec: Recommendation, words: PressWords): string {
  const { t, locale, zone } = words;
  const deal = dealOf(rec);
  if (deal)
    return joined(
      deal.company?.name,
      conciseDealName(deal.name),
      amountText(deal, words),
    );
  const lead =
    rec.lead ?? (rec.entry?.kind === "lead" ? rec.entry.lead : undefined);
  if (lead) {
    const { source, arrived } = leadKicker(lead, t, locale, zone);
    return joined(lead.name, lead.company, source, arrived);
  }
  const item =
    rec.item ?? (rec.entry?.kind === "other" ? rec.entry.item : undefined);
  if (!item) return "";
  const { label, sent } = itemKicker(item, locale, zone);
  return joined(label, sent);
}

function leadFacts(deal: HomeDealRow | undefined, words: PressWords) {
  const { t } = words;
  const facts: [string, string | null | undefined][] = [
    [t("daily.lead.stage"), deal?.stage_label],
    [t("daily.lead.value"), deal && amountText(deal, words)],
    [t("daily.lead.probability"), deal && probabilityText(deal, words)],
  ];
  return facts.flatMap(([term, value]): [string, string][] =>
    value ? [[term, value]] : [],
  );
}

/** The lead's place on the front: the clear day, the recommendation, or why there is none. */
function leadWords(
  data: HomeDeals,
  front: DailyFront,
  state: Readonly<{ stale: boolean; clear: boolean; free: boolean }>,
  words: PressWords,
) {
  const { t, plural, locale, zone } = words;
  if (state.clear)
    return {
      label: "",
      kicker: t("daily.clear.checked", {
        time: formatTimeOfDay(data.as_of, locale, zone),
      }),
      headline: t("daily.clear.title"),
      dek: lines(
        t("daily.clear.note"),
        state.free && t("daily.clear.calendar"),
      ).join(" "),
      notes: [],
      facts: [],
    };
  const { advice } = front;
  const first = advice.state === "reviewed" ? advice.first : undefined;
  const deal = first && dealOf(first);
  const asOf = formatDateTime(data.as_of, locale, zone);
  return {
    label: first
      ? joined(
          advice.state === "reviewed" &&
            advice.nextAvailable &&
            t("daily.priority.nextAvailable"),
          t("daily.priority.suggestedByAi"),
        )
      : "",
    kicker: first ? kickerText(first, words) : "",
    headline:
      first?.title ?? quietWords(t, plural, locale, data, front, state.stale),
    dek: first?.more ?? "",
    notes: lines(
      deal && sourceText(deal, words),
      ...adviceNotes(advice, asOf, t, locale, zone),
    ),
    facts: leadFacts(deal, words),
  };
}

/** Today's meetings as the strip reads them; undefined until the calendar answers. */
const homeMeetings = (data: HomeDeals, { t, locale }: PressWords) =>
  data.meetings.flatMap((item): CalendarMeeting[] =>
    item.due_at
      ? [
          {
            id: item.id,
            at: item.due_at,
            precision: item.occurred_precision,
            title: itemTitle(item, t, locale),
            minutes: null,
          },
        ]
      : [],
  );

function weekDay(
  { day, meetings }: CalendarDay,
  today: string,
  words: PressWords,
): PressDay {
  const { t, locale, zone, now } = words;
  const name = dateTileParts(day, locale, zone);
  const list = meetings ?? [];
  const isToday = day === today;
  // Today names the meeting coming up, or the last one once all have begun.
  const lead = isToday
    ? (list.find((meeting) => startOf(meeting) > now) ?? list.at(-1))
    : list[0];
  return {
    weekday: isToday ? t("daily.week.today") : name.weekday,
    day: name.day,
    today: isToday,
    clock: lead && meetingClock(lead, words),
    title: lead?.title,
    more: list.length > 1 ? `+${count(list.length - 1, words)}` : undefined,
  };
}

/** The box beside the lead: the next meeting today, or why there is none. */
function featureOf(data: HomeDeals, words: PressWords) {
  const { t, locale, now } = words;
  const meetings = byStart([...data.meetings]);
  const next = meetings.find((item) => !started(item, now));
  if (next)
    return {
      label: t("co.strip.nextMeeting"),
      title: itemTitle(next, t, locale),
      detail: clockOf(next, words),
    };
  const why = !answered(data.sections.meetings)
    ? "daily.press.unread"
    : meetings.length > 0
      ? "daily.press.noMoreMeetings"
      : "daily.week.none";
  return { label: t("daily.week.label"), title: t(why), detail: "" };
}

const clockOf = (
  item: HomeDeals["meetings"][number],
  words: PressWords,
): string =>
  (item.due_at &&
    meetingClock(
      { at: item.due_at, precision: item.occurred_precision },
      words,
    )) ||
  "";

/**
 * The leads column lists the leads and those waiting on a reply. With no lead
 * due it names the open ones Home names. With none at all it prints what is
 * later and what is parked. A read that failed prints nothing as empty.
 */
function leadColumn(data: HomeDeals, words: PressWords): PressColumn {
  const { t, plural } = words;
  const base = { title: t("daily.page.leads"), section: "leads" } as const;
  if (!answered(data.sections.leads))
    return { ...base, rows: [], empty: t("daily.press.unread") };
  const {
    rows,
    waiting = [],
    prospects = [],
    folded,
    dormant_count: dormant = 0,
  } = data.leads;
  const listed: PressRow[] = [
    ...leadsInHomeOrder(rows).map((r): PressRow => [r.name, r.company ?? ""]),
    ...waiting.map((r): PressRow => [r.name, t("home.lead.replySent")]),
    ...quietCards(folded, prospects, false, !rows.length).map(
      (r): PressRow => [r.name, r.company ?? ""],
    ),
  ];
  if (listed.length) return { ...base, rows: listed, empty: "" };
  const summary = lines(
    folded && foldedLeadText(folded, words),
    dormant > 0 &&
      plural("home.leads.dormant", dormant, { count: count(dormant, words) }),
  );
  return {
    ...base,
    rows: summary.map((line): PressRow => [line, ""]),
    empty: t("daily.leads.empty"),
  };
}

/** The four columns under the lead: the first rows of the sections a morning turns to. */
function frontColumns(
  data: HomeDeals,
  front: DailyFront,
  stale: boolean,
  words: PressWords,
): PressColumn[] {
  const { t, plural, locale } = words;
  const unread = t("daily.press.unread");
  return [
    {
      title: t("daily.upNext"),
      section: "next",
      empty: quietWords(t, plural, locale, data, front, stale),
      rows: nextRows(front, t, locale).map((rec) => [
        rec.title,
        rec.worklist
          ? t("nav.worklist")
          : (rec.deal?.name ?? rec.lead?.name ?? ""),
      ]),
    },
    {
      title: t("daily.week.label"),
      section: "meetings",
      empty: answered(data.sections.meetings) ? t("daily.week.none") : unread,
      rows: byStart([...data.meetings]).map((item) => [
        itemTitle(item, t, locale),
        clockOf(item, words),
      ]),
    },
    {
      title: t("daily.page.deals"),
      section: "deals",
      empty: answered(data.sections.deals) ? t("daily.deals.empty") : unread,
      rows: [...data.deals]
        .sort((a, b) => a.rank - b.rank)
        .map((row) => [
          conciseDealName(row.name),
          joined(
            row.company?.name,
            amountText(row, words),
            dealStateWord(row, t),
          ),
        ]),
    },
    leadColumn(data, words),
  ];
}

/**
 * The day's paper as plain words: a front page that opens on every section,
 * then each section Home shows, whole and in Home's order. Nothing is printed
 * that the screen does not show, and nothing the screen shows is cut.
 */
export function pressEdition(
  data: HomeDeals,
  front: DailyFront,
  reads: PressReads,
  /** What the masthead and the clear day depend on: the queue's length and a failed refresh. */
  state: Readonly<{ work: number; stale: boolean }>,
  words: PressWords,
): PressEdition {
  const { t, locale, zone, now } = words;
  const { stale } = state;
  const { range } = reads;
  const today = calendarDay(new Date(now), zone);
  const listed = homeMeetings(data, words);
  const daysWith = (home: readonly CalendarMeeting[] | undefined) =>
    calendarDays(today, zone, home, range === "failed" ? undefined : range);
  // The strip takes Home's list for today only from a whole, fresh answer.
  // The Meetings page prints a partial list too, and says that it is one.
  const whole = answered(data.sections.meetings) && !stale;
  const days = daysWith(whole ? listed : undefined);
  const clear = isClearDay(data, front, state.work, stale);
  const milestone = printedMilestone(data);
  const said = milestone && milestoneWords(milestone, data, words);
  return {
    name: t("daily.name"),
    date: words.date,
    edition: words.edition,
    prepared: preparedText(data, words) ?? "",
    front: {
      days: days.map((day) => weekDay(day, today, words)),
      daysNote: diaryNote(range, t),
      milestone: milestone &&
        said && {
          scene: sceneOf(milestone),
          name: said.name,
          outcome: said.outcome,
          proof: joined(said.when, said.stages, said.amount),
        },
      ...leadWords(
        data,
        front,
        { stale, clear, free: calendarClearToday(range, today, zone) },
        words,
      ),
      feature: featureOf(data, words),
      columns: frontColumns(data, front, stale, words),
    },
    sections: [
      meetingsSection(
        data,
        whole || listed.length ? daysWith(listed) : days,
        today,
        range,
        stale,
        words,
      ),
      nextSection(nextRows(front, t, locale), words),
      dealsSection(data, stale, words),
      ...(reads.done ? [doneSection(reads.done, words)] : []),
      movedSection(data, words),
      ...(reads.payments ? [paymentsSection(reads.payments, words)] : []),
      leadsSection(data, stale, words),
      otherSection(data, stale, words),
    ].flatMap(printed),
    foot: joined(t("daily.name"), t("daily.press.copy")),
    turn: (page) => t("daily.press.turn", { page: count(page, words) }),
    continued: (title) => t("daily.press.continued", { title }),
  };
}
