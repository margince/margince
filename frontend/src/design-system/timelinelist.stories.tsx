// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import type { components } from "../api/schema";
import { browserZone } from "../format/timezone";
import { LocaleProvider, useLocale, useT } from "../i18n";
import { StoryProviders } from "../testing/story-utils";
import { activityTimeline } from "./activitytimeline";
import { Avatar, Card } from "./atoms";
import type { RecordContact } from "./participants";
import { GroupedTimelineList, TimelineList } from "./timeline";
import type { TimelineEntry } from "./timelineentry";
import { groupChronology } from "./timelinegroups";
import { ThreadRow } from "./timelinethread";

const meta: Meta<typeof TimelineList> = {
  title: "Components/Text and data display/Timeline list",
  component: TimelineList,
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Card style={{ maxWidth: 640 }}>
          <Story />
        </Card>
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof TimelineList>;

const ZONE = "Europe/Berlin";

function entry(
  id: string,
  atIso: string,
  overrides: Partial<TimelineEntry>,
): TimelineEntry {
  return {
    id,
    kind: "email",
    title: "Re: Fleet renewal",
    atIso,
    atPrecision: "instant",
    provenance: { kind: "connector", connector: "gmail" },
    ...overrides,
  };
}

// Every row carries its time under its day: the day alone cannot say which of
// two calls came first.
export const Flat: Story = {
  render: () => (
    <TimelineList
      zone={ZONE}
      entries={[
        entry("f1", "2026-08-14T15:20:00Z", {
          direction: "inbound",
          counterparts: "Dana Buyer",
          body: "Can you hold the price until Friday?",
          // Two colleagues received it too: one row, with a badge.
          copies: 3,
        }),
        entry("f2", "2026-08-14T09:05:00Z", {
          kind: "call",
          title: "Call about the renewal",
          direction: "outbound",
          counterparts: "Dana Buyer",
          provenance: { kind: "human", self: true },
        }),
        entry("f3", "2026-08-12T13:00:00Z", {
          kind: "meeting",
          title: "Quarterly review",
          counterparts: "Dana Buyer, Marc Dubois",
          provenance: { kind: "agent", agent: "capture" },
        }),
        entry("f4", "2026-08-11T10:30:00Z", {
          kind: "note",
          title: "Budget approved for Q4",
          provenance: { kind: "human", self: false },
          // A note is drawn as markdown; the mail above stays plain text.
          body: "## Next steps\n\n- Send the revised quote\n- Book the **review** call\n\nTerms: https://example.com/terms",
        }),
      ]}
    />
  ),
};

const threadMembers = [
  entry("t3", "2026-08-13T16:40:00Z", {
    threadKey: "t-fleet",
    direction: "inbound",
    counterparts: "Dana Buyer",
    channel: "LinkedIn",
    body: "Friday works. Send the revised quote.",
  }),
  entry("t2", "2026-08-13T11:10:00Z", {
    threadKey: "t-fleet",
    direction: "outbound",
    counterparts: "Dana Buyer",
    provenance: { kind: "human", self: true },
    channel: "LinkedIn",
    body: "We can hold it until Friday.",
  }),
  entry("t1", "2026-08-12T08:55:00Z", {
    threadKey: "t-fleet",
    direction: "inbound",
    counterparts: "Dana Buyer",
    channel: "WhatsApp",
    body: "Can you hold the price until Friday?",
  }),
];

const bulkCopies = ["Dana Buyer", "Marc Dubois", "Ida Keller"].map(
  (name, index) =>
    entry(`b${index + 1}`, "2026-08-10T07:30:00Z", {
      title: "Price list 2027",
      direction: "outbound",
      counterparts: name,
      provenance: { kind: "human", self: true },
      body: "The new price list is attached.",
    }),
);

// A thread stands open as one card; a bulk send folds behind its newest copy;
// the last group may continue past the page, and says so.
export const Grouped: Story = {
  render: () => (
    <GroupedTimelineList
      zone={ZONE}
      groups={[
        {
          id: "s1",
          kind: "single",
          partial: false,
          entries: [
            entry("s1", "2026-08-14T09:05:00Z", {
              kind: "call",
              title: "Call about the renewal",
              direction: "outbound",
              counterparts: "Dana Buyer",
              provenance: { kind: "human", self: true },
            }),
          ],
        },
        { id: "t3", kind: "thread", partial: false, entries: threadMembers },
        { id: "b1", kind: "bulk", partial: false, entries: bulkCopies },
        {
          id: "b1-old",
          kind: "bulk",
          partial: true,
          entries: bulkCopies.map((copy) => ({
            ...copy,
            id: `${copy.id}-old`,
            atIso: "2026-07-01T07:30:00Z",
            title: "Summer closing hours",
          })),
        },
      ]}
    />
  ),
};

// A run of newsletters the account sent the team folds into one row, whatever
// their subjects and days. The grouping is the real one, from groupChronology.
function newsletterRun() {
  return groupChronology(
    [
      "October issue",
      "Webinar next week",
      "September issue",
      "Product update",
    ].map((title, week) =>
      entry(
        `n${week}`,
        `2026-10-${String(28 - 7 * week).padStart(2, "0")}T08:00:00Z`,
        {
          title,
          direction: "inbound",
          bulkAttested: true,
          counterparts: "Brandt Automotive news",
        },
      ),
    ),
  );
}

export const NewsletterRun: Story = {
  render: () => <GroupedTimelineList zone={ZONE} groups={newsletterRun()} />,
};

export const NewsletterRunOpen: Story = {
  render: () => <GroupedTimelineList zone={ZONE} groups={newsletterRun()} />,
  play: async ({ canvasElement }) => {
    // state: the run opens only from its Open button
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("button", { name: "Open" }));
    await waitFor(() =>
      expect(canvas.getByText("Product update")).toBeVisible(),
    );
  },
};

