import { describe, expect, it } from "vitest";
import type { TimelineEntry } from "./timelineentry";
import { groupChronology } from "./timelinegroups";

function mail(
  id: string,
  title: string,
  atIso: string,
  extra: Partial<TimelineEntry> = {},
): TimelineEntry {
  return {
    id,
    kind: "email",
    title,
    // A message that HAS a subject renders it as the title, so the fixture
    // carries both. `extra` can drop it back to null for the subjectless rows,
    // whose title is the body or the kind.
    subject: title,
    atIso,
    atPrecision: "instant",
    provenance: { kind: "human", self: false },
    ...extra,
  };
}

describe("grouping the account's chronology", () => {
  it("folds one conversation into one event, newest first", () => {
    const groups = groupChronology([
      mail("c", "Re: Pricing", "2026-07-03T10:00:00Z", { threadKey: "t-1" }),
      mail("b", "Re: Pricing", "2026-07-02T10:00:00Z", { threadKey: "t-1" }),
      mail("a", "Pricing", "2026-07-01T10:00:00Z", { threadKey: "t-1" }),
    ]);
    expect(groups).toHaveLength(1);
    expect(groups[0].kind).toBe("thread");
    // The group takes the position and the id of its NEWEST member, so the
    // reader's sense of what happened last survives the grouping.
    expect(groups[0].id).toBe("c");
    expect(groups[0].entries.map((e) => e.id)).toEqual(["c", "b", "a"]);
  });

  it("keeps two conversations apart even when their subjects match", () => {
    const groups = groupChronology([
      mail("x", "Re: Update", "2026-07-03T10:00:00Z", { threadKey: "t-1" }),
      mail("y", "Re: Update", "2026-07-03T11:00:00Z", { threadKey: "t-2" }),
    ]);
    // Subject grouping would have merged these. The provider's id does not.
    expect(groups).toHaveLength(2);
  });

  it("keeps one conversation together when its subject was renamed", () => {
    const groups = groupChronology([
      mail("b", "Re: now about hosting", "2026-07-03T10:00:00Z", {
        threadKey: "t-1",
      }),
      mail("a", "Pricing", "2026-07-01T10:00:00Z", { threadKey: "t-1" }),
    ]);
    expect(groups).toHaveLength(1);
  });

  it("keeps one mail held in several mailboxes as one row, not a bulk send", () => {
    const groups = groupChronology([
      mail("2", "Update zu Margince", "2026-07-17T09:00:01Z", { copies: 4 }),
      mail("1", "Update zu Margince", "2026-07-17T09:00:00Z"),
    ]);
    // Four colleagues' copies of one message are one recipient, so two
    // same-subject rows stay below the bulk threshold.
    expect(groups.map((g) => g.kind)).toEqual(["single", "single"]);
    expect(groups[0].entries).toHaveLength(1);
  });

  it("folds a bulk send addressed to several contacts into one event", () => {
    const groups = groupChronology([
      mail("1", "Update zu Margince", "2026-07-17T09:00:00Z"),
      mail("2", "Update zu Margince", "2026-07-17T09:00:01Z"),
      mail("3", "Update zu Margince", "2026-07-17T09:00:02Z"),
    ]);
    expect(groups).toHaveLength(1);
    expect(groups[0].kind).toBe("bulk");
    expect(groups[0].entries).toHaveLength(3);
  });

  it("trusts the sender's own bulk attestation over the copy count", () => {
    const groups = groupChronology([
      mail("1", "Newsletter", "2026-07-17T09:00:00Z", { bulkAttested: true }),
    ]);
    expect(groups[0].kind).toBe("bulk");
  });

  it("folds an attested send whose copies each root their own thread", () => {
    // Measured on a real mailshot: three copies, each attested by the sender's
    // own List-Unsubscribe, and each carrying a thread_key EQUAL TO ITS OWN
    // MESSAGE ID. A first message has no In-Reply-To to root on, so the
    // provider's conversation id is the message itself — every copy of a send
    // is a thread of one, and the keys are unique by construction.
    //
    // Before the attestation check, the thread branch took every one of these
    // and drew three cards that each read "1 message". A send of fifty drew
    // fifty.
    const groups = groupChronology([
      mail("m1", "Auf geht's zur digiWiesn, Joshua", "2026-09-16T08:12:29Z", {
        bulkAttested: true,
        threadKey: "m1",
      }),
      mail("m2", "Auf geht's zur digiWiesn, Lars", "2026-09-16T08:12:28Z", {
        bulkAttested: true,
        threadKey: "m2",
      }),
      mail(
        "m3",
        "Auf geht's zur digiWiesn, Charlotte",
        "2026-09-16T08:10:09Z",
        {
          bulkAttested: true,
          threadKey: "m3",
        },
      ),
    ]);
    expect(groups).toHaveLength(1);
    expect(groups[0].kind).toBe("bulk");
    expect(groups[0].entries).toHaveLength(3);
  });

  it("keeps a real conversation grouped even when a member is attested", () => {
    // Attestation only diverts a message from ITS OWN thread key. Two messages
    // sharing one key are a conversation, and a reply that happens to carry the
    // flag must not tear the thread apart.
    const groups = groupChronology([
      mail("b", "Re: Pricing", "2026-07-02T10:00:00Z", { threadKey: "t-9" }),
      mail("a", "Pricing", "2026-07-01T10:00:00Z", { threadKey: "t-9" }),
    ]);
    expect(groups).toHaveLength(1);
    expect(groups[0].kind).toBe("thread");
  });

  it("does not let the salutation strip merge two different sends", () => {
    // The strip is the risky direction: returning too much would fold two
    // unrelated mailshots into one card and hide a message. These two share no
    // subject once the salutation is off, so they stay apart.
    const groups = groupChronology([
      mail("a", "Invoice overdue, Joshua", "2026-09-16T08:00:00Z", {
        bulkAttested: true,
        threadKey: "a",
      }),
      mail("b", "Welcome aboard, Joshua", "2026-09-16T08:00:01Z", {
        bulkAttested: true,
        threadKey: "b",
      }),
    ]);
    expect(groups).toHaveLength(2);
  });

  it("keeps a subject whose tail is not a salutation", () => {
    // A trailing clause is not a name. Stripping it would key two genuinely
    // different sends the same way, so anything longer than a name, or carrying
    // punctuation of its own, is left whole.
    const groups = groupChronology([
      mail("a", "Q3 results, revenue and outlook", "2026-09-16T08:00:00Z", {
        bulkAttested: true,
        threadKey: "a",
      }),
      mail("b", "Q3 results, costs and headcount", "2026-09-16T08:00:01Z", {
        bulkAttested: true,
        threadKey: "b",
      }),
    ]);
    expect(groups).toHaveLength(2);
  });

  it("leaves an UNATTESTED personalized run as separate rows", () => {
    // Without the sender's own attestation this is just three subjects that
    // look alike, and folding them would be the subject matching this file
    // refuses everywhere else.
    //
    // THREE copies, not two, and the count is what makes this test hold the
    // attestation rule: two would stay apart anyway on BULK_COPIES, so the
    // assertion would pass with the attestation check deleted and prove
    // nothing. At three, only the missing attestation keeps them apart.
    const groups = groupChronology([
      mail("a", "Auf geht's zur digiWiesn, Joshua", "2026-09-16T08:00:00Z", {
        threadKey: "a",
      }),
      mail("b", "Auf geht's zur digiWiesn, Lars", "2026-09-16T08:00:01Z", {
        threadKey: "b",
      }),
      mail("c", "Auf geht's zur digiWiesn, Charlotte", "2026-09-16T08:00:02Z", {
        threadKey: "c",
      }),
    ]);
    expect(groups).toHaveLength(3);
  });

  it("keeps a threadless personalized run apart without attestation", () => {
    // No thread key, so these reach the bulk key directly rather than returning
    // at the thread branch. Three copies would fold on BULK_COPIES if the
    // salutation were stripped — and nothing here attested a send, so they must
    // stay three rows. This is the case that holds the attestation condition on
    // the strip itself.
    const groups = groupChronology([
      mail("a", "Auf geht's zur digiWiesn, Joshua", "2026-09-16T08:00:00Z"),
      mail("b", "Auf geht's zur digiWiesn, Lars", "2026-09-16T08:00:01Z"),
      mail("c", "Auf geht's zur digiWiesn, Charlotte", "2026-09-16T08:00:02Z"),
    ]);
    expect(groups).toHaveLength(3);
  });

  it("leaves two same-subject messages as two rows", () => {
    // Two is a coincidence, not a send. Folding them would hide a message
    // inside a summary nobody opened.
    const groups = groupChronology([
      mail("1", "Question", "2026-07-17T09:00:00Z"),
      mail("2", "Question", "2026-07-17T18:00:00Z"),
    ]);
    expect(groups).toHaveLength(2);
    expect(groups.every((g) => g.kind === "single")).toBe(true);
  });

  it("does not fold the same subject sent on different days", () => {
    const groups = groupChronology([
      mail("1", "Weekly", "2026-07-17T09:00:00Z"),
      mail("2", "Weekly", "2026-07-18T09:00:00Z"),
      mail("3", "Weekly", "2026-07-19T09:00:00Z"),
    ]);
    expect(groups).toHaveLength(3);
  });

  it("never groups record changes", () => {
    const change = (id: string, atIso: string): TimelineEntry => ({
      id,
      kind: "change",
      title: "stage",
      atIso,
      atPrecision: "instant",
      provenance: { kind: "human", self: false },
    });
    const groups = groupChronology([
      change("c1", "2026-07-17T09:00:00Z"),
      change("c2", "2026-07-17T09:00:01Z"),
    ]);
    // Two edits are two facts.
    expect(groups).toHaveLength(2);
  });

  it("marks only the oldest group as possibly continuing past the page", () => {
    const groups = groupChronology(
      [
        mail("b", "Re: Pricing", "2026-07-03T10:00:00Z", { threadKey: "t-1" }),
        mail("a", "Intro", "2026-07-01T10:00:00Z", { threadKey: "t-2" }),
      ],
      true,
    );
    expect(groups[0].partial).toBe(false);
    // Only the oldest can have members beyond the edge of what the page holds.
    expect(groups[1].partial).toBe(true);
  });

  it("marks the group holding the oldest entry, a thread folded whole at its newest message", () => {
    // The thread stays one row around the single one and holds the page's
    // oldest message. So the page edge cuts it, and the single row is complete.
    const groups = groupChronology(
      [
        mail("t-new", "Re: Pricing", "2026-07-05T10:00:00Z", {
          threadKey: "t-1",
        }),
        mail("lone", "Intro", "2026-07-03T10:00:00Z"),
        mail("t-old", "Pricing", "2026-07-01T10:00:00Z", { threadKey: "t-1" }),
      ],
      true,
    );
    expect(groups.map((group) => group.partial)).toEqual([true, false]);
    expect(groups[0]?.kind).toBe("thread");
    expect(groups[0]?.entries.map((entry) => entry.id)).toEqual([
      "t-new",
      "t-old",
    ]);
  });

  it("folds a conversation whole around intervening activities", () => {
    const entries = [
      mail("t-new", "Re: Pricing", "2026-07-10T10:00:00Z", {
        threadKey: "t-1",
      }),
      mail("task", "Send quote", "2026-07-05T10:00:00Z", { kind: "task" }),
      mail("meeting", "Review", "2026-07-02T10:00:00Z", { kind: "meeting" }),
      mail("t-old", "Pricing", "2026-07-01T10:00:00Z", { threadKey: "t-1" }),
    ];
    const firstPage = groupChronology(entries.slice(0, 3), true);
    expect(firstPage.map((group) => group.id)).toEqual([
      "t-new",
      "task",
      "meeting",
    ]);
    const groups = groupChronology(entries, true);
    expect(
      groups.map((group) => group.entries.map((entry) => entry.id)),
    ).toEqual([["t-new", "t-old"], ["task"], ["meeting"]]);
    expect(groups.map((group) => group.partial)).toEqual([true, false, false]);
  });

  it("does not let one attested message fold an unrelated same-subject reply", () => {
    // List-Unsubscribe is carried by ONE message. A reply that merely shares
    // the subject and the day is not part of the send the sender attested to,
    // and folding it would hide it inside a summary.
    const groups = groupChronology([
      mail("blast", "Produktupdate", "2026-07-17T09:00:00Z", {
        bulkAttested: true,
      }),
      mail("reply", "Re: Produktupdate", "2026-07-17T14:00:00Z"),
    ]);
    expect(groups).toHaveLength(2);
    expect(groups[0].kind).toBe("bulk");
    expect(groups[1].kind).toBe("single");
    expect(groups[1].entries.map((e) => e.id)).toEqual(["reply"]);
  });

  it("never bulk-folds subjectless messages, whatever their rendered title", () => {
    // A subjectless row renders its BODY as the title, and a wordless one
    // renders its kind. Keyed on the title, three of those on one day would
    // fold into a bulk send that was never sent.
    const groups = groupChronology([
      mail("1", "email", "2026-07-17T09:00:00Z", { subject: null }),
      mail("2", "email", "2026-07-17T09:00:01Z", { subject: null }),
      mail("3", "email", "2026-07-17T09:00:02Z", { subject: null }),
    ]);
    expect(groups).toHaveLength(3);
    expect(groups.every((g) => g.kind === "single")).toBe(true);
  });
});

