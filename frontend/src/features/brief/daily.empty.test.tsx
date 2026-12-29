/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { wholeEnd } from "../../design-system/voiceend";
import "@testing-library/jest-dom/vitest";
import { act, cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { armHoverIntent } from "../../design-system/hoverintent-testing";
import { formatDayMonth, formatTimeOfDay } from "../../format/format.dates";
import { browserZone, UTC_ZONE } from "../../format/timezone";
import { en } from "../../i18n/en";
import { meetingRow } from "../../testing/brief.fixtures";
import { jsonResponse, stubApi } from "../../testing/brief.testkit";
import { homeDeals, taskRow } from "../../testing/home.fixtures";
import { answer, renderHome } from "../../testing/home.testkit";
import { meFixture, WRITES_RECORDS } from "../../testing/mefixture";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

it("says the day is clear, with the time it was checked, only when nothing is in it", async () => {
  const day = homeDeals();
  answer(day);
  renderHome();
  expect(
    await screen.findByRole("heading", { name: en["daily.clear.title"] }),
  ).toBeTruthy();
  const time = formatTimeOfDay(day.as_of, "en", browserZone());
  expect(
    screen.getByText(en["daily.clear.checked"].replace("{time}", time)),
  ).toBeTruthy();
  expect(document.getElementById("home-deals")).toBeNull();
  expect(document.getElementById("home-leads")).toBeNull();
});

it("keeps the sections, each with one line and the way to add, when only work is due", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(homeDeals([], [taskRow("t1", "Send scope")])),
    "GET /me": () =>
      jsonResponse(meFixture({ rowScope: "all", allow: WRITES_RECORDS })),
  });
  renderHome();
  const deals = await screen.findByText(en["daily.deals.empty"]);
  const dealLine = deals.closest<HTMLElement>(".daily-empty-line");
  if (!dealLine) throw new Error("the deals line is not drawn");
  const add = await within(dealLine).findByRole("link", {
    name: en["daily.add.deal"],
  });
  expect(add.getAttribute("href")).toBe("/#/deals/new");
  const leads = screen.getByText(en["daily.leads.empty"]);
  expect(leads.closest(".daily-empty-line")).toBeTruthy();
  expect(
    screen.queryByRole("heading", { name: en["daily.clear.title"] }),
  ).toBeNull();
});

it("answers an empty Meetings page with a band back to the front page", async () => {
  window.location.hash = "#/?daily=meetings";
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(homeDeals([], [taskRow("t1", "Send scope")])),
    "GET /activities": () =>
      jsonResponse({ data: [], page: { has_more: false } }),
  });
  renderHome();
  const title = await screen.findByRole("heading", {
    level: 3,
    name: en["daily.empty.meetings"],
  });
  const band = title.closest<HTMLElement>(".daily-strip");
  if (!band) throw new Error("the band is not drawn");
  expect(
    within(band).getByRole("button", { name: en["daily.page.back"] }),
  ).toBeTruthy();
  const section = screen.getByRole("region", {
    name: en["daily.page.meetings"],
  });
  expect(section.contains(band)).toBe(true);
  expect(section.querySelector(".daily-section-head")?.textContent).toBe(
    en["daily.page.meetings"],
  );
});

it("heads today's meetings with the page's name and how many the day holds", async () => {
  window.location.hash = "#/?daily=meetings";
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([], [], {
          meetings: [
            meetingRow(
              "m1",
              true,
              new Date(Date.now() + 3_600_000).toISOString(),
            ),
          ],
        }),
      ),
    "GET /activities": () =>
      jsonResponse({
        data: [],
        page: { has_more: false },
        calendar: "connected",
      }),
  });
  renderHome();
  const section = await screen.findByRole("region", {
    name: en["daily.page.meetings"],
  });
  expect(
    await within(section).findByText("Weber GmbH · quarterly review"),
  ).toBeTruthy();
  const head = section.querySelector<HTMLElement>(".daily-section-head");
  if (!head) throw new Error("the section has no head");
  expect(await within(head).findByText("1 meeting today")).toBeTruthy();
  expect(
    within(section).getByRole("heading", {
      level: 3,
      name: en["brief.panel.schedule"],
    }),
  ).toBeTruthy();
});

