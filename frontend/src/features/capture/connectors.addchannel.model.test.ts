import { describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import {
  accountArrival,
  accountReadiness,
  botArrival,
  CHANNEL_STEPS,
  CUSTOMER_CHANNELS,
  ECHO_WAIT_MS,
  linkChoices,
  needsAccount,
  pendingLinks,
  replyEcho,
  settledAnswer,
  skippedSteps,
  stepAfterConnect,
} from "./connectors.addchannel.model";
import { pendingLink, traceEntry } from "./connectors.addchannel.testkit";

type BusinessLink = components["schemas"]["TelegramBusinessConnection"];

const BEFORE = "2026-03-04T09:00:00Z";
const AFTER = "2026-03-04T09:30:00Z";

describe("each customer channel", () => {
  it("ends on the first message", () => {
    for (const channel of CUSTOMER_CHANNELS) {
      expect(CHANNEL_STEPS[channel].at(-1)).toBe("message");
    }
  });
});

describe("the step after a connect", () => {
  it("is the webhook for a number entered by hand", () => {
    expect(stepAfterConnect("whatsapp", undefined)).toBe("webhook");
    expect(skippedSteps("whatsapp", undefined)).toEqual([]);
  });

  it("is the test message for a number Meta connected", () => {
    expect(stepAfterConnect("whatsapp", "meta")).toBe("message");
    expect(skippedSteps("whatsapp", "meta")).toEqual(["webhook"]);
  });

  it("is the test message for Zalo, whose webhook comes before the connect", () => {
    expect(stepAfterConnect("zalo", undefined)).toBe("message");
  });

  it("follows the step that picks a Telegram account or connects the bot", () => {
    expect(stepAfterConnect("account", undefined)).toBe("approve");
    expect(stepAfterConnect("bot", undefined)).toBe("checks");
  });
});

describe("the steps that need an account", () => {
  it("are the ones after the step that names it", () => {
    expect(needsAccount("zalo", "webhook")).toBe(false);
    expect(needsAccount("zalo", "connect")).toBe(false);
    expect(needsAccount("zalo", "message")).toBe(true);
    expect(needsAccount("account", "owner")).toBe(false);
    expect(needsAccount("account", "approve")).toBe(true);
    expect(needsAccount("bot", "checks")).toBe(true);
  });
});

describe("an account's first message", () => {
  it("asks for no message until the listening has a baseline", () => {
    expect(accountArrival({ lastReceivedAt: AFTER }, undefined)).toEqual({
      state: "starting",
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

describe("the reply from the provider's app", () => {
  // The test message was received at `BEFORE`, and the account's newest echo
  // was `EARLIER` when the step began.
  const LATER = "2026-03-04T10:00:00Z";
  const EARLIER = "2026-03-04T08:00:00Z";
  const since = { receivedAt: BEFORE, echoAt: EARLIER };

  it("is awaited while no echo is newer than the one the step began with", () => {
    expect(replyEcho({ lastEchoAt: EARLIER }, since, 0)).toEqual({
      state: "listening",
    });
    expect(replyEcho({ lastEchoAt: null }, since, 0)).toEqual({
      state: "listening",
    });
    expect(replyEcho(undefined, since, ECHO_WAIT_MS - 1)).toEqual({
      state: "listening",
    });
  });

  it("is filed by an echo newer than the one the step began with", () => {
    expect(replyEcho({ lastEchoAt: AFTER }, since, 0)).toEqual({
      state: "filed",
      at: AFTER,
    });
    expect(replyEcho({ lastEchoAt: AFTER }, since, ECHO_WAIT_MS * 2)).toEqual({
      state: "filed",
      at: AFTER,
    });
    expect(
      replyEcho({ lastEchoAt: EARLIER }, { ...since, echoAt: null }, 0),
    ).toEqual({ state: "filed", at: EARLIER });
  });

  it("is filed when the reply's own receipt was read as the test message", () => {
    // The tab was in the background, so the first read after the reply took
    // its receipt for the test message's. The echo is the provider's earlier
    // send time.
    const replyReceipt = { receivedAt: LATER, echoAt: EARLIER };
    expect(replyEcho({ lastEchoAt: AFTER }, replyReceipt, 0)).toEqual({
      state: "filed",
      at: AFTER,
    });
  });

  it("says a newer delivery arrived, and whether it failed, until it is filed", () => {
    expect(replyEcho({ lastReceivedAt: AFTER }, since, ECHO_WAIT_MS)).toEqual({
      state: "arrived",
      at: AFTER,
      failed: false,
    });
    const failing = { lastReceivedAt: AFTER, lastErrorClass: "provider_error" };
    expect(replyEcho(failing, since, 0)).toEqual({
      state: "arrived",
      at: AFTER,
      failed: true,
    });
  });

  it("goes back to waiting once a newer delivery is filed and is no echo", () => {
    const account = {
      lastReceivedAt: AFTER,
      lastProcessedAt: LATER,
      lastErrorClass: "provider_error",
    };
    expect(replyEcho(account, since, 0)).toEqual({ state: "listening" });
    expect(
      replyEcho({ lastReceivedAt: AFTER }, { ...since, receivedAt: AFTER }, 0),
    ).toEqual({ state: "listening" });
  });

  it("is late once the wait ran out with nothing new", () => {
    expect(replyEcho({ lastEchoAt: EARLIER }, since, ECHO_WAIT_MS)).toEqual({
      state: "late",
    });
    expect(replyEcho(undefined, since, ECHO_WAIT_MS)).toEqual({
      state: "late",
    });
  });
});

describe("the bot's first message", () => {
  const old = traceEntry("e-old", "captured");

  it("asks for no message until the activity was read once", () => {
    expect(botArrival(undefined, new Set())).toEqual({ state: "starting" });
    expect(botArrival([old], undefined)).toEqual({ state: "starting" });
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

  it("is filed when the message was captured", () => {
    const entry = traceEntry("e-new", "captured");
    expect(botArrival([entry, old], new Set([old.id]))).toEqual({
      state: "filed",
      at: entry.occurred_at,
      entry,
    });
  });

  it.each(["deferred", "suppressed", "internal", "fault"] as const)(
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

describe("the link the owner-link step goes on with", () => {
  const other: BusinessLink = {
    ...pendingLink,
    id: "other",
    connectedAt: "2026-03-05T10:00:00Z",
  };

  it("is the picked pending link, else the newest", () => {
    expect(linkChoices([pendingLink, other], undefined).chosen?.id).toBe(
      "other",
    );
    expect(linkChoices([pendingLink, other], pendingLink.id).chosen?.id).toBe(
      pendingLink.id,
    );
    expect(linkChoices(undefined, undefined)).toEqual({
      choices: [],
      chosen: undefined,
    });
  });

  it("stays the picked link once it is approved", () => {
    const approved: BusinessLink = { ...pendingLink, status: "connected" };
    const { choices, chosen } = linkChoices([approved], approved.id);
    expect(chosen).toBe(approved);
    expect(choices).toEqual([approved]);
  });

  it("never offers a link approved outside the flow", () => {
    const elsewhere: BusinessLink = { ...other, status: "connected" };
    const offered = linkChoices([pendingLink, elsewhere], undefined);
    expect(offered.choices.map((link) => link.id)).toEqual([pendingLink.id]);
    expect(offered.chosen?.id).toBe(pendingLink.id);
    expect(linkChoices([elsewhere], undefined).chosen).toBeUndefined();
    expect(linkChoices([elsewhere], pendingLink.id).chosen).toBeUndefined();
  });
});

describe("the answer a check settled on", () => {
  const answer = { tokenAccepted: true };

  it("is the last answer once the check finished", () => {
    expect(
      settledAnswer({ data: answer, isFetching: false, isError: false }),
    ).toBe(answer);
  });

  it("is none while a check runs again or after it failed", () => {
    expect(
      settledAnswer({ data: answer, isFetching: true, isError: false }),
    ).toBeUndefined();
    expect(
      settledAnswer({ data: answer, isFetching: false, isError: true }),
    ).toBeUndefined();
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