describe("a run of newsletters", () => {
  const newsletter = (id: string, subject: string, atIso: string) =>
    mail(id, subject, atIso, { bulkAttested: true, direction: "inbound" });

  it("folds four received on four days, whatever their subjects, into one row", () => {
    const groups = groupChronology([
      newsletter("d", "October issue", "2026-10-28T08:00:00Z"),
      newsletter("c", "Webinar next week", "2026-10-21T08:00:00Z"),
      newsletter("b", "September issue", "2026-10-14T08:00:00Z"),
      newsletter("a", "Product update", "2026-10-07T08:00:00Z"),
    ]);
    expect(groups.map((g) => [g.kind, g.entries.map((e) => e.id)])).toEqual([
      ["newsletters", ["d", "c", "b", "a"]],
    ]);
  });

  it("splits the run where a real exchange comes between", () => {
    const groups = groupChronology([
      newsletter("d", "October issue", "2026-10-28T08:00:00Z"),
      newsletter("c", "Webinar next week", "2026-10-21T08:00:00Z"),
      mail("reply", "Re: our order", "2026-10-18T09:00:00Z", {
        direction: "inbound",
      }),
      newsletter("b", "September issue", "2026-10-14T08:00:00Z"),
      newsletter("a", "Product update", "2026-10-07T08:00:00Z"),
    ]);
    expect(groups.map((g) => [g.kind, g.entries.map((e) => e.id)])).toEqual([
      ["newsletters", ["d", "c"]],
      ["single", ["reply"]],
      ["newsletters", ["b", "a"]],
    ]);
  });

  it("never folds the team's own attested mailing into a run", () => {
    const groups = groupChronology([
      newsletter("in", "October issue", "2026-10-28T08:00:00Z"),
      mail("out", "Our autumn offer", "2026-10-27T08:00:00Z", {
        bulkAttested: true,
        direction: "outbound",
      }),
    ]);
    expect(groups.map((g) => [g.kind, g.entries.map((e) => e.id)])).toEqual([
      ["newsletters", ["in"]],
      ["bulk", ["out"]],
    ]);
  });
});

