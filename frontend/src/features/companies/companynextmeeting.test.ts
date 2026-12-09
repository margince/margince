// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { UTC_ZONE } from "../../format/timezone";
import { upcomingMeeting } from "./companynextmeeting";

type Company360 = components["schemas"]["Company360"];

const meeting = {
  activity_id: "00000000-0000-4000-8000-0000000000bb",
  occurred_precision: "instant" as const,
  subject: "Walkthrough",
  participants: [],
};

function view(overrides: Partial<Company360>): Company360 {
  return {
    as_of: "2026-08-18T09:00:00Z",
    company: {
      id: "o-1",
      display_name: "Brandt Automotive GmbH",
      source: "manual",
      captured_by: "human:u1",
      created_at: "2026-06-01T08:00:00Z",
      updated_at: "2026-06-01T08:00:00Z",
    },
    sections_omitted: [],
    ...overrides,
  };
}

describe("upcomingMeeting", () => {
  it("names the meeting booked ahead", () => {
    expect(
      upcomingMeeting(
        view({
          next_meeting: { ...meeting, starts_at: "2026-08-20T09:00:00Z" },
        }),
        UTC_ZONE,
      )?.subject,
    ).toBe("Walkthrough");
  });

  // Read in the afternoon, a meeting known only by its day is still today's.
  it("keeps a day-only meeting later today as the next one", () => {
    expect(
      upcomingMeeting(
        view({
          as_of: "2026-08-13T15:00:00Z",
          next_meeting: {
            ...meeting,
            starts_at: "2026-08-13T12:00:00Z",
            occurred_precision: "day",
          },
        }),
        UTC_ZONE,
      ),
    ).toBeDefined();
  });

  // A meeting already held is history, never the next one.
  it("does not offer a meeting that is already past", () => {
    expect(
      upcomingMeeting(
        view({
          next_meeting: { ...meeting, starts_at: "2026-08-10T09:00:00Z" },
        }),
        UTC_ZONE,
      ),
    ).toBeUndefined();
  });
});
