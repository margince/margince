/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import type { HomeDealRow } from "../../lib/homedeals";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { BriefScreen } from "./brief";
import { loadHomeDrawer } from "./brief.queue";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const daysAgo = (days: number) =>
  new Date(Date.now() - days * 86_400_000).toISOString();

const reviewRow = (): HomeDealRow =>
  dealRow("d1", "review", {
    recommendation_id: "a".repeat(64),
    action: { kind: "create_task", label: { verb: "Plan a task" } },
    source: {
      kind: "review",
      activity_kind: "email",
      at: daysAgo(10),
      party: { name: "Anna Weber" },
    },
  } as Partial<HomeDealRow>);

async function openPane(row: HomeDealRow = reviewRow()) {
  stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals([row])),
    "GET /deals/d1": () =>
      jsonResponse({
        id: "d1",
        name: "Deal d1",
        pipeline_id: "p1",
        stage_id: "s1",
        amount_minor: 1_200_000,
        currency: "EUR",
        expected_close_date: "2027-03-15",
        last_activity_at: daysAgo(4),
      }),
  });
  await loadHomeDrawer();
  render(<BriefScreen />);
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: en["home.workThrough"] }),
  );
  return screen.findByRole("link", { name: row.name }, { timeout: 5000 });
}

it("links the deal, shows its facts and says why it is on the list", async () => {
  const link = await openPane();
  expect(link.getAttribute("href")).toContain("/deals/d1");
  expect(await screen.findByText(en["worklist.why.title"])).toBeTruthy();
  expect(
    screen.getByText(
      en["home.focus.sourceAge"].replace(
        "{age}",
        en["elapsed.days"].replace("{days}", "10"),
      ),
    ),
  ).toBeTruthy();
  expect(await screen.findByText(en["create.expectedClose"])).toBeTruthy();
  expect(await screen.findByText(en["list.lastActivity"])).toBeTruthy();
});

it("says what Plan a task and Not right do", async () => {
  await openPane();
  expect(await screen.findByText(en["home.focus.planHelp"])).toBeTruthy();
  expect(await screen.findByText(en["home.focus.notRightHelp"])).toBeTruthy();
});

it("dates a booked meeting by its booking, never by its start", async () => {
  await openPane(
    dealRow("d1", "review", {
      recommendation_id: "a".repeat(64),
      source: {
        kind: "meeting",
        activity_kind: "meeting",
        at: new Date(Date.now() + 5 * 86_400_000).toISOString(),
        booked_at: daysAgo(3),
      },
    } as Partial<HomeDealRow>),
  );
  const age = en["home.focus.sourceAge"].replace(
    "{age}",
    en["elapsed.days"].replace("{days}", "3"),
  );
  expect(await screen.findByText(age)).toBeTruthy();
});

it("has no evidence age for a meeting that is not booked yet", async () => {
  await openPane(
    dealRow("d1", "review", {
      recommendation_id: "a".repeat(64),
      source: {
        kind: "meeting",
        activity_kind: "meeting",
        at: new Date(Date.now() + 5 * 86_400_000).toISOString(),
      },
    } as Partial<HomeDealRow>),
  );
  await screen.findByText(en["worklist.why.title"]);
  expect(screen.queryByText(/^Last evidence/)).toBeNull();
});