// Emails the reader may not open fold into one line that shows a count only.
function withheldRun() {
  return groupChronology(
    [20, 19, 16, 12, 9].map((day) =>
      entry(`w${day}`, `2026-10-${String(day).padStart(2, "0")}T08:00:00Z`, {
        title: "Not shared with you",
        subject: null,
        withheld: true,
        direction: "inbound",
      }),
    ),
  );
}

export const WithheldRun: Story = {
  render: () => <GroupedTimelineList zone={ZONE} groups={withheldRun()} />,
};

export const WithheldRunOpen: Story = {
  render: () => <GroupedTimelineList zone={ZONE} groups={withheldRun()} />,
  play: async ({ canvasElement }) => {
    // state: the run opens only from its expander
    const canvas = within(canvasElement);
    await userEvent.click(
      canvas.getByRole("button", { name: "5 emails not shared with you" }),
    );
  },
};

export const NewsletterRunOpenDark: Story = {
  ...NewsletterRunOpen,
  globals: { theme: "dark" },
};

// `activityTimeline` adapts the contract's activities to the rows above, and a
// record page mounts the result in this list. What is worth a picture is whose
// face a message wears: the page's own chip sits above the list, so a sender
// who is the page's contact reads in the same colour, and anybody else in
// their own.

type Activity = components["schemas"]["Activity"];

const dana: RecordContact = { id: "p-dana", full_name: "Dana Buyer" };

