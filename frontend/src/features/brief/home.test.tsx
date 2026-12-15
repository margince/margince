/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en } from "../../i18n/en";
import { type HomeDealRow, homeDealsKey } from "../../lib/homedeals";
import { meetingRow } from "../../testing/brief.fixtures";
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
  vi.useRealTimers();
  window.location.hash = "";
});

// Midday, so the reader's day is the same in any zone a test runs in.
const NOON = "2026-12-15T12:00:00Z";
const pinClock = () =>
  vi.useFakeTimers({ now: Date.parse(NOON), toFake: ["Date"] });

const renderHome = () =>
  render(
    <ToastProvider>
      <BriefScreen />
      <ToastRegion />
    </ToastProvider>,
  );

function answer(body: ReturnType<typeof homeDeals>) {
  return stubApi({ "GET /home/deals": () => jsonResponse(body) });
}

async function sentence(): Promise<HTMLElement> {
  return await waitFor(() => {
    const line = document.getElementById("brief-today");
    if (!line?.textContent) throw new Error("the count sentence is not drawn");
    return line;
  });
}

it("counts deals and other work in one sentence that adds up", async () => {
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
  expect(line.textContent).toContain("3 deals and 2 tasks need you.");
  expect(
    await screen.findByRole("button", { name: "Work through 5" }),
  ).toBeTruthy();
});

it("says other things when the work due today is not all tasks", async () => {
  answer(
    homeDeals(
      [],
      [
        taskRow("t1", "One"),
        { ...taskRow("d1", "Decide"), source: "approval" },
      ],
    ),
  );
  renderHome();
  const line = await sentence();
  expect(line.textContent).toContain("2 other things need you.");
});

it("names a suggested call apart from what is due", async () => {
  answer(
    homeDeals([
      dealRow("s", "suggested", {
        action: { kind: "call", label: { verb: "Call" } },
      }),
    ]),
  );
  renderHome();
  const line = await sentence();
  expect(line.textContent).toContain(en["home.sentence.nothingDue"]);
  expect(line.textContent).not.toContain(en["home.sentence.allClear"]);
  expect(line.textContent).toContain("Margince suggests one call");
});

it("says follow-ups when not every suggested row is a call", async () => {
  answer(
    homeDeals([
      dealRow("s", "suggested", {
        action: { kind: "call", label: { verb: "Call" } },
      }),
      dealRow("m", "suggested", {
        action: { kind: "email", label: { verb: "Email" } },
      }),
    ]),
  );
  renderHome();
  const line = await sentence();
  expect(line.textContent).toContain("Margince suggests 2 follow-ups.");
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
  expect(line.textContent).not.toContain(en["home.sentence.allClear"]);
});

it("says all clear only when every source answered", async () => {
  answer(homeDeals());
  renderHome();
  expect((await sentence()).textContent).toContain(
    en["home.sentence.allClear"],
  );
});

it("counts each state in the index line, as many as the deals it holds", async () => {
  answer(
    homeDeals([
      dealRow("a", "act_now"),
      dealRow("r1", "review", { rank: 2 }),
      dealRow("r2", "review", { rank: 3 }),
    ]),
  );
  renderHome();
  const index = await screen.findByRole("list", {
    name: en["home.index.label"],
  });
  expect(
    within(index)
      .getAllByRole("button")
      .map((entry) => entry.textContent),
  ).toEqual([`${en["home.state.act_now"]} 1`, `${en["home.state.review"]} 2`]);
});

it("opens the pipeline from Your deals", async () => {
  const deals = ["a", "b", "c", "d", "e"].map((id, rank) =>
    dealRow(id, "act_now", { rank }),
  );
  answer(homeDeals(deals));
  renderHome();
  const link = await screen.findByRole("link", {
    name: en["home.deals.openPipeline"],
  });
  expect(link.getAttribute("href")).toBe("/#/deals");
});

it("opens the existing Worklist drawer from the one button", async () => {
  const user = userEvent.setup();
  answer(homeDeals([dealRow("a", "act_now")]));
  renderHome();
  await user.click(
    await screen.findByRole("button", { name: "Work through 1" }),
  );
  await waitFor(() => expect(window.location.hash).toContain("queue=1"));
});