it("keeps the Meetings head while the day loads and when it cannot be read", async () => {
  window.location.hash = "#/?daily=meetings";
  let answered: (response: Response) => void = () => undefined;
  const calls = stubApi({
    "GET /home/deals": () =>
      new Promise<Response>((resolve) => {
        answered = resolve;
      }),
    "GET /activities": () =>
      jsonResponse({ data: [], page: { has_more: false } }),
  });
  renderHome();
  const name = en["daily.page.meetings"];
  expect(await screen.findByRole("region", { name })).toBeTruthy();
  await vi.waitFor(() =>
    expect(calls.map((call) => call.path)).toContain("/home/deals"),
  );
  answered(jsonResponse({ title: "unavailable", status: 403 }, 403));
  const section = screen.getByRole("region", { name });
  expect(
    await within(section).findByRole("button", { name: en["common.retry"] }),
  ).toBeTruthy();
});

it("shows why a contact is non-sales and distinguishes a lead with no saved assessment", async () => {
  window.location.hash = "#/?daily=leads";
  answer(
    homeDeals([], [], {
      leads: {
        rows: [],
        folded: {
          count: 2,
          entries: [
            {
              id: "a",
              name: "Host",
              score: 0,
              assessment_status: "review",
              lead_intent: "non_sales",
              assessment_reason: "An invitation to speak.",
            },
            {
              id: "b",
              name: "Other",
              score: 0,
              assessment_status: "review",
              activity_year: 2024,
            },
          ],
        },
      },
    }),
  );
  renderHome();
  const host = await screen.findByRole("link", { name: /Host/ });
  expect(host.getAttribute("href")).toContain("leads/a");
  expect(host.textContent).toContain(wholeEnd("An invitation to speak."));
  expect(screen.getByRole("link", { name: /Other/ }).textContent).toContain(
    "2024",
  );
});

it("counts an outside-sales lead on the front and keeps its story on Leads", async () => {
  answer(
    homeDeals([], [taskRow("t1", "Send scope")], {
      leads: {
        rows: [],
        folded: {
          count: 1,
          entries: [
            {
              id: "a",
              name: "Guest host",
              score: 50,
              assessment_status: "review",
              lead_intent: "non_sales",
              assessment_reason: "An invitation to speak.",
            },
          ],
        },
      },
    }),
  );
  renderHome();
  expect(await screen.findByText(/Outside sales: 1/)).toBeTruthy();
  expect(screen.queryByText("Guest host")).toBeNull();
  await userEvent
    .setup()
    .click(screen.getByRole("button", { name: en["daily.leads.seeAll"] }));
  expect(
    await screen.findByRole("link", { name: /Guest host/ }),
  ).toHaveTextContent("An invitation to speak.");
  expect(screen.queryByText("Old import")).toBeNull();
});

it("explains each open lead in the order supplied by the server", async () => {
  answer(
    homeDeals([], [taskRow("t1", "Send scope")], {
      leads: {
        rows: [],
        folded: {
          count: 3,
          entries: [
            {
              id: "a",
              name: "Guest host",
              score: 50,
              assessment_status: "review",
              lead_intent: "non_sales",
              assessment_reason: "An invitation to speak.",
            },
            {
              id: "b",
              name: "Old import",
              score: 25,
              assessment_status: "review",
            },
            {
              id: "c",
              preview: true,
              name: "Recent inquiry",
              preview_basis: "inquiry",
              score: 15,
              assessment_status: "review",
            },
          ],
        },
      },
    }),
  );
  window.location.hash = "#/?daily=leads";
  renderHome();
  expect(
    await screen.findByText(/Without assessment: 2 · Outside sales: 1/),
  ).toBeTruthy();
  expect(screen.getByText("Guest host")).toBeTruthy();
  expect(screen.getByRole("link", { name: /Old import/ })).toHaveTextContent(
    en["lead.assessment.reviewWhy"],
  );
  expect(
    document.querySelectorAll("#home-leads .daily-lead-name"),
  ).toHaveLength(3);
  expect(screen.getByRole("link", { name: /Recent inquiry/ })).toBeTruthy();
  expect(screen.getByText(en["daily.leads.inquiry"])).toBeTruthy();
});