// Two inbound messages of one conversation, filed against `links`, each naming
// its sender with the server's phrase when one is given.
function thread(links: Activity["links"], sender: string | null): Activity[] {
  return ["m-2", "m-1"].map((id, at) => ({
    offers_email: false,
    id,
    kind: "email",
    subject: "Fleet renewal",
    body: "Can you hold the price until Friday?",
    occurred_at: `2026-08-1${2 - at}T12:00:00Z`,
    occurred_precision: "instant",
    direction: "inbound",
    thread_key: "t-fleet",
    is_done: false,
    source: "manual",
    captured_by: "human:u-1",
    created_at: "2026-08-10T12:00:00Z",
    updated_at: "2026-08-10T12:00:00Z",
    links,
    email_summary: sender
      ? {
          activity_id: id,
          occurred_at: `2026-08-1${2 - at}T12:00:00Z`,
          occurred_precision: "instant" as const,
          version: 1,
          subject: "Fleet renewal",
          preview: "Can you hold the price until Friday?",
          counterparty: sender,
          direction: "inbound",
          display_status: "team",
          move: "needs_reply",
          attachment_count: 0,
        }
      : undefined,
  }));
}

function Chronology({
  activities,
  about,
  names,
}: Readonly<{
  activities: Activity[];
  // The contact whose page this is, drawn as its own chip above the list.
  about?: RecordContact;
  // What the page can call each linked contact; absent resolves nobody.
  names?: Readonly<Record<string, string>>;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const entries = activityTimeline(
    activities,
    undefined,
    undefined,
    names ? { nameOf: (_type, id) => names[id], t, locale } : undefined,
  );
  return (
    <StoryProviders>
      {about && <Avatar name={about.full_name} identity={about.id} size="md" />}
      <GroupedTimelineList
        zone={browserZone()}
        groups={groupChronology(entries)}
      />
    </StoryProviders>
  );
}

const filedOnDana: Activity["links"] = [
  { entity_type: "contact", entity_id: dana.id },
];

// The phrase names the page's contact, so each face is keyed on her record and
// matches the chip above.
export const SenderIsThePagesContact: Story = {
  render: () => (
    <Chronology activities={thread(filedOnDana, "Dana Buyer")} about={dana} />
  ),
};

// Filed against Dana, written by somebody the phrase names instead: the face
// is his, in his own colour, never a stranger's name in Dana's.
export const SenderIsSomebodyElse: Story = {
  render: () => (
    <Chronology activities={thread(filedOnDana, "Bob Stranger")} about={dana} />
  ),
};

// Two contact records carrying one name: the thread names her once, and each
// face stays keyed on its own record.
export const TwoContactsShareAName: Story = {
  render: () => (
    <Chronology
      activities={thread(
        [
          { entity_type: "contact", entity_id: "p-ida" },
          { entity_type: "contact", entity_id: "p-ida-2" },
        ],
        null,
      )}
      names={{ "p-ida": "Ida Keller", "p-ida-2": "Ida Keller" }}
    />
  ),
};

// The sign-off and the quoted history fold behind their own control: the split
// is a heuristic, so a wrong guess stays one click from visible.
export const MailWithSignatureAndQuote: Story = {
  render: () => (
    <TimelineList
      zone={ZONE}
      entries={[
        entry("m1", "2026-08-13T09:12:00Z", {
          title: "Re: Rollout-Plan",
          direction: "inbound",
          counterparts: "Lena Fischer",
          body: [
            "From: lena.fischer@acme.de",
            "To: lars@gradion.com",
            "",
            "Hallo,",
            "",
            "der Plan sieht gut aus. Phase 1 ist realistisch, bei Phase 3 haben wir",
            "intern noch Klärungsbedarf mit dem Händlerteam. Details stehen unter",
            "https://acme.de/rollout bereit.",
            "",
            "Dienstag 14 Uhr würde bei uns passen.",
            "",
            "Mit freundlichen Grüßen",
            "Lena Fischer",
            "Acme GmbH · +49 89 123456",
            "",
            "Am 12.08.2026 um 09:14 schrieb Lars Jankowfsky:",
            "> Passt ein Termin nächste Woche für die Detailabstimmung?",
          ].join("\n"),
        }),
      ]}
    />
  ),
};

// A note is never folded: "Viele Grüße" opens it as prose, and a quoted line
// in a note is something a human typed.
export const NoteThatReadsLikeASignOff: Story = {
  render: () => (
    <TimelineList
      zone={ZONE}
      entries={[
        entry("n1", "2026-08-13T16:30:00Z", {
          kind: "note",
          title: "Nach dem Messegespräch",
          provenance: { kind: "human", self: true },
          body: [
            "Viele Grüße von der Messe ausgerichtet, Lena war sichtlich erfreut.",
            "> Sie fragte nochmal nach dem Händlerportal.",
          ].join("\n"),
        }),
      ]}
    />
  ),
};

// A conversation with files: the card totals what the whole thread carried
// and each message keeps its own count. The withheld message adds none, though its
// wire summary still holds a number.
function summaryOf(
  id: string,
  attachments: number,
  displayStatus: "team" | "withheld" = "team",
): NonNullable<TimelineEntry["emailSummary"]> {
  return {
    activity_id: id,
    occurred_at: "2026-08-14T15:20:00Z",
    occurred_precision: "instant",
    display_status: displayStatus,
    attachment_count: attachments,
    move: "none",
    version: 1,
  };
}

export const ThreadWithFiles: Story = {
  render: () => (
    <ul className="timeline">
      <ThreadRow
        zone={ZONE}
        group={{
          id: "files-thread",
          kind: "thread",
          partial: false,
          entries: [
            entry("files-3", "2026-08-14T15:20:00Z", {
              direction: "inbound",
              counterparts: "Dana Buyer",
              body: "Signed copy attached.",
              emailSummary: {
                ...summaryOf("files-3", 1),
                preview: "Signed copy attached.",
              },
            }),
            entry("files-2", "2026-08-13T10:00:00Z", {
              direction: "outbound",
              counterparts: "Dana Buyer",
              body: "Contract and annex attached.",
              emailSummary: {
                ...summaryOf("files-2", 2),
                preview: "Contract and annex attached.",
              },
            }),
            entry("files-1", "2026-08-12T10:00:00Z", {
              withheld: true,
              emailSummary: summaryOf("files-1", 4, "withheld"),
            }),
          ],
        }}
      />
    </ul>
  ),
};

export const CommitmentsToReview: Story = {
  render: () => (
    <ul className="timeline">
      <ThreadRow
        zone={browserZone()}
        group={{
          id: "review-thread",
          kind: "thread",
          partial: false,
          entries: [
            entry("review-reply", "2026-08-14T15:20:00Z", {
              direction: "inbound",
              body: "Thanks, I look forward to the pricing.",
            }),
            entry("review-promise", "2026-08-13T10:00:00Z", {
              direction: "outbound",
              body: "I will send the pricing by Friday.",
              commitmentReviewCount: 1,
              // The count is a chip that opens the message on its commitments.
              onOpenCommitments: () => {},
            }),
            entry("private-promise", "2026-08-12T10:00:00Z", {
              withheld: true,
              commitmentReviewCount: 99,
            }),
          ],
        }}
      />
    </ul>
  ),
};

export const CommitmentsToReviewDark: Story = {
  ...CommitmentsToReview,
  globals: { theme: "dark" },
};

export const TaskStates: Story = {
  args: {
    zone: ZONE,
    entries: [
      entry("task-open", "2026-08-14T09:00:00Z", {
        kind: "task",
        title: "Send the revised quote",
        isDone: false,
        terms: "Lena Fischer · Due 6 Dec 2026",
      }),
      entry("task-late", "2026-08-13T15:00:00Z", {
        kind: "task",
        title: "Call back about the delivery date",
        isDone: false,
        overdue: true,
        terms: "Lena Fischer · Due 1 Aug 2026",
      }),
      entry("task-done", "2026-08-13T09:00:00Z", {
        kind: "task",
        title: "Confirm the meeting",
        isDone: true,
      }),
      entry("task-withheld", "2026-08-12T09:00:00Z", {
        kind: "task",
        title: "Private task",
        isDone: false,
        withheld: true,
        terms: "Lena Fischer · Due 6 Dec 2026",
      }),
    ],
  },
};
export const TaskStatesDark: Story = {
  ...TaskStates,
  globals: { theme: "dark" },
};

// A meeting logged with its date and no time sits under its day with no time
// below it, beside a call whose time is known.
export const DateOnlyEntry: Story = {
  args: {
    zone: ZONE,
    entries: [
      entry("day-call", "2026-08-14T09:05:00Z", {
        kind: "call",
        title: "Call about the renewal",
        provenance: { kind: "human", self: true },
      }),
      entry("day-meeting", "2026-08-12T10:00:00Z", {
        kind: "meeting",
        title: "Site visit at the depot",
        atPrecision: "day",
        provenance: { kind: "human", self: true },
      }),
    ],
  },
};

// A relay send beside the reader's own mail. Only the first names Margince.
function sentMail(
  id: string,
  subject: string,
  controllerSend: Activity["controller_send"],
): Activity {
  const at = id === "relay" ? "2026-10-20T09:00:00Z" : "2026-10-19T15:00:00Z";
  return {
    offers_email: false,
    id,
    kind: "email",
    subject,
    occurred_at: at,
    occurred_precision: "instant",
    direction: "outbound",
    is_done: false,
    source: "manual",
    captured_by: "human:u-1",
    created_at: at,
    updated_at: at,
    controller_send: controllerSend,
    email_summary: {
      activity_id: id,
      occurred_at: at,
      occurred_precision: "instant",
      version: 1,
      subject,
      counterparty: "Dana Buyer",
      direction: "outbound",
      display_status: "team",
      move: "none",
      attachment_count: 0,
      delivery: { state: id === "relay" ? "pending" : "sent" },
    },
  };
}

export const SentByMarginceForYou: Story = {
  render: () => (
    <StoryProviders>
      <GroupedTimelineList
        zone={ZONE}
        groups={groupChronology(
          activityTimeline(
            [
              sentMail("relay", "Information about your personal data", {
                from_address: "privacy@kps.test",
              }),
              sentMail("own", "Fleet renewal", undefined),
            ],
            "u-1",
          ),
        )}
      />
    </StoryProviders>
  ),
};

const PASSPORT = "agent:0b9f3c2a-6d7e-4c1b-9a8f-1e2d3c4b5a69";

function agentNote(
  id: string,
  body: string,
  createdBy: Activity["created_by"],
): Activity {
  return {
    offers_email: false,
    id,
    kind: "note",
    body,
    occurred_at: "2026-10-21T10:00:00Z",
    occurred_precision: "instant",
    is_done: false,
    source: "manual",
    captured_by: PASSPORT,
    created_at: "2026-10-21T10:00:00Z",
    updated_at: "2026-10-21T10:00:00Z",
    created_by: createdBy,
  };
}

// A note a colleague logged through their agent names the colleague and the
// tool; a background agent with nobody behind it keeps the unnamed tag.
export const NotesAnAgentLogged: Story = {
  render: () => (
    <StoryProviders>
      <GroupedTimelineList
        zone={ZONE}
        groups={groupChronology(
          activityTimeline([
            agentNote("for-anna", "Asked for the renewal terms.", {
              actor_type: "agent",
              actor_id: PASSPORT,
              on_behalf_of_name: "Anna Weber",
              agent_client: "Claude",
            }),
            agentNote("background", "Matched the signature to the contact.", {
              actor_type: "agent",
              actor_id: PASSPORT,
            }),
          ]),
        )}
      />
    </StoryProviders>
  ),
};

// A thread is one row at its newest message, whatever was logged between its
// messages; the earlier one waits behind the row's expander.
export const ThreadFoldsWhole: Story = {
  render: () => (
    <GroupedTimelineList
      zone={ZONE}
      groups={groupChronology([
        entry("split-new", "2026-08-20T09:00:00Z", {
          threadKey: "split-thread",
          body: "The revised quote is ready.",
        }),
        entry("split-task", "2026-08-18T09:00:00Z", {
          kind: "task",
          title: "Review the pricing",
          isDone: true,
        }),
        entry("split-meeting", "2026-08-15T09:00:00Z", {
          kind: "meeting",
          title: "Pricing review",
        }),
        entry("split-old", "2026-08-11T09:00:00Z", {
          threadKey: "split-thread",
          body: "Can you update the quote?",
        }),
      ])}
    />
  ),
};

export const ThreadFoldsWholeDark: Story = {
  ...ThreadFoldsWhole,
  globals: { theme: "dark" },
};

const LONG_MAIL =
  "Could we review the implementation scope together? The team needs to confirm the rollout sequence, the acceptance criteria and the support window before we agree on the next step. Please send the revised scope so we can discuss it. ".repeat(
    3,
  );

export const ExpandMailOnTheRail: Story = {
  render: () => (
    <TimelineList
      zone={ZONE}
      entries={[
        entry("expand-rail", "2026-08-14T15:20:00Z", {
          emailSummary: {
            ...summaryOf("expand-rail", 0),
            subject: "Scope review",
            preview: LONG_MAIL,
          },
          onOpenEmail: () => {},
        }),
      ]}
    />
  ),
  play: async ({ canvasElement }) => {
    // browser: layout
    const row = canvasElement.querySelector(".emailentry");
    const body = canvasElement.querySelector(".tl-body");
    if (!(row instanceof HTMLElement) || !(body instanceof HTMLElement))
      throw new Error("Mail row missing");
    const rowBox = row.getBoundingClientRect();
    const bodyBox = body.getBoundingClientRect();
    if (
      Math.abs(rowBox.left - bodyBox.left) > 1 ||
      getComputedStyle(row).paddingTop !== "0px"
    )
      throw new Error("Mail no longer aligns with its rail");
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: "Show more" }),
    );
    await expect(
      canvas.getByRole("button", { name: "Show less" }),
    ).toHaveAttribute("aria-expanded", "true");
  },
};

