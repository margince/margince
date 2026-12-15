// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useRef } from "react";
import { dateTileParts } from "../format/datetile";
import { formatNumber } from "../format/format";
import { UTC_ZONE } from "../format/timezone";
import { useLocale, usePlural, useT } from "../i18n";
import { type PeekContent, usePeek } from "./peek";
import { useDrawOnce } from "./standingtimeline.build";
import { placeStops } from "./standingtimeline.layout";
import { LaneKey } from "./standingtimeline.marks";
import {
  type MeasureCaption,
  useMeasureCaption,
} from "./standingtimeline.measure";
import { useWidth, Wave } from "./standingtimeline.stage";
import {
  holdsNothing,
  leadOutcome,
  type WeekColumn,
  type WeekDay,
  type WeekOutcome,
  weekColumns,
  workOf,
} from "./standingtimeline.weekscale";
import "./standingtimeline.scales.css";

export type WeekLineProps = Readonly<{
  scale: "week";
  days: readonly WeekDay[];
  label: string;
  empty: string;
  /** False when the days carry no work counts: no work lane, no legend entry. */
  withWork?: boolean;
}>;

const OUTCOME_WORD = {
  won: "standing.week.won",
  lost: "standing.week.lost",
  moved: "standing.week.moved",
} as const satisfies Record<WeekOutcome["result"], string>;

const WORK = [
  ["emails", "standing.week.emails"],
  ["calls", "standing.week.calls"],
  ["meetings", "standing.week.meetings"],
] as const;

const FLAG_STEP_PX = 20;
const WAVE_SPREAD = 0.28;

export function WeekLine({
  days,
  label,
  empty,
  withWork = true,
}: WeekLineProps) {
  const t = useT();
  const stage = useRef<HTMLDivElement>(null);
  const canvasPx = useWidth(stage);
  const quiet = days.every(holdsNothing);
  const drawn = !quiet && canvasPx !== null;
  const measure = useMeasureCaption(stage, drawn);
  useDrawOnce(stage, drawn);
  return (
    // biome-ignore lint/a11y/useSemanticElements: a fieldset is a form's group; this one names a drawn line and its controls
    <div
      className="standing-timeline"
      data-scale="week"
      role="group"
      aria-label={label}
    >
      {quiet ? (
        <p className="standing-timeline-note">{empty}</p>
      ) : (
        <>
          <div className="standing-timeline-head">
            <LaneKey
              entries={[
                { lane: "theirs", name: t("standing.week.outcomes") },
                ...(withWork
                  ? [{ lane: "ours" as const, name: t("standing.week.work") }]
                  : []),
              ]}
            />
          </div>
          <div className="standing-timeline-frame">
            <div ref={stage} className="standing-timeline-stage">
              {canvasPx !== null && (
                <WeekStage
                  days={days}
                  canvasPx={canvasPx}
                  measure={measure}
                  withWork={withWork}
                />
              )}
            </div>
          </div>
        </>
      )}
    </div>
  );
}

function WeekStage({
  days,
  canvasPx,
  measure,
  withWork,
}: Readonly<{
  days: readonly WeekDay[];
  canvasPx: number;
  measure: MeasureCaption;
  withWork: boolean;
}>) {
  const columns = weekColumns(days, canvasPx);
  const widest = Math.max(...columns.map((column) => column.width), 1);
  return (
    <>
      {withWork && (
        <Wave
          points={days.flatMap((day, index) =>
            Array.from({ length: workOf(day) }, () => ({
              side: "ours" as const,
              px: columns[index]?.centre ?? 0,
            })),
          )}
          canvasPx={canvasPx}
          endPx={canvasPx}
          sigmaPx={widest * WAVE_SPREAD}
        />
      )}
      <WeekCanvas
        days={days}
        columns={columns}
        canvasPx={canvasPx}
        measure={measure}
      />
      <div className="standing-timeline-marks">
        {days.map((day, index) => (
          <DayColumn
            key={day.day}
            day={day}
            column={columns[index] ?? { left: 0, width: 0, centre: 0 }}
          />
        ))}
      </div>
    </>
  );
}

