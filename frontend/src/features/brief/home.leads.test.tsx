/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { INQUIRY_FIRST_SOURCE } from "../../components/websiteinquiry.fixtures";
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

function homeWith(...rows: ReturnType<typeof leadRow>[]) {
  return withLeads(homeDeals([dealRow("d1", "act_now")]), rows);
}

it("reserves the front page for sales inquiries and keeps the vendor on Leads", async () => {
  const rows = [
    leadRow("pitch", {
      rank: 1,
      lead_intent: "vendor",
      assessment_reason: "They sell training.",
    }),
    leadRow("one", { rank: 2 }),
    leadRow("two", { rank: 3 }),
    leadRow("buyer", {
      rank: 4,
      lead_intent: "buyer",
      assessment_reason: "They asked for a quote.",
    }),
  ];
  stubApi({ "GET /home/deals": () => jsonResponse(homeWith(...rows)) });
  render(<BriefScreen />);
  expect(await screen.findByText(/They asked for a quote/)).toBeVisible();
  expect(screen.queryByText("Lead pitch")).toBeNull();
  const user = userEvent.setup();
  await user.click(
    screen.getByRole("button", { name: en["daily.leads.seeAll"] }),
  );
  expect(await screen.findByText("Lead pitch")).toBeVisible();
});

it("shows the original inquiry before the first assessment", async () => {
  const id = "01a00000-aaaa-7000-8000-000000000039";
  const request = "Can you quote for six sites?".padEnd(318, "a");
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(homeWith(leadRow("new", { last_inbound_id: id }))),
    [`GET /activities/${id}`]: () =>
      jsonResponse({
        id,
        kind: "email",
        subject: "Request for a proposal",
        body: `${request}🇩🇪 Further details inside.`,
      }),
  });
  render(<BriefScreen />);
  const words = await screen.findByText(`${request}🇩🇪…`);
  expect(words).toBeVisible();
  expect(words.closest("[data-voice]")).toBeNull();
});

it("uses the complete form message even when the note is shorter", async () => {
  const { id } = INQUIRY_FIRST_SOURCE;
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(homeWith(leadRow("new", { last_inbound_id: id }))),
    [`GET /activities/${id}`]: () => jsonResponse(INQUIRY_FIRST_SOURCE),
  });
  render(<BriefScreen />);
  expect(
    await screen.findByText(
      "Please call me about a quote. We need it by Friday.",
    ),
  ).toBeVisible();
});

it("keeps the reply status when the incoming message is withheld", async () => {
  const id = "01a00000-aaaa-7000-8000-000000000039";
  const calls = stubApi({
    "GET /home/deals": () =>
      jsonResponse(homeWith(leadRow("new", { last_inbound_id: id }))),
    [`GET /activities/${id}`]: () =>
      jsonResponse({
        id,
        kind: "email",
        content_state: "withheld",
        subject: "Private subject",
        body: "Private words",
      }),
  });
  render(<BriefScreen />);
  const said = await screen.findByText(en["home.lead.sentence.reply_due"]);
  expect(said).toBeVisible();
  expect(said.closest("[data-voice]")).not.toBeNull();
  expect(calls.some((call) => call.path.includes(id))).toBe(true);
  expect(screen.queryByText(/Private/)).toBeNull();
});

it("keeps the missing source warning when only a vendor replied", async () => {
  const day = homeWith(leadRow("pitch", { lead_intent: "vendor" }));
  stubApi({
    "GET /home/deals": () =>
      jsonResponse({
        ...day,
        sections: {
          ...day.sections,
          leads: { state: "partial", failed_sources: ["mail"] },
        },
      }),
  });
  render(<BriefScreen />);
  expect(await screen.findByText(/This list may be incomplete/)).toBeVisible();
  expect(screen.queryByText(en["daily.review.outsideSales"])).toBeNull();
});

it("keeps a commercial lead in view when a quiet list starts with vendors", async () => {
  const entries = [
    ...["one", "two", "three"].map((id) => ({
      id,
      name: id,
      score: 20,
      lead_intent: "vendor",
    })),
    {
      id: "buyer",
      name: "Buyer",
      score: 10,
      lead_engagement: "commercial",
      assessment_reason: "Asked for a price.",
    },
  ];
  stubApi({
    "GET /home/deals": () =>
      jsonResponse({
        ...homeWith(),
        leads: { rows: [], folded: { count: 4, entries } },
      }),
  });
  render(<BriefScreen />);
  expect(await screen.findByText("Asked for a price.")).toBeVisible();
  expect(screen.queryByText("one")).toBeNull();
});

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

it("offers an unassigned lead to be opened first and handed on second, on its card", async () => {
  stubApi({
    "GET /me": () => jsonResponse(meFixture({ allow: WRITES_RECORDS })),
    "GET /home/deals": () =>
      jsonResponse(
        homeWith(
          leadRow("a", { name: "Pool Lead", unassigned: true }),
          leadRow("b", {
            name: "Phone Lead",
            unassigned: true,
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
  for (const name of ["Pool Lead", "Phone Lead"]) {
    const card = screen.getByText(name).closest("li");
    if (!card) throw new Error(`no card for ${name}`);
    expect(
      within(card)
        .getAllByRole("button")
        .map((button) => button.getAttribute("aria-label"))
        .filter((label) => label?.endsWith(`: ${name}`)),
    ).toEqual([`Open lead: ${name}`, `Assign to a colleague: ${name}`]);
    expect(
      within(card).getByRole("button", { name: `Open lead: ${name}` })
        .classList,
    ).toContain("btn-ghost");
  }
  await user.click(
    screen.getByRole("button", { name: "Open lead: Phone Lead" }),
  );
  expect(window.location.hash).toBe("#/leads/b");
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