let threadOpenCount = 0;
export const ExpandMailInsideAThread: Story = {
  render: () => {
    threadOpenCount = 0;
    return (
      <ul className="timeline">
        <ThreadRow
          zone={ZONE}
          group={{
            id: "expand-thread",
            kind: "thread",
            partial: false,
            entries: [
              entry("expand-thread-mail", "2026-08-14T15:20:00Z", {
                // A subject titles the thread, so its words show under it.
                subject: "Re: Fleet renewal",
                direction: "inbound",
                counterparts: "Dana Buyer",
                emailSummary: {
                  ...summaryOf("expand-thread-mail", 0),
                  preview: LONG_MAIL,
                },
                onOpenEmail: () => {
                  threadOpenCount++;
                },
              }),
            ],
          }}
        />
      </ul>
    );
  },
  play: async ({ canvasElement }) => {
    // browser: layout
    const canvas = within(canvasElement);
    const toggle = await canvas.findByRole("button", { name: "Show more" });
    toggle.focus();
    await userEvent.keyboard("{Enter}");
    await expect(
      canvas.getByRole("button", { name: "Show less" }),
    ).toHaveAttribute("aria-expanded", "true");
    await expect(threadOpenCount).toBe(0);
    await userEvent.click(canvas.getByRole("button", { name: "Show less" }));
    await expect(threadOpenCount).toBe(0);
    const words = canvasElement.querySelector(".emailentry__words");
    if (!(words instanceof HTMLElement)) throw new Error("Mail words missing");
    const box = words.getBoundingClientRect();
    const opener = canvasElement.querySelector(".tl-msg-opener");
    if (
      !(opener instanceof HTMLElement) ||
      document.elementFromPoint(box.left + 2, box.top + 2) !== opener
    )
      throw new Error("Words no longer open the reader");
    await userEvent.click(opener);
    await expect(threadOpenCount).toBe(1);
  },
};

