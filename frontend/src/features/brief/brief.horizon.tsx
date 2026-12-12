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
import { listFormat } from "../../format/formatters";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { isPinned } from "../../lib/worklistcopyreasons";
import { type CountFigure, pillFigure } from "../../lib/worklistcounts";
import type { Worklist, WorklistItem } from "../../lib/worklisttypes";
import {
  categoryInView,
  DEFAULT_VIEW,
  UPCOMING,
} from "../../lib/worklistviews";
import { identity } from "./brief.focuslink";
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

const STROKE_WORDS: Readonly<Record<Stroke, MessageKey>> = {
  urgent: "brief.horizon.legend.urgent",
  due: "brief.horizon.legend.due",
  planned: "brief.horizon.legend.planned",
  review: "brief.horizon.legend.review",
  rest: "brief.horizon.legend.rest",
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

// A row's part of the summary's partition, as bucketOf sorts it; the server
// sends no row's part. attention/testdata/bucketcases.json holds the two equal.
export function pressureOf(item: WorklistItem): Pressure | undefined {
  if (item.destination === undefined || item.urgent === undefined)
    return undefined;
  if (item.destination !== "today") return "review";
  if (item.urgent) return "urgent";
  if (item.due_group !== undefined)
    return item.due_group === "today" || item.due_group === "overdue"
      ? "due"
      : "planned";
  return item.due_at !== undefined || item.overdue === true ? "due" : "planned";
}

/** A kind of work on the ring, or the rest the summary did not sort. */
type Stroke = Pressure | "rest";

/**
 * The rail's day. The figure is the Today view's, as the drawer the door opens
 * counts it. The ring draws its kinds, most pressing first, then any rest the
 * kinds did not sort. `lit` is the card in hand's stroke on that ring.
 */
type RailDay = Readonly<{
  figure: CountFigure;
  parts: readonly (readonly [Stroke, number])[];
  lit?: Readonly<{ at: number; kind: Pressure }>;
  /** The card in hand's place in the drawer's order, where Home can know it. */
  place?: number;
}>;

/**
 * The day as the rail draws it, or nothing while the Today count is unknown:
 * the drawer states no figure then either. Kinds that sort more than the
 * figure are no breakdown of it, so the ring draws the figure unsorted.
 */
function railDay(
  day: Worklist | undefined,
  lead: WorklistItem | undefined,
): RailDay | undefined {
  if (!day) return undefined;
  const figure = pillFigure(day, "all", DEFAULT_VIEW);
  if (!figure) return undefined;
  const kinds = pressuresOf(day).filter(([, count]) => count > 0);
  const rest = figure.count - kinds.reduce((sum, [, count]) => sum + count, 0);
  if (rest < 0) return { figure, parts: [["rest", figure.count]] };
  if (rest > 0) return { figure, parts: [...kinds, ["rest", rest]] };
  return {
    figure,
    parts: kinds,
    lit: litOf(kinds, day.focus?.items, lead),
    place: placeOf(day, figure, lead),
  };
}

// The drawer ranks the Today items, pins first; Focus ranks them before pins.
// So the Focus cards give the place only when they are every item, ungrouped.
function placeOf(
  day: Worklist,
  figure: CountFigure,
  lead: WorklistItem | undefined,
): number | undefined {
  const focus = day.focus;
  if (!lead || !focus || figure.floor || focus.total !== focus.items.length)
    return undefined;
  const today = focus.items.filter(
    (card) =>
      card.category !== UPCOMING && categoryInView(card.category, DEFAULT_VIEW),
  );
  if (
    today.length !== figure.count ||
    today.some((card) => card.batch !== undefined || isPinned(card))
  )
    return undefined;
  const at = today.findIndex((card) => identity(card) === identity(lead));
  return at < 0 ? undefined : at + 1;
}

// The card in hand's stroke: its kind's first stroke, moved on by the Focus
// cards of that kind ranked above it. The kinds must sort the whole figure.
function litOf(
  kinds: readonly (readonly [Pressure, number])[],
  cards: readonly WorklistItem[] = [],
  lead: WorklistItem | undefined,
): RailDay["lit"] {
  const at = lead
    ? cards.findIndex((card) => identity(card) === identity(lead))
    : -1;
  if (!lead || at < 0) return undefined;
  const kind = pressureOf(lead);
  let from = 0;
  for (const [held, count] of kinds) {
    if (held === kind) {
      const above = cards
        .slice(0, at)
        .filter((card) => pressureOf(card) === kind).length;
      return { at: from + Math.min(above, count - 1), kind };
    }
    from += count;
  }
  return undefined;
}

/** One stroke of the ring: where it starts on the circle and how long it is. */
type Arc = Readonly<{ kind: Stroke; from: number; length: number }>;

function dashed(from: number, span: number, alone: boolean) {
  return { from, length: alone ? RING_C : Math.max(span - SEGMENT_GAP, 0) };
}

/** The ring's strokes, most pressing first from the top, and the lit one. */
function ringOf(rail: RailDay | undefined): { arcs: Arc[]; lead?: Arc } {
  const parts = rail?.parts ?? [];
  const total = parts.reduce((sum, [, count]) => sum + count, 0);
  if (total === 0) return { arcs: [] };
  const step = RING_C / total;
  const arcs: Arc[] = [];
  if (total <= MOST_SEGMENTS) {
    const kinds = parts.flatMap(([kind, count]) =>
      Array<Stroke>(count).fill(kind),
    );
    for (const [index, kind] of kinds.entries())
      arcs.push({ kind, ...dashed(index * step, step, total === 1) });
  } else {
    let from = 0;
    for (const [kind, count] of parts) {
      arcs.push({ kind, ...dashed(from, count * step, parts.length === 1) });
      from += count * step;
    }
  }
  if (!rail?.lit) return { arcs };
  const lead = dashed(rail.lit.at * step, step, total === 1);
  // The lit stroke is wider, so its round caps are trimmed back into the gap,
  // and it is centred on the item it stands for.
  const length = Math.max(lead.length - LIT_TRIM, LIT_LEAST);
  const from = lead.from + (lead.length - length) / 2;
  return { arcs, lead: { kind: rail.lit.kind, from, length } };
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

/** The day's figure as the rail and its dial state it, a floor marked. */
function useTotal(rail: RailDay | undefined): string {
  const { locale } = useLocale();
  if (!rail) return "";
  const { count, floor } = rail.figure;
  return floorFigure(formatNumber(count, locale), floor, count);
}

function Dial({ rail }: Readonly<{ rail: RailDay | undefined }>) {
  const t = useT();
  const { locale } = useLocale();
  const total = useTotal(rail);
  const { arcs, lead } = ringOf(rail);
  // The card in hand's place and kind, as the rail states them; else, every kind.
  const said =
    rail?.lit && rail.place !== undefined
      ? t("brief.horizon.dialItem", {
          place: formatNumber(rail.place, locale),
          total,
          kind: t(STROKE_WORDS[rail.lit.kind]),
        })
      : listFormat(locale, { type: "unit" }).format(
          (rail?.parts ?? []).map(([kind, count]) =>
            t("brief.horizon.dialKind", {
              kind: t(STROKE_WORDS[kind]),
              figure: formatNumber(count, locale),
            }),
          ),
        );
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

function DaySplit({ rail }: Readonly<{ rail: RailDay | undefined }>) {
  const t = useT();
  const { locale } = useLocale();
  const held = rail?.parts ?? [];
  if (held.length === 0) return null;
  return (
    <ul className="hz-split">
      {held.map(([kind, count]) => (
        <li key={kind}>
          <span className={`hz-swatch is-${kind}`} aria-hidden="true" />
          <span>{t(STROKE_WORDS[kind])}</span>
          <span className="t-num">{formatNumber(count, locale)}</span>
        </li>
      ))}
    </ul>
  );
}

/**
 * Where the card in hand stands on the ring, and the day's figure. A failed
 * read, or a count no source can give, says nothing here: the card itself
 * says so, once.
 */
function DayPlace({
  rail,
  waiting,
}: Readonly<{ rail: RailDay | undefined; waiting: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const total = useTotal(rail);
  if (waiting) return <Skeleton width="5rem" height="var(--space-6)" />;
  if (!rail) return null;
  if (rail.figure.count === 0)
    return <p className="hz-place">{t("brief.horizon.empty")}</p>;
  return (
    <p className="t-num hz-place">
      {rail.place !== undefined
        ? t("brief.horizon.place", {
            place: formatNumber(rail.place, locale),
            total,
          })
        : t("brief.horizon.open", { total })}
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
  lead,
  unread,
  changed,
  door,
}: Readonly<{
  day: Worklist | undefined;
  lead?: WorklistItem;
  unread: boolean;
  changed?: DayChange;
  door?: WorklistDoor;
}>) {
  const t = useT();
  const titleId = useId();
  const factsId = useId();
  // The door wakes the dial it counts for while it is pointed at or focused.
  const [awake, setAwake] = useState(false);
  const rail = railDay(day, unread ? undefined : lead);
  return (
    <section
      className="hz-side"
      aria-labelledby={titleId}
      data-awake={awake ? "" : undefined}
      data-empty={rail?.figure.count === 0 ? "" : undefined}
    >
      <Eyebrow as="h2" size="xxsmall" id={titleId} className="hz-side-title">
        {t("brief.horizon.title")}
      </Eyebrow>
      <Dial rail={rail} />
      <div className="hz-side-read">
        <div className="hz-side-facts" id={factsId}>
          <DayPlace rail={rail} waiting={!day && !unread} />
          <DaySplit rail={rail} />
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
  lead,
  unread = false,
  changed,
  door,
  foot,
}: Readonly<{
  day: Worklist | undefined;
  head: ReactNode;
  /** The work in hand. */
  focus: ReactNode;
  /** The card in hand, one of the day's Focus cards. */
  lead?: WorklistItem;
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
            lead={lead}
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
