// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient } from "@tanstack/react-query";
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
/** @vitest-environment happy-dom */
import { en as englishCopy } from "../i18n/en";
import {
  CAPTURED_MEETING,
  MEETING_ID,
  renderMeetingContent,
  stubWithMeetingRead as stubMeetingRead,
} from "../testing/meetingoutcome.testkit";
import { day, stub } from "../testing/worklist.testkit";
import { EditHeldMeeting } from "./meetingoutcome";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

function stubWithMeetingRead(...args: Parameters<typeof stubMeetingRead>) {
  stub(day());
  stubMeetingRead(...args);
}

async function renderEdit(
  user: ReturnType<typeof userEvent.setup>,
  zone = "Asia/Bangkok",
  client?: QueryClient,
) {
  renderMeetingContent(
    <EditHeldMeeting
      activity={{
        ...CAPTURED_MEETING,
        meeting_status: "held",
        awaiting_outcome: false,
      }}
      invalidateKeys={[]}
    />,
    zone,
    client,
  );
  await user.click(await screen.findByRole("button", { name: "Edit" }));
}

describe("the start a meeting outcome saves", () => {
  type User = ReturnType<typeof userEvent.setup>;

  async function openAndSave(
    zone: string,
    moveDay?: (user: User) => Promise<void>,
  ): Promise<void> {
    const user = userEvent.setup();
    await renderEdit(user, zone);
    await screen.findByDisplayValue("Discovery call with Turbinenbau");
    await moveDay?.(user);
    await user.click(screen.getByRole("button", { name: /^save$/i }));
  }

  // The day as an English reader types it, over the one the box shows.
  const typed = (day: string) => async (user: User) => {
    await user.tripleClick(screen.getByRole("textbox", { name: "Date" }));
    await user.keyboard(day.split("-").reverse().join("/"));
  };

  const picked = (dayName: string) => async (user: User) => {
    await user.click(screen.getByRole("button", { name: /^Choose date/ }));
    await user.click(await screen.findByRole("button", { name: dayName }));
  };

  it.each(["Asia/Bangkok", "America/New_York"])(
    "sends no start when the day stayed, in %s",
    async (zone) => {
      const sent: Record<string, unknown>[] = [];
      stubWithMeetingRead(sent);
      await openAndSave(zone);

      expect(
        await screen.findByText(
          englishCopy["worklist.verb.meetingOutcomeRecorded"],
        ),
      ).not.toBeNull();
      expect(sent).toHaveLength(1);
      expect(sent[0]).not.toHaveProperty("occurred_at");
    },
  );

  it.each(["Asia/Bangkok", "America/New_York"])(
    "keeps the time of day on the next day, in %s",
    async (zone) => {
      const sent: Record<string, unknown>[] = [];
      stubWithMeetingRead(sent);
      await openAndSave(zone, picked("Friday, 16 January 2026"));

      expect(
        await screen.findByText(
          englishCopy["worklist.verb.meetingOutcomeRecorded"],
        ),
      ).not.toBeNull();
      expect(sent[0]).toMatchObject({
        occurred_at: "2026-01-16T14:00:00.000Z",
        occurred_precision: "instant",
      });
    },
  );

  it("moves a date-only meeting to its new date alone and keeps it date-only", async () => {
    const sent: Record<string, unknown>[] = [];
    // Noon on the 15th in Bangkok, as the server stores a date-only meeting.
    stubWithMeetingRead(sent, 200, {
      ...CAPTURED_MEETING,
      occurred_at: "2026-01-15T05:00:00Z",
      occurred_precision: "day",
    });
    await openAndSave("Asia/Bangkok", picked("Friday, 16 January 2026"));

    expect(
      await screen.findByText(
        englishCopy["worklist.verb.meetingOutcomeRecorded"],
      ),
    ).not.toBeNull();
    expect(sent[0]).toMatchObject({
      occurred_at: "2026-01-16T12:00:00Z",
      occurred_precision: "day",
    });
  });

  // A date-only meeting has taken place once its date is over, so the server
  // refuses `held` on one dated today.
  const dateOnly = {
    ...CAPTURED_MEETING,
    occurred_at: "2026-01-15T05:00:00Z",
    occurred_precision: "day",
  };

  it("refuses to move a date-only meeting onto today, and sends nothing", async () => {
    // 05:00 on the 20th in Bangkok, still the 19th in UTC.
    vi.useFakeTimers({ toFake: ["Date"], shouldAdvanceTime: true });
    vi.setSystemTime(new Date("2026-01-19T22:00:00Z"));
    const sent: Record<string, unknown>[] = [];
    stubWithMeetingRead(sent, 200, dateOnly);
    await openAndSave("Asia/Bangkok", typed("2026-01-20"));

    expect(await screen.findByText("Latest date: 19/01/2026")).not.toBeNull();
    expect(sent).toEqual([]);
  });

  it("files a date-only meeting moved onto yesterday as that date alone", async () => {
    vi.useFakeTimers({ toFake: ["Date"], shouldAdvanceTime: true });
    vi.setSystemTime(new Date("2026-01-19T22:00:00Z"));
    const sent: Record<string, unknown>[] = [];
    stubWithMeetingRead(sent, 200, dateOnly);
    await openAndSave("Asia/Bangkok", typed("2026-01-19"));

    expect(
      await screen.findByText(
        englishCopy["worklist.verb.meetingOutcomeRecorded"],
      ),
    ).not.toBeNull();
    expect(sent[0]).toMatchObject({
      occurred_at: "2026-01-19T12:00:00Z",
      occurred_precision: "day",
    });
  });

  it("files a meeting moved onto today a minute before now while its hour is still to come", async () => {
    // 17:00 in Bangkok; the meeting's 21:00 has not come yet.
    vi.useFakeTimers({ toFake: ["Date"], shouldAdvanceTime: true });
    vi.setSystemTime(new Date("2026-01-20T10:00:00Z"));
    const sent: Record<string, unknown>[] = [];
    stubWithMeetingRead(sent);
    await openAndSave("Asia/Bangkok", typed("2026-01-20"));

    expect(
      await screen.findByText(
        englishCopy["worklist.verb.meetingOutcomeRecorded"],
      ),
    ).not.toBeNull();
    const filed = Date.parse(String(sent[0]?.occurred_at));
    expect(filed).toBeGreaterThanOrEqual(Date.parse("2026-01-20T09:59:00Z"));
    expect(filed).toBeLessThan(Date.parse("2026-01-20T10:00:00Z"));
  });

  it("files a meeting moved onto today at its own time once that hour passed", async () => {
    // 22:00 in Bangkok; the meeting's 21:00 is an hour ago.
    vi.useFakeTimers({ toFake: ["Date"], shouldAdvanceTime: true });
    vi.setSystemTime(new Date("2026-01-20T15:00:00Z"));
    const sent: Record<string, unknown>[] = [];
    stubWithMeetingRead(sent);
    await openAndSave("Asia/Bangkok", typed("2026-01-20"));

    expect(
      await screen.findByText(
        englishCopy["worklist.verb.meetingOutcomeRecorded"],
      ),
    ).not.toBeNull();
    expect(sent[0]).toMatchObject({
      occurred_at: "2026-01-20T14:00:00.000Z",
    });
  });

  it("marks the record's today, under the cap, while the browser is a day ahead", async () => {
    // 10:00Z is the 19th at 23:00 in Pago Pago and the 20th from UTC-10 eastward.
    vi.useFakeTimers({ toFake: ["Date"], shouldAdvanceTime: true });
    vi.setSystemTime(new Date("2026-01-20T10:00:00Z"));
    stubWithMeetingRead([]);
    const user = userEvent.setup();
    await renderEdit(user, "Pacific/Pago_Pago");
    await user.click(
      await screen.findByRole("button", { name: /^Choose date/ }),
    );
    const today = await screen.findByRole("button", { name: "Today" });
    expect(today).toHaveProperty("disabled", false);
    await user.click(today);

    expect(
      screen.getByRole<HTMLInputElement>("textbox", { name: "Date" }).value,
    ).toBe("19/01/2026");
  });

  it("sends nothing when the picked day does not exist in the record zone", async () => {
    // Apia skipped 30 December 2011 when it moved across the date line.
    const sent: Record<string, unknown>[] = [];
    stubWithMeetingRead(sent, 200, {
      ...CAPTURED_MEETING,
      occurred_at: "2011-12-29T22:00:00Z",
    });
    await openAndSave("Pacific/Apia", typed("2011-12-30"));

    expect(
      await screen.findByText(/does not exist in the company’s time zone/i),
    ).not.toBeNull();
    expect(sent).toEqual([]);
  });

  it("checks the save against the version the form was seeded from", async () => {
    const sent: Record<string, unknown>[] = [];
    const preconditions: (string | null)[] = [];
    // The server already holds version 5: a calendar replay moved the
    // meeting while the dialog was open.
    stubWithMeetingRead(
      sent,
      200,
      { ...CAPTURED_MEETING, version: 5 },
      preconditions,
    );
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false, staleTime: Infinity } },
    });
    client.setQueryData(["activity", MEETING_ID], CAPTURED_MEETING);
    const user = userEvent.setup();
    await renderEdit(user, "Asia/Bangkok", client);
    await screen.findByDisplayValue("Discovery call with Turbinenbau");
    client.setQueryData(["activity", MEETING_ID], {
      ...CAPTURED_MEETING,
      version: 5,
      occurred_at: "2026-01-15T15:00:00Z",
    });
    await user.click(screen.getByRole("button", { name: /^save$/i }));

    expect(await screen.findByRole("alert")).not.toBeNull();
    expect(preconditions).toEqual(["3"]);
    expect(
      screen.queryByText(englishCopy["worklist.verb.meetingOutcomeRecorded"]),
    ).toBeNull();
  });
});
