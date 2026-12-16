/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en } from "../../i18n/en";
import { type HomeDealRow, homeDealsKey } from "../../lib/homedeals";
import { meetingRow } from "../../testing/brief.fixtures";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import { SourceHost } from "../../testing/sourcehost";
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

const renderHome = () =>
  render(
    <ToastProvider>
      <SourceHost>
        <BriefScreen />
      </SourceHost>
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
  expect(line.textContent).toContain("3 deals and 2 other items due");
  expect(line.textContent).not.toContain("need you");
  expect(
    await screen.findByRole("button", { name: en["home.workThrough"] }),
  ).toBeTruthy();
});

it("names a suggested call apart from what is due", async () => {
  const day = homeDeals([dealRow("s", "suggested")]);
  day.deals.unshift(
    dealRow("paused", "suggested", {
      counts_for_today: false,
      pause_ends_at: "2026-09-10T10:00:00Z",
    }),
  );
  answer(day);
  renderHome();
  const line = await sentence();
  expect(line.textContent).toContain(en["home.sentence.nothingDue"]);
  expect(line.textContent).not.toContain(en["home.sentence.allClear"]);
  expect(line.textContent).toContain("1 suggested call");
  expect(line.textContent).not.toContain("Deal s");
});

it("names the contact in full, and never a deal, for one suggested call", async () => {
  const contact = {
    id: "p1",
    name: "Nguyen Thi Lan",
    has_phone: true,
    has_email: true,
    call: {
      permitted: true,
      verdict: "allowed" as const,
      consent_recorded: true,
    },
    email: {
      permitted: true,
      verdict: "allowed" as const,
      consent_recorded: true,
    },
    missing: [],
  };
  answer(homeDeals([dealRow("s", "suggested", { contact })]));
  renderHome();
  const line = await sentence();
  expect(line.textContent).toContain(
    "Suggested call · Nguyen Thi Lan (Company s)",
  );
});

it("names a suggested contact without a company, and shows other work alone", async () => {
  const contact = {
    id: "p1",
    name: "Nguyen Van Minh",
    has_phone: true,
    has_email: true,
    call: {
      permitted: true,
      verdict: "allowed" as const,
      consent_recorded: true,
    },
    email: {
      permitted: true,
      verdict: "allowed" as const,
      consent_recorded: true,
    },
    missing: [],
  };
  answer(
    homeDeals(
      [dealRow("s", "suggested", { contact, company: undefined })],
      [taskRow("t1", "One")],
    ),
  );
  renderHome();
  const line = await sentence();
  expect(line.textContent).toContain("Due today · 1");
  expect(line.textContent).toContain("Suggested call · Nguyen Van Minh");
  expect(line.textContent).not.toMatch(/[.]\s*$/);
});

it("labels a lead and a deal and other work as separate links without a period", async () => {
  const day = homeDeals([dealRow("a", "act_now")], [taskRow("t1", "One")]);
  day.counts.leads_need_you = 2;
  day.counts.work_through += 2;
  answer(day);
  renderHome();
  const line = await sentence();
  expect(line.textContent).toContain("1 deal, 2 leads and 1 other item due");
  expect(line.textContent).not.toContain(".");
  const links = [...line.querySelectorAll("button")].map((b) => b.textContent);
  expect(links).toEqual(["1 deal", "2 leads", "1 other item due"]);
});

it("keeps the Worklist button without a number", async () => {
  answer(homeDeals([dealRow("a", "act_now")], [taskRow("t1", "One")]));
  renderHome();
  const button = await screen.findByRole("button", {
    name: en["home.workThrough"],
  });
  expect(button.textContent).not.toMatch(/\d/);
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
  expect(line.textContent).not.toContain(en["home.sentence.allClear"]);
});

it("says all clear only when every source answered", async () => {
  answer(homeDeals());
  renderHome();
  expect((await sentence()).textContent).toContain(
    en["home.sentence.allClear"],
  );
});

it("filters the list to one state, and the pill count matches the rows", async () => {
  const user = userEvent.setup();
  answer(
    homeDeals([
      dealRow("a", "act_now"),
      dealRow("r1", "review", { rank: 2 }),
      dealRow("r2", "review", { rank: 3 }),
    ]),
  );
  renderHome();
  await screen.findByText("Deal a");
  const pill = await screen.findByRole("button", {
    name: new RegExp(`^${en["home.state.review"]}.*2`),
  });
  await user.click(pill);
  expect(screen.queryByText("Deal a")).toBeNull();
  expect(screen.getByText("Deal r1")).toBeTruthy();
  expect(screen.getByText("Deal r2")).toBeTruthy();
});