describe("hidden mail beside visible mail", () => {
  const issue = (id: string, day: number, extra: Partial<TimelineEntry>) =>
    mail(id, "Weekly digest", `2026-10-${day}T08:00:00Z`, {
      bulkAttested: true,
      ...extra,
    });
  const members = (entries: TimelineEntry[]) =>
    groupChronology(entries).map((g) => [g.kind, g.entries.map((e) => e.id)]);

  const inbound = { direction: "inbound" } as const;
  const hiddenInbound = { ...inbound, mailHidden: true };

  it("folds alternating newsletters into one hidden and one visible run", () => {
    expect(
      members([
        issue("e", 28, hiddenInbound),
        issue("d", 27, inbound),
        issue("c", 26, hiddenInbound),
        issue("b", 25, inbound),
        issue("a", 24, hiddenInbound),
      ]),
    ).toEqual([
      ["newsletters", ["e", "c", "a"]],
      ["newsletters", ["d", "b"]],
    ]);
  });

  it("ends both runs at an entry that is not mail", () => {
    const call = mail("call", "Call", "2026-10-26T08:00:00Z", { kind: "call" });
    expect(
      members([
        issue("d", 28, hiddenInbound),
        issue("c", 27, inbound),
        call,
        issue("b", 25, hiddenInbound),
        issue("a", 24, inbound),
      ]),
    ).toEqual([
      ["newsletters", ["d"]],
      ["newsletters", ["c"]],
      ["single", ["call"]],
      ["newsletters", ["b"]],
      ["newsletters", ["a"]],
    ]);
  });

  it("splits one send into its hidden and its visible copies", () => {
    const outbound = { direction: "outbound" } as const;
    expect(
      members([
        issue("d", 28, outbound),
        issue("c", 28, { ...outbound, mailHidden: true }),
        issue("b", 28, outbound),
        issue("a", 28, { ...outbound, mailHidden: true }),
      ]),
    ).toEqual([
      ["bulk", ["d", "b"]],
      ["bulk", ["c", "a"]],
    ]);
  });

  const thread = { threadKey: "t-1" };
  const noon = "2026-07-02T10:00:00Z";
  const seen = mail("seen", "Pricing", noon, thread);
  const hiddenCopy = mail("copy", "Pricing", noon, {
    ...thread,
    mailHidden: true,
  });

  it("draws a partly hidden conversation as a visible row and a hidden one", () => {
    const earlier = mail("a", "Pricing", "2026-07-01T10:00:00Z", thread);
    expect(members([seen, hiddenCopy, earlier])).toEqual([
      ["thread", ["seen", "a"]],
      ["thread", ["copy"]],
    ]);
  });

  it("groups visible mail the same with the hidden mail listed or not", () => {
    const held = (id: string, day: number) =>
      mail(id, "Not shared with you", `2026-07-0${day}T09:00:00Z`, {
        ...thread,
        withheld: true,
        subject: null,
      });
    const visible = [held("w2", 3), held("w1", 1)];
    const [newest, oldest] = visible;
    const visibleGroups = (entries: TimelineEntry[]) =>
      groupChronology(entries, true).filter(
        (group) => !group.entries[0]?.mailHidden,
      );
    expect(visibleGroups([newest, hiddenCopy, oldest, hiddenCopy])).toEqual(
      visibleGroups(visible),
    );
  });
});