it.each([
  ["connected", true, null],
  ["not_connected", false, en["daily.week.notConnected"]],
  ["unreadable", false, en["daily.week.unread"]],
] as const)(
  "calls a clear day's calendar clear only when it is connected (%s)",
  async (calendar, clear, notice) => {
    stubApi({
      "GET /home/deals": () => jsonResponse(homeDeals()),
      "GET /activities": () =>
        jsonResponse({ data: [], page: { has_more: false }, calendar }),
    });
    renderHome();
    await screen.findByRole("heading", { name: en["daily.clear.title"] });
    const note = document.querySelector(".daily-clear-note");
    if (notice) expect(await screen.findByText(notice)).toBeTruthy();
    else await screen.findByText(new RegExp(en["daily.clear.calendar"]));
    expect(
      note?.textContent?.includes(wholeEnd(en["daily.clear.calendar"])),
    ).toBe(clear);
  },
);

it("opens a shared thread without implying a reply or commercial interest", async () => {
  const name = "Sam Example";
  answer(
    homeDeals([], [taskRow("t1", "Send scope")], {
      leads: {
        rows: [],
        dormant_count: 1000,
        prospects: [
          { id: "a", name, score: 15 },
          { id: "b", name: "Older example", score: 15, activity_year: 2024 },
        ],
        folded: {
          count: 1,
          entries: [
            {
              id: "a",
              name,
              score: 15,
              assessment_status: "review",
              preview: true,
              shared_email_precision: "day",
              shared_email_at: "2026-12-10T12:00:00Z",
            },
          ],
        },
      },
    }),
  );
  renderHome();
  const card = await screen.findByRole("link", { name: /Sam Example/ });
  expect(card.getAttribute("href")).toContain("#/leads/a");
  expect(card.textContent).toContain(
    formatDayMonth("2026-12-10T12:00:00Z", "en", UTC_ZONE),
  );
  expect(within(card).getByText(en["daily.leads.recipient"])).toBeTruthy();
  expect(within(card).getByRole("img", { name: /Potential 15/ })).toBeTruthy();
  expect(screen.queryByRole("link", { name: /Older example/ })).toBeNull();
});

it("only recommends reviewed commercial history and explains the suggested action", async () => {
  answer(
    homeDeals([], [taskRow("t1", "Send scope")], {
      leads: {
        rows: [],
        dormant_count: 1000,
        folded: {
          count: 1,
          entries: [
            {
              id: "team",
              name: "Team history",
              score: 70,
              lead_engagement: "colleague",
            },
          ],
        },
        prospects: [
          {
            id: "older",
            name: "Ari Example",
            title: "VP Sales",
            score: 15,
            assessment_status: "review",
            lead_engagement: "commercial",
            assessment_reason:
              "They asked about a pilot. Ask if it is still planned.",
          },
          {
            id: "ignored",
            name: "Title only",
            score: 99,
            assessment_status: "dormant",
          },
        ],
      },
    }),
  );
  renderHome();
  const card = await screen.findByRole("link", { name: /Ari Example/ });
  expect(card.getAttribute("href")).toContain("#/leads/older");
  expect(card.textContent).toContain(en["daily.leads.revisit"]);
  expect(card.textContent).toContain("VP Sales");
  expect(card.textContent).toContain(wholeEnd("Ask if it is still planned."));
  expect(screen.queryByText("Title only")).toBeNull();
  await userEvent
    .setup()
    .click(screen.getByRole("button", { name: en["daily.leads.seeAll"] }));
  await screen.findByRole("link", { name: /Team history/ });
  expect(screen.getAllByRole("link", { name: /Ari Example/ })).toHaveLength(1);
});

