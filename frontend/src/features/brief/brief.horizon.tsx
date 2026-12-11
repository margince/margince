// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Card } from "../../design-system/atoms";
import { MarginceCoreScene } from "../../design-system/margince-core";
import { formatNumber } from "../../format/format";
import { type PluralBase, useLocale, usePlural, useT } from "../../i18n";
import type { Worklist } from "../../lib/worklisttypes";
import "./brief.horizon.css";

// The ring is one segment per open item, up to a dozen, shaded by how pressing
// each is. Past a dozen each segment stands for a share of the day.
const RING_R = 96;
const RING_C = 2 * Math.PI * RING_R;
const MOST_SEGMENTS = 12;
// The round caps reach past each dash, so the gap holds a stroke width more.
// That leaves a hairline between segments, as the design draws the ring.
const SEGMENT_GAP = 10;

type Pressure = "urgent" | "due" | "planned";

const PRESSURE_WORDS: Readonly<Record<Pressure, PluralBase>> = {
  urgent: "brief.horizon.urgent",
  due: "brief.horizon.due",
  planned: "brief.horizon.planned",
};

function pressuresOf(day: Worklist | undefined): [Pressure, number][] {
  const buckets = day?.summary.buckets;
  if (!buckets) return [];
  return [
    ["urgent", buckets.urgent],
    ["due", buckets.due_today],
    ["planned", buckets.planned],
  ];
}

function segmentsOf(day: Worklist | undefined): Pressure[] {
  const parts = pressuresOf(day);
  const total = parts.reduce((sum, [, count]) => sum + count, 0);
  const shown = Math.min(total, MOST_SEGMENTS);
  return Array.from({ length: shown }, (_, index) => {
    // Each segment takes the kind found at its middle, so shares stay fair.
    let at = ((index + 0.5) / shown) * total;
    for (const [kind, count] of parts) {
      if (at < count) return kind;
      at -= count;
    }
    return "planned";
  });
}

function Dial({ day }: Readonly<{ day: Worklist | undefined }>) {
  const segments = segmentsOf(day);
  const step = RING_C / Math.max(segments.length, 1);
  const length = segments.length > 1 ? step - SEGMENT_GAP : RING_C;
  return (
    <span className="hz-dial">
      <svg className="hz-ring" viewBox="0 0 220 220" aria-hidden="true">
        <circle className="hz-ring-halo" cx="110" cy="110" r={RING_R - 12} />
        {segments.length === 0 && (
          <circle className="hz-ring-track" cx="110" cy="110" r={RING_R} />
        )}
        {segments.map((kind, index) => (
          <circle
            // biome-ignore lint/suspicious/noArrayIndexKey: a segment is its place on the ring
            key={index}
            className={`hz-ring-seg is-${kind}`}
            cx="110"
            cy="110"
            r={RING_R}
            strokeDasharray={`${length} ${RING_C - length}`}
            strokeDashoffset={-index * step}
          />
        ))}
      </svg>
      <MarginceCoreScene size="md" className="hz-core" />
    </span>
  );
}

/** The count under the orb is the button's accessible name. */
function DayOrb({
  day,
  figure,
  onOpen,
}: Readonly<{
  day: Worklist | undefined;
  figure?: string;
  onOpen?: () => void;
}>) {
  const t = useT();
  const count = figure && <span className="hz-figure">{figure}</span>;
  if (!onOpen) {
    return (
      <div className="hz-orb">
        <Dial day={day} />
        {count}
      </div>
    );
  }
  return (
    <button
      type="button"
      className="hz-orb"
      onClick={onOpen}
      aria-label={figure ? undefined : t("brief.horizon.orb")}
    >
      <Dial day={day} />
      {count}
    </button>
  );
}

function DaySplit({ day }: Readonly<{ day: Worklist | undefined }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const held = pressuresOf(day).filter(([, count]) => count > 0);
  if (held.length === 0) return null;
  return (
    <ul className="t-caption hz-split">
      {held.map(([kind, count]) => (
        <li key={kind}>
          <span className={`hz-swatch is-${kind}`} aria-hidden="true" />
          {plural(PRESSURE_WORDS[kind], count, {
            count: formatNumber(count, locale),
          })}
        </li>
      ))}
    </ul>
  );
}

/**
 * Home's top card: the greeting and the work in hand, beside the orb ringed
 * by what the day holds. The day's meetings run along its foot.
 */
export function HorizonCard({
  day,
  onOrb,
  head,
  focus,
  figure,
  foot,
}: Readonly<{
  day: Worklist | undefined;
  /** Opens the day's whole list from the orb. */
  onOrb?: () => void;
  head: ReactNode;
  /** The work in hand. */
  focus: ReactNode;
  /** What the ring stands for, in words. */
  figure?: string;
  /** The day's meetings, on one line. */
  foot?: ReactNode;
}>) {
  return (
    <Card as="div" className="hz-card">
      <div className="hz-body">
        <div className="hz-main">
          <div className="hz-greet">{head}</div>
          <div className="hz-focus">{focus}</div>
        </div>
        <div className="hz-side">
          <DayOrb day={day} figure={figure} onOpen={onOrb} />
          <DaySplit day={day} />
        </div>
        {foot && <div className="hz-foot">{foot}</div>}
      </div>
    </Card>
  );
}
