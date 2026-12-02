// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { foldToFit } from "./recordtabs.fold";

const tabs = ["overview", "deals", "history", "files", "finance"] as const;
const width = () => 100;
const space = (room: number, gap = 0) => ({
  room,
  more: 60,
  gap,
});

describe("foldToFit", () => {
  it("folds nothing when every tab fits", () => {
    expect(foldToFit(tabs, "overview", width, space(500))).toEqual([]);
  });

  it("keeps a run from the start and folds the rest", () => {
    expect(foldToFit(tabs, "overview", width, space(400))).toEqual([
      "files",
      "finance",
    ]);
  });

  it("keeps the open tab on the row even when it comes last", () => {
    expect(foldToFit(tabs, "finance", width, space(400))).toEqual([
      "history",
      "files",
    ]);
  });

  it("stops at the first tab that does not fit, so the order holds", () => {
    const wide = (tab: string) => (tab === "deals" ? 300 : 50);
    expect(foldToFit(tabs, "overview", wide, space(300))).toEqual([
      "deals",
      "history",
      "files",
      "finance",
    ]);
  });

  it("counts the gaps between tabs, so tabs that fit by width alone fold", () => {
    expect(foldToFit(tabs, "overview", width, space(500, 0))).toEqual([]);
    expect(foldToFit(tabs, "overview", width, space(500, 20))).toEqual([
      "files",
      "finance",
    ]);
  });

  it("fits every tab when the room covers widths plus gaps", () => {
    expect(foldToFit(tabs, "overview", width, space(580, 20))).toEqual([]);
    expect(foldToFit(tabs, "overview", width, space(579, 20))).not.toEqual(
      [],
    );
  });
});
