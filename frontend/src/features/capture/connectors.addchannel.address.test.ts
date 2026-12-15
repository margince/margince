import { describe, expect, it } from "vitest";
import { NO_URL_PARAMS, type UrlParams } from "../../lib/urlstate";
import {
  closedAt,
  FLOW_DIALS,
  guidedAt,
  movedTo,
  openedAt,
  readPlace,
  SIGNUP_DIAL,
} from "./connectors.addchannel.address";

const address = (dials: Record<string, string>): UrlParams =>
  new Map(Object.entries(dials));

const dialsOf = (params: UrlParams) => Object.fromEntries(params);

describe("the flow's place in the address", () => {
  it("is closed while no opener is named", () => {
    expect(readPlace(NO_URL_PARAMS)).toBeUndefined();
    expect(
      readPlace(address({ add_channel: "whatsapp", add_account: "wa-1" })),
    ).toBeUndefined();
  });

  it("opens on the choice when the channel names no step of its own", () => {
    expect(
      readPlace(
        address({
          add_from: "button",
          add_channel: "zalo",
          add_step: "owner",
        }),
      ),
    ).toEqual({ from: "button" });
  });

  it("opens WhatsApp's connect step on its card when Meta's login returns", () => {
    expect(readPlace(address({ [SIGNUP_DIAL]: "denied" }))).toEqual({
      from: "whatsapp",
      channel: "whatsapp",
      step: "connect",
      signup: "denied",
    });
    expect(readPlace(address({ [SIGNUP_DIAL]: "" }))).toBeUndefined();
  });

  it("reads an outcome this client does not know as the plain failure", () => {
    // A newer server's outcome still connected nothing, so the step says so.
    expect(readPlace(address({ [SIGNUP_DIAL]: "a_later_outcome" }))).toEqual({
      from: "whatsapp",
      channel: "whatsapp",
      step: "connect",
      signup: "failed",
    });
    expect(readPlace(address({ [SIGNUP_DIAL]: "no_account" }))?.signup).toBe(
      "no_account",
    );
  });

  it("opens a step that needs an account the address does not name on the step that makes one", () => {
    expect(
      readPlace(
        address({
          add_from: "button",
          add_channel: "account",
          add_step: "message",
          add_via: "meta",
        }),
      ),
    ).toEqual({
      from: "button",
      channel: "account",
      step: "owner",
      account: undefined,
      via: undefined,
      signup: undefined,
    });
  });

  it("ignores a via it does not know", () => {
    const place = readPlace(
      address({
        add_from: "button",
        add_channel: "whatsapp",
        add_step: "message",
        add_account: "wa-1",
        add_via: "fax",
      }),
    );
    expect(place).toEqual({
      from: "button",
      channel: "whatsapp",
      step: "message",
      account: "wa-1",
      via: undefined,
      signup: undefined,
    });
  });
});

describe("opening the flow", () => {
  it("starts a channel at its first step and keeps the page's own dials", () => {
    expect(
      dialsOf(openedAt(address({ tab: "channels" }), "zalo-oa", "zalo")),
    ).toEqual({
      tab: "channels",
      add_from: "zalo-oa",
      add_channel: "zalo",
      add_step: "app",
    });
  });

  it("opens a closed flow again on the step it closed on", () => {
    const closed = closedAt(
      address({
        add_from: "whatsapp",
        add_channel: "whatsapp",
        add_step: "message",
        add_account: "wa-1",
      }),
      false,
    );
    expect(dialsOf(openedAt(closed, "whatsapp", "whatsapp"))).toEqual({
      add_from: "whatsapp",
      add_channel: "whatsapp",
      add_step: "message",
      add_account: "wa-1",
    });
    expect(dialsOf(openedAt(closed, "button"))).toMatchObject({
      add_step: "message",
      add_account: "wa-1",
    });
  });

  it("opens a closed flow again on its step before any account is connected", () => {
    const closed = closedAt(
      address({ add_from: "button", add_channel: "zalo", add_step: "connect" }),
      false,
    );
    expect(dialsOf(openedAt(closed, "button"))).toEqual({
      add_from: "button",
      add_channel: "zalo",
      add_step: "connect",
    });
  });

  it("resumes a number Meta connected past the webhook it needs no guide for", () => {
    const kept = address({
      add_channel: "whatsapp",
      add_account: "wa-1",
      add_via: "meta",
    });
    expect(openedAt(kept, "whatsapp", "whatsapp").get(FLOW_DIALS.step)).toBe(
      "message",
    );
  });

  it("starts another channel afresh and forgets the account kept for the last", () => {
    const kept = address({ add_channel: "whatsapp", add_account: "wa-1" });
    expect(dialsOf(openedAt(kept, "button", "bot"))).toEqual({
      add_from: "button",
      add_channel: "bot",
      add_step: "token",
    });
  });
});

