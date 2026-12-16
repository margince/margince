// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import threadCases from "../../../backend/internal/shared/ports/connector/testdata/capture-only-threads.json";
import type { components } from "../api/schema";
import { translate, type useT } from "../i18n";
import type { Transport } from "./contacttransports";
import {
  hasUnreadableChat,
  transportForActivity,
  transportsFor,
} from "./contacttransports";

type Contact360 = components["schemas"]["Contact360"];
type Activity = NonNullable<Contact360["activities"]>["data"][number];

// The scaffolding every Contact360 carries and none of these cases is about:
// the instant it was read at, the record it is about, and what it could not
// see. They were absent while a cast stood in front of the type, so the
// fixtures were a shape the server cannot send.
const AS_OF = "2026-08-20T10:00:00Z";
const SUBJECT: Contact360["contact"] = {
  id: "p-1",
  full_name: "Dana Brandt",
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

// One activity as the wire carries it: the case names what it is about, and
// everything else is what an activity always has.
function activity(
  over: Partial<Activity> & Pick<Activity, "id" | "kind">,
): Activity {
  return {
    occurred_precision: "instant",
    offers_email: false,
    occurred_at: AS_OF,
    is_done: true,
    source: "manual",
    captured_by: "human:u-1",
    created_at: AS_OF,
    updated_at: AS_OF,
    ...over,
  };
}

// Two channels and an address, so "which one" is a real question rather than
// one the fixture answers by having a single option.
const TRANSPORTS: Transport[] = [
  { id: "email", label: "Email" },
  { id: "whatsapp", label: "WhatsApp", anchorId: "wa-newest" },
  { id: "telegram", label: "Telegram", anchorId: "tg-newest" },
];

function pageWith(activities: readonly Activity[]): Contact360 {
  return {
    as_of: AS_OF,
    contact: SUBJECT,
    sections_omitted: [],
    activities: { data: [...activities], page: { has_more: false } },
  };
}

const PAGE = pageWith([
  activity({ id: "wa-older", kind: "message", channel_provider: "whatsapp" }),
  activity({ id: "wa-newest", kind: "message", channel_provider: "whatsapp" }),
  activity({ id: "tg-newest", kind: "message", channel_provider: "telegram" }),
  activity({ id: "mail-1", kind: "email" }),
]);

describe("transportForActivity", () => {
  // Nothing named is not the same as something named and missing, and the pair
  // exists so a caller can tell them apart.
  it("claims nothing when no conversation was named", () => {
    expect(transportForActivity(TRANSPORTS, PAGE, undefined)).toEqual({
      chosen: undefined,
      stale: false,
    });
  });

  it("answers a message on the channel it is on", () => {
    const got = transportForActivity(TRANSPORTS, PAGE, "tg-newest");
    expect(got.stale).toBe(false);
    expect(got.chosen?.id).toBe("telegram");
  });

  // THE NAMED MESSAGE, not the provider's newest. The transport list offers the
  // latest conversation per provider because that is what a rep means when they
  // pick from the list; a caller who named one means that one.
  it("anchors on the conversation named rather than the provider's newest", () => {
    const got = transportForActivity(TRANSPORTS, PAGE, "wa-older");
    expect(got.chosen?.id).toBe("whatsapp");
    expect(got.chosen?.anchorId).toBe("wa-older");
  });

  // Anything that is not a channel message is answered by mail, which is the
  // one transport that can open a conversation rather than continue one.
  it("answers a mail with mail", () => {
    const got = transportForActivity(TRANSPORTS, PAGE, "mail-1");
    expect(got.chosen?.id).toBe("email");
    expect(got.stale).toBe(false);
  });

  // The case the pair exists for: a channel disconnected since the row was
  // ranked. Answering with the contact's lead transport and saying nothing is
  // the reader writing into a conversation they did not choose.
  it("reports a named channel this contact no longer has as stale", () => {
    const withoutTelegram = TRANSPORTS.filter((t) => t.id !== "telegram");
    const got = transportForActivity(withoutTelegram, PAGE, "tg-newest");
    expect(got.chosen).toBeUndefined();
    expect(got.stale).toBe(true);
  });

  // And a message that has fallen off the page's own window entirely — the
  // row named it, the record no longer carries it.
  it("reports a message the record does not carry as stale", () => {
    const got = transportForActivity(TRANSPORTS, PAGE, "gone-1");
    expect(got.chosen).toBeUndefined();
    expect(got.stale).toBe(true);
  });
});

// WHICH WAYS this contact can be written to at all — the answer the composer's
// dial is built from, and the record verb's label with it.
//
// These read the rules directly rather than through a rendered composer, which
// is where they used to live. Every one of them is a statement about
// reachability and anchors; asserting them through a drawer meant mounting the
// whole composer, its queries and its consent gate to find out whether a list
// had two entries in it.

// Naming a provider is the reader's own language, so the composer passes one in.
const nameProvider = (provider: string) =>
  provider === "dispact" ? "Dispact" : provider;

// The REAL catalog, not a stub answering one key by name. A stub keeps passing
// after the key it names is renamed or retired — which is exactly what happened
// to the key this used to hold — and it proves nothing about the word a reader
// sees. No cast: `useT` returns a plain translator, so a function of the same
// shape simply is one.
const say: ReturnType<typeof useT> = (key, params) =>
  translate("en", key, params);

function contact(
  options: Readonly<{
    email?: boolean;
    reachable?: { provider: string; reachable: boolean; since: string }[];
    activities?: readonly Activity[];
  }>,
): Contact360 {
  return {
    as_of: AS_OF,
    sections_omitted: [],
    contact: {
      ...SUBJECT,
      primary_email: options.email ? "dana@brandt.example" : null,
      emails: options.email
        ? [
            {
              id: "em-1",
              email: "dana@brandt.example",
              is_primary: true,
              email_type: "work",
              position: 0,
              source: "manual",
              captured_by: "human:u-1",
            },
          ]
        : [],
      reachability: options.reachable ?? [],
    },
    activities: {
      data: [...(options.activities ?? [])],
      page: { has_more: false },
    },
  };
}

const aMessage = (provider: string, id: string, at: string): Activity =>
  activity({
    id,
    kind: "message",
    channel_provider: provider,
    occurred_at: at,
  });

describe("transportsFor", () => {
  it("offers mail alone for a contact with an address and no channel", () => {
    const got = transportsFor(contact({ email: true }), nameProvider, say);
    expect(got.map((t) => t.id)).toEqual(["email"]);
  });

  it("offers no mail when the server names no address, whatever rows remain", () => {
    const rows = contact({ email: true });
    const got = transportsFor(
      { ...rows, contact: { ...rows.contact, primary_email: null } },
      nameProvider,
      say,
    );
    expect(got).toEqual([]);
  });

  // Mail leads because it is the one transport that can OPEN a conversation:
  // `POST /emails` names its addressee, and send-message resolves one from the
  // conversation it answers.
  it("leads with mail when both are available", () => {
    const got = transportsFor(
      contact({
        email: true,
        reachable: [{ provider: "dispact", reachable: true, since: AS_OF }],
        activities: [aMessage("dispact", "a-1", "2026-08-15T08:00:00Z")],
      }),
      nameProvider,
      say,
    );
    expect(got.map((t) => t.id)).toEqual(["email", "dispact"]);
    expect(got[1].anchorId).toBe("a-1");
  });

  // Reachability and an anchor answer different questions and BOTH are
  // required: a live identity with nothing to continue would be a choice that
  // fails at the send, since no endpoint opens a channel conversation.
  it("withholds a channel the contact is reachable on but has no conversation on", () => {
    const got = transportsFor(
      contact({
        email: true,
        reachable: [{ provider: "dispact", reachable: true, since: AS_OF }],
      }),
      nameProvider,
      say,
    );
    expect(got.map((t) => t.id)).toEqual(["email"]);
  });

  // The mirror: a conversation exists, but the identity is blocked or archived.
  it("withholds a channel whose identity is no longer reachable", () => {
    const got = transportsFor(
      contact({
        email: true,
        reachable: [{ provider: "dispact", reachable: false, since: AS_OF }],
        activities: [aMessage("dispact", "a-1", "2026-08-15T08:00:00Z")],
      }),
      nameProvider,
      say,
    );
    expect(got.map((t) => t.id)).toEqual(["email"]);
  });

  // The contact this exists for: no address anywhere, one chat conversation.
  // Offering mail here would offer a mailbox nobody has.
  it("offers the channel alone for a contact with no address", () => {
    const got = transportsFor(
      contact({
        reachable: [{ provider: "dispact", reachable: true, since: AS_OF }],
        activities: [aMessage("dispact", "a-1", "2026-08-15T08:00:00Z")],
      }),
      nameProvider,
      say,
    );
    expect(got.map((t) => t.id)).toEqual(["dispact"]);
  });

  // One entry per provider, anchored on its NEWEST conversation — which is what
  // a rep means when they pick that transport from the list.
  it("anchors a provider on its most recent conversation, once", () => {
    const got = transportsFor(
      contact({
        reachable: [{ provider: "dispact", reachable: true, since: AS_OF }],
        activities: [
          aMessage("dispact", "older", "2026-08-01T08:00:00Z"),
          aMessage("dispact", "newest", "2026-08-15T08:00:00Z"),
        ],
      }),
      nameProvider,
      say,
    );
    expect(got).toHaveLength(1);
    expect(got[0].anchorId).toBe("newest");
  });
});

it.each(["whatsapp", "telegram", "zalo_oa"])(
  "does not offer a reply into a %s business conversation",
  (provider) => {
    const business = {
      ...aMessage(provider, "business", AS_OF),
      thread_key: `${provider}:biz:account:customer`,
    };
    const view = contact({
      reachable: [{ provider, reachable: true, since: AS_OF }],
      activities: [business],
    });
    expect(transportsFor(view, nameProvider, say)).toEqual([]);
  },
);

it("can still offer a Telegram bot conversation beside a newer Business conversation", () => {
  const provider = "telegram";
  const business = {
    ...aMessage(provider, "business", AS_OF),
    thread_key: "telegram:biz:account:customer",
  };
  const bot = {
    ...aMessage(provider, "bot", "2026-08-19T10:00:00Z"),
    thread_key: "telegram:42:customer",
  };
  const view = contact({
    reachable: [{ provider, reachable: true, since: AS_OF }],
    activities: [business, bot],
  });
  expect(transportsFor(view, nameProvider, say)).toEqual([
    { id: provider, label: nameProvider(provider), anchorId: "bot" },
  ]);
});

it.each(["whatsapp", "telegram", "zalo_oa"])(
  "does not anchor a %s business reply on an available ordinary transport",
  (provider) => {
    const business = {
      ...aMessage(provider, "business", AS_OF),
      thread_key: `${provider}:biz:account:customer`,
    };
    const view = contact({
      reachable: [{ provider, reachable: true, since: AS_OF }],
      activities: [business, aMessage(provider, "ordinary", AS_OF)],
    });
    const transports = transportsFor(view, nameProvider, say);
    expect(transports).toHaveLength(1);
    expect(transportForActivity(transports, view, business.id)).toEqual({
      chosen: undefined,
      stale: true,
    });
  },
);

it.each(threadCases)(
  "shares the server policy for $provider/$thread",
  (item) => {
    const message = {
      ...aMessage(item.provider, "anchor", AS_OF),
      thread_key: item.thread,
    };
    const view = contact({
      reachable: [{ provider: item.provider, reachable: true, since: AS_OF }],
      activities: [message],
    });
    const transports = transportsFor(view, nameProvider, say);
    expect(transports.length === 0).toBe(item.captureOnly);
    expect(transportForActivity(transports, view, message.id).stale).toBe(
      item.captureOnly,
    );
  },
);

it.each(threadCases.filter((item) => item.businessReply))(
  "offers $provider/$thread only while the server offers a reply into it",
  (item) => {
    const offered = {
      ...aMessage(item.provider, "anchor", AS_OF),
      thread_key: item.thread,
      business_reply: { anchor_id: "anchor" },
    };
    const refused = {
      ...offered,
      business_reply: {
        anchor_id: "anchor",
        refusal: "window_closed" as const,
      },
    };
    const reach = [{ provider: item.provider, reachable: true, since: AS_OF }];
    const open = contact({ reachable: reach, activities: [offered] });
    const closed = contact({ reachable: reach, activities: [refused] });
    expect(transportsFor(open, nameProvider, say)).toHaveLength(1);
    expect(transportsFor(closed, nameProvider, say)).toHaveLength(0);
  },
);

// A chat this reader may not read comes withheld: no thread_key, no
// business_reply. Its send-message answers 404 on every provider, so no reply is
// offered on it, and the record says why instead of "no thread to reply to".
describe.each(["whatsapp", "telegram", "zalo_oa"])(
  "a %s chat the reader may not read",
  (provider) => {
    const reach = [{ provider, reachable: true, since: AS_OF }];
    const withheld: Activity = {
      ...aMessage(provider, "unread-1", "2026-08-20T09:00:00Z"),
      content_state: "withheld",
    };
    const view = contact({ reachable: reach, activities: [withheld] });

    it("offers no conversation", () => {
      expect(transportsFor(view, nameProvider, say)).toEqual([]);
      expect(hasUnreadableChat(view)).toBe(true);
    });

    it("treats the named message as stale", () => {
      const transport = { id: provider, label: provider, anchorId: "unread-1" };
      expect(transportForActivity([transport], view, "unread-1")).toEqual({
        chosen: undefined,
        stale: true,
      });
    });

    it("anchors on an older chat on the same channel the reader may read", () => {
      const readable = {
        ...aMessage(provider, "read-1", "2026-08-19T09:00:00Z"),
        content_state: "available" as const,
      };
      const both = contact({
        reachable: reach,
        activities: [withheld, readable],
      });
      expect(transportsFor(both, nameProvider, say)).toEqual([
        { id: provider, label: provider, anchorId: "read-1" },
      ]);
    });

    it("leaves mail to a contact with an address", () => {
      const mailable = contact({
        email: true,
        reachable: reach,
        activities: [withheld],
      });
      expect(
        transportsFor(mailable, nameProvider, say).map((t) => t.id),
      ).toEqual(["email"]);
    });
  },
);

it("names no unreadable chat when the channel no longer reaches the contact", () => {
  const withheld: Activity = {
    ...aMessage("whatsapp", "unread-1", AS_OF),
    content_state: "withheld",
  };
  const unreachable = contact({
    reachable: [{ provider: "whatsapp", reachable: false, since: AS_OF }],
    activities: [withheld],
  });
  expect(hasUnreadableChat(unreachable)).toBe(false);
});
