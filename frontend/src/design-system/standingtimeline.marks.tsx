// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { activityDaysAway } from "../format/activitywhen";
import { formatNumber } from "../format/format";
import { formatRelativeDays } from "../format/relativetime";
import {
  type Locale,
  type PluralTranslator,
  useLocale,
  usePlural,
  useT,
} from "../i18n";
import { type PeekContent, type PeekItem, usePeek } from "./peek";
import type { TimelineEvent, TimelineMark } from "./standingtimeline";
import { CardAction } from "./standingtimeline.cardaction";
import {
  clearOf,
  clusterEvents,
  groupMarks,
  MARK_PX,
} from "./standingtimeline.layout";
import { TIMELINE_ICON } from "./timelineentry";
import "./standingtimeline.marks.css";

// The marks' and markers' own layers, beside the canvas rather than inside
// it. The canvas is drawn for the eye and hidden from assistive technology.
// A chip or a marker is a control a reader must be able to reach.

/** Where a mark's chip stands: above the axis when it came in, below when it
 *  went out, on the axis when it went neither way (a meeting, a note). */
export type Lane = "theirs" | "ours" | "axis";

const LANES: readonly Lane[] = ["theirs", "ours", "axis"];

export const laneOf = (mark: TimelineMark): Lane => mark.side ?? "axis";

type Placed = Readonly<{ px: number; node: ReactNode }>;

export type MarkerSpot = Readonly<{
  lead: number;
  members: readonly number[];
  px: number;
}>;

/**
 * The markers the dated events share and where each stands: at its lead's
 * day, kept whole on the canvas at either end. The overdue line stands on the
 * same spot as the marker holding its event.
 */
export function markerSpots(
  events: readonly TimelineEvent[],
  eventPcts: readonly number[],
  canvasPx: number,
): MarkerSpot[] {
  const clusters = clusterEvents(
    events.map((event, index) => ({
      pct: eventPcts[index] ?? 0,
      kind: event.kind,
      decided: event.outcome !== undefined,
    })),
    canvasPx,
  );
  return clusters.map(({ lead, members }) => ({
    lead,
    members,
    px: Math.min(
      Math.max(((eventPcts[lead] ?? 0) / 100) * canvasPx, MARK_PX / 2),
      canvasPx - MARK_PX / 2,
    ),
  }));
}

/**
 * The line's controls in time order, so Tab walks the line as it reads. Logged
 * items are chips, each lane grouped on its own so a busy side never swallows
 * the other. A dated event no chip stands for is a marker on the axis. A chip
 * on the axis steps aside for a marker, which keeps its day.
 */
export function TimelineControls({
  marks,
  markPcts,
  events,
  spots,
  canvasPx,
  nowPct,
  today,
  record,
}: Readonly<{
  marks: readonly TimelineMark[];
  markPcts: readonly number[];
  events: readonly TimelineEvent[];
  spots: readonly MarkerSpot[];
  canvasPx: number;
  nowPct: number;
  // The read instant and the record zone, which count an event's days away.
  today: number;
  record: string;
}>) {
  const markers = spots.flatMap(({ lead, members, px }): Placed[] => {
    const event = events[lead];
    return event
      ? [
          {
            px,
            node: (
              <EventMarker
                key={event.key}
                lead={event}
                px={px}
                members={members.flatMap((index) => events[index] ?? [])}
                today={today}
                record={record}
              />
            ),
          },
        ]
      : [];
  });
  const chips = LANES.flatMap((lane): Placed[] => {
    const onLane = marks.flatMap((mark, index) =>
      laneOf(mark) === lane ? [index] : [],
    );
    const grouped = groupMarks(
      onLane.map((index) => markPcts[index] ?? 0),
      canvasPx,
      nowPct,
    );
    const groups =
      lane === "axis"
        ? clearOf(
            grouped,
            markers.map((marker) => marker.px),
          )
        : grouped;
    return groups.map((group) => {
      const members = group.members.flatMap(
        (at) => marks[onLane[at] ?? -1] ?? [],
      );
      return {
        px: group.px,
        node: (
          <MarkChip
            key={members[0]?.key}
            lane={lane}
            px={group.px}
            members={members}
          />
        ),
      };
    });
  });
  return (
    <div className="standing-timeline-marks">
      {[...chips, ...markers]
        .sort((a, b) => a.px - b.px)
        .map((placed) => placed.node)}
    </div>
  );
}

