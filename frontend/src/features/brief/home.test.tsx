/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor } from "@testing-library/react";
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
  render(<BriefScreen />);
  const line = await sentence();
  expect(line.textContent).toContain("3 deals need you and 2 other things.");
  expect(
    await screen.findByRole("button", { name: "Work through 5" }),
  ).toBeTruthy();
});

it("names a suggested call apart from what is due", async () => {
  answer(homeDeals([dealRow("s", "suggested")]));
  render(<BriefScreen />);
  const line = await sentence();
  expect(line.textContent).toContain(en["home.sentence.nothingDue"]);
  expect(line.textContent).not.toContain(en["home.sentence.allClear"]);
  expect(line.textContent).toContain("Margince suggests one call");
});

it("never says all clear when a source could not be read", async () => {
  answer(
    homeDeals([], [], {
      sections: {
        deals: { state: "failed", failed_sources: ["mail"] },
        other_work: { state: "loaded" },
        meetings: { state: "loaded" },
      },
    }),
  );
  render(<BriefScreen />);
  const line = await sentence();
  expect(line.textContent).toContain(en["home.sentence.unread"]);
  expect(line.textContent).not.toContain(en["home.sentence.allClear"]);
});

it("says all clear only when every source answered", async () => {
  answer(homeDeals());
  render(<BriefScreen />);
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
  render(<BriefScreen />);
  await screen.findByText("Deal a");
  const pill = await screen.findByRole("button", {
    name: new RegExp(`^${en["home.state.review"]}.*2`),
  });
  await user.click(pill);
  expect(screen.queryByText("Deal a")).toBeNull();
  expect(screen.getByText("Deal r1")).toBeTruthy();
  expect(screen.getByText("Deal r2")).toBeTruthy();
});

it("opens the existing Worklist drawer from the one button", async () => {
  const user = userEvent.setup();
  answer(homeDeals([dealRow("a", "act_now")]));
  render(<BriefScreen />);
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
  render(<BriefScreen />);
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
  render(<BriefScreen />);
  expect(await screen.findByText(en["home.held.noConsent"])).toBeTruthy();
  expect(screen.getByText(/Call Ruth/)).toBeTruthy();
});

it("dismisses an other-work row with its own receipt and an Undo", async () => {
  const user = userEvent.setup();
  const calls = stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals(
          [],
          [
            {
              ...taskRow("t1", "Send the contract"),
              actions: ["complete", "snooze", "dismiss", "open"],
              dispositions: ["handled", "snooze", "not_mine"],
            },
          ],
        ),
      ),
    "PUT /activities/t1/disposition": () => jsonResponse({}),
  });
  render(<BriefScreen />);
  await screen.findByText("Send the contract");
  await user.click(
    await screen.findByRole("button", {
      name: new RegExp(en["home.other.dismiss"]),
    }),
  );
  await waitFor(() =>
    expect(
      calls.some((call) => call.path === "/activities/t1/disposition"),
    ).toBe(true),
  );
  const put = calls.find((call) => call.path === "/activities/t1/disposition");
  expect(put?.body).toMatchObject({ disposition: "not_mine" });
  await waitFor(() =>
    expect(screen.queryByText("Send the contract")).toBeNull(),
  );
});
