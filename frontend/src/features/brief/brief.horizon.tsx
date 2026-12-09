// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Card } from "../../design-system/atoms";
import { MarginceCoreScene } from "../../design-system/margince-core";
import type { Worklist } from "../../lib/worklisttypes";
import "./brief.horizon.css";

// The ring is drawn as arcs of one circle, a gap between each, so the share
// each kind of work takes reads at a glance.
const RING_R = 47;
const GAP = 1.6;

type Arc = Readonly<{
  kind: "urgent" | "due" | "planned";
  share: number;
  /** Where the arc starts, as a share of the ring already drawn. */
  from: number;
}>;

/** The day's open work by how pressing it is, as shares of the whole. */
function arcsOf(day: Worklist | undefined): Arc[] {
  const buckets = day?.summary.buckets;
  if (!buckets) return [];
  const parts = [
    { kind: "urgent", count: buckets.urgent },
    { kind: "due", count: buckets.due_today },
    { kind: "planned", count: buckets.planned },
  ] as const;
  const total = parts.reduce((sum, part) => sum + part.count, 0);
  if (total === 0) return [];
  const shown = parts.filter((part) => part.count > 0);
  return shown.map((part, index) => ({
    kind: part.kind,
    share: part.count / total,
    from:
      shown.slice(0, index).reduce((sum, before) => sum + before.count, 0) /
      total,
  }));
}

/** The orb inside a ring split by the day's urgent, due and planned work. */
function DayOrb({ day }: Readonly<{ day: Worklist | undefined }>) {
  const arcs = arcsOf(day);
  return (
    <div className="hz-orb">
      <svg className="hz-ring" viewBox="0 0 100 100" aria-hidden="true">
        <circle
          className="hz-ring-track"
          cx="50"
          cy="50"
          r={RING_R}
          pathLength="100"
        />
        {arcs.map((arc) => {
          const length = Math.max(
            0.5,
            arc.share * 100 - (arcs.length > 1 ? GAP : 0),
          );
          return (
            <circle
              key={arc.kind}
              className={`hz-ring-arc is-${arc.kind}`}
              cx="50"
              cy="50"
              r={RING_R}
              pathLength="100"
              strokeDasharray={`${length} ${100 - length}`}
              strokeDashoffset={-arc.from * 100}
            />
          );
        })}
      </svg>
      <MarginceCoreScene size="md" className="hz-core" />
    </div>
  );
}

/**
 * Home's top card: the greeting and the work in hand, beside the orb ringed
 * by what the day holds. The day's meetings run along its foot.
 */
export function HorizonCard({
  day,
  head,
  focus,
  figure,
  foot,
}: Readonly<{
  day: Worklist | undefined;
  /** The greeting, its facts and the day in one sentence. */
  head: ReactNode;
  /** The work in hand. */
  focus: ReactNode;
  /** What the ring stands for, in words. */
  figure?: ReactNode;
  /** The day's meetings, on one line. */
  foot?: ReactNode;
}>) {
  return (
    <Card as="div" className="hz-card">
      <div className="hz-main">
        {head}
        {focus}
      </div>
      <div className="hz-side">
        <DayOrb day={day} />
        {figure && <p className="hz-figure">{figure}</p>}
      </div>
      {foot && <div className="hz-foot">{foot}</div>}
    </Card>
  );
}
