/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, within } from "@testing-library/react";
import { afterEach, beforeAll, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import {
  dealRow,
  homeDeals,
  leadRow,
  taskRow,
  withLeads,
} from "../../testing/home.fixtures";
import { meFixture, WRITES_RECORDS } from "../../testing/mefixture";
import { BriefScreen } from "./brief";
import { loadTaskPanes } from "./home.focus";

// The drawer is Home's paper too: what Margince says there is print.

const TASK = "456f07ca-bbe2-47d6-98a5-6ef1fad00abc";

beforeAll(async () => {
  await import("./home.drawer");
  await loadTaskPanes();
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.localStorage.clear();
  window.sessionStorage.clear();
  window.location.hash = "";
});

const read = (at: Element | null | undefined) =>
  at?.textContent?.replace(/\s+/g, " ").trim();

async function openDay(
  day: ReturnType<typeof homeDeals>,
  routes: Parameters<typeof stubApi>[0] = {},
) {
  stubApi({
    "GET /me": () =>
      jsonResponse(meFixture({ rowScope: "all", allow: WRITES_RECORDS })),
    "GET /home/deals": () => jsonResponse(day),
    ...routes,
  });
  window.location.hash = "#/home?queue=1";
  render(<BriefScreen />);
  const drawer = await screen.findByRole("dialog");
  const pane = await vi.waitFor(() => {
    const found = drawer.querySelector<HTMLElement>(".home-focus");
    if (!found?.querySelector(".work-detail-head")) throw new Error("no pane");
    return found;
  });
  return { drawer, pane };
}

/** Every sentence of Margince's is print, with no chip, no mark and no violet badge. */
function expectPrint(drawer: HTMLElement) {
  const said = [...drawer.querySelectorAll("[data-voice]")];
  expect(said.length).toBeGreaterThan(0);
  for (const words of said) {
    expect(words.hasAttribute("data-paper")).toBe(true);
    expect(words.querySelector(".badge, .sparks-mark")).toBeNull();
  }
}

it("prints why a deal is listed, with its state as a pill and its source in sight", async () => {
  const { drawer, pane } = await openDay(
    homeDeals([
      dealRow("a", "suggested", {
        sentence: {
          text: "The buyer went quiet after the price.",
          made_by: "model",
          made_at: "2026-08-31T05:00:00Z",
        },
        source: {
          kind: "exchange",
          activity_kind: "email",
          at: new Date(Date.now() - 10 * 86_400_000).toISOString(),
          party: { id: "ana", name: "Ana Weber" },
        },
      }),
    ]),
  );
  expectPrint(drawer);
  const why = within(
    within(pane).getByRole("region", { name: en["home.pane.why"] }),
  );
  expect(why.getByText("The buyer went quiet after the price.")).toBeTruthy();
  expect(why.getByText(/Ana Weber/)).toBeTruthy();
  expect(why.getByText(/^Last evidence: /)).toBeTruthy();
  expect(pane.querySelector("details")).toBeNull();
  const pill = pane.querySelector(".work-detail-head .badge");
  expect(read(pill)).toBe(en["home.state.suggested"]);
  expect(pill?.className).toBe("badge badge-status");
});

it("ends a deal's small line with its passed deadline", async () => {
  const { pane } = await openDay(
    homeDeals([
      dealRow("a", "act_now", {
        due: { at: "2026-08-20T09:00:00Z", has_time: false, owner: "seller" },
      }),
    ]),
  );
  const due = pane.querySelector(".work-detail-topline > .work-detail-due");
  expect(due?.hasAttribute("data-late")).toBe(true);
  expect(pane.querySelector(".badge-primary.badge-accent")).not.toBeNull();
});

it("heads a task with its own words in print and keeps the story in sight", async () => {
  const story = "Ana asked for the terms on Friday.";
  const { drawer, pane } = await openDay(
    homeDeals([], [taskRow(TASK, "Send the terms")]),
    {
      [`GET /activities/${TASK}`]: () =>
        jsonResponse({
          id: TASK,
          kind: "task",
          subject: "Send the terms",
          task_type: "do",
          occurred_at: "2026-09-13T08:00:00Z",
          version: 1,
          is_done: false,
          links: [],
        }),
      [`GET /activities/${TASK}/task-explanation`]: () =>
        jsonResponse({
          task_id: TASK,
          generated_at: "2026-09-13T08:00:00Z",
          generated_by: "model",
          sentences: [{ nature: "fact", text: story, evidence: [] }],
        }),
    },
  );
  expect((await within(pane).findByText(story)).closest("details")).toBeNull();
  const title = within(pane).getByRole("heading", { level: 2 });
  expect(read(title)).toBe("Send the terms");
  expect(title.querySelector("[data-paper]")).not.toBeNull();
  expect(within(pane).getAllByText(story)).toHaveLength(1);
  expectPrint(drawer);
});

it("prints what Margince read in a lead's message", async () => {
  const { drawer, pane } = await openDay(
    withLeads(homeDeals([]), [
      leadRow("l1", { assessment_reason: "Asks for a demo this week." }),
    ]),
  );
  expect(within(pane).getByText("Asks for a demo this week.")).toBeTruthy();
  expect(
    pane.querySelector(".work-detail-topline > .work-detail-due"),
  ).not.toBeNull();
  expectPrint(drawer);
});
