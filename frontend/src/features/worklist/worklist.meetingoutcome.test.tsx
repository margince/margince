// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import type { QueryClient } from "@tanstack/react-query";
import {
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  messageBox,
  messageText,
  writeMessage,
} from "../../design-system/richtext-testing";
import { en } from "../../i18n/en";
import {
  CAPTURED_MEETING,
  MEETING_ID,
  renderMeetingContent,
  stubWithMeetingRead as stubMeetingRead,
} from "../../testing/meetingoutcome.testkit";
import { day, row, stub } from "../../testing/worklist.testkit";
import { WorklistScreen } from "./worklist";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

function stubWithMeetingRead(...args: Parameters<typeof stubMeetingRead>) {
  stub(aDayWithOne());
  stubMeetingRead(...args);
}

function renderUnderAToastRegion(
  zone = "Asia/Bangkok",
  client?: QueryClient,
  openSource?: (id: string) => void,
) {
  return renderMeetingContent(<WorklistScreen />, zone, client, openSource);
}

function aMeetingOwedAnAnswer(over = {}) {
  return row({
    id: MEETING_ID,
    source: "meeting_outcome",
    category: "meetings",
    title: "Discovery call with Turbinenbau",
    band: "keep_momentum",
    destination: "today",
    actions: ["decide", "cancel"],
    dispositions: ["snooze"],
    ...over,
  });
}

function aDayWithOne(over = {}) {
  return day({
    queue: [aMeetingOwedAnAnswer(over)],
    summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
  });
}

