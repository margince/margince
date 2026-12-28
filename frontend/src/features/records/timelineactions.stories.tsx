// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent, within } from "storybook/test";

import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { TimelineActions } from "./timelineactions";

// The verbs a reader gets on one timeline row, and which visibility control
// comes with them.
//
// The state worth a picture is the branch: captured mail offers a THREAD
// decision, because its audience is derived from what every importing mailbox
// asks for and a direct write is refused. Hand-logged mail offers the
// per-message dialog. They are different controls answering different
// questions, and the row has to pick the right one without asking the reader.

type Activity = components["schemas"]["Activity"];

const BASE: Activity = {
  occurred_precision: "instant",
  offers_email: false,
  id: "11111111-1111-4111-8111-111111111111",
  kind: "email",
  occurred_at: "2026-09-01T09:12:00Z",
  direction: "inbound",
  source: "manual",
  is_done: false,
  captured_by: "human:u1",
  created_at: "2026-09-01T09:12:00Z",
  updated_at: "2026-09-01T09:12:00Z",
  subject: "Angebot Q4 — Rückfragen",
  body: "Können wir Dienstag sprechen?",
  audience: "workspace",
  content_state: "available",
  writable: true,
  version: 3,
};

// Capture writes `connector:<name>:<uuid>`, which is the one signal that says
// a mailbox brought this row in — a thread key alone would misread a rep's own
// threaded reply.
const CAPTURED: Activity = {
  ...BASE,
  id: "22222222-2222-4222-8222-222222222222",
  captured_by: "connector:gmail:u1",
  thread_key: "thread:abc",
  audience: "participants",
  audience_reason: "pending_verdict",
};

// A reader outside the audience sees the row and none of its words, so there
// is nothing to change and no control to offer.
const WITHHELD: Activity = {
  ...BASE,
  id: "33333333-3333-4333-8333-333333333333",
  subject: undefined,
  body: undefined,
  content_state: "withheld",
  audience: "participants",
};

function Frame({
  activity,
  contact = false,
}: Readonly<{ activity: Activity; contact?: boolean }>) {
  installFetchStub({
    "GET /me": meRoute({ activity: ["update"] }),
  });
  return (
    <StoryProviders>
      <div
        style={{
          display: "flex",
          gap: "var(--space-2)",
          alignItems: "center",
        }}
      >
        <TimelineActions
          activity={activity}
          entityType={contact ? "contact" : "deal"}
          entityId={contact ? "p1" : "d1"}
          contactId="p1"
        />
      </div>
    </StoryProviders>
  );
}

const meta: Meta<typeof Frame> = {
  title: "Records/Record 360/Timeline actions",
  component: Frame,
};
export default meta;

type Story = StoryObj<typeof Frame>;

/** Hand-logged mail: the per-message visibility dialog. */
export const HandLogged: Story = { args: { activity: BASE } };

/** Captured mail: the thread decision, with the reason it is held. */
export const CapturedThread: Story = { args: { activity: CAPTURED } };

/** On a contact's timeline, a held mail also leads to the held list for that contact. */
export const HeldFromContact: Story = {
  args: { activity: CAPTURED, contact: true },
};

/** Outside the audience: the row keeps its verbs and loses the control. */
export const Withheld: Story = { args: { activity: WITHHELD } };

/** A logged call: the per-row visibility dialog, open. */
export const AudienceOpen: Story = {
  args: {
    activity: { ...BASE, kind: "call", subject: "Rückfragen zum Angebot" },
  },
  play: async ({ canvasElement }) => {
    // state: the dialog opens only from the row's menu.
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: "More actions for Rückfragen zum Angebot",
      }),
    );
    await userEvent.click(
      await screen.findByRole("button", { name: en["compose.audience"] }),
    );
    await screen.findByRole("dialog", {
      name: en["activity.audience.callTitle"],
    });
  },
};

/** A captured chat message: the thread dialog, saying it changes the whole conversation. */
export const ChatThreadAudienceOpen: Story = {
  args: {
    activity: {
      ...BASE,
      kind: "message",
      channel_provider: "whatsapp",
      captured_by: "connector:whatsapp:u1",
      thread_key: "chat:abc",
      mailbox_imported: true,
      thread_audience_yours: true,
    },
  },
  play: async ({ canvasElement }) => {
    // state: the dialog opens only from the row's menu.
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: "More actions for Angebot Q4 — Rückfragen",
      }),
    );
    await userEvent.click(
      await screen.findByRole("button", { name: en["compose.threadAudience"] }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: en["compose.threadAudienceTitle"],
    });
    await within(dialog).findByText(en["compose.threadAudienceNote"]);
  },
};

