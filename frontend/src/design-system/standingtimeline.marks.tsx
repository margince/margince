// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";
import { type PeekContent, type PeekItem, usePeek } from "./peek";
import type { TimelineEvent, TimelineMark } from "./standingtimeline";
import { clusterEvents, groupMarks, MARK_PX } from "./standingtimeline.layout";
import { TIMELINE_ICON } from "./timelineentry";

// The marks' and markers' own layers, beside the canvas rather than inside
// it. The canvas is drawn for the eye and hidden from assistive technology;
// a chip or a marker is a control a reader must be able to reach.

type Side = "theirs" | "ours";

const SIDES: readonly Side[] = ["theirs", "ours"];

// A mark nobody's side is known for (a note, a meeting held) is ours to have
// logged, so it sits on our lane.
export const sideOf = (mark: TimelineMark): Side =>
  mark.side === "theirs" ? "theirs" : "ours";

type Placed = Readonly<{ px: number; node: ReactNode }>;

/**
 * The line's controls in time order, so Tab walks the line as it reads: the
 * logged items as chips, theirs on the lane above the axis and ours below, each
 * lane grouped on its own so a busy side never swallows the other; and the
 * dated events no chip stands for, as markers on the axis.
 */
export function TimelineControls({
  marks,
  markPcts,
  events,
  eventPcts,
  canvasPx,
  nowPct,
}: Readonly<{
  marks: readonly TimelineMark[];
  markPcts: readonly number[];
  events: readonly TimelineEvent[];
  eventPcts: readonly number[];
  canvasPx: number;
  nowPct: number;
}>) {
  const chips = SIDES.flatMap((side): Placed[] => {
    const onSide = marks.flatMap((mark, index) =>
      sideOf(mark) === side ? [index] : [],
    );
    const groups = groupMarks(
      onSide.map((index) => markPcts[index] ?? 0),
      canvasPx,
      nowPct,
    );
    return groups.map((group) => {
      const members = group.members.flatMap(
        (at) => marks[onSide[at] ?? -1] ?? [],
      );
      return {
        px: group.px,
        node: (
          <MarkChip
            key={members[0]?.key}
            side={side}
            px={group.px}
            members={members}
          />
        ),
      };
    });
  });
  const clusters = clusterEvents(
    events.map((event, index) => ({
      pct: eventPcts[index] ?? 0,
      kind: event.kind,
      decided: event.outcome !== undefined,
    })),
    canvasPx,
  );
  const markers = clusters.flatMap(({ lead, members }): Placed[] => {
    const event = events[lead];
    // A marker at either end of the axis stays whole on the canvas.
    const px = Math.min(
      Math.max(((eventPcts[lead] ?? 0) / 100) * canvasPx, MARK_PX / 2),
      canvasPx - MARK_PX / 2,
    );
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
              />
            ),
          },
        ]
      : [];
  });
  return (
    <div className="standing-timeline-marks">
      {[...chips, ...markers]
        .sort((a, b) => a.px - b.px)
        .map((placed) => placed.node)}
    </div>
  );
}

/** Which lane is whose, shown only while the line holds a chip: each side
 *  as a small chip of the shape its marks take, filled on a stem down for
 *  theirs and hollow on a stem up for ours, so the key reads as the marks do. */
export function SidesKey({ marks }: Readonly<{ marks: readonly TimelineMark[] }>) {
  const t = useT();
  if (marks.length === 0) {
    return null;
  }
  const Glyph = TIMELINE_ICON.email;
  return (
    <span className="standing-timeline-key">
      {SIDES.map((side) => (
        <span key={side} className="standing-timeline-key-item" data-side={side}>
          <span className="standing-timeline-key-chip" aria-hidden="true">
            <Glyph />
          </span>
          {t(`standing.timeline.${side}`)}
        </span>
      ))}
    </span>
  );
}

// The most rows one card lists; the rest are named and left to History.
const CARD_ROWS = 6;

function MarkChip({
  side,
  px,
  members,
}: Readonly<{ side: Side; px: number; members: readonly TimelineMark[] }>) {
  const plural = usePlural();
  const t = useT();
  const { locale } = useLocale();
  const newest = members.at(-1);
  const oldest = members[0];
  const content: PeekContent | undefined =
    newest && oldest
      ? {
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
        }
      : undefined;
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
  const name =
    members.length === 1
      ? t("standing.mark.label", { what: newest.what, when: newest.when })
      : content.head;
  return (
    <>
      <button
        ref={peekRef}
        type="button"
        className="standing-timeline-mark"
        data-side={side}
        style={{ left: `${px}px` }}
        aria-label={`${name}, ${t(`standing.timeline.${side}`)}`}
        aria-haspopup="true"
        aria-expanded={peekOpen}
        {...peekProps}
      >
        <Icon aria-hidden="true" />
        {members.length > 1 && (
          <span className="standing-timeline-mark-count">
            {formatNumber(members.length, locale)}
          </span>
        )}
      </button>
      {peekPanel}
    </>
  );
}

function markRow(mark: TimelineMark): PeekItem {
  return {
    key: mark.key,
    title: mark.title,
    sub: [mark.detail, mark.when].filter(Boolean).join(" · "),
    onOpen: mark.onOpen,
  };
}

// A dated event as a marker: solid behind today, hollow ahead of it, a flag
// for a deal's result. Markers closer than a press target share one, led by
// its most telling event, and its card lists them all.
function EventMarker({
  lead,
  px,
  members,
}: Readonly<{
  lead: TimelineEvent;
  px: number;
  members: readonly TimelineEvent[];
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const others = members.length - 1;
  const head =
    others > 0
      ? `${lead.title}, ${plural("standing.timeline.more", others, {
          count: formatNumber(others, locale),
        })}`
      : lead.title;
  const content: PeekContent = {
    head,
    headHidden: others === 0,
    items: members.map((event) => ({
      key: event.key,
      title: event.title,
      sub: event.sub,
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
