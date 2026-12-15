// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { LocaleProvider } from "../i18n";
/** @vitest-environment happy-dom */
import { en as englishCopy } from "../i18n/en";
import { MeetingAftermath } from "./meetingaftermath";

const meeting: components["schemas"]["Activity"] = {
  id: "meeting",
  kind: "meeting",
  occurred_at: "2026-06-04T08:00:00Z",
  occurred_precision: "instant",
  is_done: false,
  offers_email: true,
  source: "manual",
  captured_by: "human",
  created_at: "2026-06-04T08:00:00Z",
  updated_at: "2026-06-04T08:00:00Z",
  version: 4,
  email_target: { entity_type: "contact", entity_id: "guest" },
};
function mount() {
  const writeTo = vi.fn();
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <MeetingAftermath
          activity={meeting}
          status="no_show"
          writeTo={writeTo}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return writeTo;
}
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
it("offers both follow-ups without sending mail or creating a task until chosen", () => {
  const fetcher = vi.fn();
  vi.stubGlobal("fetch", fetcher);
  mount();
  expect(
    screen.getByRole("button", {
      name: englishCopy["meeting.sendBookingLink"],
    }),
  ).toBeTruthy();
  expect(
    screen.getByRole("button", { name: englishCopy["meeting.remindTomorrow"] }),
  ).toBeTruthy();
  expect(fetcher).not.toHaveBeenCalled();
});
it("opens email to the resolved guest with the enabled booking page", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () =>
      Response.json({
        enabled: true,
        public_url: "https://example.test/book/rep",
      }),
    ),
  );
  const writeTo = mount();
  await userEvent.setup().click(
    screen.getByRole("button", {
      name: englishCopy["meeting.sendBookingLink"],
    }),
  );
  await waitFor(() =>
    expect(writeTo).toHaveBeenCalledWith(
      expect.objectContaining({
        entityType: "contact",
        entityId: "guest",
        initialMessage: expect.objectContaining({
          body: expect.stringContaining("https://example.test/book/rep"),
        }),
      }),
    ),
  );
});
