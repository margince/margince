// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { OpenSourceProvider } from "../lib/opensource";
import { StoryProviders } from "../testing/story-utils";
import { NoticeRow } from "./notificationrow";
import {
  AGENT_ORIGIN,
  hoursAgo,
  notice,
  stageMoveNotice,
} from "./notifications.storykit";

const DEAL = "22222222-2222-4222-8222-222222222222";

const meta: Meta<typeof NoticeRow> = {
  title: "Shell/Notification row",
  component: NoticeRow,
  decorators: [
    (Story) => (
      <StoryProviders>
        <OpenSourceProvider openSource={() => undefined}>
          <div style={{ maxWidth: 380 }}>
            <ul className="notifbell-list">
              <Story />
            </ul>
          </div>
        </OpenSourceProvider>
      </StoryProviders>
    ),
  ],
  args: {
    notice: notice("notice-1", "A lead is past its deadline", {
      body: "Nobody has answered Anna Weber since Monday.",
      target: { type: "lead", id: "11111111-1111-4111-8111-111111111111" },
    }),
    onSettle: () => undefined,
    onActivate: () => undefined,
    settling: false,
    now: new Date(),
  },
};
export default meta;
type Story = StoryObj<typeof NoticeRow>;

export const Unread: Story = {};
export const UnreadDark: Story = { globals: { theme: "dark" } };
export const Settling: Story = { args: { settling: true } };

const WEBSITE_LEAD = {
  kind: "website_lead",
  body: "Phone: +49 40 5550 100\nHow much is a seat for ten colleagues?",
  target: {
    type: "lead",
    id: "11111111-1111-4111-8111-111111111111",
  },
} as const;

/** A website lead still waiting: open it first, hand it on second. */
export const WebsiteLead: Story = {
  args: {
    notice: notice("notice-1", "New lead from Contact form: Jonas Weber", {
      ...WEBSITE_LEAD,
      assignable: true,
    }),
  },
};
export const WebsiteLeadDark: Story = {
  ...WebsiteLead,
  globals: { theme: "dark" },
};

/** Read, but nobody has the lead yet, so both choices stay. */
export const WebsiteLeadLookedAt: Story = {
  args: {
    notice: notice("notice-1", "New lead from Contact form: Jonas Weber", {
      ...WEBSITE_LEAD,
      assignable: true,
      counted: false,
      read_at: hoursAgo(0.5),
    }),
  },
};

/** Once somebody has the lead, the line names them and asks for nothing. */
export const WebsiteLeadTaken: Story = {
  args: {
    notice: notice("notice-1", "Rita Reader has this lead now: Jonas Weber", {
      ...WEBSITE_LEAD,
      read_at: hoursAgo(0.5),
    }),
  },
};

export const Read: Story = {
  args: {
    notice: notice("notice-1", "A lead is past its deadline", {
      created_at: hoursAgo(50),
      read_at: hoursAgo(49),
      target: { type: "lead", id: "11111111-1111-4111-8111-111111111111" },
    }),
  },
};

// Unread but of a class the reader turned off: no dot, still settleable.
export const Muted: Story = {
  args: {
    notice: notice("notice-1", "A colleague pointed you to a reply", {
      kind: "coach_nudge",
      counted: false,
    }),
  },
};

export const SettleRefused: Story = {
  args: { settleError: new Error("refused") },
};

const longBody = Array.from(
  { length: 30 },
  (_, index) =>
    `Step ${index + 1} of the nightly import read the supplier file again and found the same rows.`,
)
  .join(" ")
  .slice(0, 1800);

export const LongSubjectAndBody: Story = {
  args: {
    notice: notice(
      "notice-1",
      "The nightly supplier import for the Hamburg, Munich and Vienna offices stopped before it reached the last file of the week",
      { kind: "data_task_failed", body: longBody },
    ),
  },
};

export const UnbreakableToken: Story = {
  args: {
    notice: notice(
      "notice-1",
      "Mailbox procurement-and-vendor-relations-team-hamburg@enterprise-customer.example stopped answering",
      {
        kind: "capture_backlog_stalled",
        body: "https://enterprise-customer.example/a/very/long/path/that/never/breaks/on/its/own/and/must/wrap/anywhere",
      },
    ),
  },
};

export const AgentAuthored: Story = {
  args: {
    notice: notice("notice-1", "A draft is ready for you", {
      kind: "buyer_activity",
      body: "Written against the last three replies on this deal.",
      target: { type: "deal", id: DEAL },
      origin: AGENT_ORIGIN,
    }),
  },
};

export const AgentAuthoredDark: Story = {
  ...AgentAuthored,
  globals: { theme: "dark" },
};

export const Failed: Story = {
  args: {
    notice: notice("notice-1", "Background correction stopped", {
      kind: "data_task_failed",
      body: "It stopped after 5 failed attempts in a row.",
      target: { type: "data_task", id: "66666666-6666-4666-8666-666666666666" },
    }),
  },
};

export const FailedDark: Story = { ...Failed, globals: { theme: "dark" } };

export const StageMove: Story = {
  args: {
    notice: stageMoveNotice(
      "notice-1",
      {
        deal: "Northwind rollout",
        from: "Proposal",
        to: "Negotiation",
        by: "Lena Brandt",
      },
      { target: { type: "deal", id: DEAL } },
    ),
  },
};

const privacyNotice = notice("privacy-review", "Manual privacy review needed", {
  kind: "privacy_review_required",
  body: "This retained note may mention an erased contact. Review the possible match manually; its text was kept.",
  target: { type: "activity", id: "11111111-1111-4111-8111-111111111111" },
});

export const RetainedNote: Story = { args: { notice: privacyNotice } };
export const RetainedNoteDark: Story = {
  ...RetainedNote,
  globals: { theme: "dark" },
};
export const UploadedFile: Story = {
  args: {
    notice: {
      ...privacyNotice,
      body: "An uploaded document may mention an erased contact. Keep the file and open its original to review the text.",
      target: {
        type: "knowledge_document",
        id: "22222222-2222-4222-8222-222222222222",
      },
    },
  },
};
export const OwnSignature: Story = {
  args: {
    notice: {
      ...privacyNotice,
      body: "An email signature may mention an erased contact. Review the signature before deciding what to remove.",
      target: {
        type: "email_signature",
        id: "33333333-3333-4333-8333-333333333333",
      },
    },
  },
};
