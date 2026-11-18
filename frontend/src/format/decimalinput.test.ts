// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { parseTypedDecimal } from "./decimalinput";

describe("parseTypedDecimal", () => {
  it.each([
    ["33,33", 33.33],
    ["33.33", 33.33],
    ["0,5", 0.5],
    [",5", 0.5],
    ["12.", 12],
    [" 1250 ", 1250],
    ["-100", -100],
    ["9.999", 9.999],
  ])("reads %s as %d", (typed, want) => {
    expect(parseTypedDecimal(typed)).toEqual({ value: want });
  });

  it.each(["1.234,56", "1,234.56", "1 234", "1.234.567", "1'234"])(
    "refuses %s as a grouped number instead of guessing its separator",
    (typed) => {
      expect(parseTypedDecimal(typed)).toEqual({ refused: "grouping" });
    },
  );

  it.each(["", "-", "abc", "15e-1", "12€", "Infinity"])(
    "refuses %s as not a number",
    (typed) => {
      expect(parseTypedDecimal(typed)).toEqual({ refused: "notNumber" });
    },
  );
});
