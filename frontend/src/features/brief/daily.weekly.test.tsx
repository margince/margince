/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { meFixture } from "../../testing/mefixture";
import { BriefScreen } from "./brief";
import "../../testing/homepieces";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

it("keeps Add task and the foot's ways on beside the weekly report, as on Today", async () => {
  window.location.hash = "#/home?view=weekly";
  stubApi({
    "GET /me": () =>
      jsonResponse(
        meFixture({
          rowScope: "all",
          allow: { activity: ["read", "create"] },
        }),
      ),
  });
  render(<BriefScreen />);
  for (const name of [
    en["log.addTask"],
    en["daily.end.top"],
    en["daily.end.worklist"],
  ])
    expect(await screen.findByRole("button", { name })).toBeTruthy();
});

it("lays the masthead, the report and the foot on one sheet", async () => {
  window.location.hash = "#/home?view=weekly";
  stubApi({ "GET /me": () => jsonResponse(meFixture({ rowScope: "all" })) });
  render(<BriefScreen />);
  const report = await waitFor(() => {
    const drawn = document.querySelector(".brief-weekly-page");
    if (!drawn) throw new Error("the report is not drawn");
    return drawn;
  });
  const sheets = document.querySelectorAll('.daily[data-surface="daily"]');
  expect(document.querySelectorAll(".daily")).toHaveLength(1);
  expect(sheets).toHaveLength(1);
  expect(sheets[0]?.querySelector(".daily-head")).toBeTruthy();
  expect(sheets[0]?.querySelector(".daily-colophon")).toBeTruthy();
  expect(sheets[0]?.contains(report)).toBe(true);
});
