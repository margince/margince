// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight } from "lucide-react";
import { type ReactNode, useId, useRef, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Button, Card, Skeleton } from "../../design-system/atoms";
import { Eyebrow } from "../../design-system/eyebrow";
import { usePointerLight } from "../../design-system/focuscard.motion";
import { MarginceCoreScene } from "../../design-system/margince-core";
import { useDetailTooltip } from "../../design-system/tooltip";
import { floorFigure } from "../../format/figure";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { pillFigure } from "../../lib/worklistcounts";
import type { Worklist } from "../../lib/worklisttypes";
import { categoryInView, DEFAULT_VIEW } from "../../lib/worklistviews";
import { WORKLIST_DRAWER_ID } from "./brief.queue";
import "../../design-system/focuscard.css";
import "../../design-system/focuscard.motion.css";
import "./brief.horizon.css";

// Up to a dozen open items the ring draws one segment each. Past that, each
// kind of work is one arc as long as its share, so no item goes unmarked.
const RING_R = 96;
const RING_C = 2 * Math.PI * RING_R;
const MOST_SEGMENTS = 12;
// The round caps reach past each dash, so the gap holds a stroke width more.
// That leaves a hairline between segments, as the design draws the ring.
const SEGMENT_GAP = 10;
const LIT_TRIM = 6;
// Past a few dozen items a segment is shorter than its caps; the lit one still
// reads as a stroke.
const LIT_LEAST = 18;

type Pressure = "urgent" | "due" | "planned" | "review";

const PRESSURE_WORDS: Readonly<Record<Pressure, MessageKey>> = {
  urgent: "brief.horizon.legend.urgent",
  due: "brief.horizon.legend.due",
  planned: "brief.horizon.legend.planned",
  review: "brief.horizon.legend.review",
};

// Review rows are judgements and system work, held by the Decisions and System
// views. The door's Today view counts them only if it holds those kinds.
const TODAY_HOLDS_REVIEW =
  categoryInView("decisions", DEFAULT_VIEW) ||
  categoryInView("system", DEFAULT_VIEW);

function pressuresOf(day: Worklist | undefined): [Pressure, number][] {
  const buckets = day?.summary.buckets;
  if (!buckets) return [];
  const today: [Pressure, number][] = [
    ["urgent", buckets.urgent],
    ["due", buckets.due_today],
    ["planned", buckets.planned],
  ];
  return TODAY_HOLDS_REVIEW ? [...today, ["review", buckets.review]] : today;
}

/**
 * The day's one figure, as the list the door opens counts it: the kinds its
 * Today view holds. The ring, the kinds under it and the place's "of N" all
 * count from it. A server that sends no kinds has no review count to subtract.
 */
export function dayFigure(
  day: Worklist | undefined,
): Readonly<{ count: number; floor: boolean }> | undefined {
  if (!day) return undefined;
  const count = day.summary.buckets
    ? pressuresOf(day).reduce((sum, [, held]) => sum + held, 0)
    : day.summary.total;
  return {
    count,
    floor: pillFigure(day, "all", DEFAULT_VIEW)?.floor === true,
  };
}

/** One stroke of the ring: where it starts on the circle and how long it is. */
type Arc = Readonly<{ kind: Pressure; from: number; length: number }>;

function dashed(from: number, span: number, alone: boolean) {
  return { from, length: alone ? RING_C : Math.max(span - SEGMENT_GAP, 0) };
}

/** The ring's strokes, most pressing first from the top, and the lead's place on it. */
export function ringOf(
  day: Worklist | undefined,
  place: number | undefined,
): { arcs: Arc[]; lead?: Arc } {
  const parts = pressuresOf(day).filter(([, count]) => count > 0);
  const total = parts.reduce((sum, [, count]) => sum + count, 0);
  if (total === 0) return { arcs: [] };
  const step = RING_C / total;
  const kinds = parts.flatMap(([kind, count]) =>
    Array<Pressure>(count).fill(kind),
  );
  const kindAt = (index: number): Pressure => kinds[index] ?? "planned";
  const arcs: Arc[] = [];
  if (total <= MOST_SEGMENTS) {
    for (const [index, kind] of kinds.entries())
      arcs.push({ kind, ...dashed(index * step, step, total === 1) });
  } else {
    let from = 0;
    for (const [kind, count] of parts) {
      arcs.push({ kind, ...dashed(from, count * step, parts.length === 1) });
      from += count * step;
    }
  }
  if (place === undefined || place < 1 || place > total) return { arcs };
  const at = place - 1;
  const lead = dashed(at * step, step, total === 1);
  // The lit stroke is wider, so its round caps are trimmed back into the gap,
  // and it is centred on the item it stands for.
  const length = Math.max(lead.length - LIT_TRIM, LIT_LEAST);
  const from = lead.from + (lead.length - length) / 2;
  return { arcs, lead: { kind: kindAt(at), from, length } };
}