describe("a thread with other activity between its messages", () => {
  const thread = { threadKey: "t-offer" };
  const day1 = mail("m1", "Offer", "2026-09-01T09:00:00Z", thread);
  const meeting = mail("meet", "Kickoff", "2026-09-02T09:00:00Z", {
    kind: "meeting",
  });
  const task = mail("task", "Send pricing", "2026-09-05T09:00:00Z", {
    kind: "task",
  });
  const day10 = mail("m10", "Re: Offer", "2026-09-10T09:00:00Z", thread);

  it("stays one row at its newest message, whatever falls between", () => {
    const groups = groupChronology([day10, task, meeting, day1]);
    expect(groups.map((group) => group.entries.map((one) => one.id))).toEqual([
      ["m10", "m1"],
      ["task"],
      ["meet"],
    ]);
  });

  it("folds across a newsletter run as across any other row", () => {
    const newsletter = mail("news", "Weekly digest", "2026-09-07T09:00:00Z", {
      bulkAttested: true,
      direction: "inbound",
    });
    const groups = groupChronology([day10, newsletter, day1]);
    expect(groups.map((group) => group.id)).toEqual(["m10", "news"]);
  });

  it("stays one group while nothing falls between its messages", () => {
    const groups = groupChronology([day10, day1, task]);
    expect(groups[0]?.entries.map((one) => one.id)).toEqual(["m10", "m1"]);
  });
});

