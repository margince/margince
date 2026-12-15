/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { HomeDealRow } from "../../lib/homedeals";
import { readingsDay } from "../../testing/brief.fixtures";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import { BriefScreen } from "./brief";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const customerReply = {
  ...taskRow("m1", "Reply to Anna"),
  source: "customer_waiting" as const,
};

function answer() {
  stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals([], [customerReply])),
  });
}

it("opens the item a morning mail links, then clears the dial", async () => {
  answer();
  window.location.hash = "#/home?focus=customer_waiting-m1";
  render(<BriefScreen />);
  await waitFor(() =>
    expect(screen.getAllByRole("dialog").length).toBeGreaterThan(0),
  );
  await waitFor(() => expect(window.location.hash).not.toContain("focus="));
});

it("opens the deal whose task action is the item a mail links", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals(
          [
            dealRow("d1", "act_now", {
              action: {
                kind: "open_task",
                task_id: "t9",
                label: { verb: "Open" },
              },
            } as Partial<HomeDealRow>),
          ],
          [],
        ),
      ),
  });
  window.location.hash = "#/home?focus=task-t9";
  render(<BriefScreen />);
  await waitFor(() => expect(window.location.hash).toContain("/deals/d1"));
  expect(window.location.hash).not.toContain("focus=");
});

it("opens the deal whose source record is the item a mail links", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals(
          [
            dealRow("d2", "waiting", {
              source: {
                kind: "exchange",
                ref: { type: "activity", id: "a7", label: "Call" },
              },
            } as Partial<HomeDealRow>),
          ],
          [],
        ),
      ),
  });
  window.location.hash = "#/home?focus=conversation_claim-a7";
  render(<BriefScreen />);
  await waitFor(() => expect(window.location.hash).toContain("/deals/d2"));
});

it("opens the full Worklist with the row selected when Home does not hold it", async () => {
  stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals([], [])),
    "GET /worklist": () => jsonResponse(readingsDay({}, [])),
  });
  window.location.hash = "#/home?focus=notice_case-n1";
  render(<BriefScreen />);
  await waitFor(() =>
    expect(window.location.hash).toContain("selected=notice_case-n1"),
  );
  expect(window.location.hash).toContain("queue=1");
  expect(window.location.hash).toContain("queue_scope=mine");
  expect(window.location.hash).not.toContain("focus=");
  await screen.findByRole("dialog");
});

it("selects the deal row a mail links and stays on Home", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([dealRow("d1", "act_now"), dealRow("d2", "act_now")], []),
      ),
  });
  window.location.hash = "#/home?deal=d2";
  render(<BriefScreen />);
  const linked = (await screen.findByText("Deal d2")).closest("button, a");
  expect(linked).toHaveAttribute("aria-current", "true");
  expect(screen.getByText("Deal d1").closest("button, a")).not.toHaveAttribute(
    "aria-current",
  );
  expect(window.location.hash).toContain("#/home");
  expect(window.location.hash).not.toContain("/deals/");
});

it("opens the record of a linked deal that Home no longer lists", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(homeDeals([dealRow("d1", "act_now")], [])),
  });
  window.location.hash = "#/home?deal=gone";
  render(<BriefScreen />);
  await waitFor(() => expect(window.location.hash).toContain("/deals/gone"));
});
