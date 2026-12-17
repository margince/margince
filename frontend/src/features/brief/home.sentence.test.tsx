/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { homeDealsKey } from "../../lib/homedeals";
import { jsonResponse, stubApi } from "../../testing/brief.testkit";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import { answer, renderHome } from "../../testing/home.testkit";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

// The front page's lead when no recommendation leads: what it says about the
// day, and its one way on to the Worklist.

async function sentence(): Promise<HTMLElement> {
  return await waitFor(() => {
    const line = document.getElementById("brief-today");
    if (!line?.textContent) throw new Error("the lead is not drawn");
    return line;
  });
}

/** The lead's own Worklist button; the Other work section carries another. */
async function leadButton(): Promise<HTMLElement | null> {
  const lead = (await sentence()).closest("article");
  if (!lead) throw new Error("the lead is not an article");
  return within(lead).queryByRole("button", { name: en["home.workThrough"] });
}

it("sends the reader to the Worklist, without a count, when work is due and nothing leads", async () => {
  answer(
    homeDeals(
      [
        dealRow("a", "act_now"),
        dealRow("b", "act_now"),
        dealRow("c", "review"),
      ],
      [taskRow("t1", "One"), taskRow("t2", "Two")],
    ),
  );
  renderHome();
  const line = await sentence();
  expect(line.textContent).toBe(en["daily.priority.list"]);
  expect(line.textContent).not.toMatch(/\d/);
  const button = await leadButton();
  expect(button?.textContent).toBe(en["home.workThrough"]);
});

it("offers the Worklist from the lead for a suggested call alone", async () => {
  answer(homeDeals([dealRow("s", "suggested")]));
  renderHome();
  expect((await sentence()).textContent).toBe(en["daily.priority.list"]);
  expect(await leadButton()).toBeTruthy();
});

it("does not say anything is all clear under the deal list", async () => {
  answer(homeDeals([dealRow("w", "waiting")]));
  renderHome();
  await screen.findByText("Deal w");
  expect(screen.queryByText("No deal needs you today.")).toBeNull();
});

it("never says all clear when a source could not be read", async () => {
  answer(
    homeDeals([], [], {
      sections: {
        deals: { state: "failed", failed_sources: ["mail"] },
        leads: { state: "loaded" },
        other_work: { state: "loaded" },
        meetings: { state: "loaded" },
      },
    }),
  );
  renderHome();
  const line = await sentence();
  expect(line.textContent).toContain(en["home.sentence.unread"]);
  expect(line.textContent).not.toContain(en["daily.priority.quiet"]);
});

it("calls the day quiet, with no way to an empty Worklist, only when every source answered", async () => {
  answer(homeDeals());
  renderHome();
  expect((await sentence()).textContent).toBe(en["daily.priority.quiet"]);
  expect(await leadButton()).toBeNull();
});

it("marks the deals it still shows as last known after a refresh failed", async () => {
  let failing = false;
  stubApi({
    "GET /home/deals": () =>
      failing
        ? jsonResponse({ code: "internal", detail: "down" }, 500)
        : jsonResponse(homeDeals([dealRow("a", "act_now")])),
  });
  const { client } = renderHome();
  await screen.findByText("Deal a");
  failing = true;
  await client.invalidateQueries({ queryKey: homeDealsKey });
  const deals = document.getElementById("home-deals");
  if (!deals) throw new Error("the deals section is not drawn");
  await waitFor(() =>
    expect(deals.querySelector(".surfacestate-stale")?.textContent).toMatch(
      /failed\./,
    ),
  );
  expect(within(deals).getByText("Deal a")).toBeTruthy();
});

it("says part of today could not be read beside the deals it could read", async () => {
  answer(
    homeDeals([dealRow("a", "act_now")], [], {
      sections: {
        deals: { state: "loaded" },
        leads: { state: "failed", failed_sources: ["mail"] },
        other_work: { state: "loaded" },
        meetings: { state: "loaded" },
      },
    }),
  );
  renderHome();
  expect((await sentence()).textContent).toBe(en["home.sentence.unread"]);
  const deals = document.getElementById("home-deals");
  if (!deals) throw new Error("the deals section is not drawn");
  expect(within(deals).getByText("Deal a")).toBeTruthy();
});

it("says a part could not be read, not that the day is quiet, when the refresh failed on an empty day", async () => {
  let failing = false;
  stubApi({
    "GET /home/deals": () =>
      failing
        ? jsonResponse({ code: "internal", detail: "down" }, 500)
        : jsonResponse(homeDeals()),
  });
  const { client } = renderHome();
  expect((await sentence()).textContent).toBe(en["daily.priority.quiet"]);
  failing = true;
  await client.invalidateQueries({ queryKey: homeDealsKey });
  await waitFor(() =>
    expect(document.getElementById("brief-today")?.textContent).toBe(
      en["home.sentence.unread"],
    ),
  );
});

it("tells a screen reader how many items the lead's Worklist button opens", async () => {
  answer(homeDeals([dealRow("a", "act_now")], [taskRow("t1", "One")]));
  renderHome();
  const button = await leadButton();
  const described = button?.getAttribute("aria-describedby");
  expect(described && document.getElementById(described)?.textContent).toBe(
    "Opens 2 items",
  );
});
