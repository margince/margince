// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ItemDetailModal } from "./taskdetailmodal";
import { row } from "./worklist.fixtures";
import type { WorklistItem } from "./worklist.queries";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Routes = Parameters<typeof installFetchStub>[0];

const QUIET_DEAL = row({
  id: "deal-1",
  source: "deal_at_risk",
  category: "deals_at_risk",
  subject: { type: "deal", id: "d1", label: "Pilot rollout" },
  deal_company: { id: "co1", name: "Kessler Maschinenbau" },
  deal: { amount_minor: 5_080_000, currency: "EUR", quiet_days: 87 },
  because: [
    { kind: "no_champion" },
    { kind: "quiet_days", value: { kind: "days", days: 87 } },
  ],
});

function open(item: WorklistItem, routes: Routes = {}) {
  installFetchStub({
    ...routes,
    "GET /me": meRoute({ contact: ["read"], deal: ["read"] }),
    "GET /deals/d1": () =>
      jsonResponse({
        id: "d1",
        name: "Pilot rollout",
        amount_minor: 5_080_000,
        currency: "EUR",
        expected_close_date: "2027-02-19",
        last_activity_at: "2026-09-29T09:00:00Z",
      }),
    "GET /contacts/c1/360": () => jsonResponse({ contact: { id: "c1" } }),
  });
  render(
    <StoryProviders>
      <ItemDetailModal item={item} onClose={() => {}} />
    </StoryProviders>,
  );
  return within(screen.getByRole("dialog"));
}

it("says a quiet deal's name, value, silence and dates once each", async () => {
  const drawer = open(QUIET_DEAL);
  await drawer.findByText(en["create.expectedClose"]);
  expect(drawer.getAllByText("Pilot rollout")).toHaveLength(1);
  expect(
    drawer.getByRole("link", { name: "Pilot rollout" }).closest("h2"),
  ).not.toBeNull();
  expect(drawer.getAllByText(/50,800/)).toHaveLength(1);
  expect(document.querySelector('[data-testid="why-now"]')?.textContent).toBe(
    "Has gone quiet for 87 days · no champion",
  );
  expect(drawer.queryByText(en["list.lastActivity"])).toBeNull();
  // Nothing is left to say, so there is no fold.
  expect(drawer.queryByText(en["home.pane.why"])).toBeNull();
});

it("has no fold for a fault whose title and day tell the whole event", () => {
  const drawer = open(
    row({
      id: "run-1",
      source: "automation_run",
      category: "system",
      cause_label: "Welcome sequence",
      occurred_at: "2026-12-22T06:00:00Z",
      because: [{ kind: "repeated_failure" }],
    }),
  );
  expect(
    drawer.getByRole("heading", {
      name: en["worklist.untitled.automation_run"],
    }),
  ).toBeTruthy();
  expect(screen.getByTestId("why-now").textContent).toMatch(
    /^Welcome sequence · repeated failure · 22\/12\/2026/,
  );
  expect(drawer.queryByText(en["home.pane.why"])).toBeNull();
});

it("names the deal and its value among the facts where the head names somebody", async () => {
  const drawer = open(
    row({
      id: "wait-1",
      source: "awaiting_reply",
      title: "The new date",
      subject: { type: "deal", id: "d1" },
      contact: { id: "c1", label: "Ana Kessler" },
    }),
  );
  const value = await drawer.findByText(en["create.amount"]);
  const facts = value.closest("dl")?.textContent;
  expect(facts).toContain("Pilot rollout");
  expect(facts).toContain("50,800");
  expect(document.querySelector(".work-detail-amount")).toBeNull();
});

it("reads the whole conversation only once its fold is opened", async () => {
  const thread = vi.fn(() => jsonResponse({}, 404));
  const drawer = open(
    row({
      id: "wait-2",
      source: "customer_waiting",
      title: "The new date",
      contact: { id: "c1", label: "Ana Kessler" },
      email_summary: {
        activity_id: "mail-1",
        counterparty: "Ana Kessler",
        occurred_at: "2026-12-22T09:00:00Z",
        occurred_precision: "instant",
      } as WorklistItem["email_summary"],
    }),
    {
      "GET /activities/mail-1/email-presentation": thread,
      "GET /activities/mail-1": () => jsonResponse({}, 404),
    },
  );
  const fold = await drawer.findByText(en["home.pane.why"]);
  expect(thread).not.toHaveBeenCalled();
  await userEvent.click(fold);
  await waitFor(() => expect(thread).toHaveBeenCalledTimes(1));
});
