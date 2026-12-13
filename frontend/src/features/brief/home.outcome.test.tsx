/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import type { HomeDealRow } from "../../lib/homedeals";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { BriefScreen } from "./brief";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.localStorage.clear();
  window.location.hash = "";
});

const callRow = (
  state: HomeDealRow["state"],
  over: Partial<HomeDealRow> = {},
) =>
  dealRow("a", state, {
    action: { kind: "call", label: { verb: "Call", object: "Mira" } },
    contact: {
      id: "c1",
      name: "Mira Kessler",
      has_phone: true,
      has_email: true,
      call: { allowed: true, consent_recorded: true },
      email: { allowed: true, consent_recorded: true },
      missing: [],
    },
    ...over,
  } as Partial<HomeDealRow>);

/** Home as the server answers it before and after the outcome was recorded. */
function stubHome(
  answerStatus: "recorded" | "confirmation_needed" = "recorded",
) {
  let written = false;
  const calls = stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([written ? callRow("waiting") : callRow("act_now")]),
      ),
    "POST /home/call-outcomes": () => {
      written = answerStatus === "recorded";
      return jsonResponse({
        status: answerStatus,
        item: { kind: "deal", id: "a" },
        deal: callRow("waiting"),
        attempts: 1,
        next_attempt_at: new Date(Date.now() + 4 * 3_600_000).toISOString(),
        next_attempt_has_time: true,
        propose_email: false,
        window_cannot_be_met: false,
        close_proposal: { reason: "Went with another supplier" },
        receipt: {
          call_id: "call-1",
          item: { kind: "deal", id: "a" },
          outcome: "no_answer",
        },
      });
    },
    "POST /home/call-outcomes/undo": () => {
      written = false;
      return jsonResponse({
        status: "undone",
        item: { kind: "deal", id: "a" },
        deal: callRow("act_now"),
        attempts: 0,
        propose_email: false,
        window_cannot_be_met: false,
      });
    },
  });
  return calls;
}

async function openPanel() {
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: "Work through 1" }),
  );
  const panel = await screen.findByRole("region", {
    name: en["home.outcome.title"],
  });
  return { user, panel };
}

const posts = (calls: ReturnType<typeof stubApi>) =>
  calls.filter((call) => call.method === "POST");

it("records no answer in one press, changes the row from the answer and offers Undo", async () => {
  const calls = stubHome();
  render(<BriefScreen />);
  const { user, panel } = await openPanel();
  await user.click(
    within(panel).getByRole("button", { name: en["home.outcome.noAnswer"] }),
  );
  const log = await screen.findByRole("region", {
    name: en["home.outcome.logged"],
  });
  expect(within(log).getByText(/No answer: Deal a/)).toBeTruthy();
  expect(posts(calls)[0]?.body).toMatchObject({
    item: { kind: "deal", id: "a" },
    outcome: "no_answer",
  });
  await waitFor(() =>
    expect(screen.getByText(en["home.drawer.allClear"])).toBeTruthy(),
  );
  await user.click(
    within(log).getByRole("button", { name: /Undo No answer, Deal a/ }),
  );
  await waitFor(() =>
    expect(
      screen.queryByRole("region", { name: en["home.outcome.logged"] }),
    ).toBeNull(),
  );
  expect(posts(calls)[1]?.body).toEqual({ call_id: "call-1" });
});

it("asks for a time before it records a callback, and sends the time it was given", async () => {
  const calls = stubHome();
  render(<BriefScreen />);
  const { user, panel } = await openPanel();
  await user.click(
    within(panel).getByRole("button", { name: en["home.outcome.callBack"] }),
  );
  await user.click(
    screen.getByRole("button", { name: en["home.outcome.record"] }),
  );
  expect(await screen.findByText(en["home.outcome.needTime"])).toBeTruthy();
  expect(posts(calls)).toHaveLength(0);
  await user.type(screen.getByLabelText(en["home.outcome.time"]), "23:55");
  await user.click(
    screen.getByRole("button", { name: en["home.outcome.record"] }),
  );
  await waitFor(() => expect(posts(calls)).toHaveLength(1));
  expect(posts(calls)[0]?.body).toMatchObject({
    outcome: "call_back_later",
    at_has_time: true,
  });
});

it("takes two presses for a meeting and sends nothing on Escape", async () => {
  const calls = stubHome();
  render(<BriefScreen />);
  const { user, panel } = await openPanel();
  await user.click(
    within(panel).getByRole("button", { name: en["home.outcome.reached"] }),
  );
  await user.click(
    screen.getByRole("button", { name: en["home.outcome.meetingBooked"] }),
  );
  await user.keyboard("{Escape}");
  expect(
    screen.getByRole("button", { name: en["home.outcome.noAnswer"] }),
  ).toBeTruthy();
  expect(posts(calls)).toHaveLength(0);
});

it("closes a deal as lost only after the seller confirms", async () => {
  const calls = stubHome("confirmation_needed");
  render(<BriefScreen />);
  const { user, panel } = await openPanel();
  await user.click(
    within(panel).getByRole("button", { name: en["home.outcome.reached"] }),
  );
  await user.click(
    screen.getByRole("button", { name: en["home.outcome.notInterested"] }),
  );
  await user.type(
    screen.getByLabelText(new RegExp(en["home.outcome.reason"])),
    "Went with another supplier",
  );
  await user.click(
    screen.getByRole("button", { name: en["home.outcome.record"] }),
  );
  expect(
    await screen.findByText(/Close Deal a as lost\? Reason: Went with another/),
  ).toBeTruthy();
  expect(posts(calls)[0]?.body).not.toHaveProperty("confirmed");
  await user.click(
    screen.getByRole("button", { name: en["home.outcome.close"] }),
  );
  await waitFor(() => expect(posts(calls)).toHaveLength(2));
  expect(posts(calls)[1]?.body).toMatchObject({ confirmed: true });
});

it("offers no outcome on a row whose action is not a call", async () => {
  stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals([dealRow("a", "act_now")])),
  });
  render(<BriefScreen />);
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: "Work through 1" }),
  );
  await screen.findByRole("heading", { level: 2, name: "Deal a" });
  expect(
    screen.queryByRole("region", { name: en["home.outcome.title"] }),
  ).toBeNull();
});
