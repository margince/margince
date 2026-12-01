// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { TrajectoryChart, type TrajectoryChartProps } from "./trajectorychart";

afterEach(cleanup);

const amount = (minor: number) => `€${Math.round(minor / 100_000)}k`;
const weeks: [string, number, number][] = [
  ["4 Oct", 0.04, 6_500_000],
  ["11 Oct", 0.12, 14_000_000],
  ["18 Oct", 0.2, 23_500_000],
  ["25 Oct", 0.27, 33_000_000],
  ["31 Oct", 0.33, 42_000_000],
];

const quarter: TrajectoryChartProps = {
  label: "Sales won through the period",
  dataLabel: "View chart as table",
  valueLabel: "Actual",
  points: weeks.map(([label, at, value]) => ({
    key: label,
    label,
    at,
    value,
    amount: amount(value),
  })),
  nowLabel: "Today · 31 Oct",
  ticks: [{ at: 0, label: "October" }],
  axisLabel: amount,
  target: { value: 80_000_000, label: "Target €800k" },
  projection: { value: 76_000_000, label: "€760k projected" },
  range: { low: 61_000_000, high: 98_000_000, label: "Modelled finish" },
  shortfall: "€40k short of target",
  onSelect: () => undefined,
};

function draw(props: Partial<TrajectoryChartProps>) {
  return render(
    <LocaleProvider initial="en">
      <TrajectoryChart {...quarter} {...props} />
    </LocaleProvider>,
  ).container;
}

describe("TrajectoryChart", () => {
  it("marks the gap between a projection and a target it falls short of", () => {
    expect(draw({}).querySelector(".trajectory-chart-gap")).not.toBeNull();
    cleanup();
    expect(
      draw({
        projection: { value: 84_000_000, label: "€840k projected" },
      }).querySelector(".trajectory-chart-gap"),
    ).toBeNull();
  });

  it("draws the even pace to the goal only when it is named, and carries the emphasis", () => {
    const plain = draw({});
    expect(plain.querySelector(".trajectory-chart-pace")).toBeNull();
    cleanup();

    const paced = draw({ pace: "Even pace", emphasis: "projection" });
    expect(paced.querySelector(".trajectory-chart-pace")).not.toBeNull();
    expect(paced.querySelector("[data-emphasis='projection']")).not.toBeNull();
  });
});