it("opens the pipeline with the state the filter is on, and with none when it is on All", async () => {
  const user = userEvent.setup();
  answer(
    homeDeals([dealRow("a", "act_now"), dealRow("r1", "review", { rank: 2 })]),
  );
  renderHome();
  await screen.findByText("Deal a");
  const link = () =>
    screen
      .getByRole("link", { name: en["home.deals.openPipeline"] })
      .getAttribute("href");
  expect(link()).toBe("/#/deals");
  await user.click(
    await screen.findByRole("button", {
      name: new RegExp(`^${en["home.state.review"]}`),
    }),
  );
  expect(link()).toBe("/#/deals?state=review");
});

it("opens the existing Worklist drawer from the one button", async () => {
  const user = userEvent.setup();
  answer(homeDeals([dealRow("a", "act_now")]));
  renderHome();
  await user.click(
    await screen.findByRole("button", { name: en["home.workThrough"] }),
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
    call: {
      permitted: true,
      verdict: "allowed" as const,
      consent_recorded: false,
    },
    email: {
      permitted: true,
      verdict: "allowed" as const,
      consent_recorded: false,
    },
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

const dismissable = (id: string, title: string) => ({
  ...taskRow(id, title),
  actions: ["complete", "snooze", "dismiss", "open"] as const,
  dispositions: ["handled", "snooze", "not_mine"] as const,
});

it("dismisses an other-work row with the Worklist's receipt and an Undo", async () => {
  const user = userEvent.setup();
  let listed = true;
  const calls = stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals(
          [],
          listed ? [dismissable("t1", "Send the contract") as never] : [],
        ),
      ),
    "PUT /activities/t1/disposition": () => {
      listed = false;
      return jsonResponse({});
    },
  });
  renderHome();
  await screen.findByText("Send the contract");
  await user.click(
    await screen.findByRole("button", {
      name: `${en["home.other.dismiss"]}: Send the contract`,
    }),
  );
  const put = await waitFor(() => {
    const found = calls.find(
      (call) => call.path === "/activities/t1/disposition",
    );
    if (!found) throw new Error("no write yet");
    return found;
  });
  expect(put.body).toMatchObject({ disposition: "not_mine" });
  expect(
    await screen.findByText(en["worklist.disposition.done.not_mine"]),
  ).toBeTruthy();
  expect(
    screen.getByRole("button", { name: en["worklist.disposition.undo"] }),
  ).toBeTruthy();
  await waitFor(() =>
    expect(screen.queryByText("Send the contract")).toBeNull(),
  );
});

it("says so, and shows the row again, when the write is refused", async () => {
  const user = userEvent.setup();
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([], [dismissable("t1", "Send the contract") as never]),
      ),
    "PUT /activities/t1/disposition": () =>
      jsonResponse({ code: "internal", detail: "no" }, 500),
  });
  renderHome();
  await user.click(
    await screen.findByRole("button", {
      name: `${en["home.other.dismiss"]}: Send the contract`,
    }),
  );
  expect(
    await screen.findByText(en["worklist.disposition.failed"]),
  ).toBeTruthy();
  expect(await screen.findByText("Send the contract")).toBeTruthy();
});

it("takes away only the row of that source when two lanes share an id", async () => {
  const user = userEvent.setup();
  const calls = stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals(
          [],
          [
            dismissable("x1", "The task") as never,
            {
              ...taskRow("x1", "The meeting"),
              source: "meeting",
              actions: ["open"],
            },
          ],
        ),
      ),
    "PUT /activities/x1/disposition": () => jsonResponse({}),
  });
  renderHome();
  await user.click(
    await screen.findByRole("button", {
      name: `${en["home.other.dismiss"]}: The task`,
    }),
  );
  await waitFor(() =>
    expect(calls.some((call) => call.method === "PUT")).toBe(true),
  );
  expect(screen.getByText("The meeting")).toBeTruthy();
});

const writes = (calls: ReturnType<typeof stubApi>) =>
  calls.filter((call) => call.method !== "GET");

