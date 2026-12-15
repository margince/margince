// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { browserZone } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { activityTimeline } from "./activitytimeline";
import { GroupedTimelineList } from "./timeline";
import type { TimelineEntry } from "./timelineentry";
import { groupChronology } from "./timelinegroups";

type Activity = components["schemas"]["Activity"];

afterEach(cleanup);

function message(overrides: Partial<TimelineEntry>): TimelineEntry {
  return {
    id: "m",
    kind: "message",
    title: "",
    atIso: "2026-12-12T04:19:00Z",
    atPrecision: "instant",
    provenance: { kind: "connector", connector: "whatsapp" },
    counterparts: "Lan",
    direction: "inbound",
    channelProvider: "whatsapp",
    channel: "WhatsApp",
    ...overrides,
  };
}

function thread(entries: TimelineEntry[]) {
  render(
    <LocaleProvider initial="en">
      <GroupedTimelineList
        zone={browserZone()}
        groups={[{ id: "chat", kind: "thread", entries, partial: false }]}
      />
    </LocaleProvider>,
  );
}

describe("a chat thread's title", () => {
  // A folded thread shows its newest message, whose words its title once took.
  it("names the channel and the contact, and the newest message keeps its words", () => {
    thread([
      message({
        id: "newest",
        title: "Can you send the price?",
        body: "Can you send the price?",
        atIso: "2026-12-12T04:23:00Z",
      }),
      message({ id: "first", title: "Hello", body: "Hello" }),
    ]);
    expect(document.querySelector(".tl-title")?.textContent).toBe(
      "WhatsApp · Lan",
    );
    expect(screen.getByText("Can you send the price?")).toBeTruthy();
  });

  it("keeps a mail thread's subject as its title", () => {
    thread([
      message({
        id: "mail",
        kind: "email",
        title: "Signed order",
        subject: "Signed order",
        body: "Attached.",
        channel: undefined,
      }),
      message({
        id: "earlier",
        kind: "email",
        title: "Signed order",
        subject: "Signed order",
        body: "Here it is.",
        channel: undefined,
      }),
    ]);
    expect(document.querySelector(".tl-title")?.textContent).toBe(
      "Signed order",
    );
  });

  it.each([
    ["names the channel in its title", "WhatsApp", "WhatsApp · Lan", 0],
    ["says the channel it came through", undefined, "Message · Lan", 1],
  ])(
    "%s while the newest message is the team's reply",
    (_, channel, title, via) => {
      thread([
        message({
          id: "reply",
          title: "We have it in stock.",
          body: "We have it in stock.",
          direction: "outbound",
          provenance: { kind: "human", self: true },
          atIso: "2026-12-12T04:23:00Z",
          channel,
        }),
        message({ id: "ask", title: "In stock?", body: "In stock?", channel }),
      ]);
      expect(document.querySelector(".tl-title")?.textContent).toBe(title);
      const head = document.querySelector(".tl-head")?.textContent ?? "";
      expect(head.split("Via WhatsApp").length - 1).toBe(via);
    },
  );

  it("keeps the agent's tag when an agent wrote the newest message", () => {
    thread([
      message({
        id: "agent-reply",
        title: "The price is on its way.",
        body: "The price is on its way.",
        direction: "outbound",
        provenance: { kind: "agent", agent: "Follow-up" },
        atIso: "2026-12-12T04:23:00Z",
      }),
      message({ id: "ask", title: "Price?", body: "Price?" }),
    ]);
    const head = document.querySelector(".tl-head")?.textContent ?? "";
    expect(head).toContain("Follow-up");
    expect(head).not.toContain("Via WhatsApp");
  });
});

// From the server's rows, so the reply's files must survive the mapping, the
// grouping into its chat and the drawing of each message.
describe("a reply the team sent with a file", () => {
  const row = (extra: Partial<Activity>): Activity =>
    ({
      kind: "message",
      channel_provider: "whatsapp",
      thread_key: "whatsapp:1:2",
      occurred_precision: "instant",
      links: [],
      is_done: false,
      offers_email: false,
      ...extra,
    }) as Activity;

  it("shows the file once, on the sent message", () => {
    const entries = activityTimeline(
      [
        row({
          id: "reply",
          body: "Here is the list.",
          direction: "outbound",
          source: "manual",
          captured_by: "human:rep",
          occurred_at: "2026-12-12T04:23:00Z",
          message_files: [
            {
              id: "f1",
              filename: "price-list.txt",
              content_type: "text/plain",
            },
          ],
        }),
        row({
          id: "ask",
          body: "Prices?",
          direction: "inbound",
          source: "connector:whatsapp",
          captured_by: "connector:whatsapp",
          occurred_at: "2026-12-12T04:19:00Z",
        }),
      ],
      "human:rep",
    );
    render(
      <LocaleProvider initial="en">
        <GroupedTimelineList
          zone={browserZone()}
          groups={groupChronology(entries)}
        />
      </LocaleProvider>,
    );
    const reply = screen.getByText("Here is the list.").closest(".tl-msg-body");
    expect(reply?.textContent).toContain("price-list.txt");
    expect(screen.getAllByText("price-list.txt")).toHaveLength(1);
  });
});
