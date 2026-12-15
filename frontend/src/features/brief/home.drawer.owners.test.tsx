/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import type { HomeDealRow } from "../../lib/homedeals";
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

const inMinutes = (minutes: number) =>
  new Date(Date.now() + minutes * 60_000).toISOString();

const _due = (minutes: number): Partial<HomeDealRow> => ({
  due: { at: inMinutes(minutes), has_time: true, owner: "buyer" },
});

const _task = (id: string, title: string) => ({
  ...taskRow(id, title),
  actions: ["complete", "open"] as ("complete" | "open")[],
});

function answer(body: ReturnType<typeof homeDeals>) {
  return stubApi({ "GET /home/deals": () => jsonResponse(body) });
}

async function _openDrawer() {
  const user = userEvent.setup();
  const button = await screen.findByRole("button", {
    name: en["home.workThrough"],
  });
  await user.click(button);
  const queue = await screen.findByRole("list", {
    name: en["brief.queue.title"],
  });
  return { user, button, queue };
}

const _titles = (queue: HTMLElement) =>
  within(queue)
    .getAllByRole("button")
    .map((row) => row.querySelector("b")?.textContent);

it("separates my deals from other owners at my companies and respects withheld names", async () => {
  const deals = [
    dealRow("owned", "waiting", { reader_role: "both" }),
    dealRow("other", "waiting", {
      reader_role: "account_owner",
      colleague: { answering: { id: "colleague", name: "Mira Weber" } },
    }),
    dealRow("private", "scheduled", {
      reader_role: "account_owner",
      colleague: { answering: { id: "withheld", name: "" } },
    }),
    dealRow("vacant", "waiting", { reader_role: "account_owner" }),
  ];
  answer(homeDeals(deals));
  render(<BriefScreen />);
  const mine = within(
    await screen.findByRole("region", { name: en["home.deals.mine"] }),
  );
  const accounts = within(
    screen.getByRole("region", { name: en["home.deals.accounts"] }),
  );
  expect(await mine.findByText("Deal owned")).toBeTruthy();
  expect(accounts.queryByText("Deal owned")).toBeNull();
  expect(await accounts.findByText("Mira Weber’s deal")).toBeTruthy();
  expect(accounts.getByText(en["home.colleague.ownerUnnamed"])).toBeTruthy();
  expect(accounts.getByText(en["home.colleague.unowned"])).toBeTruthy();
  expect(document.body.textContent).not.toContain("withheld");
  fireEvent.click(accounts.getByText("Deal other"));
  const drawer = within(await screen.findByRole("dialog"));
  expect(await drawer.findByText("Mira Weber’s deal")).toBeTruthy();
  expect(drawer.queryByRole("button", { name: en["log.addTask"] })).toBeNull();
});

it("shows a shared account's deadline and task without assigning the reader work", async () => {
  answer(
    homeDeals([
      dealRow("team", "act_now", {
        reader_role: "account_owner",
        counts_for_today: false,
        mail_coverage_partial: true,
        colleague: { answering: { id: "teamowner", name: "Robin Adler" } },
        source: {
          kind: "task",
          activity_kind: "task",
          task_title: "Check delivery dates",
          task_assignee: "Sam May",
          at: "2026-09-15T15:40:00Z",
        },
        due: { owner: "seller", at: "2026-12-03T12:30:00Z", has_time: false },
      }),
    ]),
  );
  render(<BriefScreen />);
  const shared = within(
    await screen.findByRole("region", { name: en["home.deals.accounts"] }),
  );
  expect(screen.getByText(en["home.deals.noOwned"])).toBeTruthy();
  expect(shared.getByText("Check delivery dates")).toBeTruthy();
  expect(shared.getByText(/Assigned to Sam May · Task created/)).toBeTruthy();
  expect(shared.getByText(/^Due /)).toBeTruthy();
  expect(shared.getByText("Robin Adler’s deal")).toBeTruthy();
  expect(
    shared.queryByText(/Act now|Your follow-up|is answering|Mail is captured/),
  ).toBeNull();
  expect(screen.getByRole("button", { name: /^Act now\s*0/ })).toBeTruthy();
});

it("dates the review from its email even if it predates the brief", async () => {
  answer(
    homeDeals([
      dealRow("review", "review", {
        source: {
          kind: "review",
          activity_kind: "email",
          at: "2026-03-18T09:30:00Z",
          party: { id: "contact", name: "Mira Hoff" },
        },
      }),
    ]),
  );
  render(<BriefScreen />);
  expect(await screen.findByText(/Mail from Mira Hoff · /)).toBeTruthy();
  expect(screen.queryByText(/New since the morning brief/)).toBeNull();
  expect(screen.queryByText("The sentence for review.")).toBeNull();
});

it("keeps the summary when the reader has one for the cited mail", async () => {
  const row = dealRow("summarized", "review", {
    source: {
      kind: "review",
      activity_kind: "email",
      at: "2026-03-18T09:30:00Z",
    },
  });
  const sentence = {
    ...row.sentence,
    made_by: "model" as const,
    text: "Mira asked for the updated delivery schedule.",
  };
  answer(homeDeals([{ ...row, sentence }]));
  render(<BriefScreen />);
  expect(await screen.findByText(sentence.text)).toBeTruthy();
});

it("keeps the unassessed deal visible without declaring the day clear", async () => {
  answer(
    homeDeals([dealRow("pending", "waiting", { assessment_pending: true })]),
  );
  render(<BriefScreen />);
  await screen.findByText("Deal pending");
  expect(document.getElementById("brief-today")?.textContent).toContain(
    en["home.state.pending"],
  );
  expect(screen.queryByText(en["home.sentence.allClear"])).toBeNull();
});

it("shows the buyer's timing beside a real pause without inventing a deadline", async () => {
  const email = "We will reply after the procurement meeting next week.";
  const row = dealRow("hold", "waiting", {
    pause_ends_at: "2026-09-11T09:00:00Z",
    source: {
      kind: "exchange",
      activity_kind: "email",
      email_excerpt: email,
      at: "2026-08-30T10:00:00Z",
      party: { id: "buyer", name: "Ari Chan" },
    },
  });
  answer(homeDeals([row]));
  render(<BriefScreen />);
  const text = await screen.findByText(new RegExp(email));
  expect(text.textContent).toContain(row.sentence.text);
  expect(screen.getByText(/Mail from Ari Chan/)).toBeTruthy();
  fireEvent.click(screen.getByText(row.name));
  const dialog = await screen.findByRole("dialog");
  await waitFor(() => expect(dialog.textContent).toContain(email));
});

it.each(["unsent", "bounced"] as const)(
  "files %s email for review without calling it an inbound exchange",
  async (issue) => {
    const row = dealRow("mail", "waiting", {
      source: {
        kind: "exchange",
        activity_kind: "email",
        delivery_issue: issue,
        at: "2026-08-30T10:00:00Z",
        party: { id: "sender", name: "Sam May" },
      },
    });
    answer(homeDeals([row]));
    render(<BriefScreen />);
    expect(
      await screen.findByText(en["home.state.failedDelivery"]),
    ).toBeTruthy();
    expect(screen.queryByText(/Mail from Sam May/)).toBeNull();
    expect(screen.queryByText(en["home.sentence.allClear"])).toBeNull();
    window.location.hash = "#/home?queue=1";
    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByText(en["home.drawer.nothingNow"]),
    ).toBeTruthy();
    window.location.hash = "#/home";
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(screen.getByRole("button", { name: /^Review\s*1/ })).toBeTruthy();
    expect(screen.getByRole("button", { name: /^Act now\s*0/ })).toBeTruthy();
  },
);
