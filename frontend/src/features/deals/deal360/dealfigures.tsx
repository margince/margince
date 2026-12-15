// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../../api/schema";
import {
  StandingTimeline,
  StandingTimelinePanel,
  type TimelineEvent,
  type TimelineGap,
  type TimelineStretch,
} from "../../../design-system/standingtimeline";
import { ACTIVITY_KIND_LABEL } from "../../../design-system/timelineentry";
import {
  activityDay,
  activityHasHappened,
  activityIsAhead,
  activityPlacedAt,
} from "../../../format/activitywhen";
import { taskDueOnDay } from "../../../format/calendarday";
import {
  formatDayMonth,
  formatDueCompact,
  formatNumber,
} from "../../../format/format";
import {
  type Locale,
  type PluralTranslator,
  type Translator,
  useLocale,
  usePlural,
  useT,
} from "../../../i18n";
import { taskDueClocks, useCompanyZone } from "../../../lib/companyzone";
import { labelFor } from "../../../lib/labelfor";
import { recordsAnotherMeeting } from "../../../lib/meetingrecord";
import {
  activityMarks,
  isBookedMeeting,
  readerOpens,
} from "../../../lib/standingmarks";
import { useViewerZone } from "../../../lib/viewerzone";
import { closeEvent } from "./dealcloseevent";
import { useDealStageHistory } from "./dealstagehistory";
import type { DealStandingInputs } from "./dealstanding";
import { stageEntries } from "./dealstanding";
import { daysWaiting, waitingSince } from "./dealwaiting";

type Activity = components["schemas"]["Activity"];

type Words = Readonly<{
  t: Translator;
  plural: PluralTranslator;
  locale: Locale;
  zone: string;
  companyZone: string;
}>;

function useWords(): Words {
  const { locale } = useLocale();
  return {
    t: useT(),
    plural: usePlural(),
    locale,
    zone: useViewerZone(),
    companyZone: useCompanyZone(),
  };
}

// The calls and meetings that already happened, newest kept: the axis has room
// for a handful of labels, and the history tab holds every one.
const DONE_EVENTS = 5;
/** The deal's dated line: its own pane at the head of History, or `bare`
 *  across the foot of the Focus card. */
export function DealTimeline({
  inputs,
  onOpenHistory,
  bare = false,
}: Readonly<{
  inputs: DealStandingInputs;
  // Where a logged item on the line leads: the History tab.
  onOpenHistory?: () => void;
  bare?: boolean;
}>) {
  const words = useWords();
  const stageHistory = useDealStageHistory(inputs.deal.id, true).data;
  const Line = bare ? StandingTimeline : StandingTimelinePanel;
  return (
    <Line
      label={words.t("standing.timeline.label", {
        name: inputs.deal.name,
      })}
      asOf={inputs.asOf}
      record={words.companyZone}
      gap={timelineGap(inputs, words)}
      events={timelineEvents(inputs, words)}
      stretches={
        stageHistory?.data
          ? stageStretches(
              inputs,
              stageEntries(
                stageHistory.data,
                inputs.deal,
                !stageHistory.page?.has_more,
              ),
            )
          : []
      }
      history={inputs.history}
      marks={activityMarks(inputs.activities, {
        ...words,
        record: words.companyZone,
        asOf: inputs.asOf,
        onOpen: onOpenHistory,
      })}
    />
  );
}

// The stages the deal stood in, from the day it entered each. A stage it
// entered twice is drawn from its latest entry. One no longer configured has
// no name to show and is left to the run before it.
function stageStretches(
  { stages }: DealStandingInputs,
  entries: ReadonlyMap<string, string>,
): TimelineStretch[] {
  return [...entries]
    .flatMap(([id, from]) => {
      const name = stages.find((stage) => stage.id === id)?.name;
      return name ? [{ key: id, from, name }] : [];
    })
    .sort((a, b) => Date.parse(a.from) - Date.parse(b.from));
}

function timelineGap(
  { card, asOf }: DealStandingInputs,
  { t, plural, locale, zone }: Words,
): TimelineGap | undefined {
  const waiting = card ? waitingSince(card) : null;
  if (!waiting) {
    return undefined;
  }
  const days = daysWaiting(waiting, asOf, zone);
  return {
    from: waiting.at,
    title: plural("standing.days", days, {
      count: formatNumber(days, locale),
    }),
    sub: t("deal.standing.timeline.currentRequest"),
  };
}

