// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { homeDeals } from "../testing/home.fixtures";
import { type HomeDeals, systemIssueCount } from "./homedeals";

type Issue = HomeDeals["system"]["issues"][number];

const issue = (id: string, over: Partial<Issue> = {}): Issue => ({
  id,
  kind: "booking",
  title: "Discovery calls",
  occurrences: 1,
  fix: { screen: "booking_settings", record_id: id },
  ...over,
});

const withIssues = (issues: Issue[]) =>
  homeDeals([], [], {
    system: { visible: true, state: { state: "loaded" }, issues },
  });

it("counts the rows the System tab lists, one for each group of issues", () => {
  const data = withIssues([
    issue("i1"),
    issue("i2", { occurrences: 3 }),
    issue("i3", {
      kind: "capture",
      title: undefined,
      fix: { screen: "system_health" },
    }),
  ]);
  expect(systemIssueCount(data)).toBe(2);
});

it("counts nothing when no issue is listed", () => {
  expect(systemIssueCount(withIssues([]))).toBe(0);
});
