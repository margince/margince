// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";

import type { components } from "../api/schema";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../testing/story-utils";
import { expectTextFits, UNBROKEN_SUBJECT } from "../testing/unbrokentext";
import { Button, Card } from "./atoms";
import { EmailDetail } from "./emaildetail";
import { EmailEntry, EmailFiles } from "./emailentry";
import { EmailReference } from "./emailreference";
import { Panel, PanelBody } from "./panel";

// The one email row, and the citation that opens the same drawer.
//
// The states worth a picture are the access ones, because they are what a
// reader has to tell apart at a glance: a message the team may read, one
// limited to the contacts on it, one narrowed to named colleagues, and one this
// reader may not read at all — which keeps its shape and loses its words.
//
// `InEveryHost` is the load-bearing one. The same row is drawn inside a
// timeline list item, a Panel and a Card, and it has to look identical in all
// three: that is the whole claim of "one row", and a picture falsifies it
// faster than a test can.

type EmailSummary = components["schemas"]["EmailSummary"];

const BASE: EmailSummary = {
  activity_id: "11111111-1111-4111-8111-111111111111",
  occurred_at: "2026-09-01T09:12:00Z",
  occurred_precision: "instant",
  display_status: "team",
  attachment_count: 0,
  move: "needs_reply",
  version: 3,
  subject: "Angebot Q4 — Rückfragen zur Laufzeit",
  preview:
    "Können wir Dienstag kurz sprechen? Die Laufzeit passt uns, beim Preis müssten wir nachverhandeln.",
  direction: "inbound",
  counterparty: "Ana Sommer",
};

function Row({ summary }: Readonly<{ summary: EmailSummary }>) {
  return (
    <EmailEntry summary={summary} timestamp="1 Sep 09:12" onOpen={() => {}} />
  );
}

const meta: Meta<typeof Row> = {
  title: "Components/Text and data display/Email entry",
  component: Row,
};
export default meta;

type Story = StoryObj<typeof Row>;

/** Readable by anyone who can reach a linked record. */
export const Team: Story = { args: { summary: BASE } };

/** Limited to the contacts on the correspondence. */
export const Participants: Story = {
  args: { summary: { ...BASE, display_status: "participants" } },
};

/** Narrowed to named colleagues besides the participants. */
export const Selected: Story = {
  args: {
    summary: { ...BASE, display_status: "selected", attachment_count: 3 },
  },
};

/**
 * Outside the audience. The row keeps its shape — a reader can tell a limited
 * conversation from one that never happened — and carries none of its words.
 */
export const Withheld: Story = {
  args: {
    summary: {
      ...BASE,
      display_status: "withheld",
      subject: undefined,
      preview: undefined,
      counterparty: undefined,
      move: "none",
    },
  },
};

/** A message with no subject of its own says so, rather than drawing a gap. */
export const NoSubject: Story = {
  args: { summary: { ...BASE, subject: undefined } },
};

/** Nothing the sender wrote: a forward carrying no words of its own. */
// A calendar invitation names an event. The row draws the event's start and
// an Invitation mark where the mail's words and its move would be.
export const Invitation: Story = {
  args: {
    summary: {
      ...BASE,
      subject: "Invitation: Kickoff with Ana Sommer",
      move: "none",
      calendar_invitation: {
        response: "needs_action",
        starts_at: "2026-09-08T09:00:00Z",
      },
    },
  },
};

export const NoPreview: Story = {
  args: { summary: { ...BASE, preview: undefined, move: "waiting_for_them" } },
};

/** The paperclip mark alone: one message, then several summed. */
export const Files: StoryObj = {
  render: () => (
    <div style={{ display: "grid", gap: "var(--space-2)" }}>
      <EmailFiles summaries={[{ ...BASE, attachment_count: 1 }]} />
      <EmailFiles
        summaries={[
          { ...BASE, attachment_count: 2 },
          { ...BASE, attachment_count: 3 },
        ]}
      />
    </div>
  ),
};

/** A long subject truncates rather than pushing the timestamp off the line. */
export const LongSubject: Story = {
  args: {
    summary: {
      ...BASE,
      subject:
        "Angebot Q4 — Rückfragen zur Laufzeit, zum Wartungsfenster und zu den Abnahmekriterien der zweiten Phase",
      counterparty: "Ana Sommer +4",
      attachment_count: 12,
    },
  },
};

/**
 * The claim: one row, three hosts. A timeline item, a Panel and a Card each
 * supply position and nothing else, so the row reads the same in all of them.
 */
export const InEveryHost: StoryObj = {
  render: () => (
    <div style={{ display: "grid", gap: "var(--space-4)", maxWidth: 640 }}>
      <ul style={{ margin: 0, padding: 0, listStyle: "none" }}>
        <li>
          <EmailEntry
            summary={BASE}
            timestamp="1 Sep 09:12"
            onOpen={() => {}}
          />
        </li>
      </ul>
      <Panel title="Recent">
        <PanelBody>
          <EmailEntry
            summary={BASE}
            timestamp="1 Sep 09:12"
            onOpen={() => {}}
          />
        </PanelBody>
      </Panel>
      <Card>
        <EmailEntry summary={BASE} timestamp="1 Sep 09:12" onOpen={() => {}} />
      </Card>
    </div>
  ),
};

/**
 * The citation form: subject and date, no preview and no badge, opening the
 * same drawer a row opens. The second has no subject and no opener.
 */
