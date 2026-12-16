/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { homeDealsKey } from "../../lib/homedeals";
import { jsonResponse, stubApi } from "../../testing/brief.testkit";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import { answer, renderHome } from "../../testing/home.testkit";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

// The sentence above the day's work, and the Worklist button that counts it.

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