describe("a run of emails withheld from the reader", () => {
  const held = (id: string, day: number, extra: Partial<TimelineEntry> = {}) =>
    mail(
      id,
      "Not shared with you",
      `2026-07-${String(day).padStart(2, "0")}T10:00:00Z`,
      {
        withheld: true,
        subject: null,
        ...extra,
      },
    );

  it("folds neighbouring withheld emails into one group across days", () => {
    const groups = groupChronology([
      held("w5", 20),
      held("w4", 18),
      held("w3", 15, { threadKey: "t-3" }),
      held("w2", 12),
      held("w1", 10),
    ]);
    expect(groups).toHaveLength(1);
    expect(groups[0]?.kind).toBe("withheld");
    expect(groups[0]?.id).toBe("w5");
    expect(groups[0]?.entries).toHaveLength(5);
  });

  it("ends the run at a readable entry of any kind", () => {
    const note = mail("note", "Call notes", "2026-07-14T10:00:00Z", {
      kind: "note",
    });
    const groups = groupChronology([
      held("w4", 20),
      held("w3", 18),
      note,
      held("w2", 12),
      held("w1", 10),
    ]);
    expect(groups.map((g) => g.kind)).toEqual([
      "withheld",
      "single",
      "withheld",
    ]);
  });

  it("leaves one withheld email as it is", () => {
    const groups = groupChronology([held("w1", 20)]);
    expect(groups.map((g) => g.kind)).toEqual(["single"]);
  });

  it("keeps a withheld message of a readable conversation in its thread", () => {
    const groups = groupChronology([
      held("w2", 20, { threadKey: "t-1" }),
      mail("r1", "Re: Pricing", "2026-07-19T10:00:00Z", { threadKey: "t-1" }),
      held("w1", 10),
    ]);
    expect(groups.map((g) => g.kind)).toEqual(["thread", "single"]);
    expect(groups[0]?.entries.map((e) => e.id)).toEqual(["w2", "r1"]);
  });

  it("keeps withheld meetings as their own rows", () => {
    const meeting = (id: string, day: number) =>
      mail(id, "Meeting", `2026-07-${day}T10:00:00Z`, {
        kind: "meeting",
        withheld: true,
      });
    const groups = groupChronology([meeting("m2", 20), meeting("m1", 18)]);
    expect(groups.map((g) => g.kind)).toEqual(["single", "single"]);
  });

  it("marks only a run that touches the cut page edge as partial", () => {
    const entries = [held("w3", 20), held("w2", 18), held("w1", 10)];
    expect(groupChronology(entries, true)[0]?.partial).toBe(true);
    expect(groupChronology(entries, false)[0]?.partial).toBe(false);
  });
});