it("keeps a call out of reach when the permission could not be checked", async () => {
  const contact: NonNullable<HomeDealRow["contact"]> = {
    id: "c1",
    name: "Ruth Keller",
    has_phone: true,
    has_email: true,
    call: { permitted: true, verdict: "unknown", consent_recorded: false },
    email: { permitted: true, verdict: "unknown", consent_recorded: false },
    missing: ["consent_unread"],
  };
  answer(
    homeDeals([
      dealRow("a", "act_now", {
        contact,
        action: {
          kind: "call",
          label: { verb: "Call", object: "Ruth Keller" },
        },
      }),
    ]),
  );
  renderHome();
  expect(await screen.findByText(en["home.held.consentUnread"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: /Call/ })).toBeNull();
});

it("keeps the call and notes it when no consent is recorded", async () => {
  const contact: NonNullable<HomeDealRow["contact"]> = {
    id: "c1",
    name: "Ruth Keller",
    has_phone: true,
    has_email: true,
    call: { permitted: true, verdict: "allowed", consent_recorded: false },
    email: { permitted: true, verdict: "allowed", consent_recorded: false },
    missing: [],
  };
  answer(
    homeDeals([
      dealRow("a", "act_now", {
        contact,
        action: {
          kind: "call",
          label: { verb: "Call", object: "Ruth Keller" },
        },
      }),
    ]),
  );
  renderHome();
  expect(await screen.findByText(en["home.held.noConsent"])).toBeTruthy();
  expect(screen.getByText(/Call Ruth/)).toBeTruthy();
});

const writes = (calls: ReturnType<typeof stubApi>) =>
  calls.filter((call) => call.method !== "GET");

function numbersIn(line: string): number {
  const words: Record<string, number> = { one: 1 };
  const found = [
    ...line.matchAll(
      /(\d+) (?:deals?|leads?|tasks?|other things?|calls?|follow-ups?)\b|one (?:call|follow-up)/g,
    ),
  ].map((m) => (m[1] === undefined ? words.one : Number(m[1])));
  return found.reduce((sum, n) => sum + (n ?? 0), 0);
}

it.each([
  [
    "deals, suggestions and tasks together",
    [
      dealRow("a", "act_now"),
      dealRow("b", "act_now"),
      dealRow("c", "review"),
      dealRow("s", "suggested"),
    ],
    [taskRow("t1", "One"), taskRow("t2", "Two")],
  ],
  ["a suggestion alone", [dealRow("s", "suggested")], []],
  [
    "tasks alone",
    [],
    [taskRow("t1", "One"), taskRow("t2", "Two"), taskRow("t3", "Three")],
  ],
  [
    "quiet deals around one need",
    [
      dealRow("a", "act_now"),
      dealRow("w", "waiting"),
      dealRow("h", "scheduled"),
    ],
    [],
  ],
])(
  "keeps the sentence and the button at one number: %s",
  async (_name, deals, other) => {
    answer(homeDeals(deals, other));
    renderHome();
    const line = (await sentence()).textContent ?? "";
    const button = await screen.findByRole("button", {
      name: /^Work through \d+$/,
    });
    expect(Number(button.textContent?.match(/\d+/)?.[0])).toBe(numbersIn(line));
  },
);

it("opens the task drawer on Enter and completes nothing, there or on the row", async () => {
  const user = userEvent.setup();
  const calls = stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals(
          [dealRow("a", "act_now")],
          [
            {
              ...taskRow("t1", "Send the contract"),
              actions: ["complete", "snooze", "dismiss", "open"],
              dispositions: ["snooze", "not_mine"],
            },
          ],
        ),
      ),
    "GET /activities/t1": () =>
      jsonResponse({
        id: "t1",
        kind: "task",
        subject: "Send the contract",
        occurred_at: "2026-09-13T08:00:00Z",
        is_done: false,
        version: 1,
        links: [],
      }),
  });
  renderHome();
  await screen.findByText("Send the contract");
  const open = await screen.findByRole("button", {
    name: `${en["home.other.open"]}: Send the contract`,
  });
  open.focus();
  await user.keyboard("{Enter}");
  const drawer = await screen.findByRole("dialog");
  await waitFor(() =>
    expect(drawer.textContent).toContain("Send the contract"),
  );
  expect(
    drawer.querySelector(".home-q[aria-current='true']")?.textContent,
  ).toContain("Send the contract");
  await user.keyboard("{Enter}");
  const title = await screen.findAllByRole("button", {
    name: "Send the contract",
  });
  title[0]?.focus();
  await user.keyboard("{Enter}");
  expect(writes(calls)).toEqual([]);
});

