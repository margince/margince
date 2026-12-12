/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { writeMessage } from "../../design-system/richtext-testing";
import { pickOption } from "../../design-system/select-testing";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { installComposeClock, pressSend } from "../../testing/compose.testkit";
import { CONNECTED_ROSTER } from "../../testing/mailroster.testkit";
import {
  allowedPreview,
  isPreviewDoor,
  previewedAddresses,
} from "../../testing/sendpermission.testkit";
import { ComposeWindow } from "./composewindow";

// The composer's "why are you writing?" dial, named rather than reached for
// by role alone: the To, Cc and Bcc lines are comboboxes of their own now
// (they offer the record's contacts), so a bare role query matches four
// controls and the readiness signal every suite waits on has to say which.
const WHY_ASK = "Reason for contact";
// The door out of a scheduled send.
//
// The composer already computed whether it had scheduled — 201 waits, 202 has
// gone — and its own comment said the caller is told "so it can say so". It
// then closed both the same way and said nothing, while the confirm dialog the
// rep had just read promised: "you can move it or take it back from Scheduled
// messages." Nothing in the product went there (issue #1533).
//
// Its own file rather than compose.test.tsx, which is 2128 lines against the
// 1000-line ceiling frontend/AGENTS.md sets.

type Activity = components["schemas"]["Activity"];

// A reason that carries no unsubscribe surface, so the form is sendable with
// nothing else filled in.
const WHY_LABEL = "Open deal";

const ACTIVITY: Activity = {
  occurred_precision: "instant",
  offers_email: false,
  id: "act-1",
  kind: "email",
  subject: "Re: Q3",
  occurred_at: "2026-07-01T00:00:00Z",
  is_done: false,
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-07-01T00:00:00Z",
  updated_at: "2026-07-01T00:00:00Z",
};

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

// The send answers with the status under test and everything else answers
// empty, so nothing this screen reads on mount can fail the case for a reason
// that is not about the door.
function stubSend(status: number | readonly number[]) {
  const bodies: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const url = new URL(
        request ? request.url : String(input),
        "https://test.local",
      );
      const method = request?.method ?? init?.method ?? "GET";
      if (method === "POST" && url.pathname.endsWith("/send-email")) {
        const body: unknown = request
          ? await request.clone().json()
          : JSON.parse(String(init?.body));
        bodies.push(body);
        const code =
          typeof status === "number"
            ? status
            : status[Math.min(bodies.length - 1, status.length - 1)];
        return jsonResponse(
          code === 201 || code === 202
            ? ACTIVITY
            : { detail: "Mailbox unavailable" },
          code,
        );
      }
      if (isPreviewDoor(url.pathname)) {
        const body: unknown = request
          ? await request.clone().json()
          : JSON.parse(String(init?.body));
        return jsonResponse(allowedPreview(previewedAddresses(body)));
      }
      if (url.pathname.endsWith("/connectors")) {
        return jsonResponse(CONNECTED_ROSTER);
      }
      return jsonResponse({ data: [], page: { next_cursor: null } });
    }),
  );
  return bodies;
}

function render(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          {ui}
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

async function composeAndSend(user: UserEvent, send = true) {
  const onClose = vi.fn();
  render(
    <ComposeWindow
      activityId="act-1"
      entityType="contact"
      entityId="p-1"
      open
      onClose={onClose}
    />,
  );
  await screen.findByRole("combobox", { name: WHY_ASK });
  await user.type(screen.getByLabelText("To"), "a@x.com");
  await user.tab();
  await user.type(screen.getByLabelText("Subject"), "Hi there");
  writeMessage("Body", "Body content");
  await pickOption(
    user,
    screen.getByRole("combobox", { name: WHY_ASK }),
    WHY_LABEL,
  );
  if (send) await pressSend(user);
  return onClose;
}

beforeEach(() => {
  window.location.hash = "";
});

beforeEach(installComposeClock);

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("a scheduled send is reachable again", () => {
  it("names the queue and opens it", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubSend(201);
    await composeAndSend(user);

    // The message says the send has NOT happened, which is the half a rep acts
    // on: a confirmation reading "sent" beside a door to withdraw it would
    // contradict itself.
    expect(
      await screen.findByText(englishCopy["compose.scheduledQueued"]),
    ).toBeTruthy();

    const door = screen.getByRole("button", {
      name: englishCopy["compose.scheduledOpenQueue"],
    });
    await user.click(door);
    expect(window.location.hash).toBe("#/scheduled");
  });

  // The door belongs to the outcome, not to the composer: a message that has
  // GONE cannot be moved or taken back, and offering the queue for one would
  // point a rep at a screen their message is not on.
  it("offers no door when the message has already gone", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubSend(202);
    const onClose = await composeAndSend(user);

    // Waited on the send having COMPLETED, not on a duration: an absence
    // asserted before the response landed is an absence that would survive the
    // door being added back.
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(
      screen.queryByRole("button", {
        name: englishCopy["compose.scheduledOpenQueue"],
      }),
    ).toBeNull();
    expect(
      screen.queryByText(englishCopy["compose.scheduledQueued"]),
    ).toBeNull();
  });
});

describe("choosing a send time", () => {
  beforeEach(() => {
    vi.useFakeTimers({
      now: new Date("2026-11-20T09:00:00Z"),
      shouldAdvanceTime: true,
      advanceTimeDelta: 1,
      toFake: ["Date", "setTimeout", "clearTimeout"],
    });
  });

  async function chooseTomorrow(user: UserEvent) {
    await user.click(
      screen.getByRole("button", { name: englishCopy["compose.sendOptions"] }),
    );
    await user.click(
      screen.getByRole("button", { name: englishCopy["compose.scheduleSend"] }),
    );
    await user.click(
      await screen.findByRole("button", {
        name: new RegExp(englishCopy["compose.scheduleTomorrow"]),
      }),
    );
  }

  it("schedules a reply once on the preset press and names the queue", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const requests = stubSend(201);
    const onClose = await composeAndSend(user, false);
    await chooseTomorrow(user);
    await waitFor(() => expect(onClose).toHaveBeenCalledOnce());
    expect(requests).toEqual([
      expect.objectContaining({
        scheduled_at: expect.any(String),
        scheduled_tz: expect.any(String),
        scheduled_intent: expect.objectContaining({
          wall_clock: expect.any(String),
        }),
      }),
    ]);
    expect(
      await screen.findByText(englishCopy["compose.scheduledQueued"]),
    ).toBeTruthy();
  });

  it("keeps a refused schedule open and lets the main button retry once", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const requests = stubSend([503, 201]);
    const onClose = await composeAndSend(user, false);
    await chooseTomorrow(user);
    await screen.findByText("Mailbox unavailable");
    expect(onClose).not.toHaveBeenCalled();
    expect(requests).toHaveLength(1);
    expect(screen.getByText(/^Not scheduled\. Chosen time:/)).toBeTruthy();
    await pressSend(user, englishCopy["compose.schedule"]);
    await waitFor(() => expect(onClose).toHaveBeenCalledOnce());
    expect(requests).toHaveLength(2);
    expect(requests[1]).toEqual(requests[0]);
  });
});