describe("a meeting that owes an answer", () => {
  it("offers exactly four outcomes in their shared order", async () => {
    stub(aDayWithOne());
    renderUnderAToastRegion();
    await screen.findByText(/Discovery call with Turbinenbau/);
    const names = [
      "It happened: Discovery call with Turbinenbau",
      "No-show",
      "Canceled",
      "Rescheduled",
    ];
    const verbs = names.map((name) => screen.getByRole("button", { name }));
    for (let at = 1; at < verbs.length; at++) {
      expect(
        verbs[at - 1].compareDocumentPosition(verbs[at]) &
          Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    }
    expect(screen.queryByRole("button", { name: /^Add notes/ })).toBeNull();
  });

  it("reminds a reader who may only read it without offering Done", async () => {
    stub(
      aDayWithOne({
        actions: [],
        dispositions: ["snooze"],
        because: [{ kind: "outcome_unrecorded" }, { kind: "read_only" }],
      }),
    );
    renderUnderAToastRegion();
    expect(
      await screen.findByText(
        "No outcome yet for Discovery call with Turbinenbau",
      ),
    ).not.toBeNull();
    expect(screen.getByText(en["worklist.because.read_only"])).not.toBeNull();
    expect(
      screen.queryByRole("button", {
        name: en["worklist.disposition.verb.handled"],
      }),
    ).toBeNull();
    expect(screen.queryByRole("button", { name: /^It happened/ })).toBeNull();
  });

  it("records a held meeting from the card after skipping its optional next step", async () => {
    const sent: unknown[] = [];
    const preconditions: (string | null)[] = [];
    stubWithMeetingRead(sent, 200, CAPTURED_MEETING, preconditions);
    const user = userEvent.setup();
    renderUnderAToastRegion();

    await user.click(
      await screen.findByRole("button", {
        name: "It happened: Discovery call with Turbinenbau",
      }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("button", {
        name: en["worklist.verb.meetingSaveHeld"],
      }),
    );
    expect(await screen.findByText(/Meeting outcome recorded/i)).not.toBeNull();
    expect(sent).toEqual([{ meeting_status: "held" }]);
    expect(preconditions).toEqual(["3"]);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("records a cancellation from the card, with no dialog in the way", async () => {
    const sent: unknown[] = [];
    stubWithMeetingRead(sent);
    const user = userEvent.setup();
    renderUnderAToastRegion();

    await user.click(
      await screen.findByRole("button", {
        name: "Canceled",
      }),
    );
    expect(
      await screen.findByText(en["worklist.verb.meetingOutcomeRecorded"]),
    ).not.toBeNull();
    expect(sent).toEqual([{ meeting_status: "canceled" }]);
  });

  it("opens this calendar meeting with internal notes separate from the invitation", async () => {
    stubWithMeetingRead([]);
    const user = userEvent.setup();
    renderUnderAToastRegion();

    await user.click(
      await screen.findByRole("button", { name: /^it happened:/i }),
    );
    // The calendar description is not the rep's internal notes.
    expect(await screen.findByRole("dialog")).not.toBeNull();
    expect(screen.queryByRole("textbox", { name: "Subject" })).toBeNull();
    await waitFor(() => expect(messageText("Notes")).toBe(""));
  });

  it("patches the meeting with the outcome rather than logging a second one", async () => {
    const sent: unknown[] = [];
    stubWithMeetingRead(sent);
    const user = userEvent.setup();
    renderUnderAToastRegion();

    await user.click(
      await screen.findByRole("button", { name: /^it happened:/i }),
    );
    await screen.findByRole("dialog");
    await writeMessage("Notes", "They want a pilot in Q1.");
    await user.click(
      screen.getByRole("button", { name: en["worklist.verb.meetingSaveHeld"] }),
    );

    expect(await screen.findByText(/Meeting outcome recorded/i)).not.toBeNull();
    // ONE write, and it carries the outcome. A POST would have created a second
    // activity and left this meeting in the queue.
    expect(sent).toHaveLength(1);
    expect(sent[0]).toMatchObject({
      meeting_status: "held",
      meeting_notes: "They want a pilot in Q1.",
    });
  });

  it("records notes independently of an existing transcript", async () => {
    const sent: unknown[] = [];
    const transcript = "\n  Anna: hello\nBen: hi";
    stubWithMeetingRead(sent, 200, {
      ...CAPTURED_MEETING,
      source_system: "transcript",
      body: transcript,
    });
    const user = userEvent.setup();
    renderUnderAToastRegion();
    await user.click(
      await screen.findByRole("button", { name: /^it happened:/i }),
    );
    await waitFor(() => expect(messageText("Notes")).toBe(""));
    await writeMessage("Notes", "Rep summary");
    await user.click(
      screen.getByRole("button", { name: en["worklist.verb.meetingSaveHeld"] }),
    );
    expect(await screen.findByText(/Meeting outcome recorded/i)).not.toBeNull();
    expect(sent[0]).toMatchObject({ meeting_notes: "Rep summary" });
    expect(sent[0]).not.toHaveProperty("body");
  });

  it("preserves unchanged notes without rewriting them", async () => {
    const sent: unknown[] = [];
    const body = "Notes on snake_case naming\n\n5. Fifth\n6. Sixth";
    stubWithMeetingRead(sent, 200, {
      ...CAPTURED_MEETING,
      body,
      meeting_notes: body,
    });
    const user = userEvent.setup();
    renderUnderAToastRegion();

    await user.click(
      await screen.findByRole("button", { name: /^it happened:/i }),
    );
    await waitFor(() => expect(messageText("Notes")).toContain("Fifth"));
    fireEvent.focus(messageBox("Notes"));
    fireEvent.blur(messageBox("Notes"));
    await user.click(
      screen.getByRole("button", { name: en["worklist.verb.meetingSaveHeld"] }),
    );

    expect(
      await screen.findByText(en["worklist.verb.meetingOutcomeRecorded"]),
    ).not.toBeNull();
    expect(sent[0]).not.toHaveProperty("meeting_notes");
    expect(sent[0]).not.toHaveProperty("body");
  });

  it("edits internal notes on a calendar-managed meeting without sending invitation text", async () => {
    const sent: unknown[] = [];
    stubWithMeetingRead(sent, 200, {
      ...CAPTURED_MEETING,
      calendar_managed: true,
    });
    const user = userEvent.setup();
    renderUnderAToastRegion();
    await user.click(
      await screen.findByRole("button", { name: /^it happened:/i }),
    );
    await screen.findByRole("dialog");
    expect(screen.queryByRole("textbox", { name: "Subject" })).toBeNull();
    await writeMessage("Notes", "Approved budget");
    await user.click(
      screen.getByRole("button", { name: en["worklist.verb.meetingSaveHeld"] }),
    );
    await screen.findByText(en["worklist.verb.meetingOutcomeRecorded"]);
    expect(sent).toEqual([
      { meeting_status: "held", meeting_notes: "Approved budget" },
    ]);
  });

  it("opens the same meeting from the confirmation after recording its outcome", async () => {
    const sent: unknown[] = [];
    stubWithMeetingRead(sent);
    const open = vi.fn();
    const user = userEvent.setup();
    renderUnderAToastRegion("Asia/Bangkok", undefined, open);
    await user.click(
      await screen.findByRole("button", { name: /^it happened:/i }),
    );
    const dialog = within(await screen.findByRole("dialog"));
    await user.click(
      dialog.getByRole("button", {
        name: en["worklist.verb.meetingSaveHeld"],
      }),
    );
    await screen.findByText(en["worklist.verb.meetingOutcomeRecorded"]);
    await user.click(
      within(screen.getByRole("status")).getByRole("button", {
        name: en["create.addedOpen"],
      }),
    );
    expect(open).toHaveBeenCalledWith(MEETING_ID);
  });

  it("says so when the write is refused, rather than falling silent", async () => {
    stubWithMeetingRead([], 403);
    const user = userEvent.setup();
    renderUnderAToastRegion();

    await user.click(
      await screen.findByRole("button", {
        name: "Canceled",
      }),
    );
    // A refused write leaves the row exactly as it was, which renders the same
    // as a click that did nothing.
    expect(
      await screen.findByText(en["worklist.verb.meetingOutcomeFailed"]),
    ).not.toBeNull();
  });

  it("reads the queue again when the meeting changed under the row, so a retry carries its new version", async () => {
    // The server holds version 5; the row still carries 3.
    stubWithMeetingRead([], 200, { ...CAPTURED_MEETING, version: 5 });
    const worklistReads = () =>
      vi
        .mocked(globalThis.fetch)
        .mock.calls.filter(([input]) =>
          String(input instanceof Request ? input.url : input).includes(
            "/worklist",
          ),
        ).length;
    const user = userEvent.setup();
    renderUnderAToastRegion();
    const cancel = await screen.findByRole("button", {
      name: "Canceled",
    });
    const before = worklistReads();

    await user.click(cancel);

    expect(
      await screen.findByText(en["worklist.verb.meetingOutcomeFailed"]),
    ).not.toBeNull();
    await waitFor(() => expect(worklistReads()).toBeGreaterThan(before));
  });

  it("offers the four shared outcomes on a row with the decide action", async () => {
    stub(aDayWithOne({ actions: ["decide"] }));
    renderUnderAToastRegion();
    expect(
      await screen.findByRole("button", {
        name: "It happened: Discovery call with Turbinenbau",
      }),
    ).not.toBeNull();
    for (const name of ["No-show", "Canceled", "Rescheduled"])
      expect(screen.getByRole("button", { name })).not.toBeNull();
    expect(screen.queryByRole("button", { name: /^Add notes/ })).toBeNull();
  });

  it("keeps an unanswered meeting after a refused cancellation", async () => {
    const sent: unknown[] = [];
    stubWithMeetingRead(sent, 422, {
      ...CAPTURED_MEETING,
      invitation_status: "confirmed",
      calendar_managed: true,
    });
    const user = userEvent.setup();
    renderUnderAToastRegion();
    await user.click(await screen.findByRole("button", { name: "Canceled" }));
    expect(
      await screen.findByText(en["worklist.verb.meetingOutcomeFailed"]),
    ).not.toBeNull();
    expect(sent).toEqual([{ meeting_status: "canceled" }]);
    expect(screen.getByRole("button", { name: "Canceled" })).not.toBeNull();
  });
});