/**
 * What the axis marks: the calls and meetings held, the buyer's last word,
 * what is booked or due, and the expected close. Read off the loaded page of
 * the timeline; an offer is not drawn, because no field dates when one went
 * out.
 */
export function timelineEvents(
  { deal, stages, activities, asOf, lastInbound }: DealStandingInputs,
  { t, locale, zone, companyZone }: Words,
): TimelineEvent[] {
  const now = Date.parse(asOf);
  const day = (iso: string) => formatDayMonth(iso, locale, zone);
  const dayOf = (row: Activity) =>
    activityDay(
      row.occurred_at,
      row.occurred_precision,
      locale,
      zone,
      formatDayMonth,
    );
  const titleOf = (row: Activity) =>
    row.subject || t(labelFor(ACTIVITY_KIND_LABEL, row.kind));
  // The axis reads every stop in the company zone, so a date-only row starts its day there.
  const placedAt = (row: Activity) =>
    activityPlacedAt(
      { at: row.occurred_at, precision: row.occurred_precision },
      companyZone,
    );
  const opened = activities.filter(readerOpens);
  const held = opened
    .filter(
      (row) =>
        isConversation(row) && activityHasHappened(row, now, companyZone),
    )
    .sort((a, b) => Date.parse(b.occurred_at) - Date.parse(a.occurred_at))
    .slice(0, DONE_EVENTS)
    .map(
      (row): TimelineEvent => ({
        key: row.id,
        at: placedAt(row),
        precision: "instant",
        title: titleOf(row),
        sub: `${dayOf(row)} · ${t(labelFor(ACTIVITY_KIND_LABEL, row.kind))}`,
        kind: "done",
        noun: t(labelFor(ACTIVITY_KIND_LABEL, row.kind)),
        activityIds: [row.id],
      }),
    );
  const ahead = opened
    .filter(
      (row) =>
        row.kind === "meeting" &&
        isBookedMeeting(row) &&
        activityIsAhead(
          row.occurred_at,
          row.occurred_precision,
          now,
          companyZone,
        ),
    )
    .map(
      (row): TimelineEvent => ({
        key: row.id,
        at: placedAt(row),
        precision: "instant",
        title: titleOf(row),
        sub: `${dayOf(row)} · ${t("deal.standing.timeline.booked")}`,
        kind: "ahead",
        noun: t("standing.timeline.stop.meeting"),
      }),
    );
  const tasks = opened.flatMap((row): TimelineEvent[] => {
    if (row.kind !== "task" || row.is_done || !row.due_at) return [];
    const clocks = taskDueClocks(
      row.due_has_time,
      row.due_intent,
      zone,
      companyZone,
    );
    const dueOn = taskDueOnDay(
      row.due_at,
      row.due_has_time,
      row.due_intent,
      clocks.day,
    );
    return [
      {
        key: row.id,
        at: row.due_at,
        precision: "instant",
        title: titleOf(row),
        sub: formatDueCompact(
          row.due_at,
          row.due_has_time,
          locale,
          clocks.print,
          row.due_intent,
        ),
        kind: Date.parse(dueOn) < now ? "late" : "ahead",
        noun: t("standing.timeline.stop.due"),
      },
    ];
  });
  return [
    ...held,
    ...lastWord(lastInbound, dayOf, placedAt, t),
    ...ahead,
    ...tasks,
    ...closeEvent(deal, stages, day, { t, locale }),
  ];
}

function isConversation(row: Activity): boolean {
  if (row.kind === "call") {
    return true;
  }
  return (
    row.kind === "meeting" &&
    row.meeting_status !== "booked" &&
    row.meeting_status !== "canceled" &&
    row.meeting_status !== "no_show" &&
    row.meeting_status !== "rescheduled" &&
    !recordsAnotherMeeting(row)
  );
}

function lastWord(
  row: Activity | undefined,
  dayOf: (row: Activity) => string,
  placedAt: (row: Activity) => string,
  t: Translator,
): TimelineEvent[] {
  if (!row) {
    return [];
  }
  return [
    {
      key: `last-${row.id}`,
      at: placedAt(row),
      precision: "instant",
      title: t("deal.standing.timeline.theyWrote"),
      sub: `${dayOf(row)} · ${t("deal.standing.timeline.lastContact")}`,
      kind: "last",
      activityIds: [row.id],
    },
  ];
}
