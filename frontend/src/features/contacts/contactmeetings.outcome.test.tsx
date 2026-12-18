// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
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
import { ToastProvider } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
} from "../../testing/story-utils";
import { ContactMeetingsTab } from "./contactmeetings";

type Activity = components["schemas"]["Activity"];
type Contact360 = components["schemas"]["Contact360"];

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

// The read's own clock: "past" and "ahead" are measured against it.
const view: Contact360 = {
  as_of: "2026-09-30T09:00:00Z",
  sections_omitted: [],
  contact: {
    id: "p-1",
    full_name: "Dana Buyer",
    first_name: "Dana",
    primary_email: "dana@buyer.example",
    source: "manual",
    captured_by: "human:u-1",
    created_at: "2026-06-01T08:00:00Z",
    updated_at: "2026-08-01T08:00:00Z",
  },
  activities: { data: [], page: { has_more: false } },
};

function meeting(row: Partial<Activity>): Activity {
  return {
    id: "m-1",
    kind: "meeting",
    subject: "Discovery call",
    occurred_at: "2026-08-31T09:00:00Z",
    occurred_precision: "instant",
    offers_email: false,
    is_done: false,
    source: "gcal",
    captured_by: "connector:gcal",
    content_state: "available",
    created_at: "2026-08-01T08:00:00Z",
    updated_at: "2026-08-01T08:00:00Z",
    writable: true,
    awaiting_outcome: true,
    version: 3,
    ...row,
  };
}

function mount(
  rows: () => Activity[],
  onPatch: (body: unknown) => void = () => {},
) {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read", "update"] }, { seat: "full" }),
    "GET /activities": () =>
      jsonResponse({ data: rows(), page: { has_more: false } }),
    "GET /activities/m-1": () => jsonResponse(rows()[0]),
    "PATCH /activities/m-1": (body) => {
      onPatch(body);
      return jsonResponse(rows()[0]);
    },
  });
  const requests = vi.spyOn(globalThis, "fetch");
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const invalidated = vi.spyOn(client, "invalidateQueries");
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          <ContactMeetingsTab view={view} />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { requests, invalidated };
}

async function heldPanel() {
  const panel = await screen.findByRole("region", { name: "Past" });
  await within(panel).findByText("Discovery call");
  return panel;
}

async function openMenu(panel: HTMLElement) {
  expect(
    within(panel).queryByText(englishCopy["worklist.verb.meetingHowDidItGo"]),
  ).toBeNull();
  expect(within(panel).queryByRole("button", { name: "No-show" })).toBeNull();
  await userEvent.click(
    within(panel).getByRole("button", {
      name: "More actions for Discovery call",
    }),
  );
  await screen.findByRole("button", { name: "No-show" });
}

const UPDATE = "It happened: Discovery call";
const CANCEL = "Canceled";

it("records a no-show on a meeting the server says awaits one, then shows it on the row", async () => {
  let stored = meeting({});
  const patched: unknown[] = [];
  const { requests, invalidated } = mount(
    () => [stored],
    (body) => {
      patched.push(body);
      stored = {
        ...stored,
        meeting_status: "no_show",
        awaiting_outcome: false,
        version: 4,
      };
    },
  );
  const user = userEvent.setup();
  const panel = await heldPanel();

  await openMenu(panel);
  await user.click(screen.getByRole("button", { name: "No-show" }));
  expect(screen.queryByRole("dialog")).toBeNull();

  expect(await within(panel).findByText("No-show")).toBeTruthy();
  expect(patched).toHaveLength(1);
  expect(patched[0]).toMatchObject({ meeting_status: "no_show" });
  const patch = requests.mock.calls
    .map(([input]) => input)
    .find((input) => input instanceof Request && input.method === "PATCH");
  expect(patch instanceof Request && patch.headers.get("If-Match")).toBe("3");
  expect(within(panel).queryByRole("button", { name: UPDATE })).toBeNull();
  expect(invalidated).toHaveBeenCalledWith({ queryKey: ["worklist"] });
});

it("saves internal notes and the outcome while the invitation keeps its title and description", async () => {
  const patched: unknown[] = [];
  mount(
    () => [
      meeting({
        meeting_status: "booked",
        invitation_status: "confirmed",
        calendar_managed: true,
      }),
    ],
    (body) => patched.push(body),
  );
  const user = userEvent.setup();
  const panel = await heldPanel();

  await openMenu(panel);
  await user.click(screen.getByRole("button", { name: UPDATE }));
  const dialog = await screen.findByRole("dialog");
  expect(
    within(dialog).queryByRole("textbox", { name: englishCopy["log.subject"] }),
  ).toBeNull();
  await user.type(
    within(dialog).getByRole("textbox", {
      name: englishCopy["worklist.verb.meetingNotes"],
    }),
    "Buyer approved",
  );
  await user.click(
    within(dialog).getByRole("button", {
      name: englishCopy["worklist.verb.meetingSaveHeld"],
    }),
  );

  await waitFor(() =>
    expect(patched).toEqual([
      { meeting_status: "held", meeting_notes: "Buyer approved" },
    ]),
  );
});

it("offers the outcome on a past booked meeting the server stamps as awaiting one", async () => {
  mount(() => [meeting({ meeting_status: "booked" })]);
  const panel = await heldPanel();
  await openMenu(panel);
  expect(
    screen.getByRole("button", { name: "It happened: Discovery call" }),
  ).toBeTruthy();
  expect(screen.queryByRole("button", { name: /^Add notes/ })).toBeNull();
  expect(screen.getByRole("button", { name: "No-show" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "Rescheduled" })).toBeTruthy();
  expect(screen.getByRole("button", { name: CANCEL })).toBeTruthy();
});

it.each([
  ["the server says awaits none", { awaiting_outcome: false }],
  ["the reader may not write", { writable: false }],
])("offers no outcome on a meeting %s", async (_name, change) => {
  mount(() => [meeting(change)]);
  const panel = await heldPanel();
  await userEvent.click(
    within(panel).getByRole("button", {
      name: "More actions for Discovery call",
    }),
  );
  expect(screen.queryByRole("button", { name: UPDATE })).toBeNull();
  expect(screen.queryByRole("button", { name: CANCEL })).toBeNull();
});
