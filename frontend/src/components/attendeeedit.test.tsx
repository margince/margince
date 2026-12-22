// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { ToastProvider } from "../design-system/toast";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { renderWithQueryClient } from "../testing/queryrender";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
} from "../testing/story-utils";
import { EditHeldMeeting } from "./meetingoutcome";

type Activity = components["schemas"]["Activity"];

const CALL_ID = "01a05500-0000-7000-8000-0000000000d1";

const CALL: Activity = {
  id: CALL_ID,
  kind: "call",
  subject: "Renewal call",
  occurred_at: "2026-07-06T09:00:00Z",
  occurred_precision: "instant",
  writable: true,
  offers_email: false,
  is_done: false,
  source: "manual",
  captured_by: "human:u-me",
  created_at: "2026-07-06T09:00:00Z",
  updated_at: "2026-07-06T09:00:00Z",
  version: 4,
  links: [{ entity_type: "contact", entity_id: "c-ada" }],
  colleague_ids: ["u-me", "u-ben"],
};

afterEach(cleanup);

function stub(read: Activity, patched: Record<string, unknown>[]) {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read", "update", "create"] }),
    [`GET /activities/${CALL_ID}`]: () => jsonResponse(read),
    "GET /records/references": () =>
      jsonResponse({ data: [{ id: "c-ada", name: "Ada Open" }] }),
    "GET /users": () =>
      jsonResponse({
        data: [
          { id: "u-me", display_name: "Me Myself", is_agent: false },
          { id: "u-ben", display_name: "Ben Colleague", is_agent: false },
          { id: "u-cy", display_name: "Cy Newcomer", is_agent: false },
        ],
        page: { next_cursor: null },
      }),
    [`PATCH /activities/${CALL_ID}`]: (body) => {
      patched.push({ ...Object(body) });
      return jsonResponse({ ...read, version: 5 });
    },
  });
}

function open(read: Activity) {
  renderWithQueryClient(
    <ToastProvider>
      <EditHeldMeeting activity={read} invalidateKeys={[]} />
    </ToastProvider>,
  );
}

it("loads a call's attendees and sends only the list that changed", async () => {
  const patched: Record<string, unknown>[] = [];
  stub(CALL, patched);
  const user = userEvent.setup();
  open(CALL);
  await user.click(
    await screen.findByRole("button", { name: en["meeting.editAttendees"] }),
  );

  expect(await screen.findByText("Ada Open")).toBeTruthy();
  expect(await screen.findByText("Ben Colleague")).toBeTruthy();
  // Whoever logged the call is named and cannot be taken off.
  expect(await screen.findByText("Me Myself")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Remove Me Myself" })).toBeNull();

  await user.click(
    screen.getByRole("button", { name: "Remove Ben Colleague" }),
  );
  await user.click(screen.getByRole("button", { name: "Save" }));

  await waitFor(() => expect(patched).toHaveLength(1));
  expect(patched[0]).toEqual({ attendee_user_ids: ["u-me"] });
});

it("sends nothing when the attendees are left as they were", async () => {
  const patched: Record<string, unknown>[] = [];
  stub(CALL, patched);
  const user = userEvent.setup();
  open(CALL);
  await user.click(
    await screen.findByRole("button", { name: en["meeting.editAttendees"] }),
  );
  await screen.findByText("Ada Open");
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull(),
  );
  expect(patched).toHaveLength(0);
});

it("offers the edit only on an entry typed by hand", async () => {
  stub(CALL, []);
  const other = (over: Partial<Activity>): Activity => ({
    ...CALL,
    ...over,
    subject: over.subject ?? "Other",
  });
  renderWithQueryClient(
    <ToastProvider>
      <EditHeldMeeting activity={CALL} invalidateKeys={[]} />
      <EditHeldMeeting
        activity={other({ id: "a-captured", source: "capture" })}
        invalidateKeys={[]}
      />
      <EditHeldMeeting
        activity={other({
          id: "a-calendar",
          kind: "meeting",
          calendar_managed: true,
        })}
        invalidateKeys={[]}
      />
    </ToastProvider>,
  );
  // Only the entry typed by hand draws the verb; the others draw nothing.
  expect(
    await screen.findAllByRole("button", { name: en["meeting.editAttendees"] }),
  ).toHaveLength(1);
});

