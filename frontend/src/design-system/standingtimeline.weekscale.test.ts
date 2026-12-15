// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import {
  leadOutcome,
  type WeekDay,
  weekColumns,
} from "./standingtimeline.weekscale";

// Monday 7 to Sunday 13 December 2026.
const week = (over: Record<number, Partial<WeekDay>> = {}): WeekDay[] =>
  Array.from({ length: 7 }, (_, index) => ({
    day: `2026-12-${String(7 + index).padStart(2, "0")}`,
    emails: index < 5 ? 3 : 0,
    calls: 0,
    meetings: 0,
    outcomes: [],
    ...over[index],
  }));

describe("a week's columns", () => {
  it("shrinks a weekend day that holds nothing, and never hides it", () => {
    const columns = weekColumns(week(), 680);
    const [monday, , , , , saturday, sunday] = columns;
    expect(saturday?.width).toBeGreaterThan(0);
    expect(saturday?.width).toBeLessThan((monday?.width ?? 0) / 2);
    expect(sunday?.width).toBe(saturday?.width);
    expect(columns.reduce((sum, column) => sum + column.width, 0)).toBeCloseTo(
      680,
    );
  });

  it("gives a weekend day with work on it a full column", () => {
    const columns = weekColumns(week({ 6: { calls: 1 } }), 700);
    expect(columns[6]?.width).toBeCloseTo(columns[0]?.width ?? 0);
    expect(columns[5]?.width).toBeLessThan(columns[6]?.width ?? 0);
  });

  it("runs the columns edge to edge in day order", () => {
    const columns = weekColumns(week(), 600);
    columns.forEach((column, index) => {
      expect(column.left).toBeCloseTo(
        index === 0
          ? 0
          : (columns[index - 1]?.left ?? 0) + (columns[index - 1]?.width ?? 0),
      );
      expect(column.centre).toBeCloseTo(column.left + column.width / 2);
    });
  });
});

describe("the outcome a day's label names", () => {
  const tuesday = (outcomes: WeekDay["outcomes"]): WeekDay => ({
    day: "2026-12-08",
    emails: 0,
    calls: 0,
    meetings: 0,
    outcomes,
  });
  const lost = {
    key: "l",
    result: "lost" as const,
    title: "Brandt",
    amount: "€9,000",
  };
  const won = {
    key: "w",
    result: "won" as const,
    title: "Airwallex",
    amount: "€185,000",
  };

  it("is a win first, else the first with an amount", () => {
    expect(leadOutcome(tuesday([lost, won]))).toBe(won);
    expect(leadOutcome(tuesday([lost]))).toBe(lost);
    expect(leadOutcome(tuesday([]))).toBeUndefined();
  });
});
