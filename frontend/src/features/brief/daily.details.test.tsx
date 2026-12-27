/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ExtensionDescriptor } from "@composition/extensions";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { jsonResponse, stubApi } from "../../testing/brief.testkit";
import { dealRow, homeDeals, leadRow } from "../../testing/home.fixtures";
import { answer, renderHome } from "../../testing/home.testkit";
import { meeting } from "../../testing/meetingfixture";
import {
  meRoute,
  StoryProviders,
  storyQueryClient,
} from "../../testing/story-utils";
import { DailyCalendar } from "./daily.calendar";
import { dailyFront } from "./daily.model";
import { DailyMovedAlone } from "./daily.moved";
import { DailyPriority } from "./daily.priority";
import { dealTasks } from "./daily.tasks";
import { DailyWeek } from "./daily.week";
import { HomeSections } from "./home.sections";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const DAY = 86_400_000;
const PAST = "2020-01-06T09:00:00Z";
const LATE = { owner: "seller", at: PAST, has_time: false } as const;
const UNREVIEWED: Partial<HomeDeals> = {
  plan: { mode: "working", items: [] },
};

const id = (n: number) =>
  `7c1e2d3f-5a6b-4c7d-8e9f-${String(n).padStart(12, "0")}`;
const deal = (n: number, extra: Partial<HomeDealRow> = {}) =>
  dealRow(id(n), "act_now", { rank: n, ...extra });

const booked = (n: number, days: number) =>
  meeting(
    `00000000-0000-4000-8000-00000000009${n}`,
    new Date(Date.now() + days * DAY).toISOString(),
    `Meeting ${n}`,
    "booked",
  );
const calendar = (rows: unknown[], diary = "connected") =>
  jsonResponse({ data: rows, page: { has_more: false }, calendar: diary });

function drawn(node: React.ReactNode) {
  render(<StoryProviders client={storyQueryClient()}>{node}</StoryProviders>);
}

function drawLead(data: HomeDeals) {
  drawn(
    <DailyPriority
      data={data}
      front={dailyFront(data, false, dealTasks(data, undefined))}
      pending={false}
      stale={false}
    />,
  );
}

it("shows the deal's stage, value, win chance and lateness before the first AI review", () => {
  const row = deal(1, { due: LATE, win_probability: 62 });
  drawLead(homeDeals([row], [], UNREVIEWED));
  const strip = document.querySelector<HTMLElement>(".daily-strip");
  if (!strip) throw new Error("nothing stands in for the advice");
  const words = within(strip);
  expect(words.getByText(en["daily.priority.noReview"])).toBeTruthy();
  expect(words.getByText(/^overdue since/)).toBeTruthy();
  expect(words.getByText(en["daily.lead.stage"])).toBeTruthy();
  expect(words.getByText(en["daily.lead.value"])).toBeTruthy();
  expect(words.getByText(/62/)).toBeTruthy();
  expect(words.getByText(/^Opens \d+ item/).className).not.toContain("sr-only");
});

it("shows a lead's potential before the first AI review", () => {
  const data = homeDeals([], [], {
    ...UNREVIEWED,
    leads: { rows: [leadRow("l", { score: 88, score_reason: "Asked twice" })] },
  });
  drawLead(data);
  const facts = document.querySelector(".daily-strip-facts");
  expect(facts?.textContent).toContain("88");
});

it("says since when a deal in Up next is overdue", () => {
  const words = [1, 2, 3].map((n) => ({
    obligation: `deal:${id(n)}`,
    action: "act" as const,
    why: `Why ${n}.`,
  }));
  const as_of = "2026-08-31T05:00:00Z";
  drawLead(
    homeDeals(
      [1, 2, 3].map((n) => deal(n, { due: LATE })),
      [],
      {
        review: {
          coverage: "complete",
          as_of,
          first: words[0].obligation,
          decisions: words,
        },
        plan: { mode: "personal", as_of, items: words },
      },
    ),
  );
  const rows = [...document.querySelectorAll(".daily-next-row")];
  expect(rows.length).toBeGreaterThan(0);
  for (const row of rows) {
    const due = row.querySelector(".daily-entry-due");
    expect(due?.textContent).toMatch(/^overdue since/);
    expect(due?.hasAttribute("data-urgent")).toBe(true);
  }
});