it("leaves the row in place when Review opens a decision", async () => {
  const user = userEvent.setup();
  const calls = stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals(
          [],
          [
            {
              ...taskRow("d1", "Approve the discount"),
              source: "approval",
              category: "decisions",
              actions: ["decide"],
            },
          ],
        ),
      ),
  });
  renderHome();
  await user.click(
    await screen.findByRole("link", {
      name: `${en["home.other.review"]}: Approve the discount`,
    }),
  );
  expect(screen.getByText("Approve the discount")).toBeTruthy();
  expect(writes(calls)).toEqual([]);
});

it("leaves every story in place when a notice is followed", async () => {
  const user = userEvent.setup();
  const day = homeDeals(
    [dealRow("a", "act_now")],
    [taskRow("t1", "Send the contract")],
  );
  const calls = stubApi({
    "GET /home/deals": () =>
      jsonResponse({
        ...day,
        counts: { ...day.counts, system_issues: 2 },
        system: {
          visible: true,
          state: { state: "loaded" },
          issues: (["capture", "booking"] as const).map((kind) => ({
            id: kind,
            kind,
            occurrences: 1,
            fix: { screen: "system_health" as const },
          })),
        },
      }),
  });
  renderHome();
  const [fix] = await screen.findAllByRole("link", {
    name: new RegExp(`^${en["home.system.verb.system_health"]}:`),
  });
  await user.click(fix as HTMLElement);
  expect(screen.getAllByText("Send the contract").length).toBeGreaterThan(0);
  expect(screen.getAllByText("Deal a").length).toBeGreaterThan(0);
  expect(writes(calls)).toEqual([]);
});

it("stops the new-row movement under reduced motion", () => {
  const css = readFileSync("src/features/brief/home.css", "utf8");
  const block = css.match(
    /@media \(prefers-reduced-motion: reduce\) \{([^@]*?\n\})\s*\n/,
  );
  expect(block?.[1]).toMatch(/\.home-row-new\s*\{[^}]*animation:\s*none/);
  const moving = css.match(/(animation|transition)\s*:/g) ?? [];
  expect(moving.length).toBeGreaterThan(0);
});

// The day's placeholder carries the same name until the plan arrives.
const settledDay = () =>
  waitFor(() => {
    const day = screen.getByRole("group", { name: en["home.day.label"] });
    expect(day.getAttribute("aria-busy")).toBeNull();
    return day;
  });

it("draws the day under the greeting, a meeting that needs prep as a ring", async () => {
  pinClock();
  const soon = new Date(Date.parse(NOON) + 60_000).toISOString();
  answer(
    homeDeals([], [], {
      as_of: NOON,
      meetings: [meetingRow("m1", false, soon)],
    }),
  );
  renderHome();
  const day = await settledDay();
  expect(day.querySelector(".standing-timeline-mark[data-prep]")).toBeTruthy();
  expect(
    document.querySelector(".sheet-columns")?.textContent ?? "",
  ).not.toContain("Weber GmbH");
});

it("draws no axis for an empty day and leaves the saying to the lead", async () => {
  answer(homeDeals());
  renderHome();
  expect(
    await screen.findByRole("heading", {
      name: en["home.daily.nothingPlanned"],
    }),
  ).toBeTruthy();
  expect(
    screen.queryByRole("group", { name: en["home.day.label"] }),
  ).toBeNull();
});

it("writes a whole amount without cents and counts each state in the index", async () => {
  answer(homeDeals([dealRow("a", "act_now"), dealRow("w", "waiting")]));
  renderHome();
  expect((await screen.findAllByText("€12,000")).length).toBeGreaterThan(0);
  expect(document.body.textContent).not.toContain("€12,000.00");
  const index = screen.getByRole("list", { name: en["home.index.label"] });
  expect(
    within(index)
      .getAllByRole("button")
      .map((entry) => entry.textContent),
  ).toEqual([`${en["home.state.act_now"]} 1`, `${en["home.state.waiting"]} 1`]);
});

