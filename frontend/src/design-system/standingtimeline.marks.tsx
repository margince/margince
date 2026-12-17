// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { activityDaysAway } from "../format/activitywhen";
import { formatNumber } from "../format/format";
import { relativeTimeFormat } from "../format/formatters";
import {
  type Locale,
  type PluralTranslator,
  useLocale,
  usePlural,
  useT,
} from "../i18n";
import { type PeekContent, type PeekItem, usePeek } from "./peek";
import type {
  TimelineEvent,
  TimelineMark,
  TimelineMarkTone,
} from "./standingtimeline";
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

export type ChipSpot = Readonly<{
  lane: Lane;
  px: number;
  // Indices into the marks, oldest first.
  members: readonly number[];
}>;

/**
 * Where the chips stand. Each lane is grouped on its own, so a busy side never
 * swallows the other. The axis lane steps aside for the markers at `markerPx`.
 */
export function chipSpots(
  marks: readonly TimelineMark[],
  markPcts: readonly number[],
  markerPx: readonly number[],
  canvasPx: number,
  nowPct: number,
): ChipSpot[] {
  return LANES.flatMap((lane) => {
    const onLane = marks.flatMap((mark, index) =>
      laneOf(mark) === lane ? [index] : [],
    );
    const grouped = groupMarks(
      onLane.map((index) => markPcts[index] ?? 0),
      canvasPx,
      nowPct,
    );
    const groups = lane === "axis" ? clearOf(grouped, markerPx) : grouped;
    return groups.map((group) => ({
      lane,
      px: group.px,
      members: group.members.map((at) => onLane[at] ?? -1),
    }));
  });
}

/**
 * The line's controls in time order, so Tab walks the line as it reads. Logged
 * items are chips, as `chipSpots` places them. A dated event no chip stands
 * for is a marker on the axis. `countMarkers` writes the size of a shared
 * marker on it, as a chip does.
 */
export function TimelineControls({
  marks,
  chips,
  events,
  spots,
  today,
  record,
  countMarkers = false,
}: Readonly<{
  marks: readonly TimelineMark[];
  chips: readonly ChipSpot[];
  events: readonly TimelineEvent[];
  spots: readonly MarkerSpot[];
  // The read instant and the record zone, which count an event's days away.
  today: number;
  record: string;
  countMarkers?: boolean;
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
                counted={countMarkers}
              />
            ),
          },
        ]
      : [];
  });
  const placedChips = chips.map(({ lane, px, members }): Placed => {
    const held = members.flatMap((index) => marks[index] ?? []);
    return {
      px,
      node: <MarkChip key={held[0]?.key} lane={lane} px={px} members={held} />,
    };
  });
  return (
    <div className="standing-timeline-marks">
      {[...placedChips, ...markers]
        .sort((a, b) => a.px - b.px)
        .map((placed) => placed.node)}
    </div>
  );
}

/** Which lane is whose, one entry per lane the record has a mark on: a small
 *  chip of the shape its marks take, filled on a stem down for what came in,
 *  hollow on a stem up for what went out, and hollow on the line for the rest.
 *  Each tone a mark's state takes adds its own entry, named by that state. */
export function SidesKey({
  marks,
  axisName,
  bookedName,
}: Readonly<{
  marks: readonly TimelineMark[];
  axisName?: string;
  // The entry for the hollow ring of a date still ahead; absent, none.
  bookedName?: string;
}>) {
  const t = useT();
  const present = new Set(marks.map(laneOf));
  if (present.size === 0) {
    return null;
  }
  const toned = new Map<TimelineMarkTone, [TimelineMark, string]>();
  for (const mark of marks) {
    const state = mark.state;
    if (state?.tone && !toned.has(state.tone)) {
      toned.set(state.tone, [mark, state.word]);
    }
  }
  return (
    <span className="standing-timeline-key">
      {LANES.filter((lane) => present.has(lane)).map((lane) => (
        <KeyItem
          key={lane}
          lane={lane}
          kind={lane === "axis" ? "meeting" : "email"}
          name={lane === "axis" && axisName ? axisName : t(LANE_NAME[lane])}
        />
      ))}
      {bookedName && (
        <span className="standing-timeline-key-item" data-side="ahead">
          <span className="standing-timeline-key-chip" aria-hidden="true" />
          {bookedName}
        </span>
      )}
      {[...toned].map(([tone, [mark, word]]) => (
        <KeyItem
          key={tone}
          lane={laneOf(mark)}
          tone={tone}
          kind={mark.kind}
          name={word}
        />
      ))}
    </span>
  );
}