describe("moving through the flow", () => {
  it("records the connected account and how it was connected", () => {
    const moved = movedTo(
      address({
        add_from: "button",
        add_channel: "whatsapp",
        add_step: "connect",
      }),
      { step: "message", account: "wa-1", via: "meta" },
    );
    expect(dialsOf(moved)).toEqual({
      add_from: "button",
      add_channel: "whatsapp",
      add_step: "message",
      add_account: "wa-1",
      add_via: "meta",
    });
  });

  it("replaces the account and drops how the earlier one was connected", () => {
    const moved = movedTo(
      address({
        add_from: "button",
        add_channel: "whatsapp",
        add_step: "connect",
        add_account: "wa-1",
        add_via: "meta",
      }),
      { step: "webhook", account: "wa-2" },
    );
    expect(dialsOf(moved)).toEqual({
      add_from: "button",
      add_channel: "whatsapp",
      add_step: "webhook",
      add_account: "wa-2",
    });
  });

  it("forgets the account and its via when the account went", () => {
    const moved = movedTo(
      address({
        add_from: "button",
        add_channel: "whatsapp",
        add_step: "message",
        add_account: "wa-1",
        add_via: "meta",
      }),
      { step: "connect", account: null },
    );
    expect(dialsOf(moved)).toEqual({
      add_from: "button",
      add_channel: "whatsapp",
      add_step: "connect",
    });
  });

  it("keeps the account on a move that names none", () => {
    const moved = movedTo(
      address({ add_from: "button", add_channel: "zalo", add_account: "oa-1" }),
      { step: "message" },
    );
    expect(moved.get(FLOW_DIALS.account)).toBe("oa-1");
  });

  it("keeps the flow Meta's return opened once it moves on", () => {
    const moved = movedTo(address({ [SIGNUP_DIAL]: "ready" }), {
      step: "message",
      account: "wa-1",
      via: "meta",
    });
    expect(readPlace(moved)).toMatchObject({
      from: "whatsapp",
      channel: "whatsapp",
      step: "message",
      account: "wa-1",
      signup: undefined,
    });
  });

  it("goes back to the choice with the account kept for its channel", () => {
    const back = movedTo(
      address({
        add_from: "button",
        add_channel: "zalo",
        add_step: "connect",
        add_account: "oa-1",
      }),
      { choose: null },
    );
    expect(readPlace(back)).toMatchObject({ from: "button" });
    expect(movedTo(back, { choose: "zalo" }).get(FLOW_DIALS.step)).toBe(
      "message",
    );
  });
});

