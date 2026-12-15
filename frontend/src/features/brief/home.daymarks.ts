// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { dealTool } from "../../components/homedealaction";
import type { DayMark } from "../../design-system/standingtimeline";
import { activityDaysAway, activityTimeOfDay } from "../../format/activitywhen";
import { calendarDaysUntil } from "../../format/daysuntil";
import type { MessageKey } from "../../i18n/en";
import {
  actionText,
  dealHref,
  dueText,
  lateText,
  type RowWords,
  whenText,
} from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { isUnprepared } from "../../lib/meetingreadiness";
import { itemTitle } from "../../lib/worklistcopy";
import type { QueueTool } from "../../lib/worklistrouting";
import { kindWord } from "./home.kind";
import { isFullRow } from "./home.model";
import { rowKey } from "./home.otherdue";
import {
  type HomeLeadRow,
  leadDueText,
  leadQueueAt,
  replyOverdue,
} from "./homeleadrow";

type WorklistItem = components["schemas"]["WorklistItem"];
type MarkKind = DayMark["kind"];

export type DayDoors = Readonly<{
  meeting: (item: WorklistItem) => void;
  queue: (key: string, tool?: QueueTool) => void;
}>;

export type DayWords = RowWords &
  Readonly<{ otherWhen: (item: WorklistItem) => string | undefined }>;

const ACTION_KIND: Partial<Record<string, MarkKind>> = {
  call: "call",
  email: "email",
  open_meeting_brief: "meeting",
};

const kindOf = (action: string | undefined): MarkKind =>
  (action && ACTION_KIND[action]) || "task";

const kindName = (kind: MarkKind): MessageKey => `timeline.kind.${kind}`;

const dueByToday = (at: string, { zone, now }: RowWords): boolean =>
  calendarDaysUntil(at, zone, new Date(now)) <= 0;

function meetingMark(
  item: WorklistItem,
  words: DayWords,
  doors: DayDoors,
): DayMark | null {
  const at = item.due_at;
  if (!at) return null;
  const { t, locale, zone, now } = words;
  const precision = item.occurred_precision;
  const timed = precision !== "day";
  return {
    key: rowKey(item),
    at,
    precision,
    kind: "meeting",
    side: "theirs",
    what: t("timeline.kind.meeting"),
    title: itemTitle(item, t, locale),
    detail: item.contact?.employer?.company_name ?? item.contact?.label,
    when: activityTimeOfDay(at, precision, locale, zone) ?? "",
    needsPrep: isUnprepared(item) && !(timed && Date.parse(at) <= now),
    action: t("worklist.verb.open_meeting_brief"),
    onOpen: () => doors.meeting(item),
  };
}

// A deal whose step is to prepare a meeting stands on the line as that meeting.
function dealMark(
  row: HomeDealRow,
  meetingStarts: ReadonlySet<number>,
  words: DayWords,
  doors: DayDoors,
): DayMark | null {
  const { due, action } = row;
  if (!due || !dueByToday(due.at, words)) return null;
  if (
    action?.kind === "open_meeting_brief" &&
    meetingStarts.has(Date.parse(due.at))
  ) {
    return null;
  }
  const kind = kindOf(action?.kind);
  return {
    key: `deal:${row.id}`,
    at: due.at,
    precision: due.has_time ? "instant" : "day",
    kind,
    side: due.owner === "buyer" ? "theirs" : "ours",
    late: lateText(due.at, due.has_time, words) !== undefined,
    what: words.t(kindName(kind)),
    title: row.name,
    detail: row.company?.name,
    when: dueText(row, words) ?? whenText(due.at, due.has_time, words),
    ...dealDoor(row, words, doors),
  };
}

// The doors of the deal's own Home row, so a mark and its row never lead apart.
function dealDoor(
  row: HomeDealRow,
  words: DayWords,
  doors: DayDoors,
): Pick<DayMark, "onOpen" | "href" | "action"> {
  if (!isFullRow(row.state)) {
    return { onOpen: () => doors.queue(`deal:${row.id}`) };
  }
  const action = actionText(row, words.t);
  if (!row.counts_for_today) return { action, href: dealHref(row) };
  const task = row.action?.kind === "open_task" ? row.action.task_id : null;
  return {
    action,
    onOpen: () =>
      doors.queue(task ? `task:${task}` : `deal:${row.id}`, dealTool(row)),
  };
}

