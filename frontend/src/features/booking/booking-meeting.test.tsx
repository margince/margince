// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import {
  act,
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { formatDayFull, formatTimeRange } from "../../format/meetingtime";
import { browserZone } from "../../format/timezone";
import { en as englishCopy } from "../../i18n/en";
import { routeHash, watchAddress } from "../../lib/router";
import { bookingInvitation } from "../../testing/book.testkit";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { BookingMeetingScreen } from "./booking-meeting";

type Invitation = components["schemas"]["MeetingInvitation"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const JOIN = "https://meet.google.com/abc-defg-hij";

function host(meeting: Partial<Invitation>) {
  const changes: unknown[] = [];
  installFetchStub({
    [`GET /scheduling/invitations/${bookingInvitation.id}`]: () =>
      jsonResponse({ ...bookingInvitation, ...meeting }),
    [`PATCH /scheduling/invitations/${bookingInvitation.id}`]: (body) => {
      changes.push(body);
      return jsonResponse({ ...bookingInvitation, ...meeting });
    },
  });
  render(
    <StoryProviders>
      <BookingMeetingScreen id={bookingInvitation.id} />
    </StoryProviders>,
  );
  return changes;
}

function guest(meeting: Partial<Invitation>) {
  installFetchStub({
    "GET /public/meeting/private-link": () =>
      jsonResponse({ ...bookingInvitation, ...meeting }),
  });
  render(
    <StoryProviders>
      <BookingMeetingScreen token="private-link" />
    </StoryProviders>,
  );
}

it("names the meeting in its heading, with its delivery as a badge and its time in full", async () => {
  host({ status: "confirmed" });
  expect(
    await screen.findByRole("heading", { level: 1, name: "Project discovery" }),
  ).toBeTruthy();
  expect(screen.getByRole("status").textContent).toBe(
    englishCopy["scheduling.badge.confirmed"],
  );
  const zone = browserZone();
  expect(
    screen.getByText(
      `${formatDayFull(bookingInvitation.start, "en", zone)} · ${formatTimeRange(bookingInvitation.start, bookingInvitation.end, "en", zone)}`,
    ),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "Back" })).toBeTruthy();
});

it("takes a meeting opened cold home rather than back out of the app", async () => {
  const user = userEvent.setup();
  const go = vi.spyOn(globalThis.history, "go");
  host({ status: "confirmed" });
  await user.click(await screen.findByRole("button", { name: "Back" }));
  expect(go).not.toHaveBeenCalled();
  expect(globalThis.location.hash).toBe(routeHash({ screen: "home" }));
});

it("shows the join link with a copy action once the calendar has made one", async () => {
  host({
    status: "confirmed",
    provider: "gcal",
    video_call: true,
    video_url: JOIN,
    calendar_url: "https://calendar.google.com/event?eid=1",
  });
  const link = await screen.findByRole("link", { name: JOIN });
  expect(link.getAttribute("href")).toBe(JOIN);
  expect(screen.getByText("Google Meet")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Copy link" })).toBeTruthy();
  expect(
    screen.getByRole("link", {
      name: englishCopy["scheduling.openGoogleCalendar"],
    }),
  ).toBeTruthy();
  // The agent's verb leads, and giving up on the meeting comes last.
  const verbs = screen
    .getAllByRole("button")
    .map((button) => button.textContent)
    .filter((name) =>
      ["Prepare for this meeting", "Reschedule", "Cancel meeting"].includes(
        name ?? "",
      ),
    );
  expect(verbs).toEqual([
    englishCopy["scheduling.prepare"],
    "Reschedule",
    englishCopy["scheduling.cancel"],
  ]);
});

it("says the link is coming while the calendar has not answered yet", async () => {
  host({ status: "pending", provider: "graphcal", video_call: true });
  expect(
    await screen.findByText(englishCopy["scheduling.videoPending"]),
  ).toBeTruthy();
  expect(
    screen.getByText(englishCopy["webhooks.body.preset.teams"]),
  ).toBeTruthy();
  const delivery = screen.getByRole("region", { name: "Delivery" });
  expect(
    within(delivery).getByText(englishCopy["scheduling.step.created"]),
  ).toBeTruthy();
  const current = delivery.querySelector('[aria-current="step"]');
  expect(current?.textContent).toBe(englishCopy["scheduling.step.sending"]);
});

it("says what the calendar is doing while it works, and that a long wait goes on without the host", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  try {
    host({ status: "canceling" });
    await screen.findByRole("heading", { level: 1, name: "Project discovery" });
    const status = screen.getByRole("status");
    expect(status.textContent).toBe(
      englishCopy["scheduling.canceling"] +
        englishCopy["scheduling.progress.canceling"],
    );
    expect(status.querySelector(".busy-mark")).toBeTruthy();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(15_000);
    });
    expect(status.textContent).toContain(
      englishCopy["scheduling.progress.slow"],
    );
  } finally {
    vi.useRealTimers();
  }
});