export const Reference: StoryObj = {
  render: () => (
    <div style={{ display: "grid", gap: "var(--space-2)" }}>
      <EmailReference
        subject="Angebot Q4 — Rückfragen zur Laufzeit"
        occurredAt="1 Sep"
        onOpen={() => {}}
      />
      <EmailReference subject={null} occurredAt="28 Aug" />
    </div>
  ),
};

/**
 * The drawer a row opens: the thread newest first. The newest message is
 * whole, the earlier one folded to its row, and actions sit under each message.
 */
function detail(summary: EmailSummary = BASE) {
  return () => {
    installFetchStub({
      "GET /activities/11111111-1111-4111-8111-111111111111/email-presentation":
        () =>
          jsonResponse({
            id: BASE.activity_id,
            lifecycle: "delivered",
            occurred_at: BASE.occurred_at,
            summary,
            body: "Können wir Dienstag kurz sprechen? Die Laufzeit passt uns.\n\nViele Grüße\nAna Sommer\nBrandt Automotive",
            from: [
              { address: "ana@brandt.example", display_name: "Ana Sommer" },
            ],
            to: [{ address: "lars@margince.example", display_name: "Lars J." }],
            cc: [],
            bcc: [],
            bcc_withheld: true,
            attachments: [],
            links: [],
            thread: {
              members: [
                {
                  ...BASE,
                  activity_id: "22222222-2222-4222-8222-222222222222",
                  occurred_at: "2026-08-28T15:40:00Z",
                  direction: "outbound",
                  subject: "Angebot Q4",
                  preview: "Anbei das Angebot für das vierte Quartal.",
                  move: "none",
                },
              ],
              next_cursor: null,
            },
            access: {
              content_state: "available",
              display_status: "team",
              can_change: false,
              change_mode: "none",
            },
            can_reply: true,
            can_forward: true,
            can_relink: false,
            version: 3,
          }),
    });
    return (
      <StoryProviders>
        <EmailDetail
          activityId={BASE.activity_id}
          onClose={() => {}}
          formatWhen={() => "1 Sep 09:12"}
          renderActions={() => (
            <>
              <Button variant="primary">Reply</Button>
              <Button variant="ghost">Forward</Button>
            </>
          )}
        />
      </StoryProviders>
    );
  };
}

export const Detail: StoryObj = { render: detail() };

/** A subject with no space in it wraps inside the drawer's head on a phone. */
export const DetailUnbrokenSubjectPhone: StoryObj = {
  render: detail({ ...BASE, subject: UNBROKEN_SUBJECT }),
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async ({ canvasElement }) => {
    // browser: layout, an unbroken subject wraps inside the drawer's head
    const page = within(canvasElement.ownerDocument.body);
    const title = await page.findByRole("heading", { name: UNBROKEN_SUBJECT });
    const head = title.closest(".emaildetail__head");
    if (!head) throw new Error("the drawer drew no head");
    await expectTextFits(title, head.getBoundingClientRect());
  },
};

/** A mail whose text the server could not decode: only the From and To lines. */
export const DetailTextUnreadable: StoryObj = {
  render: () => {
    installFetchStub({
      "GET /activities/11111111-1111-4111-8111-111111111111/email-presentation":
        () =>
          jsonResponse({
            id: BASE.activity_id,
            lifecycle: "delivered",
            occurred_at: BASE.occurred_at,
            summary: { ...BASE, preview: null },
            body: "From: ana@brandt.example\nTo: lars@margince.example",
            body_completeness: "unreadable",
            from: [
              { address: "ana@brandt.example", display_name: "Ana Sommer" },
            ],
            to: [{ address: "lars@margince.example", display_name: "Lars J." }],
            cc: [],
            bcc: [],
            bcc_withheld: false,
            attachments: [],
            links: [],
            thread: { members: [], next_cursor: null },
            access: {
              content_state: "available",
              display_status: "team",
              can_change: false,
              change_mode: "none",
            },
            can_reply: true,
            can_forward: true,
            can_relink: false,
            version: 3,
          }),
    });
    return (
      <StoryProviders>
        <EmailDetail
          activityId={BASE.activity_id}
          onClose={() => {}}
          formatWhen={() => "1 Sep 09:12"}
        />
      </StoryProviders>
    );
  },
};

export const ReplyTarget: StoryObj = {
  render: () => (
    <EmailEntry
      summary={BASE}
      timestamp="1 Sep 09:12"
      onSelect={() => {}}
      selected
    />
  ),
};

export const LongMessage: Story = {
  decorators: [
    (Story) => (
      <div style={{ width: "280px", maxWidth: "100%" }}>
        <Story />
      </div>
    ),
  ],
  args: {
    summary: {
      ...BASE,
      preview:
        "Could we review the implementation scope together? The team needs to confirm the rollout sequence, the acceptance criteria and the support window before we agree on the next step. Please send the revised scope so we can discuss it.",
    },
  },
  play: async ({ canvasElement }) => {
    // browser: layout
    const canvas = within(canvasElement);
    const toggle = await canvas.findByRole("button", { name: "Show more" });
    await userEvent.click(toggle);
    await expect(
      canvas.getByRole("button", { name: "Show less" }),
    ).toHaveAttribute("aria-expanded", "true");
    const words = canvasElement.querySelector(".emailentry__full");
    if (
      !(words instanceof HTMLElement) ||
      words.scrollHeight > words.clientHeight + 1
    )
      throw new Error("Expanded words are clipped");
  },
};
