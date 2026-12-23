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

function renderLeadPriority(lead: ReturnType<typeof leadRow>) {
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
  return document.querySelector(".daily-kicker")?.textContent ?? "";
}

it("keeps a cached lead visible without its arrival day or a trailing separator", () => {
  const lead = leadRow("lead-1");
  Reflect.deleteProperty(lead, "arrived_at");
  const kicker = renderLeadPriority(lead);
  expect(kicker).toContain(lead.name);
  expect(kicker.endsWith(en["home.lead.source.webform"])).toBe(true);
});

it("omits an unreadable arrival date", () => {
  const kicker = renderLeadPriority(
    leadRow("lead-1", { arrived_at: "unknown" }),
  );
  expect(kicker.endsWith(en["home.lead.source.webform"])).toBe(true);
});

it("tells a website form lead's source and arrival day, and marks the advice as Margince AI's", () => {
  const kicker = renderLeadPriority(
    leadRow("lead-1", { arrived_at: arrivedAt }),
  );
  expect(kicker).toContain(en["home.lead.source.webform"]);
  expect(kicker).toContain(
    activityDay(arrivedAt, "instant", "en", browserZone(), formatDateAbbrev),
  );
  // The title's bubble marks it; a badge beside the record would say it twice.
  expect(screen.getByText(en["daily.priority.suggestedByAi"]).className).toBe(
    "sr-only",
  );
  expect(document.querySelectorAll(".daily-lead .badge-ai")).toHaveLength(1);
  expect(screen.queryByText(en["trust.agentUnnamed"])).toBeNull();
});