function KeyItem({
  lane,
  tone,
  kind,
  name,
}: Readonly<{
  lane: Lane;
  tone?: TimelineMarkTone;
  kind: TimelineMark["kind"];
  name: string;
}>) {
  const Glyph = TIMELINE_ICON[kind];
  return (
    <span
      className="standing-timeline-key-item"
      data-side={lane}
      data-tone={tone}
    >
      <span className="standing-timeline-key-chip" aria-hidden="true">
        <Glyph />
      </span>
      {name}
    </span>
  );
}

const LANE_NAME = {
  theirs: "standing.timeline.theirs",
  ours: "standing.timeline.ours",
  axis: "standing.timeline.logged",
} as const satisfies Record<Lane, string>;

// The most rows one card lists; the rest are named and left to History.
const CARD_ROWS = 6;
// Past this a chip's count reads "99+", so a crowded year keeps its width.
const COUNT_CAP = 99;

function MarkChip({
  lane,
  px,
  members,
}: Readonly<{ lane: Lane; px: number; members: readonly TimelineMark[] }>) {
  const plural = usePlural();
  const t = useT();
  const { locale } = useLocale();
  const newest = members.at(-1);
  const content = markCard(members, { t, plural, locale });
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
  // A shared chip names the states of its marks, so a no-show among held
  // meetings is still heard.
  const states = [
    ...new Set(members.flatMap((mark) => mark.state?.word ?? [])),
  ];
  const name = [
    members.length === 1
      ? t("standing.mark.label", { what: newest.what, when: newest.when })
      : content.head,
    ...states,
  ].join(", ");
  const { tone, part } = chipTone(members);
  return (
    <>
      <button
        ref={peekRef}
        type="button"
        className="standing-timeline-mark"
        data-side={lane}
        data-tone={tone}
        data-tone-part={part}
        style={{ left: `${px}px` }}
        aria-label={lane === "axis" ? name : `${name}, ${t(LANE_NAME[lane])}`}
        aria-haspopup="true"
        aria-expanded={peekOpen}
        {...peekProps}
      >
        <Icon aria-hidden="true" />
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

// A chip is toned when every mark in it shares a tone. A shared chip whose
// marks differ takes the edge of the most telling tone among them.
function chipTone(members: readonly TimelineMark[]): Readonly<{
  tone?: TimelineMarkTone;
  part?: TimelineMarkTone;
}> {
  const tones = new Set(members.map((mark) => mark.state?.tone));
  const [only] = tones;
  if (tones.size === 1) {
    return { tone: only };
  }
  return { part: TONES_BY_WEIGHT.find((tone) => tones.has(tone)) };
}

const TONES_BY_WEIGHT: readonly TimelineMarkTone[] = ["warning", "muted"];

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
    items: [...members].reverse().slice(0, CARD_ROWS).map(markRow),
    foot:
      members.length > CARD_ROWS
        ? plural("standing.mark.more", members.length - CARD_ROWS, {
            count: formatNumber(members.length - CARD_ROWS, locale),
          })
        : undefined,
  };
}

function markRow(mark: TimelineMark): PeekItem {
  return {
    key: mark.key,
    title: mark.title,
    sub: [mark.state?.word, mark.detail, mark.when].filter(Boolean).join(" · "),
    onOpen: mark.onOpen,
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
  counted,
}: Readonly<{
  lead: TimelineEvent;
  px: number;
  members: readonly TimelineEvent[];
  today: number;
  record: string;
  // Whether a marker standing for several events writes how many.
  counted: boolean;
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
        data-counted={counted && others > 0 ? "" : undefined}
        style={{ left: `${px}px` }}
        aria-label={
          others === 0 && lead.sub ? `${lead.title}, ${lead.sub}` : head
        }
        aria-haspopup="true"
        aria-expanded={open}
        {...props}
      >
        {counted && others > 0 && (
          <span className="standing-timeline-mark-count">
            {formatNumber(members.length, locale)}
          </span>
        )}
      </button>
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
  return relativeTimeFormat(locale, { numeric: "auto" }).format(days, "day");
}
