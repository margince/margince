// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../design-system/toast";
import { dueInstant } from "../format/calendarday";
import { browserZone } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { meFixture } from "../testing/mefixture";
import { MeetingOutcome, RecordMeetingOutcome } from "./meetingoutcome";

// The real writer, watched: the dialog must write through it, so a meeting's
// outcome has one writer.
vi.mock("./taskactions.rowwrites", async (original) => {
  const real = await original<typeof import("./taskactions.rowwrites")>();
  return { ...real, writeMeetingOutcome: vi.fn(real.writeMeetingOutcome) };
});

const MEETING_ID = "01a05500-0000-7000-8000-0000000000c1";

type Sent = {
  method: string;
  url: string;
  ifMatch: string | null;
  body: unknown;
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.clearAllMocks();
  vi.useRealTimers();
});

// Records every request the card makes, and answers a PATCH as the server
// does: with the meeting at its next version.
function stubServer(sent: Sent[], meetingStatus: string | null = "booked") {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const request = input instanceof Request ? input : new Request(input);
      const text = await request.clone().text();
      sent.push({
        method: request.method,
        url: new URL(request.url).pathname,
        ifMatch: request.headers.get("If-Match"),
        body: text === "" ? undefined : JSON.parse(text),
      });
      if (request.method === "GET" && request.url.endsWith("/me")) {
        return new Response(
          JSON.stringify(
            meFixture({ allow: { activity: ["read", "update"] } }),
          ),
          { status: 200, headers: { "content-type": "application/json" } },
        );
      }
      if (request.method === "GET") {
        return new Response(
          JSON.stringify({
            id: MEETING_ID,
            kind: "meeting",
            subject: "Site visit",
            body: "Agenda",
            occurred_at: "2026-07-06T09:00:00Z",
            occurred_precision: "instant",
            meeting_status: meetingStatus,
            version: 7,
            writable: true,
            offers_email: false,
            source: "manual",
            captured_by: "human:u1",
          }),
          { status: 200, headers: { "content-type": "application/json" } },
        );
      }
      return new Response(
        JSON.stringify({ id: MEETING_ID, meeting_status: "held", version: 8 }),
        { status: 200, headers: { "content-type": "application/json" } },
      );
    }),
  );
}

function renderCard(
  card: ReactNode = (
    <MeetingOutcome
      id={MEETING_ID}
      version={7}
      title="Site visit"
      invalidateKeys={[]}
    />
  ),
) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          {card}
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