export function SidesKey({
  marks,
}: Readonly<{ marks: readonly TimelineMark[] }>) {
  const t = useT();
  const present = new Set(marks.map(laneOf));
  if (present.size === 0) {
    return null;
  }
  return (
    <LaneKey
      entries={LANES.filter((lane) => present.has(lane)).map((lane) => ({
        lane,
        name: t(LANE_NAME[lane]),
        glyph: lane === "axis" ? "meeting" : "email",
      }))}
    />
  );
}

export function LaneKey({
  entries,
}: Readonly<{
  entries: readonly Readonly<{
    lane: Lane;
    name: string;
    glyph?: keyof typeof TIMELINE_ICON;
  }>[];
}>) {
  return (
    <span className="standing-timeline-key">
      {entries.map(({ lane, name, glyph }) => {
        const Glyph = glyph ? TIMELINE_ICON[glyph] : undefined;
        return (
          <span
            key={lane}
            className="standing-timeline-key-item"
            data-side={lane}
          >
            <span className="standing-timeline-key-chip" aria-hidden="true">
              {Glyph && <Glyph />}
            </span>
            {name}
          </span>
        );
      })}
    </span>
  );
}

const LANE_NAME = {
  theirs: "standing.timeline.theirs",
  ours: "standing.timeline.ours",
  axis: "standing.timeline.logged",
} as const satisfies Record<Lane, string>;

// The most rows one card lists; its foot counts the rest.
const CARD_ROWS = 6;
// Past this a chip's count reads "99+", so a crowded year keeps its width.
const COUNT_CAP = 99;

export function MarkChip({
  lane,
  px,
  members,
  spent = false,
  laneName,
  reach,
}: Readonly<{
  lane: Lane;
  px: number;
  members: readonly TimelineMark[];
  spent?: boolean;
  laneName?: string;
  reach?: readonly [number, number];
}>) {
  const plural = usePlural();
  const t = useT();
  const { locale } = useLocale();
  const newest = members.at(-1);
  const content = markCard(
    members,
    { t, plural, locale },
    () => peekRef.current,
  );
  const {
    ref: peekRef,
    props: peekProps,
    panel: peekPanel,
    open: peekOpen,
  } = usePeek<HTMLButtonElement>({ content, pressOpens: true });
  if (!newest || !content) {
    return null;
  }
  const Icon = TIMELINE_ICON[newest.kind];
  const unprepared = members.some((mark) => mark.needsPrep);
  const name = [
    members.length === 1
      ? t("standing.mark.label", { what: newest.what, when: newest.when })
      : content.head,
    lane === "axis" ? undefined : (laneName ?? t(LANE_NAME[lane])),
    unprepared ? t("standing.mark.notPrepared") : undefined,
  ]
    .filter(Boolean)
    .join(", ");
  return (
    <>
      <button
        ref={peekRef}
        type="button"
        className="standing-timeline-mark"
        data-side={lane}
        data-spent={spent || undefined}
        data-prep={unprepared || undefined}
        style={{ left: `${px}px` }}
        aria-label={name}
        aria-haspopup="true"
        aria-expanded={peekOpen}
        {...peekProps}
      >
        <Icon aria-hidden="true" />
        {reach && (
          <span
            className="standing-timeline-hit"
            style={{
              insetInlineStart: `calc(50% - ${reach[0]}px)`,
              insetInlineEnd: `calc(50% - ${reach[1]}px)`,
            }}
          />
        )}
        {members.length > 1 && (
          <span className="standing-timeline-mark-count">
            {members.length > COUNT_CAP
              ? `${formatNumber(COUNT_CAP, locale)}+`
              : formatNumber(members.length, locale)}
          </span>
        )}
      </button>
      {peekPanel}
    </>
  );
}