it("shows the attendees in a held meeting's edit, and hides them for a calendar meeting", async () => {
  const held: Activity = {
    ...CALL,
    kind: "meeting",
    meeting_status: "held",
    awaiting_outcome: false,
  };
  const patched: Record<string, unknown>[] = [];
  stub(held, patched);
  const user = userEvent.setup();
  open(held);
  await user.click(await screen.findByRole("button", { name: "Edit" }));
  expect(await screen.findByText("Ada Open")).toBeTruthy();
  await user.click(screen.getByRole("button", { name: "Remove Ada Open" }));
  await user.click(screen.getByRole("button", { name: en["record.save"] }));
  await waitFor(() => expect(patched).toHaveLength(1));
  expect(patched[0]).toMatchObject({
    meeting_status: "held",
    attendee_contact_ids: [],
  });
  expect(patched[0]).not.toHaveProperty("attendee_user_ids");

  cleanup();
  const managed = { ...held, calendar_managed: true };
  stub(managed, []);
  open(managed);
  await user.click(await screen.findByRole("button", { name: "Edit" }));
  await screen.findByRole("textbox", { name: /Subject/ });
  expect(screen.queryByText(en["log.otherAttendees"])).toBeNull();
  expect(screen.queryByText("Ada Open")).toBeNull();
});

function openWithClient(read: Activity, invalidated: unknown[]) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  vi.spyOn(client, "invalidateQueries").mockImplementation(async (filters) => {
    invalidated.push(filters?.queryKey);
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          <EditHeldMeeting activity={read} invalidateKeys={[]} />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

it("sends the version it read as If-Match and refreshes the History of whoever was added or removed", async () => {
  const patched: Record<string, unknown>[] = [];
  stub(CALL, patched);
  const ifMatch: (string | null)[] = [];
  const real = globalThis.fetch;
  globalThis.fetch = ((input: RequestInfo | URL, init?: RequestInit) => {
    if (input instanceof Request && input.method === "PATCH")
      ifMatch.push(input.headers.get("If-Match"));
    return real(input, init);
  }) as typeof fetch;
  const invalidated: unknown[] = [];
  const user = userEvent.setup();
  openWithClient(CALL, invalidated);
  await user.click(
    await screen.findByRole("button", { name: en["meeting.editAttendees"] }),
  );
  await screen.findByText("Ada Open");
  await user.click(screen.getByRole("button", { name: "Remove Ada Open" }));
  await user.click(screen.getByRole("button", { name: "Save" }));

  await waitFor(() => expect(patched).toHaveLength(1));
  expect(ifMatch).toEqual(["4"]);
  await waitFor(() =>
    expect(invalidated).toContainEqual(["activities", "company"]),
  );
  expect(invalidated).toContainEqual(["activity", CALL_ID]);
  expect(invalidated).toContainEqual(["company360"]);
  expect(invalidated).toContainEqual(["activities", "contact", "c-ada"]);
});

it("refreshes the History of an added or removed contact after the outcome dialog saves", async () => {
  const held: Activity = {
    ...CALL,
    kind: "meeting",
    meeting_status: "held",
    awaiting_outcome: false,
  };
  const patched: Record<string, unknown>[] = [];
  stub(held, patched);
  const invalidated: unknown[] = [];
  const user = userEvent.setup();
  openWithClient(held, invalidated);
  await user.click(await screen.findByRole("button", { name: "Edit" }));
  await user.click(
    await screen.findByRole("button", { name: "Remove Ada Open" }),
  );
  await user.click(screen.getByRole("button", { name: en["record.save"] }));
  await waitFor(() => expect(patched).toHaveLength(1));
  await waitFor(() =>
    expect(invalidated).toContainEqual(["activities", "contact", "c-ada"]),
  );
  expect(invalidated).toContainEqual(["activities", "company"]);
});
