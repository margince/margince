/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  failedApprovalRow,
  legacyStalledRow,
  taskRow,
  waitingEmailRow,
} from "../../testing/brief.fixtures";
import { stubTaskReads, triageOf } from "../../testing/brieftriage.testkit";
import { installFetchStub, meRoute } from "../../testing/story-utils";

afterEach(cleanup);

type WorklistItem = components["schemas"]["WorklistItem"];

const ACME_DEAL = {
  amount_minor: 2500000,
  currency: "EUR",
  close_date_provisional: false,
};

function inHand(
  rows: [WorklistItem, ...WorklistItem[]],
  lead: WorklistItem = rows[0],
  onChoose: (item: WorklistItem) => void = () => {},
) {
  installFetchStub({ "GET /me": meRoute({}, { roles: ["rep"] }) });
  return render(triageOf(rows, lead, onChoose));
}

const card = async () =>
  within(
    await waitFor(() => {
      const found = document.querySelector<HTMLElement>(
        ".brief-triage-frame > article",
      );
      if (!found) throw new Error("the chosen task drew no card");
      return found;
    }),
  );

const nordwindRollout = (): WorklistItem => ({
  ...legacyStalledRow(),
  id: "rollout",
  subject: { type: "deal", id: "deal-rollout", label: "Nordwind Rollout" },
  title: "Send the revised rollout proposal",
  verdict: {
    source: "brief_finding",
    line: "The buyer requested a revised proposal.",
  },
});

it("puts a pressed row in hand, naming where it stands in the day", async () => {
  const pressed = taskRow(
    "followup-3",
    "Follow up on customer commitment 3",
  );
  const day: [WorklistItem, ...WorklistItem[]] = [
    waitingEmailRow(),
    taskRow("followup-1", "Follow up on customer commitment 1"),
    taskRow("followup-2", "Follow up on customer commitment 2"),
    pressed,
    taskRow("followup-4", "Follow up on customer commitment 4"),
    taskRow("followup-5", "Follow up on customer commitment 5"),
  ];
  const onChoose = vi.fn();
  const view = inHand(day, day[0], onChoose);
  await userEvent.click(
    await screen.findByRole("button", {
      name: /^Follow up on customer commitment 3/,
    }),
  );
  expect(onChoose).toHaveBeenCalledWith(pressed);
  view.unmount();
  inHand(day, pressed);
  const chosen = await card();
  expect(chosen.getByText("Follow up on customer commitment 3")).toBeTruthy();
  expect(chosen.getByText("4")).toBeTruthy();
});

it("an approval that did not run says what it moves, why it failed and offers Retry", async () => {
  inHand([failedApprovalRow(), taskRow("call", "Call the buyer")]);
  const lead = await card();
  expect(lead.getByText("Move deal to Won")).toBeTruthy();
  expect(lead.getByText(failedApprovalRow().detail ?? "")).toBeTruthy();
  expect(
    lead.getByRole("button", { name: en["worklist.verb.retry"] }),
  ).toBeTruthy();
});

it("a stalled deal names itself once, links to the deal and keeps Mark handled in the menu", async () => {
  const user = userEvent.setup();
  const view = inHand([
    { ...legacyStalledRow(), deal: ACME_DEAL },
    nordwindRollout(),
  ]);
  const lead = await card();
  expect(lead.getByRole("heading", { name: "Acme Expansion" })).toBeTruthy();
  expect(lead.getByText("€25,000.00")).toBeTruthy();
  expect(view.container.querySelector(".worklist-row-context")).toBeNull();
  expect(lead.getAllByText("Acme Expansion")).toHaveLength(1);
  expect(lead.getByRole("link", { name: en["deal.openDeal"] })).toBeTruthy();
  expect(lead.queryByText("Why first?")).toBeNull();
  expect(lead.queryByRole("button", { name: en["brief.act"] })).toBeNull();
  await user.click(
    lead.getByRole("button", { name: /More actions for Acme Expansion/ }),
  );
  expect(
    await screen.findByRole("button", { name: en["brief.act"] }),
  ).toBeTruthy();
});

