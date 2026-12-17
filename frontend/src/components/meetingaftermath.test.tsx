// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { LocaleProvider } from "../i18n";
/** @vitest-environment happy-dom */
import { en as englishCopy } from "../i18n/en";
import {
  MeetingAftermath,
  MeetingFollowUp,
  useUndoMeetingOutcome,
} from "./meetingaftermath";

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

type Sent = Readonly<{
  method: string;
  ifMatch: string | null;
  body: unknown;
}>;

// Answers a read with the meeting at version 6, a step past the one the row
// held, and records every request.
function stubMeeting(sent: Sent[]) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const request = input instanceof Request ? input : new Request(input);
      const text = await request.clone().text();
      sent.push({
        method: request.method,
        ifMatch: request.headers.get("If-Match"),
        body: text === "" ? undefined : JSON.parse(text),
      });
      return Response.json({ ...meeting, version: 6 });
    }),
  );
}

function withClient(node: ReactNode) {
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">{node}</LocaleProvider>
    </QueryClientProvider>,
  );
}

it("asks on the row who called a canceled meeting off, and records the answer", async () => {
  const sent: Sent[] = [];
  stubMeeting(sent);
  const onDone = vi.fn();
  withClient(
    <MeetingFollowUp
      activity={{ ...meeting, meeting_status: "canceled" }}
      status="canceled"
      invalidateKeys={[]}
      onDone={onDone}
    />,
  );

  expect(screen.getByText(englishCopy["meeting.calledOffBy"])).toBeTruthy();
  await userEvent.setup().click(
    screen.getByRole("button", {
      name: englishCopy["meeting.calledOffBy.them"],
    }),
  );

  await waitFor(() => expect(onDone).toHaveBeenCalled());
  expect(sent.find((one) => one.method === "PATCH")?.body).toEqual({
    meeting_status: "canceled",
    meeting_canceled_by: "them",
  });
});

function UndoButton({ status }: Readonly<{ status: "booked" | null }>) {
  const undo = useUndoMeetingOutcome([]);
  return (
    <button
      type="button"
      onClick={() => undo.mutate({ id: meeting.id, status })}
    >
      Undo
    </button>
  );
}

it("puts the outcome back at the version the meeting holds when Undo is pressed", async () => {
  const sent: Sent[] = [];
  stubMeeting(sent);
  withClient(<UndoButton status={null} />);

  await userEvent.setup().click(screen.getByRole("button", { name: "Undo" }));

  await waitFor(() =>
    expect(sent.some((one) => one.method === "PATCH")).toBe(true),
  );
  const patch = sent.find((one) => one.method === "PATCH");
  expect(patch?.ifMatch).toBe("6");
  expect(patch?.body).toEqual({ meeting_status: null });
});
