// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight } from "lucide-react";
import { type ComponentProps, useState } from "react";
import { flushSync } from "react-dom";
import { Button } from "../../design-system/atoms";
import { activityStartsIn } from "../../format/activitywhen";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { itemTitle } from "../../lib/worklistcopy";
import type { Worklist } from "../../lib/worklisttypes";
import { useListedByCard } from "./brief.daylayout";
import { allMeetingsTimed, DayLine } from "./brief.dayline";
import { MeetingBriefDrawer } from "./brief.deferred";
import { calendarDay } from "./brief.facts";
import { byStart, nextMeeting } from "./brief.meetingorder";
import { MEETING, rowsFrom, SchedulePanel } from "./brief.schedule";

// How close a meeting's start must be for the narrow card to name it up top.
const SOON_MS = 30 * 60_000;

/**
 * Whether the card's foot has a schedule to show. A quiet day leaves it empty;
 * a calendar that stopped syncing says so, or the day would look free. A
 * meeting read that failed is told by the coverage note under it.
 */
function footHolds(day: Worklist): boolean {
  return (
    rowsFrom(day, MEETING).length > 0 || calendarDay(day).state === "unreadable"
  );
}

/** The way into one meeting's brief, and the drawer that shows it. */
function useMeetingBrief() {
  const [prepFor, setPrepFor] = useState<string | null>(null);
  // Mounted from the first open on, so closing the brief plays its exit.
  const [asked, setAsked] = useState(false);
  const prepare = (activityId: string) => {
    setPrepFor(activityId);
    setAsked(true);
  };
  // Opening it is what has Margince write the brief.
  const drawer = asked && (
    <MeetingBriefDrawer
      activityId={prepFor}
      open={prepFor !== null}
      onClose={() => setPrepFor(null)}
    />
  );
  return { prepare, drawer };
}

// The day's meetings; the caller opens one, and a meeting's brief opens here.
export function DaySchedule({
  day,
  state,
  briefOnCard,
  now,
  onOpenMeeting,
}: Readonly<Omit<ComponentProps<typeof SchedulePanel>, "onPrepareMeeting">>) {
  const t = useT();
  const brief = useMeetingBrief();
  const [probe, setProbe] = useState<HTMLDivElement | null>(null);
  const narrowCard = useListedByCard(probe);
  const [listAsked, setListAsked] = useState(false);
  // The control pressed leaves with the form it belonged to, so focus moves
  // to the first way in of the form that takes its place.
  const showList = (asked: boolean) => {
    flushSync(() => setListAsked(asked));
    probe?.querySelector<HTMLElement>("button, a[href]")?.focus();
  };
  if (!day || !footHolds(day)) return null;
  const lineFits = allMeetingsTimed(day) && !narrowCard;
  return (
    <>
      {/* A day with timed meetings lays them on a line where the card is wide
          enough; any other day says what the calendar holds as a list. */}
      <div ref={setProbe} className="hz-day-form">
        {lineFits && !listAsked ? (
          <DayLine
            day={day}
            onOpenMeeting={onOpenMeeting}
            onPrepareMeeting={brief.prepare}
            onShowAll={() => showList(true)}
            briefOnCard={briefOnCard}
            now={now}
          />
        ) : (
          <SchedulePanel
            day={day}
            state={state}
            onOpenMeeting={onOpenMeeting}
            onPrepareMeeting={brief.prepare}
            briefOnCard={briefOnCard}
            now={now}
          />
        )}
        {lineFits && listAsked && (
          <Button
            variant="link"
            align="start"
            className="hz-day-asline"
            onClick={() => showList(false)}
          >
            {t("brief.schedule.asLine")}
          </Button>
        )}
      </div>
      {brief.drawer}
    </>
  );
}

/**
 * A meeting that starts within half an hour, named under the greeting with
 * the way into its brief. The card shows it only while narrow, where the
 * meetings list sits far below; none when the card above offers that brief.
 */
export function SoonMeetingCue({
  day,
  briefOnCard,
  now,
}: Readonly<{
  day: Worklist | undefined;
  briefOnCard?: string;
  /** The clock "starts in" counts from; the live minute when absent. */
  now?: number;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const liveNow = useNow(now === undefined ? 60_000 : 0);
  const at = now ?? liveNow;
  const brief = useMeetingBrief();
  const next = nextMeeting(byStart(rowsFrom(day, MEETING)), at);
  const startsIn =
    next?.due_at && Date.parse(next.due_at) - at <= SOON_MS
      ? activityStartsIn(
          { at: next.due_at, precision: next.occurred_precision },
          at,
          locale,
        )
      : null;
  return (
    <>
      {next && startsIn && next.id !== briefOnCard && (
        <p className="hz-cue">
          {t("brief.schedule.soon", {
            title: itemTitle(next, t, locale),
            startsIn,
          })}
          {" · "}
          <Button
            variant="link"
            className="hz-cue-prep"
            onClick={() => brief.prepare(next.id)}
          >
            {t("brief.schedule.prepare")}
            <ArrowRight aria-hidden="true" />
          </Button>
        </p>
      )}
      {brief.drawer}
    </>
  );
}
