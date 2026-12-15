// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { CSSProperties } from "react";
import { Button, TableScroll } from "./atoms";
import "./waterfall.css";

export type WaterfallAnchor = Readonly<{
  label: string;
  value: number;
  amount: string;
}>;

export type WaterfallStep = WaterfallAnchor & Readonly<{ key: string }>;

/** A place on the scale, as a share of it: up the plot, or across it when a
 *  narrow box lays the bars on their side. */
type ScaleAt = CSSProperties & Readonly<{ "--waterfallAt": string }>;
type ScaleSpan = CSSProperties &
  Readonly<{ "--waterfallFrom": string; "--waterfallSize": string }>;

type PositionedBar = WaterfallAnchor &
  Readonly<{
    key: string;
    start: number;
    end: number;
    anchor: boolean;
  }>;

function positionBars(
  opening: WaterfallAnchor,
  closing: WaterfallAnchor,
  steps: readonly WaterfallStep[],
): PositionedBar[] {
  let running = opening.value;
  const movement = steps.map((step) => {
    const start = running;
    running += step.value;
    return { ...step, start, end: running, anchor: false };
  });
  return [
    { ...opening, key: "opening", start: 0, end: opening.value, anchor: true },
    ...movement,
    { ...closing, key: "closing", start: 0, end: closing.value, anchor: true },
  ];
}

export function Waterfall({
  opening,
  closing,
  steps,
  label,
  reconciliationWarning,
  onSelect,
}: Readonly<{
  opening: WaterfallAnchor;
  closing: WaterfallAnchor;
  steps: readonly WaterfallStep[];
  label: string;
  reconciliationWarning: string;
  onSelect?: (key: string) => void;
}>) {
  const bars = positionBars(opening, closing, steps);
  const reconciles =
    opening.value + steps.reduce((sum, step) => sum + step.value, 0) ===
    closing.value;
  const low = Math.min(0, ...bars.flatMap((bar) => [bar.start, bar.end]));
  const high = Math.max(0, ...bars.flatMap((bar) => [bar.start, bar.end]));
  const span = Math.max(high - low, 1);
  const share = (amount: number) => `${(amount / span) * 100}%`;
  const at = (value: number): ScaleAt => ({
    "--waterfallAt": share(value - low),
  });
  const fill = (bar: PositionedBar): ScaleSpan => ({
    "--waterfallFrom": share(Math.min(bar.start, bar.end) - low),
    "--waterfallSize": share(Math.abs(bar.end - bar.start)),
  });

  return (
    <div className="report-chart">
      <TableScroll className="waterfall-scroll" label={label}>
        <ol
          className="waterfall-bars"
          aria-hidden={onSelect ? undefined : true}
        >
          {bars.map((bar, index) => (
            <li
              key={bar.key}
              className={`waterfall-bar waterfall-${bar.anchor ? "anchor" : bar.value < 0 ? "down" : "up"}`}
            >
              <div className="waterfall-plot">
                {onSelect && (
                  <Button
                    variant="link"
                    className="waterfall-mark-action"
                    aria-label={`${bar.label}: ${bar.amount}`}
                    onClick={() => onSelect(bar.key)}
                  />
                )}
                <span className="waterfall-zero" style={at(0)} />
                <span className="waterfall-fill" style={fill(bar)} />
                {index < bars.length - 1 && (
                  <span className="waterfall-connector" style={at(bar.end)} />
                )}
              </div>
              <span className="waterfall-label">
                <span>{bar.label}</span>
                <strong>{bar.amount}</strong>
              </span>
            </li>
          ))}
        </ol>
      </TableScroll>
      {!reconciles && (
        <p className="waterfall-warning" role="status">
          {reconciliationWarning}
        </p>
      )}
      <table className="sr-only">
        <caption>{label}</caption>
        <tbody>
          {bars.map((bar) => (
            <tr key={bar.key}>
              <th scope="row">{bar.label}</th>
              <td>{bar.amount}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