describe("MeetingOutcome", () => {
  it("records held without a task when no next step is typed", async () => {
    const user = userEvent.setup();
    const sent: Sent[] = [];
    stubServer(sent);
    renderCard();

    await user.click(
      screen.getByRole("button", { name: "It happened: Site visit" }),
    );

    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByRole("heading", { name: "Site visit" }),
    ).toBeTruthy();
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["worklist.verb.meetingSaveHeld"],
      }),
    );
    expect(
      await screen.findByText(
        englishCopy["worklist.verb.meetingOutcomeRecorded"],
      ),
    ).toBeTruthy();
    expect(sent.filter((request) => request.method === "PATCH")).toEqual([
      {
        method: "PATCH",
        url: `/v1/activities/${MEETING_ID}`,
        ifMatch: "7",
        body: { meeting_status: "held" },
      },
    ]);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("lands focus on the notes and offers one Save beside Close", async () => {
    const user = userEvent.setup();
    stubServer([]);
    renderCard();

    await user.click(
      screen.getByRole("button", { name: "It happened: Site visit" }),
    );

    const dialog = await screen.findByRole("dialog");
    const notes = await within(dialog).findByRole("textbox", { name: "Notes" });
    await waitFor(() => expect(document.activeElement).toBe(notes));
    expect(
      within(dialog)
        .getAllByRole("button")
        .map((button) => button.textContent)
        .filter(
          (label) =>
            label === englishCopy["worklist.verb.meetingSaveHeld"] ||
            label === "Close",
        ),
    ).toEqual(["Close", englishCopy["worklist.verb.meetingSaveHeld"]]);
    expect(
      within(dialog).getAllByText(/Notes stay inside Margince/),
    ).toHaveLength(1);
  });

  it("names an untitled meeting in the dialog's title", async () => {
    const user = userEvent.setup();
    stubServer([]);
    renderCard(
      <MeetingOutcome
        id={MEETING_ID}
        version={7}
        title={undefined}
        invalidateKeys={[]}
      />,
    );

    await user.click(screen.getByRole("button", { name: "It happened" }));

    expect(
      within(await screen.findByRole("dialog")).getByRole("heading", {
        name: englishCopy["contact.meetings.untitled"],
      }),
    ).toBeTruthy();
  });

  it("offers exactly four outcomes, including for a calendar-managed meeting", () => {
    stubServer([]);
    renderCard(
      <MeetingOutcome
        id={MEETING_ID}
        version={7}
        title="Site visit"
        invalidateKeys={[]}
      />,
    );
    expect(
      screen.getByText(englishCopy["worklist.verb.meetingHowDidItGo"]),
    ).toBeTruthy();
    expect(
      screen.getAllByRole("button").map((button) => button.textContent),
    ).toEqual(["It happened", "No-show", "Canceled", "Rescheduled"]);
    expect(screen.queryByRole("button", { name: /Add notes/ })).toBeNull();
  });

  it("submits a typed next step through the same held outcome write", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-07-06T09:00:00Z"));
    const user = userEvent.setup();
    const sent: Sent[] = [];
    stubServer(sent);
    renderCard();
    await user.click(
      screen.getByRole("button", { name: "It happened: Site visit" }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("checkbox", {
        name: englishCopy["log.addFollowUp"],
      }),
    );
    expect(
      within(dialog)
        .getByRole("button", {
          name: englishCopy["worklist.verb.meetingSaveHeld"],
        })
        .hasAttribute("disabled"),
    ).toBe(true);
    fireEvent.change(
      within(dialog).getByRole("textbox", { name: "Next step" }),
      { target: { value: "Send revised quote" } },
    );
    const dueBox = within(dialog).getByRole("textbox", { name: "Due date" });
    const dueField = dueBox.parentElement;
    if (!dueField) throw new Error("expected due date inside its field");
    await user.click(
      within(dueField).getByRole("button", { name: /^Choose date/ }),
    );
    await user.click(
      await screen.findByRole("button", { name: "Friday, 10 July 2026" }),
    );
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["worklist.verb.meetingSaveHeld"],
      }),
    );
    await waitFor(() =>
      expect(sent.filter((request) => request.method === "PATCH")).toHaveLength(
        1,
      ),
    );
    const writes = sent.filter((request) => request.method !== "GET");
    expect(writes).toEqual([
      {
        method: "PATCH",
        url: `/v1/activities/${MEETING_ID}`,
        ifMatch: "7",
        body: {
          meeting_status: "held",
          follow_up_task: {
            subject: "Send revised quote",
            body: null,
            due_at: dueInstant("2026-07-10", browserZone()),
            due_has_time: false,
            due_intent: {
              wall_clock: "2026-07-10T23:59:59",
              timezone: browserZone(),
            },
          },
        },
      },
    ]);
  });

  it("saves notes typed into It happened in the same held write", async () => {
    const user = userEvent.setup();
    const sent: Sent[] = [];
    stubServer(sent);
    renderCard();

    await user.click(
      screen.getByRole("button", { name: "It happened: Site visit" }),
    );
    const dialog = await screen.findByRole("dialog");
    const notes = await within(dialog).findByRole("textbox", {
      name: "Notes",
    });
    await user.clear(notes);
    await user.type(notes, "Budget approved");
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["worklist.verb.meetingSaveHeld"],
      }),
    );

    expect(
      await screen.findByText(
        englishCopy["worklist.verb.meetingOutcomeRecorded"],
      ),
    ).toBeTruthy();
    expect(
      sent.filter((request) => request.method === "PATCH").map((r) => r.body),
    ).toEqual([{ meeting_status: "held", meeting_notes: "Budget approved" }]);
  });

  it.each([
    ["No-show", "no_show"],
    ["Canceled", "canceled"],
    ["Rescheduled", "rescheduled"],
  ])("records %s with one click", async (label, status) => {
    const sent: Sent[] = [];
    stubServer(sent);
    renderCard();
    await userEvent.setup().click(screen.getByRole("button", { name: label }));
    await waitFor(() =>
      expect(sent.filter((r) => r.method === "PATCH")).toHaveLength(1),
    );
    expect(sent.find((r) => r.method === "PATCH")).toMatchObject({
      ifMatch: "7",
      body: { meeting_status: status },
    });
  });

  it("stores the optional caller of a cancellation at the saved version", async () => {
    const sent: Sent[] = [];
    stubServer(sent);
    renderCard();
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Canceled" }));
    await user.click(await screen.findByRole("button", { name: "Them" }));
    await waitFor(() =>
      expect(sent.filter((r) => r.method === "PATCH")).toHaveLength(2),
    );
    expect(sent.filter((r) => r.method === "PATCH")[1]).toMatchObject({
      ifMatch: "8",
      body: { meeting_status: "canceled", meeting_canceled_by: "them" },
    });
  });

  it("offers optional no-show follow-ups without starting them", async () => {
    const sent: Sent[] = [];
    stubServer(sent);
    renderCard();
    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "No-show" }));
    expect(
      await screen.findByRole("button", {
        name: englishCopy["meeting.sendBookingLink"],
      }),
    ).toBeTruthy();
    expect(
      screen.getByRole("button", {
        name: englishCopy["meeting.remindTomorrow"],
      }),
    ).toBeTruthy();
    expect(sent.filter((r) => r.method !== "GET")).toHaveLength(1);
  });

  it("creates a next-day reminder only when chosen", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-07-06T09:00:00Z"));
    const sent: Sent[] = [];
    stubServer(sent);
    renderCard();
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "No-show" }));
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["meeting.remindTomorrow"],
      }),
    );
    await waitFor(() =>
      expect(sent.find((r) => r.url === "/v1/tasks")).toBeTruthy(),
    );
    expect(sent.find((r) => r.url === "/v1/tasks")).toMatchObject({
      method: "POST",
      body: { source_activity_id: MEETING_ID, due_has_time: false },
    });
  });

  it("holds every answer while the outcome is being written", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(() => new Promise<Response>(() => undefined)),
    );
    renderCard();
    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "Canceled" }));
    for (const button of screen.getAllByRole("button"))
      expect(button.hasAttribute("disabled")).toBe(true);
  });

  it("lets a held meeting take its notes the day after, without answering it again", async () => {
    const user = userEvent.setup();
    const sent: Sent[] = [];
    stubServer(sent, "held");
    renderCard(
      <RecordMeetingOutcome
        activity={{
          id: MEETING_ID,
          kind: "meeting",
          subject: "Site visit",
          body: "Agenda",
          occurred_at: "2026-07-06T09:00:00Z",
          occurred_precision: "instant",
          meeting_status: "held",
          awaiting_outcome: false,
          is_done: false,
          created_at: "2026-07-06T09:00:00Z",
          updated_at: "2026-07-06T09:00:00Z",
          version: 7,
          writable: true,
          offers_email: false,
          source: "manual",
          captured_by: "human:u1",
        }}
        invalidateKeys={[]}
      />,
    );

    await user.click(
      await screen.findByRole("button", { name: "Edit notes on Site visit" }),
    );
    const dialog = await screen.findByRole("dialog");
    const notes = await within(dialog).findByRole("textbox", {
      name: "Notes",
    });
    await user.clear(notes);
    await user.type(notes, "Budget approved");
    await user.click(within(dialog).getByRole("button", { name: "Save" }));

    expect(await screen.findByText("Notes saved")).toBeTruthy();
    expect(sent.filter((request) => request.method === "PATCH")).toEqual([
      {
        method: "PATCH",
        url: `/v1/activities/${MEETING_ID}`,
        ifMatch: "7",
        body: { meeting_notes: "Budget approved" },
      },
    ]);
  });

  it("holds the notes still while their save runs, so no typed word is dropped", async () => {
    const user = userEvent.setup();
    const sent: Sent[] = [];
    stubServer(sent);
    const answered = vi.mocked(fetch).getMockImplementation();
    vi.mocked(fetch).mockImplementation((input, init) => {
      const request = input instanceof Request ? input : new Request(input);
      return request.method === "PATCH"
        ? new Promise<Response>(() => undefined)
        : (answered?.(input, init) ?? Promise.reject(new Error("unstubbed")));
    });
    renderCard();

    await user.click(
      screen.getByRole("button", { name: "It happened: Site visit" }),
    );
    const dialog = await screen.findByRole("dialog");
    const notes = await within(dialog).findByRole("textbox", {
      name: "Notes",
    });
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["worklist.verb.meetingSaveHeld"],
      }),
    );

    await waitFor(() =>
      expect(notes.getAttribute("aria-disabled")).toBe("true"),
    );
  });
});
