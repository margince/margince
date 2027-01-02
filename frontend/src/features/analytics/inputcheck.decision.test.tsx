/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { ToastProvider } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { jsonResponse } from "../../testing/company.fixtures";
import { meFixture } from "../../testing/mefixture";
import { ReviewActionsProvider } from "../../testing/reviewactions";
import { ForecastReview } from "./analytics.forecast.review";

// A decision on a deal no rule settles: what the reader is shown and what each
// answer sends.

type InputCheck = components["schemas"]["InputCheck"];

function decision(reason: string, days: number): InputCheck {
  return {
    id: "f-1",
    type: "deal_undecided",
    subject_kind: "deal",
    subject_id: "d-1",
    subject: { type: "deal", id: "d-1", label: "Harbourline retrofit" },
    severity: "medium",
    status: "open",
    owner_id: "u-1",
    affected_minor: 250000,
    currency: "EUR",
    observed: { reason, days },
    review_at: "2026-12-01T09:00:00Z",
    first_seen_at: "2026-10-12T02:00:00Z",
    last_seen_at: "2026-10-31T02:00:00Z",
    inputs_changed: false,
    destination: { screen: "forecast_review", mode: "answer" },
  };
}

type Sent = { path: string; body: Record<string, unknown> };

function show(finding: InputCheck, writable = true): Sent[] {
  const sent: Sent[] = [];
  const deal = {
    id: "d-1",
    name: "Harbourline retrofit",
    pipeline_id: "p-1",
    stage_id: "s-2",
    status: "open",
    version: 4,
    writable,
  };
  const stage = (
    id: string,
    name: string,
    position: number,
    semantic = "open",
  ) => ({
    id,
    pipeline_id: "p-1",
    name,
    position,
    semantic,
    win_probability: 10,
  });
  window.location.hash = "#/analytics/forecast";
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: Request) => {
      const path = new URL(input.url).pathname;
      if (input.method === "POST") {
        sent.push({ path, body: await input.clone().json() });
        return jsonResponse(deal);
      }
      if (path.endsWith("/me"))
        return jsonResponse(
          meFixture({
            allow: { deal: ["read", "update"], forecast: ["read", "update"] },
          }),
        );
      if (path.endsWith("/forecast/assurance/exceptions"))
        return jsonResponse({ data: [finding] });
      if (path.includes("/forecast/assurance"))
        return jsonResponse({ status: "complete", readiness: "needs_review" });
      if (path.endsWith("/deals/d-1")) return jsonResponse(deal);
      if (path.endsWith("/pipelines"))
        return jsonResponse({
          data: [
            {
              id: "p-1",
              name: "Sales",
              is_default: true,
              stages: [
                stage("s-1", "Prospecting", 1),
                stage("s-2", "Proposal", 2),
                stage("s-9", "Lost", 9, "lost"),
              ],
            },
          ],
        });
      return jsonResponse({}, 404);
    }),
  );
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <ToastProvider>
          <ReviewActionsProvider>
            <ForecastReview />
          </ReviewActionsProvider>
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return sent;
}

async function openSheet() {
  const user = userEvent.setup({ delay: null });
  await user.click(
    await screen.findByRole("button", { name: en["review.answer"] }),
  );
  return user;
}

const moveBack = "Move back to Prospecting";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

describe("a deal that needs a decision", () => {
  it("names its reason in the list and its value and owner in the sheet", async () => {
    show(decision("cold_outreach", 75));
    expect(
      await screen.findByText(/No progress for 75 days/),
    ).toBeInTheDocument();
    await openSheet();
    expect(
      screen.getByText(en["review.decision.weighted"]),
    ).toBeInTheDocument();
    expect(screen.getByText(en["review.decision.owner"])).toBeInTheDocument();
    expect(
      screen.getByRole("radio", {
        name: new RegExp(en["review.decision.keep"]),
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("radio", { name: en["review.decision.later"] }),
    ).toBeInTheDocument();
    expect(screen.getAllByRole("radio")).toHaveLength(2);
  });

  it("returns a cold deal to the first open stage", async () => {
    const sent = show(decision("cold_outreach", 75));
    const user = await openSheet();
    await user.click(await screen.findByRole("button", { name: moveBack }));
    await waitFor(() => expect(sent).toHaveLength(1));
    expect(sent[0].path).toMatch(/\/deals\/d-1\/advance$/);
    expect(sent[0].body).toMatchObject({ to_stage_id: "s-1" });
  });

  it("offers no move back for another reason, and asks why before losing", async () => {
    const sent = show(decision("expired_offer", 80));
    const user = await openSheet();
    await user.click(
      await screen.findByRole("button", { name: en["deal.card.markLost"] }),
    );
    expect(screen.queryByRole("button", { name: moveBack })).toBeNull();
    expect(
      await screen.findByRole("button", { name: en["deals.confirm"] }),
    ).toBeInTheDocument();
    expect(sent).toHaveLength(0);
  });

  it("offers no move to a reader who may not write the deal", async () => {
    show(decision("cold_outreach", 75), false);
    await openSheet();
    expect(screen.queryByRole("button", { name: moveBack })).toBeNull();
    expect(
      screen.queryByRole("button", { name: en["deal.card.markLost"] }),
    ).toBeNull();
  });

  it("keeps the deal open with the reason the owner states", async () => {
    const sent = show(decision("silent_close_off", 130));
    const user = await openSheet();
    await user.click(
      screen.getByRole("radio", {
        name: new RegExp(en["review.decision.keep"]),
      }),
    );
    await user.type(
      screen.getByRole("textbox", { name: new RegExp(en["review.reason"]) }),
      "Budget moves to spring",
    );
    await user.click(screen.getByRole("button", { name: en["review.submit"] }));
    await waitFor(() => expect(sent).toHaveLength(1));
    expect(sent[0].path).toMatch(/\/exceptions\/f-1\/resolve$/);
    expect(sent[0].body).toMatchObject({
      outcome: "value_correct",
      reason: "Budget moves to spring",
    });
  });
});