function RingStroke({
  arc,
  className,
}: Readonly<{ arc: Arc; className: string }>) {
  return (
    <circle
      className={className}
      cx="110"
      cy="110"
      r={RING_R}
      strokeDasharray={`${arc.length} ${RING_C - arc.length}`}
      strokeDashoffset={-arc.from}
    />
  );
}

function Dial({
  day,
  place,
}: Readonly<{ day: Worklist | undefined; place?: number }>) {
  const t = useT();
  const { locale } = useLocale();
  const { arcs, lead } = ringOf(day, place);
  const figure = dayFigure(day);
  // The lit stroke says which item is in hand and what kind it is, in words.
  const said =
    lead && place !== undefined && figure
      ? t("brief.horizon.dialItem", {
          place: formatNumber(place, locale),
          total: formatNumber(figure.count, locale),
          kind: t(PRESSURE_WORDS[lead.kind]),
        })
      : "";
  const { ref, trigger, tip } = useDetailTooltip<HTMLSpanElement>(said);
  // The label names the dial, so the tip adds no description.
  const { "aria-describedby": _spoken, ...onHover } = trigger;
  const ring = (
    <>
      <svg className="hz-ring" viewBox="0 0 220 220" aria-hidden="true">
        <circle className="hz-ring-halo" cx="110" cy="110" r={RING_R - 12} />
        {arcs.length === 0 && (
          <circle className="hz-ring-track" cx="110" cy="110" r={RING_R} />
        )}
        {arcs.map((arc) => (
          <RingStroke
            key={arc.from}
            arc={arc}
            className={`hz-ring-seg is-${arc.kind}`}
          />
        ))}
        {lead && (
          <RingStroke arc={lead} className={`hz-ring-lit is-${lead.kind}`} />
        )}
      </svg>
      <MarginceCoreScene size="md" className="hz-core" />
    </>
  );
  if (!said) return <span className="hz-dial">{ring}</span>;
  return (
    <span
      ref={ref}
      {...onHover}
      role="img"
      aria-label={said}
      className="hz-dial"
    >
      {ring}
      {tip}
    </span>
  );
}

function DaySplit({ day }: Readonly<{ day: Worklist | undefined }>) {
  const t = useT();
  const { locale } = useLocale();
  const held = pressuresOf(day).filter(([, count]) => count > 0);
  if (held.length === 0) return null;
  return (
    <ul className="hz-split">
      {held.map(([kind, count]) => (
        <li key={kind}>
          <span className={`hz-swatch is-${kind}`} aria-hidden="true" />
          <span>{t(PRESSURE_WORDS[kind])}</span>
          <span className="t-num">{formatNumber(count, locale)}</span>
        </li>
      ))}
    </ul>
  );
}

/**
 * Where the card in hand stands in the day. A failed read says nothing here:
 * the card itself says it failed, once.
 */
