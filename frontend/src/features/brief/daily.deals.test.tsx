/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { wholeEnd } from "../../design-system/voiceend";
import { translate } from "../../i18n";
import { en } from "../../i18n/en";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { reviewDates } from "../../lib/reviewcopy";
import { removeStored, STORAGE_KEYS } from "../../lib/storage";
import { render } from "../../testing/brief.testkit";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import { DailyDeals, DealsPage } from "./daily.deals";
import { DailyOther } from "./daily.other";
import { dealCopy } from "./daily.pipeline";
import { dealTasks } from "./daily.tasks";
import { DailyMoved, DailyWin } from "./daily.win";
import { drawerDeals } from "./home.drawerread";

afterEach(() => {
  cleanup();
  window.localStorage.clear();
  window.location.hash = "";
});

const read = { pending: false, refreshFailed: false, onRetry: () => {} };

// A colleague's deal with a dated follow-up: it has a fact to show.
const withFacts = (id: string, over: Partial<HomeDealRow> = {}) =>
  dealRow(id, "review", {
    soft_signal: { kind: "start_date_asked", ref: { type: "activity", id } },
    name: `Deal ${id}`,
    reader_role: "account_owner",
    source: { kind: "follow_up", at: "2026-08-28T09:00:00Z" },
    ...over,
  });

// A colleague's deal with no source, colleague note or signal: nothing to show.
const bare = (id: string) =>
  dealRow(id, "review", {
    name: `Deal ${id}`,
    reader_role: "account_owner",
    stage_label: undefined,
    source: { kind: "none" },
  });

const detailsButtons = () =>
  screen.queryAllByRole("button", { name: en["daily.deals.details"] });

const milestone = {
  event_id: "ev-1",
  record_type: "deal" as const,
  record_id: "won-1",
  record_name: "Fleet renewal",
  occurred_at: "2026-08-30T10:00:00Z",
  kind: "won" as const,
};

it("closes every row with the section's command, a row opened by hand too", async () => {
  const user = userEvent.setup();
  render(
    <DealsPage
      data={homeDeals([withFacts("a"), withFacts("b", { rank: 2 })])}
      read={read}
    />,
  );
  const [first] = detailsButtons();
  if (!first) throw new Error("no Details control");
  await user.click(first);
  expect(first.getAttribute("aria-expanded")).toBe("true");

  await user.click(
    screen.getByRole("button", { name: en["daily.deals.allDetails"] }),
  );
  expect(detailsButtons().map((b) => b.getAttribute("aria-expanded"))).toEqual([
    "true",
    "true",
  ]);

  await user.click(
    screen.getByRole("button", { name: en["daily.deals.hideDetails"] }),
  );
  expect(detailsButtons().map((b) => b.getAttribute("aria-expanded"))).toEqual([
    "false",
    "false",
  ]);
});

it("keeps the command when only colleagues' deals are listed", () => {
  render(<DailyDeals data={homeDeals([withFacts("a")])} read={read} />);
  expect(
    screen.getByRole("button", { name: en["daily.deals.allDetails"] }),
  ).not.toBeNull();
});

it.each([false, true])(
  "shows the complete recommendation without an empty Details toggle (full=%s)",
  (full) => {
    const row = bare("a");
    const text =
      "Ask the buyer to confirm the new launch date.\nThe team needs a date before it can book the installation. Ask whether the second week of May still works.";
    row.sentence = { ...row.sentence, text, made_by: "model" };
    const Deals = full ? DealsPage : DailyDeals;
    render(<Deals data={homeDeals([row])} read={read} />);
    const advice = screen.getByText(/Ask the buyer to confirm/);
    expect(advice.textContent).toBe(wholeEnd(text));
    expect(advice.closest("[data-voice]")?.hasAttribute("data-inline")).toBe(
      true,
    );
    expect(advice.hasAttribute("data-clamp")).toBe(false);
    expect(document.querySelectorAll(".daily-deal-more")).toHaveLength(0);
  },
);

it("sets a rule's sentence in the voice, and its suggested state as no claim of AI", () => {
  const row = { ...bare("a"), state: "suggested" as const };
  render(<DailyDeals data={homeDeals([row])} read={read} />);
  const text = screen.getByText(row.sentence.text);
  expect(text.closest("[data-voice]")).not.toBeNull();
  const state = screen.getByText(en["home.state.suggested"]);
  expect(state.closest("[data-voice], .badge-ai")).toBeNull();
});

