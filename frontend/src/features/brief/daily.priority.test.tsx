/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { activityDay } from "../../format/activitywhen";
import { formatDateAbbrev } from "../../format/format.dates";
import { browserZone } from "../../format/timezone";
import { en } from "../../i18n/en";
import { render } from "../../testing/brief.testkit";
import { leadRow } from "../../testing/home.fixtures";
import type { DailyFront, Recommendation } from "./daily.model";
import { DailyPriority } from "./daily.priority";

afterEach(() => {
  cleanup();
  window.location.hash = "";
});

const arrivedAt = "2026-08-24T08:00:00Z";

function frontWith(rec: Recommendation): DailyFront {
  return {
    advice: {
      state: "reviewed",
      first: rec,
      nextAvailable: false,
      upNext: [],
      partial: false,
      stale: false,
    },
    urgent: [],
    round: [],
  };
}

it("tells a website form lead's source and arrival day, and marks the advice as Margince AI's", () => {
  const lead = leadRow("lead-1", { arrived_at: arrivedAt });
  render(
    <DailyPriority
      data={undefined}
      front={frontWith({
        obligation: "o1",
        kind: "lead",
        id: lead.id,
        action: "act",
        title: "Reply to the form lead",
        more: "",
        lead,
        suggestDeal: false,
      })}
      pending={false}
      stale={false}
    />,
  );
  const kicker = document.querySelector(".daily-kicker")?.textContent ?? "";
  expect(kicker).toContain(en["home.lead.source.webform"]);
  expect(kicker).toContain(
    activityDay(arrivedAt, "instant", "en", browserZone(), formatDateAbbrev),
  );
  expect(screen.getByText(en["daily.priority.suggestedByAi"])).toBeTruthy();
  expect(screen.queryByText(en["trust.agentUnnamed"])).toBeNull();
});