it.each([
  ["connected", "daily.week.free"],
  ["not_connected", "daily.week.dayUnread"],
] as const)(
  "tells a free day from an unread one on the Meetings page (%s)",
  async (diary, word) => {
    stubApi({ "GET /activities": () => calendar([booked(1, 1)], diary) });
    drawn(<DailyCalendar meetings={[]} onOpenMeeting={() => undefined} />);
    await screen.findByText("Meeting 1");
    expect(
      screen.getByRole("heading", { name: en["daily.calendar.ahead"] }),
    ).toBeTruthy();
    expect(screen.getAllByText(en[word]).length).toBeGreaterThan(0);
  },
);

const HIDES_DEALS: ExtensionDescriptor = {
  name: "overview",
  title: "",
  summary: "",
  verbs: [],
  entries: [],
  panels: [],
  secretScope: "",
  home: {
    changes: [{ action: "hide", section: "pipeline", reason: "own overview" }],
  },
};

it.each([
  [[HIDES_DEALS], 1],
  [[], 0],
] as const)(
  "keeps the look back when an extension hides the deals",
  (registry, times) => {
    stubApi({ "GET /me": meRoute({}) });
    const data = homeDeals([], [], {
      progress: [
        {
          event_id: "e1",
          kind: "won" as const,
          record_type: "deal" as const,
          record_id: id(1),
          record_name: "Fleet renewal",
          occurred_at: PAST,
        },
      ],
    });
    drawn(
      <HomeSections
        registry={[...registry]}
        components={{}}
        parts={{
          meetings: null,
          win: null,
          work_queue: null,
          pipeline: null,
          leads: null,
          other_work: <DailyMovedAlone data={data} />,
        }}
      />,
    );
    expect(screen.queryAllByText(en["daily.moved.title"])).toHaveLength(times);
  },
);

/** A day with meetings is wider, so reading them pushes the later days along. */
function layOutStrip() {
  vi.spyOn(HTMLElement.prototype, "offsetLeft", "get").mockImplementation(
    function (this: HTMLElement) {
      let left = 0;
      for (
        let at = this.previousElementSibling;
        at;
        at = at.previousElementSibling
      )
        left += at.hasAttribute("data-busy") ? 216 : 80;
      return left;
    },
  );
}

const strip = () => {
  const nav = document.querySelector<HTMLElement>("nav.daily-cal");
  const today = nav?.querySelector<HTMLElement>("[data-today]");
  if (!nav || !today) throw new Error("the week strip is not drawn");
  return { nav, today };
};

it.each([false, true])(
  "keeps today in view once the week's meetings are read, unless the reader scrolled (%s)",
  async (scrolled) => {
    layOutStrip();
    let send: (response: Response) => void = () => undefined;
    stubApi({
      "GET /activities": () =>
        new Promise<Response>((resolve) => {
          send = resolve;
        }) as unknown as Response,
    });
    drawn(
      <DailyWeek
        meetings={[]}
        section={undefined}
        read={{
          pending: false,
          refreshFailed: false,
          onRetry: () => undefined,
        }}
        onOpenMeeting={() => undefined}
      />,
    );
    const before = strip().nav.scrollLeft;
    expect(before).toBe(strip().today.offsetLeft);
    if (scrolled) strip().nav.scrollLeft = 7;
    await waitFor(() => expect(send.length).toBe(1));
    // Weekdays only: a weekend meeting would add a day, not only widen one.
    const weekdays = [-1, -2, -3, -4].filter(
      (days) => new Date(Date.now() + days * DAY).getDay() % 6 !== 0,
    );
    send(calendar(weekdays.map((days, n) => booked(n, days))));
    await screen.findAllByText(/Meeting/);
    expect(strip().today.offsetLeft).toBeGreaterThan(before);
    expect(strip().nav.scrollLeft).toBe(
      scrolled ? 7 : strip().today.offsetLeft,
    );
  },
);

it("says under today that nothing is on, once the calendar says so", async () => {
  stubApi({ "GET /activities": () => calendar([]) });
  drawn(
    <DailyWeek
      meetings={[]}
      section={{ state: "loaded" }}
      read={{ pending: false, refreshFailed: false, onRetry: () => undefined }}
      onOpenMeeting={() => undefined}
    />,
  );
  expect(await screen.findByText(en["daily.week.free"])).toBeTruthy();
  expect(strip().today.textContent).toContain(en["daily.week.free"]);
});

it.each(["deals", "leads", "meetings"])(
  "renews the AI review from the foot of the %s page",
  async (page) => {
    window.location.hash = `#/?daily=${page}`;
    answer(
      homeDeals([deal(1)], [], {
        refresh_state: "idle",
        review: {
          coverage: "complete",
          as_of: new Date().toISOString(),
          decisions: [],
        },
      }),
    );
    renderHome();
    await screen.findByText(en["daily.end.title"]);
    const foot = document.querySelector<HTMLElement>(".daily-colophon");
    if (!foot) throw new Error("the page has no foot");
    await waitFor(() =>
      expect(
        within(foot).getByRole("button", { name: en["home.refresh.request"] }),
      ).toBeTruthy(),
    );
    expect(within(foot).getByText(/^Prepared/)).toBeTruthy();
  },
);