it("draws no Details control on a row without facts", () => {
  render(
    <DealsPage
      data={homeDeals([bare("a"), withFacts("b", { rank: 2 })])}
      read={read}
    />,
  );
  expect(detailsButtons()).toHaveLength(1);
});

it("draws no section command when no row has facts", () => {
  render(<DealsPage data={homeDeals([bare("a")])} read={read} />);
  expect(detailsButtons()).toHaveLength(0);
  expect(
    screen.queryByRole("button", { name: en["daily.deals.allDetails"] }),
  ).toBeNull();
});

it("shows a reviewed forecast of 0% and nothing for a deal without one", () => {
  render(
    <DealsPage
      data={homeDeals(
        [
          bare("a"),
          { ...bare("b"), rank: 2, win_probability: 0 },
          { ...bare("c"), rank: 3, win_probability: 40 },
        ],
        [],
        {
          review: {
            coverage: "complete",
            as_of: "2026-08-31T05:00:00Z",
            decisions: [],
          },
        },
      )}
      read={read}
    />,
  );
  const rows = screen.getAllByRole("listitem");
  const chance = (row: HTMLElement) =>
    row.querySelector(".score-words")?.textContent ?? null;
  expect(rows.map(chance)).toEqual([
    null,
    `${en["daily.deals.chance"]} 0%`,
    `${en["daily.deals.chance"]} 40%`,
  ]);
});

it("lists five deals on the front page and counts every one in See all", async () => {
  const user = userEvent.setup();
  const deals = Array.from({ length: 7 }, (_, at) => bare(`d${at}`)).map(
    (row, at) => ({ ...row, rank: at + 1 }),
  );
  render(<DailyDeals data={homeDeals(deals)} read={read} />);
  expect(
    screen.getAllByRole("heading", { level: 3 }).map((h) => h.textContent),
  ).toEqual(["Deal d0", "Deal d1", "Deal d2", "Deal d3", "Deal d4"]);
  await user.click(screen.getByRole("button", { name: "See all 7 deals" }));
  expect(window.location.hash).toContain("daily=deals");
});

it("keeps the supplied change column on the full Deals page", () => {
  render(
    <DealsPage
      data={homeDeals([bare("a")], [], { progress: [milestone] })}
      read={read}
      aside={<p>Summary</p>}
    />,
  );
  expect(
    within(screen.getByRole("complementary")).getByText("Summary"),
  ).toBeTruthy();
});

it("draws neither the milestone nor the recap on a day without progress", () => {
  const day: HomeDeals = homeDeals([bare("a")], [], { progress: [] });
  const { container } = render(
    <>
      <DailyWin data={day} />
      <DailyMoved data={day} />
    </>,
  );
  expect(container.innerHTML).toBe("");
});

it("titles the recap by what the reader moved forward", () => {
  const day = homeDeals([], [], {
    progress: [
      {
        ...milestone,
        kind: "advanced",
        from_stage: "Scoping",
        to_stage: "Proposal",
      },
    ],
  });
  render(<DailyMoved data={day} />);
  const recap = screen.getByRole("region", {
    name: en["daily.moved.title"],
  });
  expect(within(recap).getByText("Fleet renewal")).not.toBeNull();
  expect(within(recap).getByText(/Scoping to Proposal/)).toBeTruthy();
});

it("separates the seller’s expired forecast from a date the owner must confirm", async () => {
  const user = userEvent.setup();
  const stale = {
    expected_close_date: "2099-01-01",
    expected_close_past: true,
    win_probability: 90,
    win_probability_source: "stage" as const,
  };
  const data = homeDeals([
    dealRow("mine", "review", stale),
    withFacts("theirs", stale),
  ]);
  render(<DealsPage data={data} read={read} />);
  expect(screen.getAllByText(/^Close was due/)).toHaveLength(2);
  await user.click(
    screen.getByRole("button", { name: en["daily.deals.allDetails"] }),
  );
  expect(screen.getByText(/Confirm status and update the date/)).toBeTruthy();
  expect(screen.getByText(/Owner confirmation needed/)).toBeTruthy();
  expect(screen.getAllByText("90%")).toHaveLength(2);
});

it("includes owned preview rows once without adding colleagues or changing today's work", () => {
  const data = homeDeals([
    dealRow("a", "waiting"),
    dealRow("b", "review"),
    bare("c"),
  ]);
  const rows = drawerDeals(data, [
    { kind: "deal", key: "deal:b", deal: data.deals[1] },
  ]);
  expect(rows.map((row) => row.key)).toEqual(["deal:b", "deal:a"]);
});