it("a deal closing soon says so first and keeps Dismiss in the menu", async () => {
  inHand([
    {
      ...legacyStalledRow(),
      kind: "closing_soon",
      because: [{ kind: "closing_soon" }, { kind: "no_next_step" }],
    },
    nordwindRollout(),
  ]);
  const lead = await card();
  expect(lead.getByText(en["worklist.ask.brief.closing_soon"])).toBeTruthy();
  expect(lead.queryByText(en["worklist.because.closing_soon"])).toBeNull();
  expect(lead.getByRole("link", { name: en["deal.openDeal"] })).toBeTruthy();
  expect(lead.queryByRole("button", { name: en["brief.dismiss"] })).toBeNull();
});

it("a deal with a next action names the deal, the action and the buyer's finding", async () => {
  inHand([nordwindRollout()]);
  const lead = await card();
  expect(lead.getByRole("heading", { name: "Nordwind Rollout" })).toBeTruthy();
  expect(lead.getByText("Send the revised rollout proposal")).toBeTruthy();
  expect(
    lead.getByText("The buyer requested a revised proposal."),
  ).toBeTruthy();
});

it("a deal with no recorded next step asks for one and leaves the ranking talk out", async () => {
  inHand([
    {
      ...legacyStalledRow(),
      because: [{ kind: "no_next_step" }, { kind: "material" }],
      deal: ACME_DEAL,
    },
  ]);
  const lead = await card();
  expect(lead.getByText(en["worklist.ask.brief.no_next_step"])).toBeTruthy();
  expect(lead.getByRole("link", { name: en["deal.openDeal"] })).toBeTruthy();
  expect(lead.queryByText(/typical|If ignored|Ranked above/)).toBeNull();
});

it("a meeting the reader may only read says no outcome is recorded and offers Done", async () => {
  inHand([
    {
      ...taskRow("held-demo", "Second demo for the document system"),
      source: "meeting_outcome",
      category: "meetings",
      consequence: "data_drifts",
      occurred_at: "2026-09-03T07:00:00Z",
      because: [{ kind: "outcome_unrecorded" }, { kind: "read_only" }],
      actions: [],
      dispositions: ["handled"],
    },
    taskRow("one", "Call the buyer"),
  ]);
  const lead = await card();
  expect(
    await lead.findByText(
      "No outcome yet for Second demo for the document system",
    ),
  ).toBeTruthy();
  expect(
    lead.getByRole("button", { name: en["worklist.disposition.verb.handled"] }),
  ).toBeTruthy();
});

const CALL_BACK: WorklistItem = {
  ...taskRow("call-back", "Call back Alice about the renewal"),
  contact: { id: "c-alice", label: "Alice Brandt" },
};

function reachOut(primaryEmail: string | null, replyChannel: "email" | null) {
  stubTaskReads({
    taskId: "call-back",
    title: CALL_BACK.title,
    contactId: "c-alice",
    taskType: "reach_out",
    replyChannel,
    primaryEmail,
  });
  render(triageOf([CALL_BACK, taskRow("one", "Call the buyer")], CALL_BACK));
}

it("a reach out to a contact with no address says so under the verbs", async () => {
  reachOut(null, null);
  const lead = await card();
  expect(await lead.findByText(en["task.next.noAddress"])).toBeTruthy();
});

it("a reach out after a mail leads with Email and keeps Call out of the card", async () => {
  reachOut("alice@brandt.example", "email");
  const lead = await card();
  expect(
    await lead.findByRole("link", { name: en["record.verb.email"] }),
  ).toBeTruthy();
  expect(lead.queryByRole("link", { name: en["record.verb.call"] })).toBeNull();
});

it("a long task title is drawn in the value-label button", async () => {
  const title =
    "Call back about retrofit delivery and the revised installation schedule";
  inHand([
    {
      ...taskRow("long-call", title),
      subject: { type: "contact", id: "alice", label: "Alice" },
    },
  ]);
  const lead = await card();
  expect(
    lead
      .getByRole("button", { name: title })
      .classList.contains("btn-valuelabel"),
  ).toBe(true);
});
