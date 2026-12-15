/** @vitest-environment happy-dom */
import { cleanup, render as rtlRender, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { ACTIVITY_KINDS } from "../../design-system/recordtimeline";
import type {
  TimelineEntry,
  TimelineGroup,
} from "../../design-system/timelineentry";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import {
  CONVERSATION_FILTER_KINDS,
  ConversationList,
  conversationFilters,
  conversationGroups,
  conversationRead,
} from "./recordconversations";

// What this cut is FOR, as assertions: only the exchanges a reader can answer
// — email and message — become rows here, each one carrying whose move it is,
// and expanding a row hands the reader the same TimelineRow the chronicle
// renders rather than a second telling of it.

function entry(
  kind: TimelineEntry["kind"],
  overrides: Partial<TimelineEntry> = {},
): TimelineEntry {
  return {
    id: overrides.id ?? `${kind}-1`,
    kind,
    title: overrides.title ?? kind,
    // A titled message had that subject; the title falls back only without one.
    subject: overrides.title,
    atIso: overrides.atIso ?? "2026-07-01T10:00:00Z",
    atPrecision: "instant",
    provenance: { kind: "human", self: false },
    ...overrides,
  };
}

function group(
  id: string,
  entries: TimelineEntry[],
  partial = false,
): TimelineGroup {
  return {
    id,
    kind: entries.length > 1 ? "thread" : "single",
    entries,
    partial,
  };
}

function draw(groups: readonly TimelineGroup[]) {
  rtlRender(
    <LocaleProvider initial="en">
      <ConversationList groups={groups} zone="UTC" />
    </LocaleProvider>,
  );
}

afterEach(cleanup);

describe("which groups become conversation rows", () => {
  it("keeps only email and message threads and drops call, meeting, note and change", () => {
    draw(
      [
        entry("call", { id: "call-1", title: "Discovery call" }),
        entry("meeting", { id: "meeting-1", title: "Kickoff meeting" }),
        entry("note", { id: "note-1", title: "Rep's own note" }),
        entry("change", { id: "change-1", title: "stage" }),
        entry("email", { id: "email-1", title: "Re: Pricing" }),
        entry("message", { id: "message-1", title: "Quick check-in" }),
      ].map((one) => group(one.id, [one])),
    );

    expect(screen.getByText("Re: Pricing")).toBeTruthy();
    expect(screen.getByText("Quick check-in")).toBeTruthy();
    expect(screen.queryByText("Discovery call")).toBeNull();
    expect(screen.queryByText("Kickoff meeting")).toBeNull();
    expect(screen.queryByText("Rep's own note")).toBeNull();
    // The change row's rendered title is the field name, which the fixture
    // above also uses as the group's own title.
    expect(screen.queryByText("stage")).toBeNull();
  });
});

function summary(
  move: NonNullable<TimelineEntry["emailSummary"]>["move"],
  subject?: string,
): NonNullable<TimelineEntry["emailSummary"]> {
  return {
    subject,
    activity_id: "11111111-1111-4111-8111-111111111111",
    occurred_at: "2026-07-03T10:00:00Z",
    occurred_precision: "instant",
    display_status: "team",
    attachment_count: 0,
    move,
    version: 1,
  };
}

function badgesOf(title: string): (string | null)[] {
  const row = screen.getByText(title).closest("li");
  expect(row).toBeTruthy();
  return Array.from(row?.querySelectorAll(".badge") ?? []).map(
    (b) => b.textContent,
  );
}

describe("whose move a conversation is waiting on", () => {
  it("marks the thread whose newest message the server says needs a reply", () => {
    draw([
      group("inbound-1", [
        entry("email", {
          id: "in-2",
          title: "Re: Contract terms",
          atIso: "2026-07-03T10:00:00Z",
          direction: "inbound",
          emailSummary: summary("needs_reply", "Re: Contract terms"),
        }),
        entry("email", {
          id: "in-1",
          title: "Contract terms",
          atIso: "2026-07-01T10:00:00Z",
          direction: "outbound",
        }),
      ]),
    ]);

    expect(badgesOf("Re: Contract terms")).toContain("Needs reply");
  });

  it("marks the thread the server says waits on them", () => {
    draw([
      group("outbound-1", [
        entry("email", {
          id: "out-1",
          title: "Following up",
          direction: "outbound",
          emailSummary: summary("waiting_for_them", "Following up"),
        }),
      ]),
    ]);

    expect(badgesOf("Following up")).toContain(
      englishCopy["email.move.waitingForThem"],
    );
  });

  it("draws no move on a received invitation the server says needs nothing", () => {
    draw([
      group("invite-1", [
        entry("email", {
          id: "invite-1",
          title: "Invitation: Kickoff",
          direction: "inbound",
          emailSummary: summary("none", "Invitation: Kickoff"),
        }),
      ]),
    ]);

    expect(badgesOf("Invitation: Kickoff")).not.toContain("Needs reply");
  });

  it("draws no move on a chat row, which carries no server move", () => {
    draw([
      group("chat-1", [
        entry("message", {
          id: "chat-1",
          title: "Quick check-in",
          direction: "inbound",
        }),
      ]),
    ]);

    expect(badgesOf("Quick check-in")).not.toContain("Needs reply");
  });
});

describe("reading a conversation", () => {
  it("draws the thread open, newest first, and folds the rest behind a count", async () => {
    const user = userEvent.setup();
    draw([
      group(
        "thread-1",
        [5, 4, 3, 2, 1].map((n) =>
          entry("email", {
            id: `m${n}`,
            title: n === 1 ? "Renewal" : "Re: Renewal",
            atIso: `2026-07-0${n}T10:00:00Z`,
            direction: n % 2 === 0 ? "outbound" : "inbound",
            body: `message ${n} of the thread`,
          }),
        ),
      ),
    ]);

    // The newest stands open without a click, at the row's place on the
    // chronology, and the four older ones wait behind a count.
    expect(screen.getByText("message 5 of the thread")).toBeTruthy();
    expect(screen.queryByText("message 4 of the thread")).toBeNull();
    expect(screen.queryByText("message 1 of the thread")).toBeNull();

    await user.click(
      screen.getByRole("button", { name: "Show 4 earlier messages" }),
    );
    expect(await screen.findByText("message 1 of the thread")).toBeTruthy();

    await user.click(
      screen.getByRole("button", {
        name: englishCopy["timeline.group.hideEarlier"],
      }),
    );
    expect(screen.queryByText("message 1 of the thread")).toBeNull();
    expect(screen.getByText("message 5 of the thread")).toBeTruthy();
  });

  it("folds even one older message, a press away", async () => {
    draw([
      group("thread-1", [
        entry("email", {
          id: "newest",
          title: "Re: Renewal",
          atIso: "2026-07-03T10:00:00Z",
          direction: "inbound",
          body: "the newest word in the thread",
        }),
        entry("email", {
          id: "older",
          title: "Renewal",
          atIso: "2026-07-01T10:00:00Z",
          direction: "outbound",
          body: "the opening message",
        }),
      ]),
    ]);

    expect(screen.getByText("the newest word in the thread")).toBeTruthy();
    expect(screen.queryByText("the opening message")).toBeNull();
    await userEvent.click(
      screen.getByRole("button", { name: "Show 1 earlier message" }),
    );
    expect(screen.getByText("the opening message")).toBeTruthy();
  });
});

describe("a withheld newest message", () => {
  // The row has just told this reader the message is not theirs. Claiming
  // their move on it says they owe a reply to words they are not allowed to
  // read — and the per-message move label is already suppressed for exactly
  // that reason, so leaving the thread's chip drawing made the two disagree
  // about one row, with the unsuppressed one winning on screen.
  it("claims no move on a conversation it will not show", () => {
    // The same two-message thread the case above marks "Needs reply", with the
    // newest message withheld — so the ONE thing varying is whether the reader
    // may read what they are being told to answer.
    draw([
      group("withheld-1", [
        entry("email", {
          id: "in-2",
          title: "Re: Contract terms",
          atIso: "2026-07-03T10:00:00Z",
          direction: "inbound",
          withheld: true,
        }),
        entry("email", {
          id: "in-1",
          title: "Contract terms",
          atIso: "2026-07-01T10:00:00Z",
          direction: "outbound",
        }),
      ]),
    ]);

    // The thread is named by the member the reader may read: the withheld
    // one's title is the kind it was, not the subject it had.
    const row = screen.getByText("Contract terms").closest("li");
    expect(row).toBeTruthy();
    expect(screen.queryByText("Re: Contract terms")).toBeNull();
    const badges =
      row &&
      Array.from(row.querySelectorAll(".badge")).map((b) => b.textContent);
    expect(badges).not.toContain("Needs reply");
    // And not the other verdict either: a withheld row claims no move in
    // either direction, rather than quietly reporting the opposite one.
    expect(badges).not.toContain(englishCopy["email.move.waitingForThem"]);
  });

  it("keeps the withheld member's words off the card, open as it is", async () => {
    draw([
      group("thread-1", [
        entry("email", {
          id: "newest",
          title: "Re: Renewal terms",
          atIso: "2026-07-03T10:00:00Z",
          direction: "inbound",
          withheld: true,
          body: "only participants may read this line",
        }),
        entry("email", {
          id: "older",
          title: "Renewal terms",
          atIso: "2026-07-01T10:00:00Z",
          direction: "outbound",
          body: "the opening message",
        }),
      ]),
    ]);

    // The card stands, named by the member the reader may read, and the
    // withheld member keeps its place in it: the sentence where its words
    // would be, and never the words — while the sibling's body still draws.
    expect(screen.getByText("Renewal terms")).toBeTruthy();
    expect(screen.getByText(englishCopy["timeline.withheld"])).toBeTruthy();
    expect(
      screen.queryByText("only participants may read this line"),
    ).toBeNull();
    await userEvent.click(screen.getByRole("button", { name: /earlier/ }));
    expect(screen.getByText("the opening message")).toBeTruthy();
  });

  it("says so where the subject would go when every member is withheld", async () => {
    draw([
      group("thread-1", [
        entry("email", {
          id: "newest",
          title: "email",
          atIso: "2026-07-03T10:00:00Z",
          direction: "inbound",
          withheld: true,
        }),
        entry("email", {
          id: "older",
          title: "email",
          atIso: "2026-07-01T10:00:00Z",
          direction: "outbound",
          withheld: true,
        }),
      ]),
    ]);

    // Once as the thread's subject, once per member.
    await userEvent.click(screen.getByRole("button", { name: /earlier/ }));
    expect(screen.getAllByText(englishCopy["timeline.withheld"])).toHaveLength(
      3,
    );
    expect(screen.queryByText("email")).toBeNull();
  });
});

describe("a record with no conversations", () => {
  it("says so honestly rather than drawing an empty list", () => {
    draw([group("call-1", [entry("call", { id: "call-1" })])]);

    expect(
      screen.getByText(englishCopy["chronology.conversationsEmpty"]),
    ).toBeTruthy();
  });

  it("says so for a record with no chronology at all", () => {
    draw([]);

    expect(
      screen.getByText(englishCopy["chronology.conversationsEmpty"]),
    ).toBeTruthy();
  });
});

// The dial that narrows this cut, and the cut itself, are one answer asked
// twice: a kind the dial offers whose rows the cut throws away is an empty
// list the reader cannot explain, and a kind the cut keeps that the dial never
// offers is a reading they cannot reach.
describe("the kinds the cut can be narrowed by", () => {
  // Derived from the activity list's own vocabulary rather than a list spelled
  // here: a transport added to ACTIVITY_KINDS is asked about by this test the
  // day it lands, which is the whole point of deriving the dial the same way.
  it("offers exactly the kinds whose rows survive the cut", () => {
    for (const kind of ACTIVITY_KINDS) {
      const survives =
        conversationGroups([group(kind, [entry(kind)])]).length === 1;
      expect([kind, CONVERSATION_FILTER_KINDS.includes(kind)]).toEqual([
        kind,
        survives,
      ]);
    }
  });

  it("keeps a narrowing the cut can honour", () => {
    expect(conversationFilters({ kind: "email", q: "renewal" })).toEqual({
      kind: "email",
      q: "renewal",
    });
  });

  it("drops one it cannot, and nothing else the reader asked for", () => {
    expect(
      conversationFilters({ kind: "meeting", q: "depot", after: "2026-07-01" }),
    ).toEqual({ kind: undefined, q: "depot", after: "2026-07-01" });
  });

  it("leaves an unnarrowed read alone", () => {
    expect(conversationFilters({})).toEqual({});
    expect(
      conversationFilters({ chat_provider: "slack", q: "renewal" }),
    ).toEqual({ q: "renewal", chat_provider: undefined });
  });

  it("asks the server for every conversation kind until the reader picks one", () => {
    expect(conversationRead({ q: "renewal" })).toEqual({
      q: "renewal",
      kinds: CONVERSATION_FILTER_KINDS,
    });
    expect(conversationRead({ kind: "message" })).toEqual({ kind: "message" });
  });
});
