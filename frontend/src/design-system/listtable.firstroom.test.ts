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

  it("meets a column's short value ahead of the even split", () => {
    const short = { ...signal, ahead: 167 };
    const widths = splitFirstRoom([name, short], 460);
    expect(widths.get("signal")).toBe(183.5);
    expect(widths.get("name")).toBe(276.5);
  });

  it("splits a short room between the values asked ahead", () => {
    const close = { key: "close", min: 150, first: 290, ahead: 216 };
    const widths = splitFirstRoom(
      [name, { ...signal, ahead: 167 }, close],
      610,
    );
    expect(widths.get("signal")).toBe(167);
    expect(widths.get("close")).toBe(183);
    expect(widths.get("name")).toBe(260);
  });

  it("holds every column at its minimum when the room is short", () => {
    const widths = splitFirstRoom([name, signal], 300);
    expect(widths.get("name")).toBe(260);
    expect(widths.get("signal")).toBe(140);
  });
});