// A reply the provider refused reads as not sent, with the reason under it.
// composed.thread.delivery.test.tsx checks the words; this story shows them.
export const RefusedChatReplyInAThread: Story = {
  render: () => {
    const chat = (
      id: string,
      atIso: string,
      overrides: Partial<TimelineEntry>,
    ): TimelineEntry =>
      entry(id, atIso, {
        kind: "message",
        counterparts: "Dana Buyer",
        channelProvider: "whatsapp",
        provenance: { kind: "connector", connector: "whatsapp" },
        ...overrides,
      });
    return (
      <ul className="timeline">
        <ThreadRow
          zone={ZONE}
          group={{
            id: "refused-reply",
            kind: "thread",
            partial: false,
            entries: [
              chat("refused-reply-out", "2026-08-14T15:21:00Z", {
                channel: "WhatsApp",
                // A chat has no subject: the thread is titled by channel and
                // contact, and this row keeps its own words.
                title: "Yes, we hold the price until Friday.",
                direction: "outbound",
                body: "Yes, we hold the price until Friday.",
                provenance: { kind: "human", self: true },
                messageDelivery: {
                  state: "parked",
                  reason_code: "recipient_not_allowed",
                },
              }),
              chat("refused-reply-in", "2026-08-14T15:20:00Z", {
                title: "Can you hold the price until Friday?",
                direction: "inbound",
                body: "Can you hold the price until Friday?",
              }),
            ],
          }}
        />
      </ul>
    );
  },
};