// The card a chip opens: the mark itself, or a group named by its count and
// span with its newest rows first.
function markCard(
  members: readonly TimelineMark[],
  {
    t,
    plural,
    locale,
  }: Readonly<{
    t: ReturnType<typeof useT>;
    plural: ReturnType<typeof usePlural>;
    locale: ReturnType<typeof useLocale>["locale"];
  }>,
  owner: () => HTMLElement | null,
): PeekContent | undefined {
  const newest = members.at(-1);
  const oldest = members[0];
  if (!newest || !oldest) {
    return undefined;
  }
  return {
    // A lone mark with no subject would name its kind twice.
    headHidden: members.length === 1 && newest.title === newest.what,
    head:
      members.length === 1
        ? newest.what
        : plural("standing.mark.group", members.length, {
            count: formatNumber(members.length, locale),
            range:
              oldest.when === newest.when
                ? newest.when
                : t("standing.mark.range", {
                    from: oldest.when,
                    to: newest.when,
                  }),
          }),
    ...cappedRows([...members].reverse(), owner, (rest) =>
      plural("standing.mark.more", rest, {
        count: formatNumber(rest, locale),
      }),
    ),
  };
}

/** A card's first rows, and a foot naming how many more it leaves out. */
export function cappedRows(
  marks: readonly TimelineMark[],
  owner: () => HTMLElement | null,
  more: (rest: number) => string,
): Pick<PeekContent, "items" | "foot"> {
  const rest = marks.length - CARD_ROWS;
  return {
    items: marks.slice(0, CARD_ROWS).map((mark) => markRow(mark, owner)),
    foot: rest > 0 ? more(rest) : undefined,
  };
}

function markRow(
  mark: TimelineMark,
  owner: () => HTMLElement | null,
): PeekItem {
  const line = [mark.detail, mark.when].filter(Boolean).join(" · ");
  if (!mark.action) {
    return {
      key: mark.key,
      title: mark.title,
      sub: line,
      onOpen: mark.onOpen,
      href: mark.href,
    };
  }
  return {
    key: mark.key,
    title: mark.title,
    sub: (
      <>
        {line}
        <CardAction mark={mark} owner={owner} />
      </>
    ),
    href: mark.onOpen ? mark.href : undefined,
  };
}

// A dated event as a marker: solid behind today, hollow ahead of it, a flag
// for a deal's result. Markers closer than a press target share one, led by
// its most telling event, and its card lists them all. Each row says how far
// from today it stands, which the label on the line cannot.
function EventMarker({
  lead,
  px,
  members,
  today,
  record,
}: Readonly<{
  lead: TimelineEvent;
  px: number;
  members: readonly TimelineEvent[];
  today: number;
  record: string;
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const away = (event: TimelineEvent) =>
    daysAway(event, today, record, locale, plural);
  const others = members.length - 1;
  const rows = others === 0 ? lead.rows : undefined;
  let head = lead.title;
  if (others > 0) {
    head = `${lead.title}, ${plural("standing.timeline.more", others, {
      count: formatNumber(others, locale),
    })}`;
  } else if (rows) {
    head = [lead.title, lead.sub, away(lead)].filter(Boolean).join(" · ");
  }
  const content: PeekContent = {
    head,
    headHidden: others === 0 && !rows,
    items:
      rows ??
      members.map((event) => ({
        key: event.key,
        title: event.title,
        sub: event.sub,
        right: away(event),
        href: event.href,
      })),
  };
  const { ref, props, panel, open } = usePeek<HTMLButtonElement>({
    content,
    pressOpens: true,
  });
  return (
    <>
      <button
        ref={ref}
        type="button"
        className="standing-timeline-marker"
        data-kind={lead.kind}
        data-outcome={lead.outcome}
        style={{ left: `${px}px` }}
        aria-label={
          others === 0 && lead.sub ? `${lead.title}, ${lead.sub}` : head
        }
        aria-haspopup="true"
        aria-expanded={open}
        {...props}
      />
      {panel}
    </>
  );
}

// How far an event stands from today in the record's days: "in 37 days",
// "yesterday", or for a slipped date how late it is.
function daysAway(
  event: TimelineEvent,
  today: number,
  record: string,
  locale: Locale,
  plural: PluralTranslator,
): string {
  const days = activityDaysAway(
    event.at,
    event.precision,
    today,
    record,
    record,
  );
  if (event.kind === "late" && days < 0) {
    return plural("standing.timeline.late", -days, {
      count: formatNumber(-days, locale),
    });
  }
  return formatRelativeDays(days, locale);
}
