// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { leadArrival } from "../../components/leadinquiry";
import { leadScoreText } from "../../components/leadscoremark";
import { activityTimeOfDay } from "../../format/activitywhen";
import type { ISODate } from "../../format/datepattern";
import { formatDayLong } from "../../format/format";
import { formatPercent } from "../../format/percent";
import { dealStateWord, dueText, ownerText } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { dueToday } from "../../lib/homerows";
import {
  isLeadNotice,
  leadAssessment,
  nonBuyer,
} from "../../lib/leadassessment";
import { isUnprepared } from "../../lib/meetingreadiness";
import { itemTitle } from "../../lib/worklistcopy";
import { meetingGuests, started } from "./brief.schedule";
import { closeDateText, dealDetails, pipelineGroups } from "./daily.deals";
import { entryWhen } from "./daily.entry";
import {
  openLeadsText,
  quietCards,
  quietLeadLabel,
  quietLeadSay,
  worthRevisit,
} from "./daily.leads";
import { dealSaid, entrySentence, type NextRow } from "./daily.model";
import { groupOf, OTHER_GROUPS } from "./daily.other";
import { conciseDealName, pipelineValue } from "./daily.pipeline";
import {
  amountText,
  caveat,
  count,
  currency,
  joined,
  lines,
  type PressReads,
  type PressSection,
  type PressStory,
  type PressWords,
} from "./daily.press.words";
import { contextOf } from "./daily.upnext";
import {
  type CalendarDay,
  type CalendarMeeting,
  diaryNote,
  overlapping,
} from "./daily.week.range";
import { kindWord } from "./home.kind";
import { earliest, otherDue } from "./home.otherdue";
import { otherSentence } from "./home.otherwork";
import {
  foldedLeadText,
  type HomeLeadRow,
  leadDueText,
  leadSourceText,
  leadsInHomeOrder,
} from "./homeleadrow";

type WorklistItem = HomeDeals["other_work"][number];
type QuietLead = NonNullable<HomeDeals["leads"]["prospects"]>[number];

/** Who a meeting is with, in the order its row on Home names them. */
function guestLine(item: WorklistItem, words: PressWords): string {
  const { company, contacts, outside, more } = meetingGuests(item);
  const names = [
    company?.company_name,
    ...contacts.map((contact) => contact.full_name),
    ...outside.map((other) => other.name),
  ];
  return lines(
    names.filter(Boolean).join(", "),
    more > 0 &&
      words.plural("meeting.attendeesMore", more, {
        count: count(more, words),
      }),
  ).join(" ");
}

export function meetingClock(
  meeting: Pick<CalendarMeeting, "at" | "precision">,
  { locale, zone }: PressWords,
): string | undefined {
  return (
    activityTimeOfDay(meeting.at, meeting.precision, locale, zone) ?? undefined
  );
}

/** Every meeting of the week strip, by day; today's also name who comes. */
export function meetingsSection(
  data: HomeDeals,
  days: readonly CalendarDay[],
  today: ISODate,
  range: PressReads["range"],
  stale: boolean,
  words: PressWords,
): PressSection {
  const { t, locale, zone, now } = words;
  const listed = new Map(data.meetings.map((item) => [item.id, item]));
  const story = (
    meeting: Pick<CalendarMeeting, "id" | "title"> & Partial<CalendarMeeting>,
    clash: boolean,
  ): PressStory => {
    const item = listed.get(meeting.id);
    const { at, precision } = meeting;
    return {
      title: meeting.title,
      aside: at && precision && meetingClock({ at, precision }, words),
      meta: item && guestLine(item, words),
      facts: lines(
        item &&
          !started(item, now) &&
          isUnprepared(item) &&
          t("worklist.needsPrep"),
        clash && t("daily.week.overlap"),
      ),
    };
  };
  // A meeting Home lists without a start has no place on a clock, so it ends the day.
  const undated = data.meetings
    .filter((item) => !item.due_at)
    .map((item) => ({ id: item.id, title: itemTitle(item, t, locale) }));
  return {
    key: "meetings",
    title: t("daily.page.meetings"),
    groups: days.map(({ day, meetings }) => {
      const clash = overlapping(meetings ?? []);
      return {
        title: joined(
          day === today && t("daily.week.today"),
          formatDayLong(day, locale, zone),
        ),
        stories: [...(meetings ?? []), ...(day === today ? undated : [])].map(
          (m) => story(m, clash.has(m.id)),
        ),
      };
    }),
    foot: lines(
      caveat(currency(data.sections.meetings, data.meetings.length, stale), t),
      diaryNote(range, t),
    ),
  };
}

export function nextSection(
  rows: readonly NextRow[],
  words: PressWords,
): PressSection {
  const { t, companyZone } = words;
  return {
    key: "next",
    title: t("daily.upNext"),
    groups: [
      {
        stories: rows.map((rec) => ({
          title: rec.title,
          meta: joined(rec.worklist && t("nav.worklist"), contextOf(rec)),
          facts: lines(
            rec.entry && entryWhen(rec.entry, words, companyZone).text,
          ),
        })),
      },
    ],
    foot: [],
  };
}

/** The win probability as Home writes it, or nothing where none is given. */
export function probabilityText(
  row: HomeDealRow,
  { locale }: PressWords,
): string | undefined {
  return row.win_probability == null
    ? undefined
    : formatPercent(row.win_probability / 100, locale);
}

