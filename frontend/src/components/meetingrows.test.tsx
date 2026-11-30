/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { HELD_MEETING } from "../testing/meetingfixture";
import { renderWithQueryClient } from "../testing/queryrender";
import { installFetchStub, meRoute } from "../testing/story-utils";
import { MeetingRow } from "./meetingrows";

const originalFetch = globalThis.fetch;
afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
});

const MEETING = HELD_MEETING;

function rowOf(activity: typeof HELD_MEETING) {
  installFetchStub({ "GET /me": meRoute({ activity: ["read"] }) });
  renderWithQueryClient(<MeetingRow activity={activity} />);
  return screen
    .findByText("Depot walkthrough")
    .then((title) => title.closest("article"));
}

it("shows a meeting logged by its day with no clock", async () => {
  const row = await rowOf({ ...MEETING, occurred_precision: "day" });

  expect(row).not.toBeNull();
  expect(row?.textContent).not.toMatch(/\d{1,2}:\d{2}/);
});

it("shows the span of a meeting logged at its hour", async () => {
  const row = await rowOf(MEETING);

  expect(row?.textContent).toMatch(/\d{1,2}:\d{2}/);
});