describe("closing the flow", () => {
  const open = address({
    tab: "channels",
    add_from: "button",
    add_channel: "whatsapp",
    add_step: "webhook",
    add_account: "wa-1",
    [SIGNUP_DIAL]: "ready",
  });

  it("keeps the channel, step and account when it closes unfinished", () => {
    expect(dialsOf(closedAt(open, false))).toEqual({
      tab: "channels",
      add_channel: "whatsapp",
      add_step: "webhook",
      add_account: "wa-1",
    });
  });

  it("leaves only the page's own dials once it finishes", () => {
    expect(dialsOf(closedAt(open, true))).toEqual({ tab: "channels" });
  });

  it("leaves nothing of an account's Setup guide, so Add customer channel starts on the choice", () => {
    const guide = guidedAt(
      openedAt(address({ tab: "channels" }), "whatsapp", "whatsapp"),
      { step: "webhook", account: "wa-1" },
    );
    expect(readPlace(guide)).toMatchObject({
      step: "webhook",
      account: "wa-1",
    });
    expect(movedTo(guide, { step: "message" }).has(FLOW_DIALS.guide)).toBe(
      true,
    );
    const closed = closedAt(movedTo(guide, { step: "message" }), false);
    expect(dialsOf(closed)).toEqual({ tab: "channels" });
    expect(readPlace(openedAt(closed, "button"))).toEqual({ from: "button" });
  });

  it("ends the guide once the admin goes back to the choice, so a new connect resumes after a close", () => {
    const guide = guidedAt(
      openedAt(address({ tab: "channels" }), "whatsapp", "whatsapp"),
      { step: "connect", account: "wa-1" },
    );
    const back = movedTo(guide, { choose: null });
    expect(back.has(FLOW_DIALS.guide)).toBe(false);
    const zalo = movedTo(movedTo(back, { choose: "zalo" }), {
      step: "webhook",
      account: "oa-1",
    });
    expect(readPlace(zalo)).not.toHaveProperty("guide");
    expect(dialsOf(closedAt(zalo, false))).toMatchObject({
      add_channel: "zalo",
      add_account: "oa-1",
    });
  });

  it("is a plain open again once a later open names no account", () => {
    const guide = guidedAt(openedAt(NO_URL_PARAMS, "zalo-oa", "zalo"), {
      step: "webhook",
      account: "oa-1",
    });
    const plain = guidedAt(openedAt(guide, "button", "zalo"));
    expect(plain.has(FLOW_DIALS.guide)).toBe(false);
  });

  it("keeps Meta's number pick through a close, so opening WhatsApp offers the numbers again", () => {
    const closed = closedAt(
      address({ tab: "channels", [SIGNUP_DIAL]: "ready" }),
      false,
    );
    expect(dialsOf(closed)).toEqual({
      tab: "channels",
      add_channel: "whatsapp",
      add_step: "connect",
      add_pick: "ready",
    });
    expect(readPlace(openedAt(closed, "button"))).toMatchObject({
      channel: "whatsapp",
      step: "connect",
      signup: "ready",
    });
  });

  it("drops the pick on a cancel, on a picked number and on another channel", () => {
    const picking = openedAt(
      closedAt(address({ [SIGNUP_DIAL]: "ready" }), false),
      "button",
    );
    const cancelled = movedTo(picking, { step: "connect", account: null });
    expect(cancelled.has(FLOW_DIALS.pick)).toBe(false);
    expect(readPlace(cancelled)?.signup).toBeUndefined();
    const picked = movedTo(picking, {
      step: "message",
      account: "wa-1",
      via: "meta",
    });
    expect(picked.has(FLOW_DIALS.pick)).toBe(false);
    expect(openedAt(picking, "button", "zalo").has(FLOW_DIALS.pick)).toBe(
      false,
    );
  });

  it("keeps a waiting step's first read through a close and drops it once the step is left", () => {
    const waiting = address({
      add_from: "button",
      add_channel: "zalo",
      add_step: "webhook",
      add_since: "none",
    });
    const reopened = openedAt(closedAt(waiting, false), "button");
    expect(reopened.get(FLOW_DIALS.since)).toBe("none");
    expect(movedTo(reopened, { step: "connect" }).has(FLOW_DIALS.since)).toBe(
      false,
    );
  });
});