// A chat message's files sit under its words: a photo is shown, a voice note
// plays, and any other file is a chip. composed.thread.files.test.tsx checks it.
export const ChatThreadWithFiles: Story = {
  render: () => {
    const chat = (
      id: string,
      atIso: string,
      overrides: Partial<TimelineEntry>,
    ): TimelineEntry =>
      entry(id, atIso, {
        kind: "message",
        counterparts: "Lan Nguyen",
        channelProvider: "zalo_oa",
        provenance: { kind: "connector", connector: "zalo_oa" },
        direction: "inbound",
        ...overrides,
      });
    return (
      <ul className="timeline">
        <ThreadRow
          zone={ZONE}
          group={{
            id: "chat-files",
            kind: "thread",
            partial: false,
            entries: [
              chat("chat-files-pdf", "2026-08-14T08:50:00Z", {
                title: "Báo giá tháng 8",
                body: "[file]",
                messageFiles: [
                  {
                    id: "chat-offer",
                    filename: "bao-gia-thang-8.pdf",
                    content_type: "application/pdf",
                    byte_size: 4_281_034,
                  },
                ],
              }),
              chat("chat-files-voice", "2026-08-14T08:48:00Z", {
                title: "Message",
                body: "[audio]",
                messageFiles: [
                  {
                    id: "chat-voice",
                    filename: "voice.aac",
                    content_type: "audio/aac",
                    byte_size: 19_712,
                  },
                ],
              }),
              chat("chat-files-photo", "2026-08-14T08:45:00Z", {
                title: "Mẫu này còn hàng không?",
                body: "Mẫu này còn hàng không?",
                messageFiles: [
                  {
                    id: "photo.png",
                    filename: "photo.jpg",
                    content_type: "image/jpeg",
                    byte_size: 48_211,
                  },
                ],
              }),
            ],
          }}
        />
      </ul>
    );
  },
  play: async ({ canvasElement }) => {
    // state: a thread's files show only once its folded messages are opened
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("button", { expanded: false }));
    await expect(canvas.getByRole("img", { name: "photo.jpg" })).toBeTruthy();
    await expect(canvasElement.querySelector("audio")).not.toBeNull();
    await expect(canvas.queryByText("[audio]")).toBeNull();
  },
};