it("distinguishes an unpriced deal from a zero and hides the total when an amount is masked", () => {
  const day = homeDeals([
    dealRow("zero", "waiting", {
      amount: { currency: "EUR", amount_minor: 0 },
    }),
    dealRow("unknown", "review", { amount: undefined }),
  ]);
  day.header.amount_total_minor = 0;
  const { rerender } = render(<DailyDeals data={day} read={read} />);
  expect(screen.getByText(/1 of 2 valued/)).toBeTruthy();
  rerender(
    <DailyDeals
      data={{
        ...day,
        header: { ...day.header, masked_amounts_left_out: true },
      }}
      read={read}
    />,
  );
  expect(screen.queryByText(/1 of 2 valued/)).toBeNull();
});

it("keeps associated deals out of the personal total in the section header", () => {
  const mine = dealRow("a", "review", {
    name: "Deal - DE- Renewal",
    amount: { currency: "EUR", amount_minor: 0 },
  });
  const data = homeDeals([
    mine,
    dealRow("b", "review", { reader_role: "both" }),
    bare("c"),
    { ...bare("d"), amount: { currency: "USD", amount_minor: 50000 } },
    bare("e"),
    bare("f"),
  ]);
  const { rerender } = render(<DailyDeals data={data} read={read} />);
  const total = () =>
    document.querySelector("#home-deals .daily-section-note")?.textContent;
  expect(total()).toBe("€12,000");
  expect(screen.queryByText(/My deals · .*\$/)).toBeNull();
  expect(screen.getByRole("button", { name: "DE · Renewal" })).toBeTruthy();
  expect(mine.name).toBe("Deal - DE- Renewal");
  rerender(<DailyDeals data={data} read={{ ...read, refreshFailed: true }} />);
  expect(total()).toBeUndefined();
});

it("places a colleague check first and keeps background advice behind a press", async () => {
  const active = "01a00000-aaaa-7000-8000-000000000001";
  const quiet = "01a00000-aaaa-7000-8000-000000000002";
  const background = "No task for you.";
  const data = homeDeals(
    [
      {
        ...bare(quiet),
        name: "Old renewal",
        state: "waiting",
        due: undefined,
        expected_close_date: "2000-01-01",
        sentence: {
          ...bare(quiet).sentence,
          text: background,
          made_by: "model",
        },
      },
      { ...bare(active), name: "Supplier quote", rank: 6 },
    ],
    [],
    {
      review: {
        coverage: "complete",
        decisions: [
          { obligation: `deal:${quiet}`, action: "routine", why: background },
          {
            obligation: `deal:${active}`,
            action: "check",
            why: "Check the scope with Sam.",
          },
        ],
      },
    },
  );
  const { rerender } = render(<DailyDeals data={data} read={read} />);
  expect(screen.queryByText("Old renewal")).toBeNull();
  expect(screen.getByText("Supplier quote")).toBeTruthy();
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "Show 1 more" }));
  expect(screen.getByText("Old renewal")).toBeTruthy();
  rerender(<DealsPage data={data} read={read} />);
  expect(
    screen.getAllByRole("heading", { level: 4 }).map((el) => el.textContent),
  ).toEqual(["Supplier quote", "Old renewal"]);
  expect(screen.getByText(background)).toBeTruthy();
  expect(screen.queryByText(en["home.state.quiet"])).toBeNull();
});

it("opens colleagues' deals that all sit in the background, beside one's own", async () => {
  const data = homeDeals(
    [dealRow("mine", "review"), { ...bare("quiet"), name: "Old renewal" }],
    [],
    {
      review: {
        coverage: "complete",
        decisions: [
          { obligation: "deal:quiet", action: "routine", why: "No task." },
        ],
      },
    },
  );
  render(<DailyDeals data={data} read={read} />);
  expect(screen.queryByText("Old renewal")).toBeNull();
  await userEvent
    .setup()
    .click(
      screen.getByRole("button", { name: "Other deal at my companies (1)" }),
    );
  expect(screen.getByText("Old renewal")).toBeTruthy();
});

it("counts the deals a reader who owns none sees, on the page's title", () => {
  render(<DealsPage data={homeDeals([bare("a"), bare("b")])} read={read} />);
  expect(
    screen.getByRole("heading", { level: 2, name: "2 open deals" }),
  ).toBeTruthy();
});

