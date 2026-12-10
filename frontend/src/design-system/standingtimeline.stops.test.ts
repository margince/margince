// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { UTC_ZONE } from "../format/timezone";
import { translate } from "../i18n";
import type { TimelineEvent } from "./standingtimeline";
import { STOPS_NAMED, stopsOf } from "./standingtimeline.stops";

const words = {
  t: (key: Parameters<typeof translate>[1]) => translate("en", key),
  locale: "en",
  record: UTC_ZONE,
} as const;

describe("the stops the line tries to name", () => {
  it("are the most telling few, however many deals were decided", () => {
    const won: TimelineEvent[] = Array.from({ length: 40 }, (_, index) => ({
      key: `won-${index}`,
      at: `2026-0${1 + (index % 9)}-1${index % 10}`,
      precision: "day",
      title: `Deal ${index}`,
      kind: "done",
      outcome: "won",
    }));
    const stops = stopsOf(won, undefined, words);
    expect(stops.length).toBe(3 * STOPS_NAMED);
    expect(stops[0]?.key).toBe("won-0");
  });
});
