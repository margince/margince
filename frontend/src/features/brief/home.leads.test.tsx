/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { browserZone } from "../../format/timezone";
import { en } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import {
  dealRow,
  homeDeals,
  leadRow,
  withLeads,
} from "../../testing/home.fixtures";
import { BriefScreen } from "./brief";
import { buildQueue } from "./home.queue";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const minutesFromNow = (minutes: number) =>
  new Date(Date.now() + minutes * 60_000).toISOString();

const skew = () =>
  new Response(
    JSON.stringify({
      type: "about:blank",
      title: "Conflict",
      status: 409,
      code: "version_skew",
    }),
    { status: 409, headers: { "Content-Type": "application/json" } },
  );

function homeWith(...rows: ReturnType<typeof leadRow>[]) {
  return withLeads(homeDeals([dealRow("d1", "act_now")]), rows);
}

it("shows a late first reply as overdue and a running one as time left", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeWith(
          leadRow("late", {
            name: "Late Lead",
            reply: { sla_deadline_at: minutesFromNow(-61), state: "breached" },
          }),
          leadRow("soon", {
            name: "Soon Lead",
            reply: {
              sla_deadline_at: minutesFromNow(42),
              state: "within_target",
            },
          }),
        ),
      ),
  });
  render(<BriefScreen />);
  expect(await screen.findByText("overdue by 1h 1m")).toBeTruthy();
  expect(screen.getByText(/4[12]m left/)).toBeTruthy();
});

it("marks an unassigned lead and offers the two take buttons", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeWith(
          leadRow("a", { name: "Pool Lead", unassigned: true }),
          leadRow("b", {
            name: "Phone Lead",
            unassigned: true,
            channels: { email: false, call: true },
            action: { kind: "call" },
          }),
        ),
      ),
  });
  render(<BriefScreen />);
  expect(await screen.findAllByText(en["home.lead.unassigned"])).toHaveLength(
    2,
  );
  expect(
    screen.getByRole("button", { name: "Take and reply: Pool Lead" }),
  ).toBeTruthy();
  expect(
    screen.getByRole("button", { name: "Take and call: Phone Lead" }),
  ).toBeTruthy();
});

it("takes the lead with the version it was read at, and says who won when it is lost", async () => {
  const user = userEvent.setup();
  const claims: Request[] = [];
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeWith(
          leadRow("a", { name: "Pool Lead", unassigned: true, version: 7 }),
        ),
      ),
    "POST /records/lead/a/claim": () => skew(),
    "GET /leads/a": () => jsonResponse({ id: "a", owner_id: "u2", version: 8 }),
  });
  const fetchMock = vi.mocked(fetch);
  render(<BriefScreen />);
  // The row opens the drawer on the lead; the lead is taken from its panel.
  await user.click(
    await screen.findByRole("button", { name: "Take and reply: Pool Lead" }),
  );
  const drawer = await screen.findByRole("dialog");
  await user.click(
    await within(drawer).findByRole("button", {
      name: "Take and reply: Pool Lead",
    }),
  );
  await waitFor(() =>
    expect(screen.getByText(en["home.lead.takenByColleague"])).toBeTruthy(),
  );
  for (const [input] of fetchMock.mock.calls) {
    if (
      input instanceof Request &&
      input.url.endsWith("/records/lead/a/claim")
    ) {
      claims.push(input);
    }
  }
  expect(claims).toHaveLength(1);
  expect(claims[0].headers.get("If-Match")).toContain("7");
  expect(
    within(drawer).queryByRole("button", { name: "Take and reply: Pool Lead" }),
  ).toBeNull();
});

it("lists leads below deals and puts a first reply before a dated callback in the queue", () => {
  const day = withLeads(
    homeDeals([
      dealRow("d1", "act_now", {
        due: { at: minutesFromNow(120), has_time: true, owner: "seller" },
      }),
    ]),
    [
      leadRow("a", {
        reply: { sla_deadline_at: minutesFromNow(5), state: "at_risk" },
      }),
    ],
  );
  const queue = buildQueue(day, Date.now(), "en", browserZone());
  expect(queue.map((entry) => entry.key)).toEqual(["lead:a", "deal:d1"]);
});

it("folds the leads that owe nothing today into one line", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        withLeads(homeDeals(), [leadRow("a")], {
          count: 3,
          next_due_at: minutesFromNow(26 * 60),
        }),
      ),
  });
  render(<BriefScreen />);
  const line = await screen.findByText(/3 more leads, next due/);
  expect(
    within(line.closest("section") ?? document.body).getAllByRole("link")
      .length,
  ).toBeGreaterThan(0);
});

it("shows a lead that was answered today as waiting for an answer, not as a row", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse({
        ...withLeads(homeDeals(), [leadRow("a", { name: "Open Lead" })]),
        leads: {
          rows: [leadRow("a", { name: "Open Lead" })],
          waiting: [
            {
              id: "w",
              name: "Answered Lead",
              company: "Acme",
              replied_at: minutesFromNow(-30),
            },
          ],
        },
      }),
  });
  render(<BriefScreen />);
  const waiting = await screen.findByText(
    new RegExp(en["home.lead.replySent"]),
  );
  expect(waiting.closest("li")?.textContent).toContain("Answered Lead, Acme");
  expect(
    screen.queryByRole("button", { name: /Reply: Answered Lead/ }),
  ).toBeNull();
});

it("keeps dormant leads out of the work count and links to the seller's list", async () => {
  const day = homeWith(
    leadRow("a", {
      assessment_status: "automatic_reply",
      assessment_reason: "The buyer is away until Monday.",
      action: { kind: "open_lead" },
      reply: { state: "breached", sla_deadline_at: minutesFromNow(-60) },
    }),
  );
  day.leads.dormant_count = 4;
  day.leads.folded = { count: 2 };
  stubApi({ "GET /home/deals": () => jsonResponse(day) });
  render(<BriefScreen />);
  const dormant = await screen.findByRole("link", { name: "4 dormant leads" });
  const params = new URLSearchParams(
    dormant.getAttribute("href")?.split("?")[1],
  );
  expect(params.get("status")).toBe("dormant");
  expect(params.get("owner_id")).toBe("00000000-0000-4000-8000-000000000001");
  expect(screen.getByText("2 more leads, nothing due")).toBeTruthy();
  expect(screen.getByText(en["lead.assessment.automatic"])).toBeTruthy();
  expect(screen.getByText("The buyer is away until Monday.")).toBeTruthy();
  expect(screen.queryByText(/overdue by/)).toBeNull();
  expect(
    buildQueue(day, Date.now(), "en", browserZone()).filter(
      (entry) => entry.kind === "lead",
    ),
  ).toHaveLength(1);
});