it("shows a milestone until the reader closes it, and keeps it in the look back", async () => {
  const user = userEvent.setup();
  const day = homeDeals([], [], { progress: [milestone] });
  const story = <DailyWin data={day} />;
  const button = (name: string) => screen.getByRole("button", { name });
  removeStored(STORAGE_KEYS.dailyMilestones);
  try {
    const first = render(story);
    expect(document.querySelector(".daily-win[data-enter]")).toBeTruthy();
    first.unmount();
    const second = render(story);
    // The second showing stands still.
    expect(document.querySelector(".daily-win[data-enter]")).toBeNull();
    await user.click(button(en["daily.win.trail"]));
    expect(await screen.findByRole("dialog")).toBeTruthy();
    await user.keyboard("{Escape}");
    await user.click(button(en["daily.win.close"]));
    second.unmount();
    render(
      <>
        {story}
        <DailyMoved data={day} />
      </>,
    );
    expect(
      screen.queryByRole("button", { name: en["daily.win.close"] }),
    ).toBeNull();
    expect(screen.getByText("Fleet renewal")).toBeTruthy();
  } finally {
    removeStored(STORAGE_KEYS.dailyMilestones);
  }
});

it("leads with a win once and keeps a later step available after dismissal", async () => {
  const user = userEvent.setup();
  const step = {
    ...milestone,
    kind: "advanced" as const,
    record_name: "Newer step",
    record_id: "other",
    event_id: "later",
    occurred_at: "2026-08-31T02:00:00Z",
  };
  render(
    <DailyWin data={homeDeals([], [], { progress: [step, milestone] })} />,
  );
  expect(screen.getByText(/Fleet renewal/)).toBeTruthy();
  await user.click(screen.getByRole("button", { name: en["daily.win.close"] }));
  expect(screen.getByText(/Newer step/)).toBeTruthy();
});

it("keeps the side column on the Deals page even when only closed deals changed", () => {
  render(
    <DealsPage
      data={homeDeals([])}
      read={read}
      aside={<p>Renewal marked lost</p>}
    />,
  );
  const side = screen.getByRole("complementary", {
    name: en["brief.done.title"],
  });
  expect(within(side).getByText("Renewal marked lost")).toBeTruthy();
  expect(screen.getByText(en["daily.deals.empty"])).toBeTruthy();
});

it("does not infer a past close from the reader's clock", () => {
  const data = homeDeals([
    dealRow("mine", "review", {
      expected_close_date: "2000-01-01",
      expected_close_past: false,
    }),
  ]);
  render(<DealsPage data={data} read={read} />);
  const label = screen.getByText((text) =>
    text.startsWith(en["daily.deals.closes"].split("{date}")[0] ?? ""),
  );
  expect(label.hasAttribute("data-urgent")).toBe(false);
});

it("spells out dated German review text and leaves ambiguous names alone", () => {
  expect(reviewDates("Angebot vor dem 27 Dec. Treffen am 3 Mar.", "de")).toBe(
    "Angebot vor dem 27. Dezember. Treffen am 3. März.",
  );
  expect(reviewDates("Gọi ngày 2026-12-31.", "vi")).toBe(
    "Gọi ngày 31 thg 12, 2026.",
  );
  const local = "Termin am 3. Apr. 2026, am 3. Nov. anrufen.";
  expect(reviewDates(local, "de")).toBe(local);
  expect(reviewDates("Sam May am 31 Feb.", "de")).toBe("Sam May am 31 Feb.");
});

it("shows the reason for a matching headline and keeps contact dates in the details", async () => {
  const user = userEvent.setup();
  const row = bare("a");
  const headline = "Confirm the installation date";
  const why = "The buyer needs the team on site before the audit.";
  row.sentence = { ...row.sentence, made_by: "model", text: headline };
  row.colleague = {
    last_contact: {
      kind: "call",
      by: { id: "sam", name: "Sam May" },
      at: "2026-08-28T09:00:00Z",
    },
  };
  const data = homeDeals([row], [], {
    review: {
      coverage: "complete",
      decisions: [
        {
          obligation: "deal:a",
          action: "check",
          headline,
          why: `${headline}. ${why}`,
        },
      ],
    },
  });
  const { rerender } = render(<DealsPage data={data} read={read} />);
  expect(
    screen.getByText(/before the audit/).textContent?.replace(/\s+/gu, " "),
  ).toBe(`${headline}. ${why}`);
  expect(screen.queryByText(/Called by Sam May/)).toBeNull();
  const [details] = detailsButtons();
  if (!details) throw new Error("no Details control");
  await user.click(details);
  expect(screen.getByText(/Called by Sam May/)).toBeTruthy();
  const other = {
    ...row,
    sentence: { ...row.sentence, text: "Check the contract." },
  };
  rerender(<DealsPage data={{ ...data, deals: [other] }} read={read} />);
  expect(screen.queryByText(/before the audit/)).toBeNull();
});

