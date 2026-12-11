// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight } from "lucide-react";
import type { ReactNode } from "react";
import { Button, Card } from "../../design-system/atoms";
import { MarginceCoreScene } from "../../design-system/margince-core";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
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

/** The kind each segment stands for, in the order the day is worked. */
function segmentsOf(day: Worklist | undefined): Pressure[] {
  const buckets = day?.summary.buckets;
  if (!buckets) return [];
  const parts: readonly [Pressure, number][] = [
    ["urgent", buckets.urgent],
    ["due", buckets.due_today],
    ["planned", buckets.planned],
  ];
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

/** The orb inside a ring of the day's open work; pressed, it opens that work. */
function DayOrb({
  day,
  onOpen,
}: Readonly<{ day: Worklist | undefined; onOpen?: () => void }>) {
  const t = useT();
  const segments = segmentsOf(day);
  const step = RING_C / Math.max(segments.length, 1);
  const length = segments.length > 1 ? step - SEGMENT_GAP : RING_C;
  return (
    <button
      type="button"
      className="hz-orb"
      onClick={onOpen}
      disabled={!onOpen}
      aria-label={t("brief.horizon.orb")}
    >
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
    </button>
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
  more,
  figure,
  foot,
}: Readonly<{
  day: Worklist | undefined;
  /** Opens the day's whole list from the orb. */
  onOrb?: () => void;
  /** The greeting, its facts and the day in one sentence. */
  head: ReactNode;
  /** The work in hand. */
  focus: ReactNode;
  /** Names the way to the rest of the day's work, under the work in hand. */
  more?: string;
  /** What the ring stands for, in words. */
  figure?: ReactNode;
  /** The day's meetings, on one line. */
  foot?: ReactNode;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const buckets = day?.summary.buckets;
  return (
    <Card as="div" className="hz-card">
      <div className="hz-main">
        <div className="hz-greet">{head}</div>
        <div className="hz-focus">{focus}</div>
        {more && onOrb && (
          <div className="hz-more">
            <Button variant="link" align="start" onClick={onOrb}>
              {more}
              <ArrowRight aria-hidden />
            </Button>
          </div>
        )}
      </div>
      <div className="hz-side">
        <DayOrb day={day} onOpen={onOrb} />
        {figure &&
          (onOrb ? (
            <Button
              variant="link"
              align="start"
              className="hz-figure"
              onClick={onOrb}
            >
              {figure}
            </Button>
          ) : (
            <p className="hz-figure">{figure}</p>
          ))}
        {buckets && segmentsOf(day).length > 0 && (
          <p className="t-caption hz-split">
            {t("brief.horizon.split", {
              urgent: formatNumber(buckets.urgent, locale),
              due: formatNumber(buckets.due_today, locale),
              planned: formatNumber(buckets.planned, locale),
            })}
          </p>
        )}
      </div>
      {foot && <div className="hz-foot">{foot}</div>}
    </Card>
  );
}
