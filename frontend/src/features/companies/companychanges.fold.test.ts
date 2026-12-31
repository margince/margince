// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { signalFixture, technologyFixture } from "./companychanges.fixtures";
import { changeRows, tallyTechnology } from "./companychanges.fold";

const idsOf = (rows: ReturnType<typeof changeRows>) =>
  rows.map((row) =>
    "technology" in row
      ? row.technology.map(({ signal }) => signal.id)
      : row.signal.id,
  );

describe("the rows of the company's changes", () => {
  it("puts urgent before warn before the rest, each newest first, and technology last", () => {
    const rows = changeRows([
      technologyFixture("t-1", "gone", "Shopify", "2026-08-09"),
      technologyFixture("t-2", "appeared", "Plausible", "2026-08-08"),
      signalFixture({ id: "old", detected_at: "2026-08-01T09:00:00Z" }),
      signalFixture({ id: "new", detected_at: "2026-08-07T09:00:00Z" }),
      signalFixture({
        id: "warn",
        severity: "warn",
        detected_at: "2026-07-01T09:00:00Z",
      }),
      signalFixture({
        id: "urgent",
        severity: "urgent",
        detected_at: "2026-06-01T09:00:00Z",
      }),
    ]);

    expect(idsOf(rows)).toEqual([
      "urgent",
      "warn",
      "new",
      "old",
      ["t-1", "t-2"],
    ]);
  });

  it("shows a pair of opposites once, as its newest reading, and keeps both signals", () => {
    const rows = changeRows([
      technologyFixture("came", "appeared", "WordPress", "2026-08-01"),
      technologyFixture("went", "gone", "WordPress", "2026-08-02"),
      technologyFixture("other", "gone", "SAP", "2026-07-01"),
    ]);

    expect(rows).toHaveLength(1);
    const [row] = rows;
    if (!("technology" in row)) throw new Error("the changes did not fold");
    expect(
      row.technology.map(({ signals }) => signals.map(({ id }) => id)),
    ).toEqual([["went", "came"], ["other"]]);
  });

  it("keeps the same name apart when another field changed", () => {
    const rows = changeRows([
      technologyFixture("a", "gone", "Google", "2026-08-01"),
      technologyFixture(
        "b",
        "appeared",
        "Google",
        "2026-08-02",
        "mail_provider",
      ),
    ]);

    expect(idsOf(rows)).toEqual([["b", "a"]]);
  });

  it("draws one technology change alone as a row of its own", () => {
    const rows = changeRows([
      technologyFixture("came", "appeared", "WordPress", "2026-08-01"),
      technologyFixture("went", "gone", "WordPress", "2026-08-02"),
    ]);

    expect(idsOf(rows)).toEqual(["went"]);
  });
});

describe("what the technology row counts", () => {
  it("counts by direction, and a change without parts as changed", () => {
    const rows = changeRows([
      technologyFixture("a", "gone", "SAP", "2026-08-03"),
      technologyFixture("b", "appeared", "Plausible", "2026-08-02"),
      technologyFixture("c", "moved", "Hetzner", "2026-08-01"),
      signalFixture({
        id: "d",
        kind: "technical_change",
        detected_at: "2026-07-01T09:00:00Z",
      }),
    ]);
    const [row] = rows;
    if (!("technology" in row)) throw new Error("the changes did not fold");

    expect(tallyTechnology(row.technology)).toEqual({
      gone: { count: 1, names: ["SAP"] },
      new: { count: 1, names: ["Plausible"] },
      changed: { count: 2, names: ["Hetzner"] },
    });
  });
});
