// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { splitFirstRoom } from "./listtable.firstroom";

const name = { key: "name", min: 260, first: 440 };
const signal = { key: "signal", min: 140, first: 280 };

describe("splitFirstRoom", () => {
  it("grows a column with a wide minimum alongside the others", () => {
    const widths = splitFirstRoom([name, signal], 460);
    expect(widths.get("name")).toBe(290);
    expect(widths.get("signal")).toBe(170);
  });

  it("gives the room a capped column cannot take to the others", () => {
    const widths = splitFirstRoom([name, signal], 680);
    expect(widths.get("signal")).toBe(280);
    expect(widths.get("name")).toBe(400);
  });

  it("holds every column at its minimum when the room is short", () => {
    const widths = splitFirstRoom([name, signal], 300);
    expect(widths.get("name")).toBe(260);
    expect(widths.get("signal")).toBe(140);
  });
});