function dealStory(row: HomeDealRow, words: PressWords): PressStory {
  const { t, companyZone } = words;
  const odds = probabilityText(row, words);
  return {
    title: conciseDealName(row.name),
    aside: amountText(row, words),
    meta: joined(
      row.company?.name,
      dealStateWord(row, t),
      ownerText(row, t) ?? t("daily.deals.yours"),
    ),
    text: dealSaid(row, t)?.text,
    facts: lines(
      joined(closeDateText(row, words, companyZone), dueText(row, words)),
      odds && `${t("daily.lead.probability")} ${odds}`,
      ...dealDetails(row, words),
    ),
  };
}

export function dealsSection(
  data: HomeDeals,
  stale: boolean,
  words: PressWords,
): PressSection {
  const { t, plural, locale } = words;
  const { mine, others } = pipelineGroups(data);
  const state = currency(data.sections.deals, data.deals.length, stale);
  const value =
    state === "current" && pipelineValue(data, mine, locale, plural);
  const group = (
    title: string,
    rows: readonly HomeDealRow[],
    worth?: string | false,
  ) => ({
    title: joined(title, count(rows.length, words), worth),
    stories: rows.map((row) => dealStory(row, words)),
  });
  return {
    key: "deals",
    title: t("daily.page.deals"),
    groups: [
      group(t("daily.deals.mine"), mine, value),
      group(t("daily.deals.others"), others),
    ],
    foot: lines(caveat(state, t)),
  };
}

/** A lead's score as the screen says it. A notice has none, because no reply earned it. */
const potential = (row: HomeLeadRow | QuietLead, words: PressWords) =>
  isLeadNotice(row) ? undefined : leadScoreText(row, words.t, words.locale);

function leadStory(row: HomeLeadRow, words: PressWords): PressStory {
  const { t, locale, zone } = words;
  const entry = { key: `lead:${row.id}`, kind: "lead", lead: row } as const;
  return {
    title: row.name,
    aside: leadDueText(row, words),
    meta: joined(
      row.company,
      row.unassigned && t("home.lead.unassigned"),
      leadArrival(row, t, locale, zone)?.text,
    ),
    text: entrySentence(entry, t)?.text,
    facts: [
      joined(
        (isLeadNotice(row) || nonBuyer(row)) && leadAssessment(row, t)?.word,
        potential(row, words),
        leadSourceText(row, t),
      ),
    ],
  };
}

function quietStory(
  row: QuietLead,
  prospect: boolean,
  words: PressWords,
): PressStory {
  const { t, locale, zone } = words;
  return {
    title: row.name,
    meta: joined(
      row.title,
      row.company,
      leadArrival(row, t, locale, zone)?.text,
    ),
    text: quietLeadSay(row, t).text,
    facts: lines(
      joined(
        prospect
          ? t("daily.leads.revisit")
          : quietLeadLabel(row, t, locale, zone),
        potential(row, words),
      ),
    ),
  };
}

/** The leads due, the ones answered today, then every one Home names that owes nothing. */
export function leadsSection(
  data: HomeDeals,
  stale: boolean,
  words: PressWords,
): PressSection {
  const { t, plural, locale } = words;
  const { rows, waiting = [], folded, dormant_count: dormant = 0 } = data.leads;
  const state = currency(data.sections.leads, rows.length, stale);
  const prospects = data.leads.prospects ?? [];
  const cards = quietCards(folded, prospects, true, false);
  return {
    key: "leads",
    title: t("daily.page.leads"),
    groups: [
      { stories: leadsInHomeOrder(rows).map((row) => leadStory(row, words)) },
      {
        stories: waiting.map((lead) => ({
          title: lead.name,
          meta: joined(lead.company, t("home.lead.replySent")),
        })),
      },
      {
        title: folded && foldedLeadText(folded, words),
        stories: cards.map((row) =>
          quietStory(row, worthRevisit(prospects, row.id), words),
        ),
      },
    ],
    foot: lines(
      caveat(state, t),
      folded && !cards.length && foldedLeadText(folded, words),
      joined(
        openLeadsText(data.leads, plural, locale),
        dormant > 0 &&
          plural("home.leads.dormant", dormant, {
            count: count(dormant, words),
          }),
      ),
    ),
  };
}

/** Other work due today, fold by fold and every fold open, then what comes later. */
export function otherSection(
  data: HomeDeals,
  stale: boolean,
  words: PressWords,
): PressSection {
  const { t, plural, locale, viewer, companyZone, operator } = words;
  const today = data.other_work.filter(dueToday);
  const later = data.other_work.filter((item) => !dueToday(item));
  const next = earliest(later);
  return {
    key: "other",
    title: t("daily.other.title"),
    groups: OTHER_GROUPS.map((group) => {
      const rows = today.filter((item) => groupOf(item) === group);
      return {
        title: joined(t(`daily.other.${group}`), count(rows.length, words)),
        stories: rows.map((item) => ({
          title: itemTitle(item, t, locale),
          meta: joined(t(kindWord(item)), otherDue(item, words, companyZone)),
          text: otherSentence(item, viewer, t),
        })),
      };
    }),
    foot: lines(
      caveat(currency(data.sections.other_work, today.length, stale), t),
      next &&
        plural("home.other.later", later.length, {
          count: count(later.length, words),
          when: otherDue(next, words, companyZone) ?? "",
        }),
      operator && !!data.counts.system_issues && t("home.other.showSystem"),
    ),
  };
}
