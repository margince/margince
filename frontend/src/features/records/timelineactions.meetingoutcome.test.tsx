// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en as englishCopy } from "../../i18n/en";
import { render } from "../../testing/compose.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
} from "../../testing/story-utils";
import { TimelineActions } from "./timelineactions";

type Activity = components["schemas"]["Activity"];

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const MEETING: Activity = {
  id: "m-1",
  kind: "meeting",
  subject: "Site visit",
  occurred_at: "2020-03-02T09:00:00Z",
  occurred_precision: "instant",
  offers_email: false,
  is_done: false,
  source: "gcal",
  captured_by: "connector:gcal",
  content_state: "available",
  created_at: "2020-03-01T08:00:00Z",
  updated_at: "2020-03-01T08:00:00Z",
  writable: true,
  awaiting_outcome: true,
  version: 5,
};

function show(activity: Activity) {
  const patched: unknown[] = [];
  installFetchStub({
    "GET /me": meRoute({ activity: ["read", "update"] }, { seat: "full" }),
    "GET /activities/m-1": () => jsonResponse(activity),
    "PATCH /activities/m-1": (body) => {
      patched.push(body);
      return jsonResponse({ ...activity, version: 6 });
    },
  });
  render(
    <ToastProvider>
      <TimelineActions
        activity={activity}
        entityType="company"
        entityId="company-1"
      />
      <ToastRegion />
    </ToastProvider>,
  );
  return patched;
}

async function openMeetingMenu() {
  expect(
    screen.queryByText(englishCopy["worklist.verb.meetingHowDidItGo"]),
  ).toBeNull();
  expect(screen.queryByRole("button", { name: "No-show" })).toBeNull();
  await userEvent.click(
    await screen.findByRole("button", { name: "More actions for Site visit" }),
  );
}

it("keeps optional outcome logging in the meeting menu", async () => {
  const patched = show(MEETING);
  const user = userEvent.setup();

  await openMeetingMenu();
  await user.click(await screen.findByRole("button", { name: "No-show" }));
  expect(screen.queryByRole("dialog")).toBeNull();

  expect(
    await screen.findByText(
      englishCopy["worklist.verb.meetingOutcomeRecorded"],
    ),
  ).toBeTruthy();
  expect(patched).toHaveLength(1);
  expect(patched[0]).toMatchObject({ meeting_status: "no_show" });
});

it("offers a past booked meeting the server stamps as awaiting one", async () => {
  show({ ...MEETING, meeting_status: "booked" });
  await openMeetingMenu();
  expect(await screen.findByRole("button", { name: "Canceled" })).toBeTruthy();
});

it.each([
  ["the server says awaits none", { awaiting_outcome: false }],
  ["the reader may not write", { writable: false }],
])("offers no outcome on a meeting %s", async (_name, change) => {
  show({ ...MEETING, ...change });
  await userEvent.click(
    screen.getByRole("button", { name: "More actions for Site visit" }),
  );
  expect(
    await screen.findByRole("button", {
      name: englishCopy["email.fileUnder"],
    }),
  ).toBeTruthy();
  expect(
    screen.queryByRole("button", { name: /^(Add notes|It happened)/ }),
  ).toBeNull();
  expect(screen.queryByRole("button", { name: /canceled/ })).toBeNull();
});

it("offers cancellation on a past calendar-managed meeting", async () => {
  show({ ...MEETING, invitation_status: "confirmed", calendar_managed: true });
  await openMeetingMenu();
  expect(await screen.findByRole("button", { name: "Canceled" })).toBeTruthy();
  expect(
    screen.getByRole("button", { name: "It happened: Site visit" }),
  ).toBeTruthy();
  expect(screen.queryByRole("button", { name: /^Add notes/ })).toBeNull();
});

it("offers a cancel on a meeting the server does not mark calendar-managed", async () => {
  show({ ...MEETING, invitation_status: "canceled", calendar_managed: false });
  await openMeetingMenu();
  expect(await screen.findByRole("button", { name: "Canceled" })).toBeTruthy();
});

it("opens the existing editor from a held meeting’s timeline menu", async () => {
  show({ ...MEETING, meeting_status: "held", awaiting_outcome: false });
  const user = userEvent.setup();
  await user.click(
    screen.getByRole("button", { name: "More actions for Site visit" }),
  );
  await user.click(await screen.findByRole("button", { name: "Edit" }));
  const dialog = await screen.findByRole("dialog");
  expect(await within(dialog).findByDisplayValue("Site visit")).toBeTruthy();
});
