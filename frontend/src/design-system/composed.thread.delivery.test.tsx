// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { browserZone } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { GroupedTimelineList } from "./timeline";
import type { TimelineEntry } from "./timelineentry";

type Delivery = components["schemas"]["EmailDelivery"];

afterEach(cleanup);

// The customer's question, then our reply: the reply is the newest message, so
// it is the one the folded thread shows.
function chat(delivery?: Delivery) {
  const message = (overrides: Partial<TimelineEntry>): TimelineEntry => ({
    id: "m",
    kind: "message",
    title: "WhatsApp",
    atIso: "2026-12-11T09:07:00Z",
    atPrecision: "instant",
    provenance: { kind: "connector", connector: "whatsapp" },
    counterparts: "Dũng",
    channelProvider: "whatsapp",
    ...overrides,
  });
  const entries = [
    message({
      id: "reply",
      direction: "outbound",
      body: "Okie la !",
      atIso: "2026-12-11T09:07:57Z",
      provenance: { kind: "human", self: true },
      messageDelivery: delivery,
    }),
    message({ id: "question", direction: "inbound", body: "Helu" }),
  ];
  render(
    <LocaleProvider initial="en">
      <GroupedTimelineList
        zone={browserZone()}
        groups={[{ id: "reply", kind: "thread", entries, partial: false }]}
      />
    </LocaleProvider>,
  );
}

describe("our chat reply in a thread", () => {
  it("says a reply the provider refused was not sent, and why", () => {
    chat({ state: "parked", reason_code: "recipient_not_allowed" });
    expect(
      screen.getByText(
        en["timeline.thread.notSentTo"].replace("{who}", "Dũng"),
      ),
    ).toBeTruthy();
    expect(
      screen.queryByText(en["timeline.thread.sentTo"].replace("{who}", "Dũng")),
    ).toBeNull();
    expect(
      screen.getByText(en["deliveryReason.recipientNotAllowed"]),
    ).toBeTruthy();
  });

  it("says a reply the provider took and later could not deliver was not delivered, and why", () => {
    chat({ state: "bounced", reason_code: "undelivered" });
    expect(
      screen.getByText(
        en["timeline.thread.bouncedTo"].replace("{who}", "Dũng"),
      ),
    ).toBeTruthy();
    expect(screen.getByText(en["deliveryReason.undelivered"])).toBeTruthy();
    expect(screen.queryByText(en["deliveryReason.bounced"])).toBeNull();
  });

  it("says a reply still waiting for its send is waiting, with no reason", () => {
    chat({ state: "pending" });
    expect(
      screen.getByText(
        en["timeline.thread.sendingTo"].replace("{who}", "Dũng"),
      ),
    ).toBeTruthy();
    expect(document.querySelector(".emailentry__trouble")).toBeNull();
  });

  it("says a reply the provider accepted was sent", () => {
    chat({ state: "sent" });
    expect(
      screen.getByText(en["timeline.thread.sentTo"].replace("{who}", "Dũng")),
    ).toBeTruthy();
  });

  it("says a reply sent from outside Margince was sent, since nothing staged it", () => {
    chat();
    expect(
      screen.getByText(en["timeline.thread.sentTo"].replace("{who}", "Dũng")),
    ).toBeTruthy();
  });
});