/** Captured mail on a deal's timeline, marked not about it: the mark, and "About this deal" in the menu. */
export const NotAboutThisDeal: Story = {
  args: {
    activity: {
      ...CAPTURED,
      subject: "Rechnungslauf Oktober",
      links: [
        {
          entity_type: "deal",
          entity_id: "d1",
          deal_relevance: "unrelated",
          relevance_source: "human",
        },
      ],
    },
  },
  play: async ({ canvasElement }) => {
    // state: the menu opens only from the row's own button.
    await within(canvasElement).findByText(en["dealDecline.action"]);
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: "More actions for Rechnungslauf Oktober",
      }),
    );
    await screen.findByRole("button", { name: en["dealRelevance.about"] });
  },
};
export const NotAboutThisDealDark: Story = {
  ...NotAboutThisDeal,
  globals: { theme: "dark" },
};

/** A row an extension filed on the deal, which this reader may not change: the badge alone, with no Undo. */
export const FiledHereNotYours: Story = {
  args: {
    activity: {
      ...CAPTURED,
      subject: "Rechnungslauf Oktober",
      writable: false,
      links: [
        {
          entity_type: "deal",
          entity_id: "d1",
          filed_by: { actor: "deal-rules", hook: "deal", reason: "stale" },
        },
      ],
    },
  },
};

export const InvitationPending: Story = {
  args: {
    activity: {
      ...BASE,
      kind: "meeting",
      meeting_status: "booked",
      invitation_status: "pending",
    },
  },
};
export const InvitationConfirmed: Story = {
  args: {
    activity: {
      ...BASE,
      kind: "meeting",
      meeting_status: "booked",
      invitation_status: "confirmed",
    },
  },
};
export const InvitationNeedsAttention: Story = {
  args: {
    activity: {
      ...BASE,
      kind: "meeting",
      meeting_status: "booked",
      invitation_status: "needs_attention",
    },
  },
};
export const InvitationPendingDark: Story = {
  ...InvitationPending,
  globals: { theme: "dark" },
};
export const InvitationConfirmedDark: Story = {
  ...InvitationConfirmed,
  globals: { theme: "dark" },
};
export const InvitationNeedsAttentionDark: Story = {
  ...InvitationNeedsAttention,
  globals: { theme: "dark" },
};

export const OpenTask: Story = {
  args: { activity: { ...BASE, kind: "task", is_done: false } },
};
export const CompletedTask: Story = {
  args: { activity: { ...BASE, kind: "task", is_done: true } },
};
export const OpenTaskDark: Story = { ...OpenTask, globals: { theme: "dark" } };

export const CompletedTaskDark: Story = {
  ...CompletedTask,
  globals: { theme: "dark" },
};

// A hand-logged note, with the server's per-row archive answer.
const NOTE: Activity = {
  ...BASE,
  id: "44444444-4444-4444-8444-444444444444",
  kind: "note",
  direction: undefined,
  subject: "Spoke on LinkedIn",
  archivable: true,
};

const openArchive =
  (confirm: boolean): Story["play"] =>
  async ({ canvasElement }) => {
    // state: the menu and the confirm open only from the row's own buttons.
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: "More actions for Spoke on LinkedIn",
      }),
    );
    const archive = await screen.findByRole("button", { name: "Archive" });
    if (confirm) {
      await userEvent.click(archive);
      await screen.findByRole("dialog");
    }
  };

/** The author's own note: Archive is offered in the menu. */
export const ArchiveOffered: Story = {
  args: { activity: NOTE },
  play: openArchive(false),
};
/** A note the reader did not write: Archive is disabled with the reason. */
export const ArchiveRefused: Story = {
  args: { activity: { ...NOTE, archivable: false } },
  play: openArchive(false),
};
/** The confirm step before anything leaves the History. */
export const ArchiveConfirm: Story = {
  args: { activity: NOTE },
  play: openArchive(true),
};
export const ArchiveOfferedDark: Story = {
  ...ArchiveOffered,
  globals: { theme: "dark" },
};
export const ArchiveRefusedDark: Story = {
  ...ArchiveRefused,
  globals: { theme: "dark" },
};
export const ArchiveConfirmDark: Story = {
  ...ArchiveConfirm,
  globals: { theme: "dark" },
};