function DayPlace({
  day,
  place,
  unread,
}: Readonly<{ day: Worklist | undefined; place?: number; unread: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  if (unread) return null;
  const figure = dayFigure(day);
  if (!figure) return <Skeleton width="5rem" height="var(--space-6)" />;
  if (figure.count === 0)
    return <p className="hz-place">{t("brief.horizon.empty")}</p>;
  const total = floorFigure(
    formatNumber(figure.count, locale),
    figure.floor,
    figure.count,
  );
  return (
    <p className="t-num hz-place">
      {place === undefined
        ? t("brief.horizon.open", { total })
        : t("brief.horizon.place", {
            place: formatNumber(place, locale),
            total,
          })}
    </p>
  );
}

/** What moved since the overnight run, and the door to those rows. */
function DayChanged({ changed }: Readonly<{ changed?: DayChange }>) {
  const { locale } = useLocale();
  const plural = usePlural();
  if (!changed) return null;
  return (
    <AppLink className="entity-link t-caption hz-changed" href={changed.href}>
      {plural("brief.horizon.changed", changed.count, {
        count: formatNumber(changed.count, locale),
      })}
    </AppLink>
  );
}

type DayChange = Readonly<{ count: number; href: string }>;

/** The Worklist drawer's one way in from Home, and the words for each state. */
export type WorklistDoor = Readonly<{ open: boolean; onToggle: () => void }>;

/**
 * The day in one column beside the work. The ring shows what it holds, with the
 * card in hand lit; under it stand its place, the kinds of work and the door.
 */
function DayRail({
  day,
  place,
  unread,
  changed,
  door,
}: Readonly<{
  day: Worklist | undefined;
  place?: number;
  unread: boolean;
  changed?: DayChange;
  door?: WorklistDoor;
}>) {
  const t = useT();
  const titleId = useId();
  const factsId = useId();
  // The door wakes the dial it counts for while it is pointed at or focused.
  const [awake, setAwake] = useState(false);
  return (
    <section
      className="hz-side"
      aria-labelledby={titleId}
      data-awake={awake ? "" : undefined}
      data-empty={dayFigure(day)?.count === 0 ? "" : undefined}
    >
      <Eyebrow as="h2" size="xxsmall" id={titleId} className="hz-side-title">
        {t("brief.horizon.title")}
      </Eyebrow>
      <Dial day={day} place={unread ? undefined : place} />
      <div className="hz-side-read">
        <div className="hz-side-facts" id={factsId}>
          <DayPlace day={day} place={place} unread={unread} />
          <DaySplit day={day} />
          <DayChanged changed={changed} />
        </div>
        {door && (
          <Button
            variant="link"
            align="start"
            className="hz-door"
            aria-expanded={door.open}
            aria-controls={WORKLIST_DRAWER_ID}
            aria-describedby={factsId}
            onClick={door.onToggle}
            onPointerEnter={() => setAwake(true)}
            onPointerLeave={() => setAwake(false)}
            onFocus={() => setAwake(true)}
            onBlur={() => setAwake(false)}
          >
            {t(door.open ? "brief.queue.hide" : "brief.queue.show")}
            <ArrowRight aria-hidden="true" />
          </Button>
        )}
      </div>
    </section>
  );
}

/**
 * Home's top card: the greeting and the work in hand, beside the day's rail.
 * It wears the Focus card's light in the agent's indigo, because the agent
 * wrote it; the day's meetings run along its foot.
 */
export function HorizonCard({
  day,
  head,
  focus,
  place,
  unread = false,
  changed,
  door,
  foot,
}: Readonly<{
  day: Worklist | undefined;
  head: ReactNode;
  /** The work in hand. */
  focus: ReactNode;
  /** The card in hand's place in the day, counted from one. */
  place?: number;
  /** The day's read failed, so no count can be given. */
  unread?: boolean;
  /** How many rows moved since the overnight run, and where they are. */
  changed?: DayChange;
  door?: WorklistDoor;
  /** The day's meetings, on one line. */
  foot?: ReactNode;
}>) {
  const card = useRef<HTMLDivElement>(null);
  const light = useRef<HTMLSpanElement>(null);
  usePointerLight(card, light);
  return (
    <div ref={card} className="focus-card hz-card" data-light="ai">
      <Card as="div" className="focus-card-pane hz-pane">
        <div className="hz-body">
          <div className="hz-main">
            <div className="hz-greet">{head}</div>
            <div className="hz-focus">{focus}</div>
          </div>
          <DayRail
            day={day}
            place={place}
            unread={unread}
            changed={changed}
            door={door}
          />
          {foot && <div className="hz-foot">{foot}</div>}
        </div>
      </Card>
      <span ref={light} className="focus-card-light" aria-hidden="true" />
    </div>
  );
}
