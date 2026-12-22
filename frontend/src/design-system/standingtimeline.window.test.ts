// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { FIXTURE_TIMEZONE } from "../testing/mefixture";
import type { TimelineEvent, TimelineMark } from "./standingtimeline";
import type { ChipSpot } from "./standingtimeline.marks";
import { chipAnchors, placed } from "./standingtimeline.window";

describe("where a dated moment stands", () => {
  it("puts a day at its start in the record zone, as the callers place theirs", () => {
    const day = Date.parse("2026-08-12T22:00:00Z");
    expect(
      placed({ at: "2026-08-13", precision: "day" }, FIXTURE_TIMEZONE),
    ).toBe(day);
    expect(
      placed(
        { at: "2026-08-13T12:00:00Z", precision: "day" },
        FIXTURE_TIMEZONE,
      ),
    ).toBe(day);
  });

  it("keeps an instant at its time", () => {
    expect(
      placed(
        { at: "2026-08-13T12:00:00Z", precision: "instant" },
        FIXTURE_TIMEZONE,
      ),
    ).toBe(Date.parse("2026-08-13T12:00:00Z"));
  });
});

describe("where a named event's leader lands", () => {
  const mark = (key: string) =>
    ({
      key,
      at: "2026-08-13T12:00:00Z",
      precision: "instant",
      kind: "meeting",
      what: "Meeting",
      title: "Call",
      when: "13 Aug",
    }) satisfies TimelineMark;
  const event = (key: string, activityIds: string[]) =>
    ({
      key,
      at: "2026-08-13T12:00:00Z",
      precision: "instant",
      title: "Call",
      kind: "done",
      activityIds,
    }) satisfies TimelineEvent;
  const chips: ChipSpot[] = [{ lane: "axis", px: 120, members: [0] }];

  it("is the chip that holds every one of its items", () => {
    expect(
      chipAnchors([event("held", ["a"])], [mark("a")], chips).get("held"),
    ).toBe(120);
  });

  it("is its own marker when only some of its items are on the line", () => {
    expect(
      chipAnchors([event("split", ["a", "gone"])], [mark("a")], chips).has(
        "split",
      ),
    ).toBe(false);
  });
});
