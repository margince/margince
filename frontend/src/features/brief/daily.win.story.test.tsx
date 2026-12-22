/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { en } from "../../i18n/en";
import { render } from "../../testing/brief.testkit";
import { homeDeals } from "../../testing/home.fixtures";
import { DailyWin } from "./daily.win";

afterEach(() => {
  cleanup();
  window.localStorage.clear();
});

const step = (id: string, kind: "advanced" | "won", at: string) => ({
  event_id: id,
  record_type: "deal" as const,
  record_id: "won-1",
  record_name: "Fleet renewal",
  occurred_at: at,
  kind,
  from_stage: kind === "advanced" ? "Qualified" : undefined,
  to_stage: kind === "advanced" ? "Proposal" : undefined,
});

it("tells the milestone in a side drawer, its steps oldest first", async () => {
  const user = userEvent.setup();
  const progress = [
    step("ev-2", "won", "2026-08-30T10:00:00Z"),
    step("ev-1", "advanced", "2026-08-20T10:00:00Z"),
    { ...step("ev-0", "advanced", "2026-08-10T10:00:00Z"), record_id: "x" },
  ];
  render(<DailyWin data={homeDeals([], [], { progress })} />);

  await user.click(screen.getByRole("button", { name: en["daily.win.trail"] }));

  const drawer = screen.getByRole("dialog", { name: en["daily.moved.won"] });
  const steps = within(drawer).getAllByRole("listitem");
  expect(steps.map((li) => li.dataset.latest ?? "")).toEqual(["", "true"]);
  expect(steps[0]?.textContent).toContain("Qualified to Proposal");
  expect(
    within(drawer).getByRole("link", { name: en["daily.win.viewDeal"] }),
  ).not.toBeNull();
});