it("keeps the lead count and directory available when every import is bare", async () => {
  answer(
    homeDeals([], [], {
      leads: {
        rows: [],
        folded: {
          count: 1,
          entries: [{ id: "import", name: "No signal", score: 0 }],
        },
      },
    }),
  );
  renderHome();
  await screen.findByText(/Without assessment: 1/);
  expect(screen.queryByRole("link", { name: /No signal/ })).toBeNull();
  expect(
    screen.getByRole("button", { name: en["daily.leads.seeAll"] }),
  ).toBeEnabled();
});

it.each([
  { preview_basis: "inquiry" },
  { lead_engagement: "commercial" },
  { shared_email_at: "2026-12-10T12:00:00Z" },
  { score_hidden: true },
] as const)(
  "keeps a zero-score prospect with %o and leaves a bare import in the directory",
  async (signal) => {
    const inquiry = {
      id: "mail",
      name: "Buyer",
      score: 0,
      ...signal,
    } as const;
    answer(
      homeDeals([], [], {
        leads: {
          rows: [],
          folded: {
            count: 2,
            entries: [{ id: "import", name: "No signal", score: 0 }, inquiry],
          },
        },
      }),
    );
    renderHome();
    await screen.findByRole("link", { name: /Buyer/ });
    expect(screen.queryByText("No signal")).toBeNull();
  },
);

it("gives a reviewed lead a place before job titles and keeps room for the rest", async () => {
  const entries = ["First", "Second", "Third"].map((name) => ({
    arrived_at: "2026-06-01T00:00:00Z",
    id: name,
    name,
    score: 15,
  }));
  answer(
    homeDeals([], [], {
      leads: {
        rows: [],
        folded: {
          count: 4,
          entries: [
            ...entries,
            {
              id: "buyer",
              name: "Pilot buyer",
              score: 10,
              lead_engagement: "commercial",
              assessment_reason: "Asked for a pilot in June.",
            },
          ],
        },
      },
    }),
  );
  renderHome();
  await screen.findByRole("link", { name: /Pilot buyer/ });
  expect(screen.getByRole("link", { name: /First/ })).toHaveTextContent(
    en["lead.assessment.reviewWhy"],
  );
  expect(screen.getByRole("link", { name: /Second/ })).toBeTruthy();
  expect(screen.queryByRole("link", { name: /Third/ })).toBeNull();
});

it("keeps team history off the front page even when there is no priority buyer", async () => {
  const history = {
    id: "team",
    name: "Past contact",
    score: 5,
    lead_engagement: "colleague",
    assessment_reason: "Alex sent the scope in May. Leave it with Alex.",
  } as const;
  answer(
    homeDeals([], [], {
      leads: {
        rows: [],
        folded: {
          count: 5,
          entries: [
            ...["One", "Two", "Three"].map((name) => ({
              id: name,
              name,
              score: 15,
            })),
            {
              ...history,
              id: "vendor",
              name: "Supplier",
              lead_intent: "vendor",
            },
            history,
          ],
        },
      },
    }),
  );
  renderHome();
  await screen.findByRole("link", { name: /Three/ });
  expect(screen.queryByRole("link", { name: /Supplier/ })).toBeNull();
  expect(screen.queryByRole("link", { name: /Past contact/ })).toBeNull();
});