it("formats paused request dates and includes a shared reason only once", () => {
  const headline = "Lieferung am 12 Dec bestätigen";
  const row = dealRow("a", "act_now", {
    source: { kind: "request" },
    sentence: {
      made_by: "model",
      text: headline,
      made_at: "2026-08-28T09:00:00Z",
    },
  });
  const now = "2026-09-01T09:00:00Z";
  const words: Parameters<typeof dealCopy>[1] = {
    locale: "de",
    t: (key, params) => translate("de", key, params),
    zone: "UTC",
    companyZone: "UTC",
    now: Date.parse(now),
  };
  const why = "Der Kunde hat am 11 Dec zugesagt.";
  const priorities = new Map([
    [
      "deal:a",
      {
        rank: 1,
        decision: {
          action: "act" as const,
          headline,
          why,
          obligation: "deal:a",
        },
      },
    ],
  ]);
  const tasks = new Map([
    ["a", { ...taskRow("t", "Bestätigen"), why: { text: why } }],
  ]);
  const paused = dealCopy({ ...row, pause_ends_at: now }, words, priorities);
  expect(paused.said.said).toBe("Lieferung am 12. Dezember bestätigen");
  const copy = dealCopy(row, words, priorities, tasks);
  expect(copy.said.said).toBe(
    "Lieferung am 12. Dezember bestätigen. Der Kunde hat am 11. Dezember zugesagt.",
  );
  expect(copy.said.plain).toBeUndefined();
  const taskTitle = dealCopy(
    { ...row, source: { kind: "task", task_title: headline } },
    words,
    priorities,
  );
  expect(taskTitle.said.said).toBe(
    "Lieferung am 12 Dec bestätigen. Der Kunde hat am 11. Dezember zugesagt.",
  );
  const quoted = dealCopy(
    {
      ...row,
      sentence: { ...row.sentence, text: why, made_by: "rule" },
      source: { kind: "request", email_excerpt: "Können Sie liefern?" },
    },
    words,
    priorities,
    tasks,
  );
  expect(quoted.said.quote).toContain("Können Sie liefern?");
  expect(quoted.said.plain).toBe(why);
});

it("shows an unranked task in Other work only when its request falls outside the front page", () => {
  const row = dealRow("offer", "act_now", {
    counts_for_today: true,
    source: { kind: "request" },
    action: { kind: "create_task", label: { verb: "Create task" } },
  });
  const item = {
    ...taskRow("t", "Check the terms"),
    subject: { type: "deal" as const, id: row.id },
    owner: { kind: "user" as const, id: "viewer", label: "Seller" },
    why: { text: "Check whether the customer needs a deposit." },
  };
  const data = homeDeals([row], [item]);
  const tasks = dealTasks(data, "viewer");
  expect(tasks.get(row.id)?.id).toBe(item.id);
  const { rerender } = render(
    <DailyOther tasks={tasks} data={data} read={read} />,
  );
  expect(screen.queryByText(en["daily.other.title"])).toBeNull();
  const earlier = Array.from({ length: 5 }, (_, i) =>
    dealRow(String(i), "review", { rank: i }),
  );
  const more = homeDeals([...earlier, { ...row, rank: 6 }], [item]);
  rerender(<DailyOther tasks={tasks} data={more} read={read} />);
  expect(screen.getByText(en["daily.other.title"])).toBeTruthy();
});

it("formats dated review prose in Vietnamese without guessing incomplete dates", () => {
  expect(reviewDates("Gọi trước 29 Dec 2026.", "vi")).toBe(
    "Gọi trước 29 thg 12, 2026.",
  );
  expect(reviewDates("Sam May, 29 Feb 2025, 2 May", "vi")).toBe(
    "Sam May, 29 Feb 2025, 2 May",
  );
  expect(reviewDates("Call by 29 Dec 2026.", "en")).toBe(
    "Call by 29 Dec 2026.",
  );
});
