/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeAll, beforeEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { meFixture } from "../../testing/mefixture";
import {
  NOTICE_DUTY,
  NOTICE_DUTY_GRANTS,
  noticeDutyRoutes,
} from "../../testing/noticeduty.fixtures";
import { loadTaskPanes } from "./home.focus";
import { OtherItemFocus } from "./home.otherfocus";

type WorklistItem = components["schemas"]["WorklistItem"];

beforeAll(async () => {
  await loadTaskPanes();
});

beforeEach(() => {
  // After the duty's deadline and in its year, so the date prints without one.
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-09-01T09:00:00Z"));
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const mail: WorklistItem = {
  id: "w1",
  source: "customer_waiting",
  category: "customer_waiting",
  level: 1,
  consequence: "buyer_waits",
  because: [],
  actions: ["snooze"],
  title: "Question about the offer",
  occurred_at: "2026-08-30T18:20:00Z",
  occurred_precision: "instant",
  subject: { type: "deal", id: "d1", label: "Pilot rollout" },
  contact: {
    id: "c1",
    label: "Ana Kessler",
    employer: { company_id: "co1", company_name: "Kessler Maschinenbau" },
  },
  email_summary: {
    activity_id: "mail",
    counterparty: "Ana Kessler",
    counterparty_contact_id: "c1",
    occurred_at: "2026-08-30T18:20:00Z",
    occurred_precision: "instant",
  } as WorklistItem["email_summary"],
};

it("keeps a privacy duty whole: what it rests on, its deadline and its three ways out", async () => {
  stubApi({
    "GET /me": () => jsonResponse(meFixture({ allow: NOTICE_DUTY_GRANTS })),
    ...noticeDutyRoutes,
  });
  render(
    <OtherItemFocus
      entry={{ kind: "other", key: "notice_case:n1", item: NOTICE_DUTY }}
    />,
  );
  // The duty's own heading names it, so no bubble says it again.
  expect(document.querySelector("[data-voice]")).toBeNull();
  for (const verb of [
    "noticeDuty.sendNotice",
    "noticeDuty.askConfirm",
    "noticeDuty.end",
  ] as const)
    expect(await screen.findByRole("button", { name: en[verb] })).toBeTruthy();
  for (const fact of [
    "noticeDuty.what",
    "noticeDuty.dateUnknown",
    "notice.acq.mailboxHistory",
    "notice.rule.art14",
    "notice.ruleHint.art14",
    "notice.unassigned",
  ] as const)
    expect(screen.getByText(en[fact])).toBeTruthy();
  expect(screen.getByText(/Via Gmail$/)).toBeTruthy();
  expect(screen.getByText(/late, due .*28 February/)).toBeTruthy();
});

it("shows the deadline of an introduction request, as the list does", async () => {
  stubApi({
    "GET /me": () => jsonResponse(meFixture()),
    "GET /contacts/c1/360": () => jsonResponse({}, 404),
    "GET /deals/d1": () => jsonResponse({}, 404),
  });
  const item: WorklistItem = {
    ...mail,
    id: "i1",
    source: "introduction_request",
    title: "Introduce Ana to our finance team",
    occurred_at: undefined,
    email_summary: undefined,
    due_at: new Date(Date.now() - 2 * 86_400_000).toISOString(),
    overdue: true,
  };
  render(
    <OtherItemFocus
      entry={{ kind: "other", key: "introduction_request:i1", item }}
    />,
  );
  const due = await screen.findByText(/^2 days late, due/);
  expect(due.hasAttribute("data-late")).toBe(true);
});

it("heads a waiting mail with who wrote it and opens their words before the fold", async () => {
  stubApi({
    "GET /me": () => jsonResponse(meFixture({ allow: { activity: ["read"] } })),
    "GET /contacts/c1/360": () => jsonResponse({}, 404),
    "GET /deals/d1": () => jsonResponse({}, 404),
    "GET /activities/mail/email-presentation": () => jsonResponse({}, 404),
    "GET /activities/mail": () =>
      jsonResponse({
        id: "mail",
        kind: "email",
        subject: "Question about the offer",
        body: "Is the discount still open?",
        version: 1,
        occurred_at: "2026-08-30T18:20:00Z",
        occurred_precision: "instant",
        links: [],
        source: "capture",
        is_done: false,
      }),
  });
  render(
    <OtherItemFocus
      entry={{ kind: "other", key: "customer_waiting:w1", item: mail }}
    />,
  );
  const words = await screen.findByText("Is the discount still open?");
  expect(words.closest("details")).toBeNull();
  expect(
    screen.getByRole("heading", { level: 2, name: "Ana Kessler" }),
  ).toBeTruthy();
  expect(screen.getByRole("link", { name: "Pilot rollout" })).toBeTruthy();
  expect(screen.getByText(/^Waiting /).hasAttribute("data-late")).toBe(true);
  // Their words are nobody's bubble, and the message carries its own subject.
  expect(document.querySelector("[data-voice]")).toBeNull();
  expect(screen.getAllByText("Question about the offer")).toHaveLength(1);
  expect(screen.getAllByText(en["home.pane.why"])).toHaveLength(1);
});