it("sorts Other work by the server's due group and words the deadline as the Worklist does", async () => {
  pinClock();
  const soon = new Date(Date.parse(NOON) + 3_600_000).toISOString();
  answer(
    homeDeals(
      [],
      [
        {
          ...taskRow("n", "Due by the server's word today"),
          due_at: soon,
          due_has_time: true,
          due_group: "today",
        },
        {
          ...taskRow("l", "Due later by the server's word"),
          due_at: soon,
          due_has_time: true,
          due_group: "tomorrow",
        },
      ],
      {
        counts: {
          ...homeDeals().counts,
          other_things: 1,
          work_through: 1,
        },
      },
    ),
  );
  renderHome();
  const story = (
    await screen.findByText("Due by the server's word today")
  ).closest("article");
  expect(story?.textContent).toContain("Due ");
  expect(screen.queryByText("Due later by the server's word")).toBeNull();
  expect(document.querySelector(".home-foot")?.textContent).toContain("1 more");
});

it("does not say all clear or show the counts as current after a refresh failed", async () => {
  const user = userEvent.setup();
  let failing = false;
  stubApi({
    "GET /home/deals": () =>
      failing
        ? jsonResponse({ code: "internal", detail: "down" }, 500)
        : jsonResponse(homeDeals([dealRow("a", "act_now")])),
  });
  const { client } = renderHome();
  expect((await sentence()).textContent).toContain("1 deal needs you");
  failing = true;
  await client.invalidateQueries({ queryKey: homeDealsKey });
  await waitFor(() =>
    expect(document.getElementById("brief-today")?.textContent).toContain(
      "Last known values, as of",
    ),
  );
  await user.click(
    await screen.findByRole("button", { name: /^Work through \d+$/ }),
  );
  expect(document.getElementById("brief-today")?.textContent).not.toContain(
    en["home.sentence.allClear"],
  );
});

it("says a part could not be read, not all clear, when the refresh failed on an empty day", async () => {
  let failing = false;
  stubApi({
    "GET /home/deals": () =>
      failing
        ? jsonResponse({ code: "internal", detail: "down" }, 500)
        : jsonResponse(homeDeals()),
  });
  const { client } = renderHome();
  expect((await sentence()).textContent).toContain(
    en["home.sentence.allClear"],
  );
  failing = true;
  await client.invalidateQueries({ queryKey: homeDealsKey });
  await waitFor(() =>
    expect(document.getElementById("brief-today")?.textContent).toContain(
      en["home.sentence.unread"],
    ),
  );
  expect(document.getElementById("brief-today")?.textContent).not.toContain(
    en["home.sentence.allClear"],
  );
});

it("shows the button the sum of the sentence, whatever total the read carries", async () => {
  const day = homeDeals([dealRow("a", "act_now")], [taskRow("t1", "One")]);
  answer({ ...day, counts: { ...day.counts, work_through: 9 } });
  renderHome();
  expect(
    await screen.findByRole("button", { name: "Work through 2" }),
  ).toBeTruthy();
});

it("names each verb by its item, and each side section by its head", async () => {
  const deals = ["a", "b", "c", "d", "e"].map((id, rank) =>
    dealRow(id, "act_now", {
      rank,
      action: { kind: "open_task", task_id: `x${id}`, label: { verb: "Open" } },
    }),
  );
  answer(
    homeDeals(deals, [
      { ...taskRow("t1", "One"), actions: ["open"], dispositions: [] },
    ]),
  );
  renderHome();
  expect(
    await screen.findByRole("button", {
      name: `${en["home.action.openTask"]}: Deal a`,
    }),
  ).toBeTruthy();
  expect(
    screen.getByRole("region", { name: en["home.deals.title"] }),
  ).toBeTruthy();
  expect(
    screen.getByRole("region", { name: en["home.other.title"] }),
  ).toBeTruthy();
});

it("leads with Act now and prints a notice only in Notices, never as a story", async () => {
  const notice = {
    ...taskRow("n1", "Captured mail is waiting for review"),
    source: "notice" as const,
    category: "system" as const,
  };
  answer(
    homeDeals(
      [
        dealRow("r", "review", { rank: 0 }),
        dealRow("a", "act_now", { rank: 1 }),
      ],
      [notice, { ...notice, id: "n2" }],
    ),
  );
  renderHome();
  const front = await screen.findByRole("region", {
    name: en["home.daily.frontPage"],
  });
  const [lead] = within(front).getAllByRole("heading", { level: 3 });
  expect(lead?.textContent).toBe("Deal a");
  expect(front.textContent).not.toContain("Captured mail");
  const notices = screen.getByRole("region", {
    name: en["home.notices.title"],
  });
  expect(within(notices).getAllByRole("listitem")).toHaveLength(1);
});