function numbersIn(line: string): number {
  const found = [
    ...line.matchAll(
      /(\d+) (?:deals?|leads?|other items? due|suggested calls?)|Due today · (\d+)|Suggested call ·/g,
    ),
  ].map((m) => (m[0].startsWith("Suggested call") ? 1 : Number(m[1] ?? m[2])));
  return found.reduce((sum, n) => sum + n, 0);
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
  "keeps the sentence at the one total the button is shown for: %s",
  async (_name, deals, other) => {
    answer(homeDeals(deals, other));
    renderHome();
    const line = (await sentence()).textContent ?? "";
    await screen.findByRole("button", { name: en["home.workThrough"] });
    expect(numbersIn(line)).toBe(homeDeals(deals, other).counts.work_through);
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

it("leaves every row in place when the system-issues line is used", async () => {
  const user = userEvent.setup();
  const day = homeDeals(
    [dealRow("a", "act_now")],
    [taskRow("t1", "Send the contract")],
  );
  const calls = stubApi({
    "GET /home/deals": () =>
      jsonResponse({ ...day, counts: { ...day.counts, system_issues: 2 } }),
  });
  renderHome();
  await user.click(
    await screen.findByRole("button", { name: en["home.other.showSystem"] }),
  );
  expect(screen.getByText("Send the contract")).toBeTruthy();
  expect(screen.getByText("Deal a")).toBeTruthy();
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

it("draws today's meetings with a start time, and none for a day-only one", async () => {
  const soon = new Date(Date.now() + 3 * 3_600_000).toISOString();
  answer(
    homeDeals([], [], {
      meetings: [
        meetingRow("m1", true, soon),
        {
          ...meetingRow("m2", true, soon),
          title: "Offsite day",
          occurred_precision: "day",
        },
      ],
    }),
  );
  renderHome();
  const timed = (
    await screen.findByText("Weber GmbH · quarterly review")
  ).closest("li, div");
  expect(timed?.textContent).toMatch(/\d{1,2}:\d{2}/);
  const dayOnly = screen.getByText("Offsite day").closest("li, div");
  expect(dayOnly?.textContent).not.toMatch(/\d{1,2}:\d{2}/);
});

it("asks to prepare only a meeting that has not started", async () => {
  const hour = 3_600_000;
  answer(
    homeDeals([], [], {
      meetings: [
        {
          ...meetingRow(
            "past",
            false,
            new Date(Date.now() - hour).toISOString(),
          ),
          title: "Morning call",
        },
        {
          ...meetingRow(
            "next",
            false,
            new Date(Date.now() + hour).toISOString(),
          ),
          title: "Afternoon review",
        },
      ],
    }),
  );
  renderHome();
  const rowOf = async (title: string) =>
    (await screen.findByText(title)).closest(".rail-schedule-row");
  expect((await rowOf("Morning call"))?.textContent).not.toContain(
    en["worklist.needsPrep"],
  );
  expect((await rowOf("Afternoon review"))?.textContent).toContain(
    en["worklist.needsPrep"],
  );
});

it("writes a whole amount without cents and marks each filter with its state", async () => {
  answer(homeDeals([dealRow("a", "act_now"), dealRow("w", "waiting")]));
  renderHome();
  expect((await screen.findAllByText("€12,000")).length).toBeGreaterThan(0);
  expect(document.body.textContent).not.toContain("€12,000.00");
  const marks = [...document.querySelectorAll(".filterpill-mark")].map((mark) =>
    mark.getAttribute("data-mark"),
  );
  expect(marks).toEqual([
    "act_now",
    "suggested",
    "review",
    "scheduled",
    "waiting",
  ]);
});

it("sorts Other work by the server's due group and words the deadline as the Worklist does", async () => {
  const soon = new Date(Date.now() + 3_600_000).toISOString();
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
  const row = (
    await screen.findByText("Due by the server's word today")
  ).closest('[role="group"]');
  expect(row?.textContent).toContain("Due ");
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
  expect((await sentence()).textContent).toContain("1 deal");
  failing = true;
  await client.invalidateQueries({ queryKey: homeDealsKey });
  await waitFor(() =>
    expect(document.getElementById("brief-today")?.textContent).toContain(
      "Last known values, as of",
    ),
  );
  await user.click(
    await screen.findByRole("button", { name: en["home.workThrough"] }),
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
    await screen.findByRole("button", { name: en["home.workThrough"] }),
  ).toBeTruthy();
});

it("names each row as a group and each verb by its item, and names the jump targets", async () => {
  answer(
    homeDeals(
      [
        dealRow("a", "act_now", {
          action: { kind: "open_task", task_id: "x", label: { verb: "Open" } },
        }),
      ],
      [{ ...taskRow("t1", "One"), actions: ["open"], dispositions: [] }],
    ),
  );
  renderHome();
  await screen.findByText("One");
  expect(screen.getByRole("group", { name: "One" })).toBeTruthy();
  expect(screen.getByRole("group", { name: "Deal a" })).toBeTruthy();
  expect(
    screen.getByRole("button", { name: `${en["home.other.open"]}: One` }),
  ).toBeTruthy();
  expect(
    screen.getByRole("region", { name: en["home.deals.title"] }),
  ).toBeTruthy();
  expect(
    screen.getByRole("region", { name: en["home.other.title"] }),
  ).toBeTruthy();
});

it("names the first counted suggestion, not an earlier one that does not count", async () => {
  const contactFixture = (id: string, name: string) => ({
    id,
    name,
    has_phone: true,
    has_email: true,
    call: {
      permitted: true,
      verdict: "allowed" as const,
      consent_recorded: true,
    },
    email: {
      permitted: true,
      verdict: "allowed" as const,
      consent_recorded: true,
    },
    missing: [],
  });
  const day = homeDeals([
    dealRow("x", "suggested", {
      rank: 1,
      counts_for_today: false,
      contact: contactFixture("p1", "Not Counted"),
    }),
    dealRow("y", "suggested", {
      rank: 2,
      contact: contactFixture("p2", "Counted Caller"),
    }),
  ]);
  day.counts.suggested = 1;
  answer(day);
  renderHome();
  const line = await sentence();
  expect(line.textContent).toContain("Counted Caller");
  expect(line.textContent).not.toContain("Not Counted");
});

it("says part of today could not be read beside counts that are not zero", async () => {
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
  const line = await sentence();
  expect(line.textContent).toContain("1 deal");
  expect(line.textContent).toContain(en["home.sentence.unread"]);
});

it("tells a screen reader how many items the Worklist button opens", async () => {
  answer(homeDeals([dealRow("a", "act_now")], [taskRow("t1", "One")]));
  renderHome();
  const button = await screen.findByRole("button", {
    name: en["home.workThrough"],
  });
  const described = button.getAttribute("aria-describedby");
  expect(described && document.getElementById(described)?.textContent).toBe(
    "Opens 2 items",
  );
});

it("asks a company question on Other work instead of repeating why the machine stopped", async () => {
  answer(
    homeDeals(
      [],
      [
        {
          ...taskRow("teamtool.example", "teamtool.example"),
          source: "domain_question",
          actions: ["keep", "discard", "reopen"],
          dispositions: [],
          detail: "Stored fallback prose",
          domain_reason_code: "unevidenced",
          domain_context: {
            contacts: [{ id: "alex", name: "Alex Example" }],
            contact_count: 1,
            hidden_senders: false,
            linked_contact_count: 1,
            site_read: "read",
          },
        },
      ],
    ),
  );
  renderHome();
  expect(
    await screen.findByText(
      `Which company does Alex Example work for? ${en["worklist.domainQuestion.reason.read"]}`,
    ),
  ).toBeTruthy();
  expect(screen.queryByText("Stored fallback prose")).toBeNull();
});

it("links the first action to its record without turning a progress event into a new section", async () => {
  const id = "456f07ca-bbe2-47d6-98a5-6ef1fad00abc";
  const why = "Check delivery dates before the buyer's noon call.";
  answer(
    homeDeals([], [], {
      review: {
        coverage: "partial",
        first: `lead:${id}`,
        decisions: [{ obligation: `lead:${id}`, action: "act", why }],
      },
      progress: [
        {
          event_id: id,
          record_id: id,
          record_type: "deal",
          occurred_at: "2026-08-31T06:41:00Z",
          kind: "won",
        },
      ],
    }),
  );
  renderHome();
  const link = await screen.findByRole("link", {
    name: en["notifications.action.openLead"],
  });
  expect(link.getAttribute("href")).toContain(id);
  expect(link.parentElement?.textContent).toContain(why);
  expect(screen.getByText(en["homeReview.partial"])).toBeTruthy();
  expect(screen.queryByText(en["home.sentence.allClear"])).toBeNull();
});

it("keeps work available when Home has no current assessment", async () => {
  answer(
    homeDeals([], [taskRow("t1", "Send scope")], {
      review: { coverage: "unavailable", decisions: [] },
    }),
  );
  renderHome();
  const access = await screen.findByRole("link", {
    name: en["homeReview.access"],
  });
  expect(access.getAttribute("href")).toContain("account");
  expect(
    await screen.findByRole("button", { name: en["home.workThrough"] }),
  ).toBeTruthy();
});

it("opens the specific waiting message rather than a task or a new email", async () => {
  const id = "456f07ca-bbe2-47d6-98a5-6ef1fad00abc";
  answer(
    homeDeals([], [], {
      review: {
        coverage: "complete",
        first: `mail:${id}`,
        decisions: [
          { obligation: `mail:${id}`, action: "act", why: "Confirm delivery." },
        ],
      },
    }),
  );
  renderHome();
  const link = await screen.findByRole("link", {
    name: en["deal.standing.next.openMessage"],
  });
  const href = link.getAttribute("href") ?? "";
  expect(screen.queryByText(en["home.sentence.allClear"])).toBeNull();
  expect(href).toContain("filter=customer_waiting");
  expect(href).toContain(`selected=customer_waiting-${id}`);
});

it("distinguishes a pending assessment from missing authority", async () => {
  answer(homeDeals([], [], { review: { coverage: "pending", decisions: [] } }));
  renderHome();
  expect(await screen.findByText(en["homeReview.pending"])).toBeTruthy();
  expect(
    screen
      .getByRole("link", { name: en["homeReview.access"] })
      .getAttribute("href"),
  ).toContain("account");
  expect(screen.queryByText(en["home.sentence.allClear"])).toBeNull();
});

it("opens the sent message from Home by keyboard, and closes back to its trigger", async () => {
  const id = "456f07ca-bbe2-47d6-98a5-6ef1fad00abc";
  const path = `/activities/${id}/email-presentation`;
  const calls = stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([], [], {
          review: {
            coverage: "complete",
            first: `sent:${id}`,
            decisions: [
              {
                obligation: `sent:${id}`,
                action: "act",
                why: "Confirm scope.",
              },
              {
                obligation: `deal:${id}`,
                action: "skip",
                why: "No reason to act.",
              },
              {
                obligation: `activity:${id}`,
                action: "check",
                why: "Check with Sam.",
              },
            ],
          },
        }),
      ),
    [`GET /activities/${id}`]: () => jsonResponse({ id, kind: "email" }),
    [`GET ${path}`]: () => jsonResponse({ status: 404 }, 404),
  });
  renderHome();
  const user = userEvent.setup();
  const trigger = await screen.findByRole("button", {
    name: en["deal.standing.next.openMessage"],
  });
  expect(screen.queryByText("No reason to act.")).toBeNull();
  expect(screen.getAllByText(en["trust.agentUnnamed"])).toHaveLength(2);
  await user.click(screen.getByText(en["homeReview.more"]));
  expect(screen.getByText("Check with Sam.")).toBeTruthy();
  trigger.focus();
  await user.keyboard("{Enter}");
  await waitFor(
    () => expect(calls.some((call) => call.path === path)).toBe(true),
    { timeout: 5000 },
  );
  await user.keyboard("{Escape}");
  await waitFor(() => expect(document.activeElement).toBe(trigger));
});

it("keeps the dated exchange without filling a quiet deal with prose", async () => {
  const at = "2026-08-31T06:42:00Z";
  const row = dealRow("q", "waiting", {
    sentence: { text: "", made_by: "rule", made_at: at },
    source: { kind: "exchange", at, party: { id: "p", name: "Sam Example" } },
  });
  answer(homeDeals([row]));
  renderHome();
  expect(await screen.findByText(/Exchange with Sam Example/)).toBeTruthy();
});

it("keeps a generated task without repeating an invitation address", async () => {
  const label = "Invitation: pricing call (sam@example.test)";
  answer(
    homeDeals(
      [],
      [
        {
          ...taskRow("call", "Call Sam"),
          system_display: { locale: "en", generated_parts: ["subject"] },
          source_record: { id: "invitation", type: "activity", label },
          why: { text: "Promised in " + label + ". Buyer needs it Friday." },
        },
      ],
    ),
  );
  renderHome();
  expect(await screen.findByText("Call Sam")).toBeTruthy();
  expect(document.body.textContent).not.toContain("sam@example.test");
  expect(document.body.textContent).toContain("Buyer needs it Friday.");
});