// Drawn for the eye: each day's button holds what its amount label says.
function WeekCanvas({
  days,
  columns,
  canvasPx,
  measure,
}: Readonly<{
  days: readonly WeekDay[];
  columns: readonly WeekColumn[];
  canvasPx: number;
  measure: MeasureCaption;
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const labels = days.flatMap((day, index) => {
    const lead = leadOutcome(day);
    const others = day.outcomes.length - 1;
    if (!lead?.amount) {
      return [];
    }
    const rest =
      others > 0
        ? plural("standing.timeline.more", others, {
            count: formatNumber(others, locale),
          })
        : "";
    return [{ key: day.day, px: columns[index]?.centre ?? 0, lead, rest }];
  });
  const places = placeStops(
    labels.map(({ px, lead, rest }) => ({
      px,
      widths: [
        measure(lead.amount ?? "", true) + (rest ? measure(` ${rest}`) : 0),
      ],
    })),
    canvasPx,
  );
  return (
    <div className="standing-timeline-canvas" aria-hidden="true">
      <span className="standing-timeline-spine is-past" data-current="true" />
      {labels.map(({ key, lead, rest }, index) => {
        const place = places[index];
        return place ? (
          <span
            key={key}
            className="standing-timeline-stop-label"
            style={{ left: `${place.left}px` }}
          >
            <span className="standing-timeline-stop-lead">{lead.amount}</span>
            {rest ? ` ${rest}` : null}
          </span>
        ) : null;
      })}
    </div>
  );
}

function DayColumn({
  day,
  column,
}: Readonly<{ day: WeekDay; column: WeekColumn }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const name = dateTileParts(day.day, locale, UTC_ZONE).weekday;
  const work = WORK.flatMap(([field, key]) =>
    day[field] > 0
      ? [plural(key, day[field], { count: formatNumber(day[field], locale) })]
      : [],
  ).join(", ");
  const outcomes = day.outcomes.map((outcome) => ({
    outcome,
    word: t(OUTCOME_WORD[outcome.result], { title: outcome.title }),
  }));
  const content: PeekContent = {
    head: name,
    items: [
      ...(work ? [{ key: "work", title: work }] : []),
      ...outcomes.map(({ outcome, word }) => ({
        key: outcome.key,
        title: word,
        right: outcome.amount,
        href: outcome.href,
        onOpen: outcome.onOpen,
      })),
    ],
  };
  const { ref, props, panel, open } = usePeek<HTMLButtonElement>({
    content,
    pressOpens: true,
  });
  const box = { left: `${column.left}px`, width: `${column.width}px` };
  const dayName = (
    <span className="standing-timeline-day-name" aria-hidden="true">
      {name}
    </span>
  );
  if (holdsNothing(day)) {
    return (
      <span className="standing-timeline-day-column" style={box}>
        {dayName}
      </span>
    );
  }
  const said = [
    name,
    work,
    ...outcomes.map(({ outcome, word }) =>
      [word, outcome.amount].filter(Boolean).join(" "),
    ),
  ];
  return (
    <>
      <button
        ref={ref}
        type="button"
        className="standing-timeline-day-column"
        style={box}
        aria-label={said.filter(Boolean).join(" · ")}
        aria-haspopup="true"
        aria-expanded={open}
        {...props}
      >
        {day.outcomes.map((outcome, index) => (
          <span
            key={outcome.key}
            className="standing-timeline-marker"
            data-outcome={outcome.result}
            style={{
              left: `${column.width / 2 + (index - (day.outcomes.length - 1) / 2) * FLAG_STEP_PX}px`,
            }}
          />
        ))}
        {dayName}
      </button>
      {panel}
    </>
  );
}
