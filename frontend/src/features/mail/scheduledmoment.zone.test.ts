// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { otherZone } from "./scheduledmoment";

const READER = "Asia/Ho_Chi_Minh";

it("names no other zone for a message scheduled in the reader's own", () => {
  expect(otherZone({ scheduled_tz: READER }, READER)).toBeUndefined();
});

it("names the zone a message was scheduled in when it is not the reader's", () => {
  expect(otherZone({ scheduled_tz: "Europe/Berlin" }, READER)).toBe(
    "Europe/Berlin",
  );
});

it("prefers the zone the schedule fires in over the stored one", () => {
  expect(
    otherZone(
      {
        scheduled_tz: READER,
        scheduled_intent: {
          timezone: "Europe/Berlin",
          wall_clock: "2026-09-01T09:00",
        },
      },
      READER,
    ),
  ).toBe("Europe/Berlin");
});

it("names nothing for a zone this page cannot render", () => {
  expect(otherZone({ scheduled_tz: "+01:00" }, READER)).toBeUndefined();
});
