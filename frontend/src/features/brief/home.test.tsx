/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import {
  act,
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { wholeEnd } from "../../design-system/voiceend";
import { en } from "../../i18n/en";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { meetingRow } from "../../testing/brief.fixtures";
import { jsonResponse, stubApi } from "../../testing/brief.testkit";
import {
  dealRow,
  homeDeals,
  leadRow,
  taskRow,
  withLeads,
} from "../../testing/home.fixtures";
import { answer, renderHome } from "../../testing/home.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

/** Opens every fold of Other work, once its rows are drawn. */
async function openFolds() {
  const section = await waitFor(() => {
    const found = document.getElementById("home-other");
    if (!found) throw new Error("Other work is not drawn");
    return found;
  });
  for (const fold of within(section).getAllByRole("button", {
    expanded: false,
  }))
    fireEvent.click(fold);
}

/** A deal's row on the front page, with the facts behind it opened. */
async function dealWithDetails(name: string) {
  const row = (await screen.findByText(name)).closest<HTMLElement>(
    ".daily-deal",
  );
  if (!row) throw new Error(`no row for ${name}`);
  fireEvent.click(
    within(row).getByRole("button", {
      name: en["daily.deals.detailsOf"].replace("{name}", name),
    }),
  );
  return within(row);
}

/** A deal's win chance on its row: the figure that holds its reason. */
async function chanceOf(figure: string) {
  const chance = await waitFor(() => {
    const found = [...document.querySelectorAll(".daily-deal .score-words")]
      .find((el) => el.textContent?.endsWith(` ${figure}`))
      ?.closest<HTMLElement>(".readonly-value");
    if (!found) throw new Error(`no chance of ${figure}`);
    return found;
  });
  expect(chance.tabIndex).toBe(0);
  return chance;
}

/** The front page's lead: the day's first recommendation, or the band in its place. */
async function lead() {
  const article = await waitFor(() => {
    const found = document
      .querySelector('.daily-lead-title, [data-testid="daily-strip-title"]')
      ?.closest<HTMLElement>(".daily-lead, .daily-strip");
    if (!found) throw new Error("the lead is not drawn");
    return found;
  });
  return within(article);
}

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
  const row = await dealWithDetails("Deal a");
  expect(row.getByText(en["home.held.consentUnread"])).toBeTruthy();
  expect(document.querySelector('a[href^="tel:"]')).toBeNull();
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
  const row = await dealWithDetails("Deal a");
  expect(row.getByText(en["home.held.noConsent"])).toBeTruthy();
  expect(row.getByText(/Call Ruth/)).toBeTruthy();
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
  await openFolds();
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
  await openFolds();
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
  await openFolds();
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
  await openFolds();
  await screen.findByText("Send the contract");
  const open = await screen.findByRole("button", {
    name: `${en["home.other.open"]}: Send the contract`,
  });
  open.focus();
  await user.keyboard("{Enter}");
  const drawer = await screen.findByRole("dialog");
  await waitFor(() =>
    expect(
      drawer.querySelector(".work-row[aria-current='true']")?.textContent,
    ).toContain("Send the contract"),
  );
  await user.keyboard("{Enter}");
  const title = await screen.findAllByRole("button", {
    name: wholeEnd("Send the contract"),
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
  await openFolds();
  await user.click(
    await screen.findByRole("link", {
      name: `${en["home.other.review"]}: Approve the discount`,
    }),
  );
  expect(screen.getByText("Approve the discount")).toBeTruthy();
  expect(writes(calls)).toEqual([]);
});

it("keeps system issues behind one operator link without a sales task count", async () => {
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
  await openFolds();
  expect(screen.queryByText(/2 system issues/)).toBeNull();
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

it("names today's next meeting on the strip and opens the day with every start time", async () => {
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
  const chip = (
    await screen.findByText("Weber GmbH · quarterly review")
  ).closest("button");
  if (!chip) throw new Error("the day's chip is not drawn");
  expect(chip.textContent).toMatch(/\d{1,2}:\d{2}/);
  // The day's own line names both; the start times wait in the opened day.
  expect(chip.textContent).toContain("Offsite day");
  fireEvent.click(chip);
  const day = await screen.findByRole("dialog");
  const rows = within(day).getAllByRole("listitem");
  expect(rows[0]?.textContent).toMatch(/\d{1,2}:\d{2}/);
  expect(rows[1]?.textContent).toContain("Offsite day");
  expect(rows[1]?.textContent).not.toMatch(/\d{1,2}:\d{2}/);
});

it("asks to prepare only a meeting that has not started", async () => {
  const hour = 3_600_000;
  const body = homeDeals([], [], {
    meetings: [
      {
        ...meetingRow("past", false, new Date(Date.now() - hour).toISOString()),
        title: "Morning call",
      },
      {
        ...meetingRow("next", false, new Date(Date.now() + hour).toISOString()),
        title: "Afternoon review",
      },
    ],
  });
  stubApi({
    "GET /home/deals": () => jsonResponse(body),
    "GET /activities": () =>
      jsonResponse({ data: [], page: { has_more: false } }),
  });
  // The paper's Meetings page lists each meeting with what it asks for.
  window.location.hash = "#/home?daily=meetings";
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

it("writes a whole amount without cents", async () => {
  answer(homeDeals([dealRow("a", "act_now"), dealRow("w", "waiting")]));
  renderHome();
  expect((await screen.findAllByText("€12,000")).length).toBeGreaterThan(0);
  expect(document.body.textContent).not.toContain("€12,000.00");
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
  await openFolds();
  const row = (
    await screen.findByText("Due by the server's word today")
  ).closest('[role="group"]');
  expect(row?.textContent).toContain("Due ");
  expect(screen.queryByText("Due later by the server's word")).toBeNull();
  expect(
    document.querySelector("#home-other .daily-foot")?.textContent,
  ).toMatch(/^1 more, due (?!due)/);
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
  await openFolds();
  await screen.findByText("One");
  expect(screen.getByRole("group", { name: "One" })).toBeTruthy();
  expect(
    screen.getByRole("button", { name: `${en["home.other.open"]}: One` }),
  ).toBeTruthy();
  const deals = screen.getByRole("region", { name: en["daily.deals.mine"] });
  expect(
    within(deals).getByRole("heading", { level: 3, name: "Deal a" }),
  ).toBeTruthy();
  expect(
    screen.getByRole("region", { name: en["daily.other.title"] }),
  ).toBeTruthy();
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
  await openFolds();
  expect(
    await screen.findByText(
      `Which company does Alex Example work for? ${en["worklist.domainQuestion.reason.read"]}`,
    ),
  ).toBeTruthy();
  expect(screen.queryByText("Stored fallback prose")).toBeNull();
});

it("shows the saved task request when a pick only names the email thread", async () => {
  const id = "456f07ca-bbe2-47d6-98a5-6ef1fad00abc";
  const subject = "Re: Agreement";
  const body = "Please include all subsidiaries in the agreement.";
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([], [taskRow(id, subject)], {
          review: {
            coverage: "complete",
            first: `activity:${id}`,
            decisions: [
              { obligation: `activity:${id}`, action: "act", why: subject },
            ],
          },
        }),
      ),
    [`GET /activities/${id}`]: () =>
      jsonResponse({ id, kind: "task", subject, body }),
  });
  renderHome();
  const story = await lead();
  expect((await story.findByText(body)).textContent).toContain(
    en["home.source.task"],
  );
});

it("links the first action to its record without turning a progress event into a new section", async () => {
  const id = "456f07ca-bbe2-47d6-98a5-6ef1fad00abc";
  const why = "Check delivery dates before the buyer's noon call.";
  const body = withLeads(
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
    [leadRow(id, { name: "Ines Brandt" })],
  );
  stubApi({
    "GET /home/deals": () => jsonResponse(body),
    [`GET /deals/${id}`]: () => jsonResponse({ id, name: "Completed sale" }),
  });
  renderHome();
  const story = await lead();
  expect(
    story.getByRole("link", { name: "Ines Brandt" }).getAttribute("href"),
  ).toContain(id);
  expect(story.getByRole("heading", { level: 2 }).textContent).toContain(
    wholeEnd(why),
  );
  expect(
    story.getByRole("button", { name: en["daily.priority.inquiry"] }),
  ).toBeTruthy();
  expect(screen.getByText(new RegExp(en["homeReview.partial"]))).toBeTruthy();
  expect(screen.queryByText(en["daily.priority.quiet"])).toBeNull();
});

it("keeps work available when Home has no current assessment", async () => {
  answer(
    homeDeals([], [taskRow("t1", "Send scope")], {
      review: { coverage: "unavailable", decisions: [] },
    }),
  );
  renderHome();
  const quiet = await lead();
  expect(document.querySelector(".daily-front-note a")).toBeNull();
  expect(quiet.getByText(en["homeReview.unavailable"])).toBeTruthy();
  expect(
    quiet.getByRole("button", { name: en["home.workThrough"] }),
  ).toBeTruthy();
});

/**
 * A message the review names that is not due today, so it has no Worklist
 * entry and the recommendation opens the message itself.
 */
function notDueToday(
  id: string,
  source: "customer_waiting" | "awaiting_reply",
): HomeDeals["other_work"][number] {
  return {
    ...taskRow(id, "A message"),
    source,
    due_at: new Date(Date.now() + 2 * 86_400_000).toISOString(),
    due_group: "later",
  };
}

it("opens the specific waiting message rather than a task or a new email", async () => {
  const id = "456f07ca-bbe2-47d6-98a5-6ef1fad00abc";
  answer(
    homeDeals([], [notDueToday(id, "customer_waiting")], {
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
  expect(screen.queryByText(en["daily.priority.quiet"])).toBeNull();
  expect(href).toContain("filter=customer_waiting");
  expect(href).toContain(`selected=customer_waiting-${id}`);
});

it("opens real work while the first review is missing and never dates it from the brief", async () => {
  answer(
    homeDeals([], [taskRow("scope", "Send the scope")], {
      brief_generated_at: "2026-08-31T05:01:00Z",
      review: { coverage: "pending", decisions: [] },
    }),
  );
  renderHome();
  expect(
    await screen.findByRole("heading", { name: "Send the scope" }),
  ).toBeTruthy();
  expect(screen.queryByText(/Prepared at/)).toBeNull();
  expect(screen.queryByText(en["homeReview.pending"])).toBeNull();
});

it("distinguishes a pending assessment from missing authority", async () => {
  answer(homeDeals([], [], { review: { coverage: "pending", decisions: [] } }));
  renderHome();
  expect(await screen.findByText(en["homeReview.pending"])).toBeTruthy();
  expect(document.querySelector(".daily-front-note a")).toBeNull();
  expect(screen.queryByText(en["daily.priority.quiet"])).toBeNull();
});

it("opens the sent message from Home by keyboard, and closes back to its trigger", async () => {
  const id = "456f07ca-bbe2-47d6-98a5-6ef1fad00abc";
  const path = `/activities/${id}/email-presentation`;
  const check = taskRow(id, "Check with Sam");
  const calls = stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([], [notDueToday(id, "awaiting_reply"), check], {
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
                headline: "Check with Sam.",
                why: "Sam requested a shipping date yesterday.",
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
  const story = await lead();
  const trigger = story.getByRole("button", {
    name: en["daily.priority.followUp"],
  });
  expect(trigger.getAttribute("aria-haspopup")).toBe("dialog");
  expect(screen.queryByText("No reason to act.")).toBeNull();
  expect(story.getAllByText(en["daily.priority.suggestedByAi"])).toHaveLength(
    1,
  );
  expect(story.queryByText(en["trust.agentUnnamed"])).toBeNull();
  expect(screen.getByText("AI review · 1 action · 1 check")).toBeTruthy();
  expect(
    within(screen.getByRole("region", { name: en["daily.upNext"] }))
      .getByText("Sam requested a shipping date yesterday.")
      .closest("[data-voice]"),
  ).not.toBeNull();
  expect(
    within(screen.getByRole("region", { name: en["daily.upNext"] })).getByText(
      "Check with Sam.",
    ),
  ).toBeTruthy();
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
  const deal = (await screen.findByText("Deal q")).closest<HTMLElement>(
    ".daily-deal",
  );
  if (!deal) throw new Error("Missing deal");
  const card = within(deal);
  expect(card.getByText(/Exchange with Sam Example/)).toBeTruthy();
  expect(card.queryByText(/The sentence for/)).toBeNull();
});

it("keeps a generated task without repeating an invitation address", async () => {
  const label = "Invitation: pricing call (sam@example.test)";
  answer(
    homeDeals(
      [],
      [
        {
          ...taskRow("call", "Call Sam"),
          system_display: {
            locale: "en",
            generated_parts: ["subject"],
            subject_by_system: true,
          },
          source_record: { id: "invitation", type: "activity", label },
          why: { text: `Promised in ${label}. Buyer needs it Friday.` },
        },
      ],
    ),
  );
  renderHome();
  await openFolds();
  expect(await screen.findByText("Call Sam")).toBeTruthy();
  expect(document.body.textContent).not.toContain("sam@example.test");
  expect(document.body.textContent).toContain(
    wholeEnd("Buyer needs it Friday."),
  );
});

it("keeps a colleague's waiting assessment and explains the reviewed probability without fetching the deal", async () => {
  const text =
    "Mira owns the proposal. Wait for her call before contacting the buyer.";
  answer(
    homeDeals([
      dealRow("w", "waiting", {
        reader_role: "account_owner",
        sentence: { made_by: "model", text, made_at: "2026-08-31T05:00:00Z" },
        stage_label: "Changed after review",
        win_probability: 25,
        win_probability_source: "stage",
        win_chance: {
          typed: 60,
          in_use: 50,
          evidence_n: 40,
          won_share: 45,
          self_correcting: true,
          effect_signal: "quiet",
          effect_days: 12,
          effect_learned: false,
          explanation: "English-only fallback",
        },
      }),
    ]),
  );
  renderHome();
  expect(await screen.findByText(text)).toBeTruthy();
  const why = await chanceOf("25%");
  act(() => why.focus());
  const tip = await screen.findByRole("tooltip");
  expect(tip.textContent).toContain("The default for this stage is 60%.");
  expect(tip.textContent).not.toContain("Changed after review");
  expect(tip.textContent).toMatch(/60%.*40.*45%.*50%.*12.*25%/);
  expect(tip.textContent).not.toContain("English-only fallback");
});

it("keeps a reviewed zero distinct from missing data and makes no claim about its source", async () => {
  answer(
    homeDeals([
      dealRow("a", "act_now", { win_probability: 0 }),
      dealRow("b", "review"),
    ]),
  );
  renderHome();
  const why = await chanceOf("0%");
  expect(document.querySelectorAll(".daily-deal .score-words")).toHaveLength(1);
  act(() => why.focus());
  expect((await screen.findByRole("tooltip")).textContent).toContain(
    en["deal.winChance.unavailable"],
  );
});

it("reports a manual forecast without guessing that a colleague set it", async () => {
  answer(
    homeDeals([
      dealRow("manual", "review", {
        win_probability: 70,
        win_probability_source: "human",
      }),
    ]),
  );
  renderHome();
  const why = await chanceOf("70%");
  act(() => why.focus());
  const tip = await screen.findByRole("tooltip");
  expect(tip.textContent).toContain(en["deal.winProbability.reason.human"]);
  expect(tip.textContent).not.toMatch(/colleague|you set/i);
});

it("shows a live urgent task under Up next even without an AI pick", async () => {
  const task = {
    ...taskRow("456f07ca-bbe2-47d6-98a5-6ef1fad00abc", "Confirm delivery date"),
    urgent: true,
  };
  answer(
    homeDeals([], [task], { review: { coverage: "complete", decisions: [] } }),
  );
  renderHome();
  const next = within(
    await screen.findByRole("region", { name: en["daily.upNext"] }),
  );
  expect(next.getByText(en["nav.worklist"])).toBeTruthy();
  expect(
    next.getByText("Confirm delivery date").closest("[data-voice]"),
  ).toBeNull();
  expect(screen.queryByText(en["daily.priority.quiet"])).toBeNull();
  await userEvent
    .setup()
    .click(next.getByRole("button", { name: /Confirm delivery date/ }));
  const drawer = await screen.findByRole("dialog");
  await waitFor(() => expect(drawer.textContent).toContain(task.title));
  expect(window.location.hash).toContain("queue=1");
});

it("keeps an independent task in More work without repeating the deal task", async () => {
  const deal = dealRow("a", "act_now", {
    counts_for_today: true,
    reader_role: "deal_owner",
    action: { kind: "open_task", task_id: "one", label: { verb: "Open" } },
  });
  answer(
    homeDeals(
      [deal],
      [taskRow("one", "Send the price"), taskRow("two", "Check the stock")],
    ),
  );
  renderHome();
  await openFolds();
  const other = document
    .getElementById("home-other")
    ?.textContent?.replace(/\s+/g, " ");
  expect(other).toContain("Check the stock");
  expect(other).not.toContain("Send the price");
});
