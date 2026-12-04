import { describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import {
  accountArrival,
  accountReadiness,
  botArrival,
  CHANNEL_STEPS,
  CUSTOMER_CHANNELS,
  pendingLinks,
} from "./connectors.addchannel.model";
import { pendingLink, traceEntry } from "./connectors.addchannel.testkit";

type BusinessLink = components["schemas"]["TelegramBusinessConnection"];

const BEFORE = "2026-03-04T09:00:00Z";
const AFTER = "2026-03-04T09:30:00Z";

describe("each customer channel", () => {
  it("ends on the first message", () => {
    for (const channel of CUSTOMER_CHANNELS) {
      expect(CHANNEL_STEPS[channel].at(-1)).toBe(
        "addChannel.step.firstMessage",
      );
    }
  });
});

describe("an account's first message", () => {
  it("is awaited until the listening has a baseline", () => {
    expect(accountArrival({ lastReceivedAt: AFTER }, undefined)).toEqual({
      state: "listening",
    });
  });

  it("is awaited while the receipt time is the one read at the start", () => {
    expect(accountArrival({ lastReceivedAt: BEFORE }, BEFORE)).toEqual({
      state: "listening",
    });
    expect(accountArrival({ lastReceivedAt: null }, null)).toEqual({
      state: "listening",
    });
    expect(accountArrival(undefined, null)).toEqual({ state: "listening" });
  });

  it("is received once a newer receipt is not yet processed", () => {
    expect(
      accountArrival({ lastReceivedAt: AFTER, lastProcessedAt: BEFORE }, null),
    ).toEqual({ state: "received", at: AFTER });
  });

  it("is filed once processing caught up with the receipt", () => {
    expect(
      accountArrival({ lastReceivedAt: AFTER, lastProcessedAt: AFTER }, BEFORE),
    ).toEqual({ state: "filed", at: AFTER });
  });

  it("failed when the account carries an error and nothing was processed", () => {
    expect(
      accountArrival(
        { lastReceivedAt: AFTER, lastErrorClass: "forbidden" },
        null,
      ),
    ).toEqual({ state: "failed", at: AFTER });
  });
});

describe("the bot's first message", () => {
  const old = traceEntry("e-old", "captured");

  it("is awaited until the activity was read once", () => {
    expect(botArrival(undefined, new Set())).toEqual({ state: "listening" });
    expect(botArrival([old], undefined)).toEqual({ state: "listening" });
  });

  it("never counts a message seen when the listening began", () => {
    expect(botArrival([old], new Set([old.id]))).toEqual({
      state: "listening",
    });
  });

  it("skips what another connector carried", () => {
    const mail = { ...traceEntry("e-mail", "captured"), connector: "gmail" };
    expect(botArrival([mail], new Set())).toEqual({ state: "listening" });
  });

  it.each(["captured", "deferred", "suppressed"] as const)(
    "is filed when the message landed as %s",
    (outcome) => {
      const entry = traceEntry("e-new", outcome);
      expect(botArrival([entry, old], new Set([old.id]))).toEqual({
        state: "filed",
        at: entry.occurred_at,
        entry,
      });
    },
  );

  it.each(["internal", "fault"] as const)(
    "failed when the message ended as %s",
    (outcome) => {
      const entry = traceEntry("e-new", outcome);
      expect(botArrival([entry], new Set())).toEqual({
        state: "failed",
        at: entry.occurred_at,
        entry,
      });
    },
  );
});

describe("links that wait for an admin", () => {
  it("are the pending ones, newest first", () => {
    const older: BusinessLink = { ...pendingLink, id: "older" };
    const newer: BusinessLink = {
      ...pendingLink,
      id: "newer",
      connectedAt: "2026-03-05T10:00:00Z",
    };
    const live: BusinessLink = {
      ...pendingLink,
      id: "live",
      status: "connected",
    };
    expect(pendingLinks([older, live, newer]).map((link) => link.id)).toEqual([
      "newer",
      "older",
    ]);
    expect(pendingLinks(undefined)).toEqual([]);
  });
});

describe("what a Telegram account needs first", () => {
  const states = (conditions: Parameters<typeof accountReadiness>[0]) =>
    accountReadiness(conditions).map((row) => [row.id, row.state]);

  it("is met by a polling bot in Business Mode and a team", () => {
    expect(states({ botPolling: true, businessMode: true, teams: 2 })).toEqual([
      ["bot", "done"],
      ["business", "done"],
      ["team", "done"],
    ]);
  });

  it("makes the first unmet condition current and the rest open", () => {
    expect(
      states({ botPolling: false, businessMode: undefined, teams: 0 }),
    ).toEqual([
      ["bot", "current"],
      ["business", "open"],
      ["team", "open"],
    ]);
    expect(
      states({ botPolling: true, businessMode: false, teams: undefined }),
    ).toEqual([
      ["bot", "done"],
      ["business", "current"],
      ["team", "open"],
    ]);
    expect(states({ botPolling: true, businessMode: true, teams: 0 })).toEqual([
      ["bot", "done"],
      ["business", "done"],
      ["team", "current"],
    ]);
  });
});