it.each([
  [LATE, "Something is overdue on 1 of them."],
  [undefined, en["daily.deals.noneLate"]],
])("counts the overdue deals over the Deals page", async (due, words) => {
  window.location.hash = "#/?daily=deals";
  answer(homeDeals([deal(1, { due }), deal(2)]));
  renderHome();
  expect(await screen.findByText(words)).toBeTruthy();
});

it("says when a deal has no amount", async () => {
  answer(homeDeals([deal(1, { amount: undefined }), deal(2)]));
  renderHome();
  expect(await screen.findAllByText(en["daily.deals.noAmount"])).toHaveLength(
    1,
  );
});

it("opens the reader's own deals past the fifth in place", async () => {
  answer(homeDeals([1, 2, 3, 4, 5, 6, 7].map((n) => deal(n))));
  renderHome();
  const rows = () => document.querySelectorAll(".daily-deal").length;
  const more = await screen.findByRole("button", { name: "Show 2 more" });
  expect(rows()).toBe(5);
  fireEvent.click(more);
  expect(rows()).toBe(7);
  fireEvent.click(
    screen.getByRole("button", { name: en["daily.upNext.less"] }),
  );
  expect(rows()).toBe(5);
});

it.each([
  [2, "2 leads need you"],
  [0, en["daily.leads.noneDue"]],
])(
  "says over the Leads page how many leads are due (%s)",
  async (count, words) => {
    window.location.hash = "#/?daily=leads";
    answer(
      homeDeals([], [], {
        leads: {
          rows: Array.from({ length: count }, (_, n) => leadRow(`l-${n}`)),
          folded: { count: 1, entries: [] },
        },
      }),
    );
    renderHome();
    expect(await screen.findByText(words)).toBeTruthy();
  },
);

it("shows no figures before the first review when a source could not be read", () => {
  const data = homeDeals([deal(1, { due: LATE })], [], UNREVIEWED);
  drawLead({
    ...data,
    sections: { ...data.sections, leads: { state: "failed" } },
  });
  expect(screen.getByText(en["home.sentence.unread"])).toBeTruthy();
  expect(screen.queryByText(en["daily.priority.noReview"])).toBeNull();
  expect(document.querySelector(".daily-strip-facts")).toBeNull();
});

it("does not call today free while the calendar's own state is unknown", async () => {
  stubApi({
    "GET /activities": () =>
      jsonResponse({ data: [], page: { has_more: false } }),
  });
  drawn(
    <DailyWeek
      meetings={[]}
      section={{ state: "loaded" }}
      read={{ pending: false, refreshFailed: false, onRetry: () => undefined }}
      onOpenMeeting={() => undefined}
    />,
  );
  await screen.findAllByText(en["daily.week.dayUnread"]);
  expect(screen.queryByText(en["daily.week.free"])).toBeNull();
});

it("does not say that nothing is overdue over a deal whose close date has passed", async () => {
  window.location.hash = "#/?daily=deals";
  answer(
    homeDeals([
      deal(1, { expected_close_past: true, expected_close_date: "2020-01-05" }),
    ]),
  );
  renderHome();
  await screen.findByText(en["daily.end.title"]);
  await waitFor(() =>
    expect(document.querySelectorAll(".daily-deal")).toHaveLength(1),
  );
  expect(screen.queryByText(en["daily.deals.noneLate"])).toBeNull();
});

it("keeps a meeting of today that is still ahead out of the past", async () => {
  const noon = new Date();
  noon.setHours(12, 0, 0, 0);
  vi.spyOn(Date, "now").mockReturnValue(noon.getTime());
  const hours = (n: number, by: number) => booked(n, by / 24);
  stubApi({
    "GET /activities": () => calendar([hours(1, -2), hours(2, 2)]),
  });
  drawn(<DailyCalendar meetings={[]} onOpenMeeting={() => undefined} />);
  await screen.findByText("Meeting 2");
  const under = (key: "daily.calendar.ahead" | "daily.calendar.past") =>
    screen.getByRole("heading", { name: en[key] }).closest("section")
      ?.textContent;
  expect(under("daily.calendar.ahead")).toContain("Meeting 2");
  expect(under("daily.calendar.past")).toContain("Meeting 1");
  expect(under("daily.calendar.past")).not.toContain("Meeting 2");
});