it("keeps networking in the lead directory and uses front page space for prospects", async () => {
  answer(
    homeDeals([], [taskRow("t1", "Send scope")], {
      sections: {
        ...homeDeals().sections,
        leads: { state: "partial", failed_sources: ["mail"] },
      },
      leads: {
        rows: [],
        folded: {
          count: 5,
          entries: [
            {
              id: "first",
              name: "Director",
              score: 15,
              title: "Director",
              assessment_status: "review",
            },
            {
              id: "a",
              name: "Network contact",
              score: 0,
              lead_engagement: "networking",
              assessment_reason: "Met at a conference.",
            },
            ...["One", "Two", "Three"].map((name) => ({
              id: name,
              name,
              score: 15,
            })),
          ],
        },
      },
    }),
  );
  renderHome();
  await screen.findByRole("link", { name: /Director/ });
  expect(screen.queryByText("Network contact")).toBeNull();
  expect(screen.queryByText(en["daily.leads.revisit"])).toBeNull();
  expect(
    Array.from(
      document.querySelectorAll("#home-leads .daily-lead-name"),
      (node) => node.textContent,
    ),
  ).toEqual(["Director", "One", "Two"]);
  expect(screen.getAllByText(en["daily.leads.qualify"])).toHaveLength(1);
  expect(screen.getByRole("link", { name: /Director/ })).toHaveTextContent(
    en["lead.assessment.reviewWhy"],
  );
  for (const card of document.querySelectorAll("#home-leads .daily-lead-card"))
    expect(
      card.querySelector("[data-voice], .deal-say-plain")?.textContent?.trim(),
    ).toBeTruthy();
});

it("keeps the vendor and waiting labels when a review mentions networking", async () => {
  const contact = {
    score: 15,
    lead_engagement: "networking",
    assessment_reason: "Met at a conference.",
  } as const;
  answer(
    homeDeals([], [], {
      leads: {
        rows: [],
        folded: {
          count: 2,
          entries: [
            {
              ...contact,
              id: "a",
              name: "Morgan",
              assessment_status: "review",
              lead_intent: "vendor",
            },
            {
              ...contact,
              id: "b",
              name: "Taylor",
              assessment_status: "waiting",
            },
          ],
        },
      },
    }),
  );
  window.location.hash = "#/?daily=leads";
  renderHome();
  expect(await screen.findByRole("link", { name: /Morgan/ })).toHaveTextContent(
    en["lead.intent.vendor"],
  );
  expect(screen.getByRole("link", { name: /Taylor/ })).toHaveTextContent(
    en["lead.assessment.waiting"],
  );
  expect(screen.queryByText(en["lead.engagement.networking"])).toBeNull();
});

it.each([false, true])(
  "explains the Home score without loading the record (keyboard %s)",
  async (focus) => {
    const user = userEvent.setup();
    armHoverIntent();
    answer(
      homeDeals([], [], {
        leads: {
          rows: [],
          folded: {
            count: 2,
            entries: [
              { id: "b", name: "Robin", score: 0, score_hidden: true },
              {
                id: "a",
                name: "Morgan",
                score: 15,
                score_reason: "decision_maker_title",
              },
            ],
          },
        },
      }),
    );
    renderHome();
    const label = "Potential 15/100 · Fit · Decision-maker title";
    const ring = await screen.findByRole("img", { name: label });
    expect(
      within(screen.getByRole("link", { name: /Robin/ })).queryByRole("img"),
    ).toBeNull();
    if (focus) {
      const link = screen.getByRole("link", { name: /Morgan/ });
      act(() => link.focus());
      expect(within(link).getByRole("status")).toHaveTextContent(label);
    } else {
      await user.hover(ring);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(label);
    }
  },
);

it("dates a reviewed quiet day without asking for work", async () => {
  const day = homeDeals();
  answer({ ...day, plan: { mode: "quiet", items: [], as_of: day.as_of } });
  renderHome();
  expect(
    await screen.findByRole("heading", { name: en["daily.clear.title"] }),
  ).toBeTruthy();
  expect(screen.getByText(/AI review from/)).toBeTruthy();
});

it("dates the next task on a future lead card", async () => {
  answer(
    homeDeals([], [taskRow("t1", "Send scope")], {
      leads: {
        rows: [],
        folded: {
          count: 1,
          entries: [
            {
              id: "a",
              name: "Sam",
              score: 12,
              preview: true,
              preview_basis: "task",
              next_attempt: {
                subject: "Confirm volume",
                at: "2030-08-13T12:00:00Z",
                has_time: false,
              },
            },
          ],
        },
      },
    }),
  );
  renderHome();
  const card = await screen.findByRole("link", { name: /Sam/ });
  expect(card).toHaveTextContent("Confirm volume");
  expect(card).toHaveTextContent(/Aug.*13|13.*Aug/);
});
