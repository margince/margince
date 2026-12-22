/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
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
import { meFixture, WRITES_RECORDS } from "../../testing/mefixture";
import { BriefScreen } from "./brief";
import { rowsOf } from "./home.drawerread";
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
          leadRow("a", {
            name: "Pool Lead",
            unassigned: true,
            score_reason: "decision_maker_title",
          }),
          leadRow("b", {
            name: "Phone Lead",
            unassigned: true,
            channels: { email: false, call: true },
            action: { kind: "call" },
          }),
        ),
      ),
  });
  const user = userEvent.setup();
  render(<BriefScreen />);
  expect(
    await screen.findAllByText(new RegExp(`· ${en["home.lead.unassigned"]}$`)),
  ).toHaveLength(2);
  // Each card opens its lead in the drawer, where the lead is taken.
  for (const [name, take] of [
    ["Pool Lead", "Take and reply: Pool Lead"],
    ["Phone Lead", "Take and call: Phone Lead"],
  ]) {
    await user.click(leadCard(name));
    const drawer = await screen.findByRole("dialog");
    expect(
      await within(drawer).findByRole("button", { name: take }),
    ).toBeTruthy();
    if (name === "Pool Lead") {
      const heading = within(drawer).getByRole("heading", { name });
      heading.focus();
      await user.tab();
      const ring = await within(drawer).findByRole("img", {
        name: /Decision-maker title/,
      });
      expect(document.activeElement).toContainElement(ring);
    }
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  }
});

/** A lead's card on the front page, which is one button. */
function leadCard(name: string): HTMLElement {
  const card = screen.getByText(name).closest("button");
  if (!card) throw new Error(`no card for ${name}`);
  return card;
}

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
  // The card opens the drawer on the lead; the lead is taken from its panel.
  await screen.findByText("Pool Lead");
  await user.click(leadCard("Pool Lead"));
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
  const line = await screen.findByText(/3 leads, next due/);
  // The folded leads stay one press away, on the paper's Leads page.
  expect(
    within(line.closest("section") ?? document.body).getByRole("button", {
      name: en["daily.leads.seeAll"],
    }),
  ).toBeTruthy();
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
  expect(dormant.parentElement).toHaveTextContent(
    "7 open leads on Home · 4 dormant leads",
  );
  const params = new URLSearchParams(
    dormant.getAttribute("href")?.split("?")[1],
  );
  expect(params.get("status")).toBe("dormant");
  expect(params.get("owner_id")).toBe("00000000-0000-4000-8000-000000000001");
  expect(screen.getByText("2 leads, nothing due")).toBeTruthy();
  expect(screen.getByText(en["lead.assessment.automatic"])).toBeTruthy();
  expect(screen.getByText("The buyer is away until Monday.")).toBeTruthy();
  expect(screen.queryByText(/overdue by/)).toBeNull();
  expect(
    buildQueue(day, Date.now(), "en", browserZone()).filter(
      (entry) => entry.kind === "lead",
    ),
  ).toHaveLength(1);
});

it("offers the buyer's qualification preview only with deal rights and a usable address", async () => {
  const me = meFixture({ allow: WRITES_RECORDS });
  const fields = {
    lead_intent: "buyer" as const,
    suggest_deal: true,
    assessment_reason: "The buyer asked for a quote.",
  };
  const id = "456f07ca-bbe2-47d6-98a5-6ef1fad00abc";
  const day = homeWith(
    leadRow(id, fields),
    leadRow("unassigned", { ...fields, unassigned: true }),
    leadRow("no-email", { ...fields, channels: { email: false, call: true } }),
    leadRow("host", {
      ...fields,
      lead_intent: "non_sales",
      assessment_reason: "Podcast invitation.",
    }),
    leadRow("vendor", {
      ...fields,
      lead_intent: "vendor",
      assessment_reason: "A supplier pitch.",
    }),
  );
  day.review = {
    coverage: "complete",
    first: `lead:${id}`,
    decisions: [
      {
        obligation: `lead:${id}`,
        action: "check",
        why: "Check the requested scope.",
      },
    ],
  };
  stubApi({
    "GET /me": () => jsonResponse(me),
    "GET /home/deals": () => jsonResponse(day),
  });
  render(<BriefScreen />);
  const links = await screen.findAllByRole("link", {
    name: en["lead.intent.reviewDeal"],
  });
  expect(links).toHaveLength(2);
  for (const link of links)
    expect(link.getAttribute("href")).toContain(
      `leads/${id}?action=review-deal`,
    );
  // The front page previews three leads; the Leads page lists the fourth.
  await userEvent
    .setup()
    .click(
      within(
        screen.getByRole("group", { name: en["daily.sections"] }),
      ).getByRole("button", { name: en["daily.page.leads"] }),
    );
  expect(await screen.findByText(en["lead.intent.vendor"])).toBeTruthy();
  expect(await screen.findByText(en["lead.intent.nonSales"])).toBeTruthy();
});
it("shows the buyer's reason but no deal link without permissions", async () => {
  const reason = "The buyer requested pricing.";
  const day = homeWith(
    leadRow("buyer", {
      lead_intent: "buyer",
      suggest_deal: true,
      assessment_reason: reason,
    }),
  );
  stubApi({ "GET /home/deals": () => jsonResponse(day) });
  render(<BriefScreen />);
  await screen.findByText(reason);
  expect(
    screen.queryByRole("link", { name: en["lead.intent.reviewDeal"] }),
  ).toBeNull();
});

it.each(["delivery_failed", "automatic_reply"] as const)(
  "never treats %s as a buyer answer even on an old answered row",
  async (assessment_status) => {
    const day = homeWith(
      leadRow("old", {
        name: "Ali",
        state: "answered",
        assessment_status,
        score: 99,
        suggest_deal: true,
        lead_intent: "buyer",
        action: { kind: "email" },
      }),
    );
    stubApi({
      "GET /home/deals": () => jsonResponse(day),
      "GET /me": () => jsonResponse(meFixture({ allow: WRITES_RECORDS })),
    });
    render(<BriefScreen />);
    const label =
      assessment_status === "delivery_failed"
        ? en["lead.assessment.failed"]
        : en["lead.assessment.automatic"];
    const row = await screen.findByText(label);
    expect(row).toBeTruthy();
    expect(screen.queryByText(en["home.lead.sentence.answered"])).toBeNull();
    expect(screen.queryByRole("button", { name: /Reply: Ali/ })).toBeNull();
    expect(
      screen.queryByRole("link", { name: en["lead.intent.reviewDeal"] }),
    ).toBeNull();
  },
);

it("keeps the real deadline in Today and the newest inquiry first on the Leads tab", () => {
  const deadline = "2026-01-02T10:00:00Z";
  const day = withLeads(homeDeals(), [
    leadRow("fresh", { rank: 0, state: "answered", lead_intent: "vendor" }),
    leadRow("urgent", {
      rank: 1,
      state: "reply_due",
      reply: { sla_deadline_at: deadline, state: "breached" },
    }),
  ]);
  const queue = buildQueue(day, 0, "en", browserZone());
  expect(queue[0]).toMatchObject({ key: "lead:urgent", at: deadline });
  const tab = rowsOf("leads", {
    queue,
    round: { rows: [], total: 0, cleared: null, begun: false },
    waiting: [],
    deals: [],
  });
  expect(tab.map((row) => row.key)).toEqual(["lead:fresh", "lead:urgent"]);
});