it("tells a guest the host's calendar is sending the invitation", async () => {
  guest({ status: "pending" });
  await screen.findByRole("heading", { level: 1, name: "Project discovery" });
  expect(screen.getByRole("status").textContent).toBe(
    englishCopy["scheduling.pending"] + englishCopy["book.progress.pending"],
  );
});

it("reads the invitation each second while the calendar works, and stops once it answers", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  try {
    let reads = 0;
    installFetchStub({
      [`GET /scheduling/invitations/${bookingInvitation.id}`]: () => {
        reads += 1;
        return jsonResponse({
          ...bookingInvitation,
          status: reads < 3 ? "pending" : "confirmed",
        });
      },
    });
    render(
      <StoryProviders>
        <BookingMeetingScreen id={bookingInvitation.id} />
      </StoryProviders>,
    );
    await screen.findByRole("heading", { level: 1, name: "Project discovery" });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2_100);
    });
    expect(screen.getByRole("status").textContent).toBe(
      englishCopy["scheduling.badge.confirmed"],
    );
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000);
    });
    expect(reads).toBe(3);
  } finally {
    vi.useRealTimers();
  }
});

it("tells the host when the calendar accepted without a link", async () => {
  host({ status: "confirmed", provider: "gcal", video_call: true });
  expect(
    await screen.findByText(englishCopy["scheduling.videoMissing"]),
  ).toBeTruthy();
  // Accepted by the calendar is not accepted by the guest.
  const delivery = screen.getByRole("region", { name: "Delivery" });
  expect(delivery.querySelector('[aria-current="step"]')?.textContent).toBe(
    englishCopy["scheduling.step.reply"],
  );
});

it("keeps the host's delivery and link notes off the guest's page", async () => {
  guest({ status: "confirmed", video_call: true });
  await screen.findByRole("heading", { level: 1, name: "Project discovery" });
  // The fixture's location is itself the words "Video call", so the row is
  // looked for by its term.
  expect(screen.queryByText("Video call", { selector: "dt" })).toBeNull();
  expect(screen.queryByRole("region", { name: "Delivery" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Back" })).toBeNull();
});

// A refused calendar parked the host's whole queue: retrying one invitation
// would fail the same way, so the notice sends the host to reconnect instead.
it("sends the host to reconnect when their calendar refused Margince", async () => {
  host({
    status: "needs_attention",
    version: 4,
    attention_reason: "calendar_disconnected",
  });
  const notice = (
    await screen.findByText(englishCopy["scheduling.calendarDisconnectedTitle"])
  ).closest(".callout");
  if (!(notice instanceof HTMLElement))
    throw new Error("The refusal is explained in a callout");
  expect(
    within(notice).getByRole("button", {
      name: englishCopy["scheduling.reconnectCalendar"],
    }),
  ).toBeTruthy();
  expect(
    within(notice).queryByRole("button", {
      name: englishCopy["scheduling.retry"],
    }),
  ).toBeNull();
});

it("offers a retry of the same invitation before cancelling when the calendar refused it", async () => {
  const user = userEvent.setup();
  const changes = host({ status: "needs_attention", version: 4 });
  const notice = (
    await screen.findByText(englishCopy["scheduling.attentionTitle"])
  ).closest(".callout");
  if (!(notice instanceof HTMLElement))
    throw new Error("The refusal is explained in a callout");
  const retry = within(notice).getByRole("button", {
    name: englishCopy["scheduling.retry"],
  });
  const cancel = screen.getByRole("button", {
    name: englishCopy["scheduling.cancel"],
  });
  expect(
    retry.compareDocumentPosition(cancel) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  // A refused invitation never reached the guest, so nothing awaits a reply.
  const delivery = screen.getByRole("region", { name: "Delivery" });
  expect(
    within(delivery).queryByText(englishCopy["scheduling.step.reply"]),
  ).toBeNull();
  await user.click(retry);
  await waitFor(() =>
    expect(changes).toEqual([{ action: "retry", version: 4 }]),
  );
});

// Placed last: the address store it starts keeps counting for any case after it.
it("steps back once for two presses before the browser has moved", async () => {
  const unwatch = watchAddress(() => undefined);
  const arrive = async (hash: string) => {
    const moved = new Promise((resolve) =>
      globalThis.addEventListener("hashchange", resolve, { once: true }),
    );
    globalThis.location.hash = hash;
    await moved;
  };
  await arrive("#/contacts/p-anna");
  await arrive(`#/meetings/${bookingInvitation.id}`);
  const user = userEvent.setup();
  const go = vi
    .spyOn(globalThis.history, "go")
    .mockImplementation(() => undefined);
  host({ status: "confirmed" });
  const back = await screen.findByRole("button", { name: "Back" });

  await user.click(back);
  await user.click(back);

  expect(go.mock.calls).toEqual([[-1]]);
  go.mockRestore();
  globalThis.history.go(-1);
  unwatch();
});