const LEAD_VERB: Partial<Record<HomeLeadRow["action"]["kind"], MessageKey>> = {
  email: "home.action.email",
  call: "home.action.call",
};

function leadMark(
  row: HomeLeadRow,
  words: DayWords,
  doors: DayDoors,
): DayMark | null {
  const at = leadQueueAt(row);
  if (!at || !dueByToday(at, words)) return null;
  const { t } = words;
  const replying = row.state === "reply_due" && row.reply !== undefined;
  const timed = replying || Boolean(row.next_attempt?.has_time);
  const kind = kindOf(row.action.kind);
  const verb =
    (!row.unassigned && LEAD_VERB[row.action.kind]) || "home.lead.verb.open";
  const writes = row.action.kind === "email" && !row.unassigned;
  return {
    key: `lead:${row.id}`,
    at,
    precision: timed ? "instant" : "day",
    kind,
    side: replying ? "theirs" : "ours",
    late: replying
      ? replyOverdue(row, words.now)
      : lateText(at, timed, words) !== undefined,
    what: replying ? t("home.day.replyDue") : t(kindName(kind)),
    title: row.name,
    detail: row.company ?? undefined,
    when: leadDueText(row, words) ?? whenText(at, timed, words),
    action: t(verb, { name: row.name }),
    onOpen: () => doors.queue(`lead:${row.id}`, writes ? "write" : undefined),
  };
}

const MEETING_SOURCES = new Set([
  "meeting",
  "meeting_outcome",
  "meeting_follow_up",
]);

function otherMark(
  item: WorklistItem,
  words: DayWords,
  doors: DayDoors,
): DayMark | null {
  // A task's due day carries no clock unless it says so.
  if (item.source === "task") {
    const at = item.due_at;
    if (!at || !dueByToday(at, words)) return null;
    const timed = item.due_has_time === true;
    const late =
      calendarDaysUntil(at, words.zone, new Date(words.now)) < 0 ||
      (timed && Date.parse(at) < words.now);
    return otherListed(item, words, doors, {
      at,
      precision: timed ? "instant" : "day",
      late,
    });
  }
  // Any other row's time keeps the precision its activity was logged with.
  const at = item.due_at;
  if (!at) return null;
  const precision = item.occurred_precision;
  const { now, zone } = words;
  const days = activityDaysAway(at, precision, now, zone, zone);
  if (days > 0) return null;
  return otherListed(item, words, doors, { at, precision, late: days < 0 });
}

function otherListed(
  item: WorklistItem,
  words: DayWords,
  doors: DayDoors,
  { at, precision, late }: Pick<DayMark, "at" | "precision" | "late">,
): DayMark {
  const { t, locale } = words;
  const task = item.source === "task";
  return {
    key: rowKey(item),
    at,
    precision,
    kind: MEETING_SOURCES.has(item.source) ? "meeting" : "task",
    side: "ours",
    late: item.overdue === true || item.due_group === "overdue" || late,
    what: t(kindWord(item)),
    title: itemTitle(item, t, locale),
    when: words.otherWhen(item) ?? "",
    action: t(task ? "home.action.openTask" : "home.other.open"),
    onOpen: () => doors.queue(rowKey(item)),
  };
}

export function dayMarks(
  data: HomeDeals,
  words: DayWords,
  doors: DayDoors,
): DayMark[] {
  const meetingStarts = new Set(
    data.meetings.flatMap((item) =>
      item.due_at ? [Date.parse(item.due_at)] : [],
    ),
  );
  return [
    ...data.meetings.map((item) => meetingMark(item, words, doors)),
    ...data.deals.map((row) => dealMark(row, meetingStarts, words, doors)),
    ...data.leads.rows.map((row) => leadMark(row, words, doors)),
    ...data.other_work.map((item) => otherMark(item, words, doors)),
  ].filter((mark): mark is DayMark => mark !== null);
}
