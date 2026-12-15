/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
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
  id = "a",
) =>
  dealRow(id, state, {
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

type Stub = Readonly<{
  /** A second call row under the first, to move the selection to. */
  second?: boolean;
  /** The write answers only once `release` is called. */
  deferWrite?: boolean;
  /** Home's read after the write never answers, so only the answer's row counts. */
  hangRead?: boolean;
}>;

/** Home as the server answers it before and after the outcome was recorded. */
function stubHome(
  answerStatus: "recorded" | "confirmation_needed" = "recorded",
  options: Stub = {},
) {
  let written = false;
  let closed = false;
  let release = () => {};
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  const second = options.second ? [callRow("act_now", { rank: 2 }, "b")] : [];
  const calls = stubApi({
    "GET /home/deals": () => {
      if (written && options.hangRead) return new Promise<Response>(() => {});
      const mine = closed
        ? []
        : [callRow(written ? "waiting" : "act_now", {}, "a")];
      return jsonResponse(homeDeals([...mine, ...second]));
    },
    "POST /home/call-outcomes": async (body) => {
      const confirmed = (body as { confirmed?: boolean }).confirmed === true;
      const proposes = answerStatus === "confirmation_needed" && !confirmed;
      if (options.deferWrite) await gate;
      if (!proposes) written = true;
      closed = answerStatus === "confirmation_needed" && confirmed;
      return jsonResponse({
        status: proposes ? "confirmation_needed" : "recorded",
        item: { kind: "deal", id: "a" },
        deal: proposes || closed ? null : callRow("waiting", {}, "a"),
        attempts: 1,
        next_attempt_at: new Date(Date.now() + 4 * 3_600_000).toISOString(),
        next_attempt_has_time: true,
        propose_email: false,
        window_cannot_be_met: false,
        close_proposal: proposes
          ? { reason: "Went with another supplier" }
          : null,
        receipt: proposes
          ? null
          : {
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
        deal: callRow("act_now", {}, "a"),
        attempts: 0,
        propose_email: false,
        window_cannot_be_met: false,
      });
    },
  });
  return { calls, release };
}

async function openPanel() {
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: en["home.workThrough"] }),
  );
  const panel = await screen.findByRole("region", {
    name: en["home.outcome.title"],
  });
  return { user, panel };
}

const posts = (calls: ReturnType<typeof stubApi>) =>
  calls.filter((call) => call.method === "POST");

it("records no answer in one press, changes the row from the answer and offers Undo", async () => {
  const { calls } = stubHome();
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
  const { calls } = stubHome();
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
  const { calls } = stubHome();
  render(<BriefScreen />);
  const { user, panel } = await openPanel();
  await user.click(
    within(panel).getByRole("button", { name: en["home.outcome.reached"] }),
  );
  await user.click(
    screen.getByRole("button", { name: en["home.outcome.meetingBooked"] }),
  );
  await user.keyboard("{Escape}");
  const opener = screen.getByRole("button", {
    name: en["home.outcome.meetingBooked"],
  });
  expect(document.activeElement).toBe(opener);
  expect(screen.getByRole("dialog")).toBeTruthy();
  expect(posts(calls)).toHaveLength(0);
});

it("closes a deal as lost only after the seller confirms", async () => {
  const { calls } = stubHome("confirmation_needed", { hangRead: true });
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
  // Home's read after the write never answers: only the answer's row is gone.
  expect(await screen.findByText(en["home.drawer.allClear"])).toBeTruthy();
  expect(
    screen.queryByRole("region", { name: en["home.outcome.title"] }),
  ).toBeNull();
  expect(
    screen.queryByRole("heading", { level: 2, name: "Deal a" }),
  ).toBeNull();
  expect(
    screen.queryByRole("button", { name: en["home.workThrough"] }),
  ).toBeNull();
});

it("keeps the receipt when the panel goes away while the write is out", async () => {
  const { release } = stubHome("recorded", { second: true, deferWrite: true });
  render(<BriefScreen />);
  const { user, panel } = await openPanel();
  await user.click(
    within(panel).getByRole("button", { name: en["home.outcome.noAnswer"] }),
  );
  await user.keyboard("{ArrowDown}");
  await screen.findByRole("heading", { level: 2, name: "Deal b" });
  expect(
    screen.queryByRole("region", { name: en["home.outcome.logged"] }),
  ).toBeNull();
  release();
  const log = await screen.findByRole("region", {
    name: en["home.outcome.logged"],
  });
  expect(within(log).getByText(/No answer: Deal a/)).toBeTruthy();
  expect(window.localStorage.getItem("margince.home.callOutcomes")).toContain(
    "call-1",
  );
});

it("moves focus to the heading of the item now shown after a write", async () => {
  stubHome("recorded", { second: true });
  render(<BriefScreen />);
  const { user, panel } = await openPanel();
  await user.click(
    within(panel).getByRole("button", { name: en["home.outcome.noAnswer"] }),
  );
  await waitFor(() => {
    const active = document.activeElement;
    expect(active?.tagName).toBe("H2");
    expect(active?.textContent).toBe("Deal b");
  });
});

it("returns focus to the button that opened a form on Escape", async () => {
  stubHome();
  render(<BriefScreen />);
  const { user, panel } = await openPanel();
  await user.click(
    within(panel).getByRole("button", { name: en["home.outcome.callBack"] }),
  );
  await user.keyboard("{Escape}");
  expect(document.activeElement).toBe(
    screen.getByRole("button", { name: en["home.outcome.callBack"] }),
  );
});

it("offers no outcome on a row whose action is not a call", async () => {
  stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals([dealRow("a", "act_now")])),
  });
  render(<BriefScreen />);
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: en["home.workThrough"] }),
  );
  await screen.findByRole("heading", { level: 2, name: "Deal a" });
  expect(
    screen.queryByRole("region", { name: en["home.outcome.title"] }),
  ).toBeNull();
});

it("says the result and the next buyer once through the shared live region, and not again on reopening", async () => {
  stubHome("recorded", { second: true });
  render(
    <ToastProvider>
      <BriefScreen />
      <ToastRegion />
    </ToastProvider>,
  );
  const { user, panel } = await openPanel();
  const live = () => document.querySelector("output");
  expect(live()?.textContent ?? "").toBe("");
  await user.click(
    within(panel).getByRole("button", { name: en["home.outcome.noAnswer"] }),
  );
  await waitFor(() =>
    expect(live()?.textContent).toBe("No answer: Deal a. Next: Deal b."),
  );
  // Reopening the drawer shows the same receipt and says nothing new.
  await user.keyboard("{Escape}");
  await waitFor(() => expect(live()?.textContent ?? "").not.toBe(""));
  cleanup();
  render(
    <ToastProvider>
      <BriefScreen />
      <ToastRegion />
    </ToastProvider>,
  );
  await openPanel();
  expect(document.querySelector("output")?.textContent ?? "").toBe("");
});
