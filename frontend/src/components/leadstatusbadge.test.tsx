/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { LeadStatusBadge } from "./leadstatusbadge";

type LeadStatus = components["schemas"]["Lead"]["status"];

afterEach(cleanup);

function renderStatuses(statuses: readonly LeadStatus[], archived = false) {
  render(
    <LocaleProvider initial="en">
      {statuses.map((status) => (
        <LeadStatusBadge key={status} status={status} archived={archived} />
      ))}
    </LocaleProvider>,
  );
}

describe("the lead status badge", () => {
  it("draws each status in its status look, and none in blue", () => {
    renderStatuses(["new", "contacted", "engaged", "promoted", "disqualified"]);
    const lookOf = (label: string) =>
      screen.getByText(label).closest(".badge")?.className;
    expect(lookOf(en["lead.statusNew"])).toBe("badge badge-status");
    expect(lookOf(en["lead.statusContacted"])).toBe("badge badge-status");
    // Engaged is progress, not a warning: its dot says it is live.
    expect(lookOf(en["lead.statusEngaged"])).toBe("badge badge-status");
    expect(lookOf(en["lead.statusPromoted"])).toBe(
      "badge badge-success badge-status",
    );
    expect(lookOf(en["lead.statusDisqualified"])).toBe("badge badge-status");
  });

  it("marks only an engaged lead with the resting dot", () => {
    renderStatuses(["contacted", "engaged"]);
    const dotOf = (label: string) =>
      screen.getByText(label).closest(".badge")?.querySelector(".badge-dot");
    expect(dotOf(en["lead.statusEngaged"])).not.toBeNull();
    expect(dotOf(en["lead.statusContacted"])).toBeNull();
  });

  it("draws an archived engaged lead quiet, with no dot", () => {
    renderStatuses(["engaged"], true);
    const badge = screen.getByText(en["lead.statusEngaged"]).closest(".badge");
    expect(badge?.className).toBe("badge badge-status");
    expect(badge?.querySelector(".badge-dot")).toBeNull();
  });

  it("names a status this build does not know with the neutral label", () => {
    renderStatuses(["a_status_from_a_later_release" as LeadStatus]);
    const badge = screen.getByText(en["common.unknownValue"]).closest(".badge");
    expect(badge?.className).toBe("badge badge-status");
  });
});
