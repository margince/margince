/** @vitest-environment happy-dom */
import { cleanup, render as rtlRender, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { browserZone } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { ENTRY_PARAM } from "../lib/historyentry";
import { navigate } from "../lib/router";
import { GroupedTimelineList } from "./timeline";
import type { TimelineEntry, TimelineGroup } from "./timelineentry";

// What a thread on the chronology says, as assertions. The card's head names
// the count and the other side. Each message says who wrote it, in words the
// row can stand behind. Every row on the axis carries its time under its day.

afterEach(cleanup);

const render = (ui: ReactNode) =>
  rtlRender(<LocaleProvider initial="en">{ui}</LocaleProvider>);

function entry(overrides: Partial<TimelineEntry> = {}): TimelineEntry {
  return {
    id: overrides.id ?? "m1",
    kind: "email",
    title: "Re: Renewal",
    atIso: "2026-07-03T10:00:00Z",
    atPrecision: "instant",
    provenance: { kind: "connector", connector: "gmail" },
    ...overrides,
  };
}

function thread(entries: TimelineEntry[]): TimelineGroup {
  return { id: entries[0].id, kind: "thread", entries, partial: false };
}

describe("a thread's card", () => {
  it("counts each side's messages and leaves out the ones no human wrote", () => {
    const theirs = [1, 2, 3, 4].map((n) =>
      entry({ id: `in${n}`, direction: "inbound", counterparts: "Ida Keller" }),
    );
    const ours = [1, 2, 3, 4, 5].map((n) =>
      entry({ id: `out${n}`, direction: "outbound" }),
    );
    const invitation = entry({
      id: "invite",
      direction: "outbound",
      automaticKind: "calendar",
    });
    render(
      <GroupedTimelineList
        zone="UTC"
        groups={[thread([invitation, ...theirs, ...ours])]}
      />,
    );
    expect(screen.getByText("10 messages")).toBeTruthy();
    expect(screen.getByText("4 from them, 5 from your team")).toBeTruthy();
    expect(
      screen.getByText(englishCopy["timeline.automatic.calendar"]),
    ).toBeTruthy();
  });

  it("marks a newsletter and leaves it out of either side's count", () => {
    const reply = entry({
      id: "in1",
      direction: "inbound",
      counterparts: "Ida Keller",
    });
    const newsletter = entry({
      id: "news",
      direction: "inbound",
      counterparts: "Ida Keller",
      automaticKind: "bulk",
    });
    render(
      <GroupedTimelineList
        zone="UTC"
        groups={[
          thread([
            newsletter,
            reply,
            entry({ id: "out1", direction: "outbound" }),
          ]),
        ]}
      />,
    );
    expect(screen.getByText("3 messages")).toBeTruthy();
    expect(screen.getByText("1 from them, 1 from your team")).toBeTruthy();
    expect(
      screen.getByText(englishCopy["timeline.automatic.bulk"]),
    ).toBeTruthy();
  });

  it("names the count and who it was with, and seats the verbs in its head", () => {
    render(
      <GroupedTimelineList
        zone="UTC"
        groups={[
          thread([
            entry({
              id: "m3",
              direction: "inbound",
              counterparts: "Ida Keller",
              actions: <button type="button">Reply</button>,
            }),
            entry({
              id: "m2",
              atIso: "2026-07-02T10:00:00Z",
              direction: "outbound",
              counterparts: "Ida Keller",
            }),
            entry({
              id: "m1",
              atIso: "2026-07-01T10:00:00Z",
              direction: "inbound",
              counterparts: "Marc Dubois",
            }),
          ]),
        ]}
      />,
    );
    expect(screen.getByText("3 messages")).toBeTruthy();
    expect(screen.getByText("2 from them, 1 from your team")).toBeTruthy();
    // Each name once, however many messages it was on.
    expect(screen.getByText("Ida Keller, Marc Dubois")).toBeTruthy();
    // In the row's own verb slot, where every other entry keeps its verbs.
    expect(
      screen.getByRole("button", { name: "Reply" }).closest(".tl-actions"),
    ).toBeTruthy();
  });

  it("says who wrote each message, and claims 'you' only for the reader's own", async () => {
    render(
      <GroupedTimelineList
        zone="UTC"
        groups={[
          thread([
            entry({
              id: "m3",
              direction: "inbound",
              counterparts: "Ida Keller",
              body: "their word",
            }),
            entry({
              id: "m2",
              atIso: "2026-07-02T10:00:00Z",
              direction: "outbound",
              counterparts: "Ida Keller",
              provenance: { kind: "human", self: true },
              body: "the reader's own reply",
            }),
            entry({
              id: "m1",
              atIso: "2026-07-01T10:00:00Z",
              direction: "outbound",
              counterparts: "Ida Keller",
              body: "a colleague's opener, captured by the connector",
            }),
          ]),
        ]}
      />,
    );
    await userEvent.click(screen.getByRole("button", { name: /earlier/ }));
    const leads = Array.from(document.querySelectorAll(".tl-msg-lead")).map(
      (lead) => lead.textContent,
    );
    expect(leads).toEqual([
      "Ida Keller",
      "Yousent to Ida Keller",
      "Your teamsent to Ida Keller",
    ]);
    // Their word carries their face; ours carries a send mark, not a
    // monogram of "Your team".
    expect(screen.getByText("IK")).toBeTruthy();
    expect(document.querySelectorAll(".tl-msg-mark")).toHaveLength(2);
  });

  it("counts each contact once across messages, and gives a face to one contact", async () => {
    render(
      <GroupedTimelineList
        zone="UTC"
        groups={[
          thread([
            entry({
              id: "m2",
              direction: "inbound",
              counterparts: "Ida Keller, Marc Dubois",
              counterpartContacts: [
                { key: "p-ida", name: "Ida Keller" },
                { key: "p-marc", name: "Marc Dubois" },
              ],
            }),
            entry({
              id: "m1",
              atIso: "2026-07-01T10:00:00Z",
              direction: "inbound",
              counterparts: "Ida Keller",
              counterpartContacts: [{ key: "p-ida", name: "Ida Keller" }],
            }),
          ]),
        ]}
      />,
    );
    // The head names the contacts, not the phrases: "Ida Keller" and
    // "Ida Keller, Marc Dubois" are two contacts, not three entries. Once in
    // the head, once as the two-contact message's own lead.
    expect(screen.getAllByText("Ida Keller, Marc Dubois")).toHaveLength(2);
    expect(screen.queryByText(/Ida Keller, Ida Keller/)).toBeNull();
    // The face on the two-contact message is the first contact's, never a
    // monogram of the phrase.
    await userEvent.click(screen.getByRole("button", { name: /earlier/ }));
    expect(screen.getAllByText("IK")).toHaveLength(2);
  });

  it("prefers the server's own counterparty to the resolved links", () => {
    render(
      <GroupedTimelineList
        zone="UTC"
        groups={[
          thread([
            entry({
              id: "m2",
              direction: "inbound",
              counterparts: "Ida Keller, Marc Dubois",
              emailSummary: {
                activity_id: "m2",
                occurred_at: "2026-07-03T10:00:00Z",
                occurred_precision: "instant",
                direction: "inbound",
                counterparty: "Ida Keller +1",
                attachment_count: 0,
                move: "needs_reply",
                display_status: "team",
                version: 1,
              },
            }),
            entry({ id: "m1", atIso: "2026-07-01T10:00:00Z" }),
          ]),
        ]}
      />,
    );
    // Once in the card's head, once on the message itself.
    expect(screen.getAllByText("Ida Keller +1")).toHaveLength(2);
    expect(screen.queryByText("Ida Keller, Marc Dubois")).toBeNull();
  });

  it("opens a message into the drawer the surface mounted, through the row's own opener", async () => {
    const user = userEvent.setup();
    const opened: string[] = [];
    const summary = (id: string) => ({
      activity_id: id,
      occurred_at: "2026-07-03T10:00:00Z",
      occurred_precision: "instant" as const,
      direction: "inbound" as const,
      counterparty: "Ida Keller",
      preview: `what ${id} said`,
      attachment_count: 0,
      move: "none" as const,
      display_status: "team" as const,
      version: 1,
    });
    render(
      <GroupedTimelineList
        zone="UTC"
        groups={[
          thread([
            entry({
              id: "m2",
              emailSummary: summary("m2"),
              onOpenEmail: () => opened.push("m2"),
            }),
            entry({
              id: "m1",
              atIso: "2026-07-01T10:00:00Z",
              emailSummary: summary("m1"),
              onOpenEmail: () => opened.push("m1"),
            }),
          ]),
        ]}
      />,
    );
    await user.click(screen.getByRole("button", { name: /earlier/ }));
    await user.click(screen.getByRole("button", { name: /what m1 said/ }));
    expect(opened).toEqual(["m1"]);
    expect(
      document
        .querySelector('[data-entry="m2"] .tl-msg-opener')
        ?.getAttribute("aria-haspopup"),
    ).toBe("dialog");
  });

  it("marks a sealed message and leaves the open default unmarked", () => {
    render(
      <GroupedTimelineList
        zone="UTC"
        groups={[
          thread([
            entry({ id: "m2", direction: "inbound", audience: "participants" }),
            entry({
              id: "m1",
              atIso: "2026-07-01T10:00:00Z",
              direction: "inbound",
              audience: "workspace",
            }),
          ]),
        ]}
      />,
    );
    expect(document.querySelectorAll(".tl-msg .visibility")).toHaveLength(1);
  });
});

describe("a row's place on the axis", () => {
  it("carries the time under the day, in the record's zone", async () => {
    render(
      <GroupedTimelineList
        zone="Europe/Berlin"
        groups={[
          thread([
            entry({ id: "m2", atIso: "2026-09-01T12:22:00Z" }),
            entry({ id: "m1", atIso: "2026-08-27T06:15:00Z" }),
          ]),
          {
            id: "call-1",
            kind: "single",
            partial: false,
            entries: [
              entry({
                id: "call-1",
                kind: "call",
                title: "Renewal terms",
                atIso: "2026-08-26T13:00:00Z",
              }),
            ],
          },
        ]}
      />,
    );
    const gutter = Array.from(document.querySelectorAll(".tl-when")).map(
      (when) => when.textContent,
    );
    expect(gutter).toEqual(["01/09/202614:22", "26/08/202615:00"]);
    // Inside the card an older member from another day carries its day and
    // time: the gutter holds only the newest member's day.
    await userEvent.click(screen.getByRole("button", { name: /earlier/ }));
    expect(
      document.querySelector('[data-entry="m1"] .tl-msg-when')?.textContent,
    ).toMatch(/^27 Aug( 2026)? · 08:15$/);
  });
});

it("shows commitment review counts on a thread without exposing private readings", () => {
  render(
    <GroupedTimelineList
      zone={browserZone()}
      groups={[
        thread([
          entry({ id: "visible", commitmentReviewCount: 2 }),
          entry({ id: "private", withheld: true, commitmentReviewCount: 7 }),
        ]),
      ]}
    />,
  );
  expect(screen.getAllByText("Commitments to review: 2")).toHaveLength(2);
  expect(screen.queryByText("Commitments to review: 7")).toBeNull();
  expect(screen.queryByText("Commitments to review: 9")).toBeNull();
});

it("opens the commitments a count names, from the thread and from its message", async () => {
  const user = userEvent.setup();
  const opened: string[] = [];
  render(
    <GroupedTimelineList
      zone={browserZone()}
      groups={[
        thread([
          entry({
            id: "promised",
            commitmentReviewCount: 1,
            onOpenCommitments: () => opened.push("promised"),
          }),
          entry({ id: "plain" }),
        ]),
      ]}
    />,
  );
  const counts = screen.getAllByRole("button", {
    name: "Commitment to review: 1",
  });
  // The conversation's head and the message that holds it back.
  expect(counts).toHaveLength(2);
  for (const count of counts) {
    await user.click(count);
  }
  expect(opened).toEqual(["promised", "promised"]);
});

it("keeps a count a reader cannot open as a label", () => {
  render(
    <GroupedTimelineList
      zone={browserZone()}
      groups={[thread([entry({ id: "m", commitmentReviewCount: 1 })])]}
    />,
  );
  expect(screen.getAllByText("Commitment to review: 1").length).toBeGreaterThan(
    0,
  );
  expect(
    screen.queryByRole("button", { name: "Commitment to review: 1" }),
  ).toBeNull();
});

describe("the files a thread carried", () => {
  const summary = (
    attachments: number,
    status: "team" | "withheld" = "team",
  ): NonNullable<TimelineEntry["emailSummary"]> => ({
    activity_id: "11111111-1111-4111-8111-111111111111",
    occurred_at: "2026-07-01T10:00:00Z",
    occurred_precision: "instant",
    display_status: status,
    attachment_count: attachments,
    move: "none",
    version: 1,
    preview: "words",
  });

  it("totals them under the card's subject and keeps each message's own count on it", async () => {
    render(
      <GroupedTimelineList
        zone="UTC"
        groups={[
          thread([
            entry({ id: "m3", emailSummary: summary(2) }),
            entry({
              id: "m2",
              atIso: "2026-07-02T10:00:00Z",
              emailSummary: summary(0),
            }),
            entry({
              id: "m1",
              atIso: "2026-07-01T10:00:00Z",
              emailSummary: summary(1),
            }),
          ]),
        ]}
      />,
    );
    const card = document.querySelector(".tl-thread-messages")?.parentElement;
    expect(
      card?.querySelector(":scope > .tl-head .emailentry__files")?.textContent,
    ).toBe("3 attachments");
    await userEvent.click(screen.getByRole("button", { name: /earlier/ }));
    const members = Array.from(document.querySelectorAll(".tl-msg")).map(
      (message) => message.querySelector(".emailentry__files")?.textContent,
    );
    expect(members).toEqual(["2 attachments", undefined, "1 attachment"]);
  });

  it("counts no files for a message the reader may not open, and says the rest once", async () => {
    render(
      <GroupedTimelineList
        zone="UTC"
        groups={[
          thread([
            entry({
              id: "m2",
              withheld: true,
              emailSummary: summary(4, "withheld"),
            }),
            entry({
              id: "m1",
              atIso: "2026-07-01T10:00:00Z",
              emailSummary: summary(1),
            }),
          ]),
        ]}
      />,
    );
    // Once the one readable message is on screen, its own mark is the total.
    await userEvent.click(screen.getByRole("button", { name: /earlier/ }));
    expect(document.querySelectorAll(".emailentry__files")).toHaveLength(1);
    expect(
      document.querySelector(".tl-msg .emailentry__files")?.textContent,
    ).toBe("1 attachment");
  });

  it("totals the files when the message carrying them is folded away", async () => {
    const user = userEvent.setup();
    render(
      <GroupedTimelineList
        zone="UTC"
        groups={[
          thread(
            [4, 3, 2, 1].map((n) =>
              entry({
                id: `m${n}`,
                atIso: `2026-07-0${n}T10:00:00Z`,
                emailSummary: summary(n === 1 ? 2 : 0),
              }),
            ),
          ),
        ]}
      />,
    );
    expect(
      document
        .querySelector(".tl-thread-messages")
        ?.parentElement?.querySelector(":scope > .tl-head .emailentry__files")
        ?.textContent,
    ).toBe("2 attachments");

    await user.click(screen.getByRole("button", { name: /earlier/ }));
    // Once the carrying message is on screen its mark says it, not the card.
    expect(document.querySelectorAll(".emailentry__files")).toHaveLength(1);
  });
});

it("opens the whole thread when a channel post links to a folded message", () => {
  const linked = "018f3a1b-0000-7000-8000-0000000000e1";
  navigate(
    { screen: "deals", id: "018f3a1b-0000-7000-8000-0000000000d1" },
    new Map([[ENTRY_PARAM, linked]]),
  );
  render(
    <GroupedTimelineList
      zone="UTC"
      groups={[
        thread(
          [4, 3, 2]
            .map((n) =>
              entry({ id: `m${n}`, atIso: `2026-07-0${n}T10:00:00Z` }),
            )
            .concat(entry({ id: linked, atIso: "2026-07-01T10:00:00Z" })),
        ),
      ]}
    />,
  );
  expect(document.querySelector(`[data-entry="${linked}"]`)).not.toBeNull();
});

it("opens a bulk send when a channel post links to one of its copies", () => {
  const linked = "018f3a1b-0000-7000-8000-0000000000e2";
  navigate(
    { screen: "deals", id: "018f3a1b-0000-7000-8000-0000000000d1" },
    new Map([[ENTRY_PARAM, linked]]),
  );
  const entries = [
    entry({ id: "copy2", atIso: "2026-07-02T10:00:00Z" }),
    entry({ id: linked, atIso: "2026-07-01T10:00:00Z" }),
  ];
  render(
    <GroupedTimelineList
      zone="UTC"
      groups={[{ id: "copy2", kind: "bulk", entries, partial: false }]}
    />,
  );
  expect(document.querySelector(`[data-entry="${linked}"]`)).not.toBeNull();
});
