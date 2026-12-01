// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ComposeWindow } from "./composewindow";

const MESSAGES: components["schemas"]["Activity"][] = [
  "Delivery window",
  "Re: Pricing proposal",
].map((subject, index) => ({
  offers_email: false,
  id: `message-${index}`,
  kind: "email",
  subject,
  body: "Hello Ada,\n\nWe can deliver the first phase in September. The second phase depends on your team's availability.\n\nPlease confirm which week works for you.\n\nBest regards,\nSam",
  direction: index === 0 ? "inbound" : "outbound",
  thread_key: "delivery",
  occurred_at: "2026-09-01T09:00:00Z",
  occurred_precision: "instant",
  created_at: "2026-09-01T09:00:00Z",
  updated_at: "2026-09-01T09:00:00Z",
  source: "manual",
  captured_by: "human:u1",
  is_done: false,
  content_state: "available",
  email_summary: {
    activity_id: `message-${index}`,
    subject,
    preview: "We can deliver the first phase in September…",
    direction: index === 0 ? "inbound" : "outbound",
    occurred_at: "2026-09-01T09:00:00Z",
    occurred_precision: "instant" as const,
    counterparty: "Ada Sommer",
    display_status: "team",
    move: "needs_reply",
    attachment_count: 0,
    version: 1,
  },
}));

const meta: Meta = {
  title: "Patterns/Compose mail/Conversation",
  excludeStories: ["selectedReplyRoutes"],
};
export default meta;
export function selectedReplyRoutes() {
  return {
    "GET /me": meRoute({}),
    "GET /activities": () =>
      jsonResponse({ data: MESSAGES, page: { has_more: false } }),
    "GET /activities/message-0": () => jsonResponse(MESSAGES[0]),
    "GET /activities/message-1": () => jsonResponse(MESSAGES[1]),
    "GET /activities/message-0/reply-recipient": () =>
      jsonResponse({ address: "ada@example.test", mailbox_user_ids: [] }),
    "GET /activities/message-1/reply-recipient": () =>
      jsonResponse({ address: "ada@example.test", mailbox_user_ids: [] }),
  };
}

function SelectedReplyComposer() {
  return (
    <StoryProviders>
      <ComposeWindow
        activityId="message-0"
        entityType="contact"
        entityId="ada"
        open
        onClose={() => {}}
      />
    </StoryProviders>
  );
}

export const SelectedReply: StoryObj = {
  render: () => {
    installFetchStub(selectedReplyRoutes());
    return <SelectedReplyComposer />;
  },
};

// A long draft keeps room for writing while the thread and send controls stay available.
export const DraftedBesideThread: StoryObj = {
  render: () => {
    installFetchStub({
      ...selectedReplyRoutes(),
      // The composer keeps the draft as the reader writes; the server answers
      // with the draft it stored, so the composer reads its own words back.
      "PUT /mail-drafts": (body) =>
        jsonResponse({
          ...(typeof body === "object" && body !== null ? body : {}),
          id: "md-1",
          version: 1,
          agent_drafted: true,
          created_at: "2026-09-01T10:00:00Z",
          updated_at: "2026-09-01T10:00:00Z",
        }),
      "POST /activities/message-0/draft-email": () =>
        jsonResponse({
          subject: "Re: Delivery window",
          body: [
            "Hi Ada,",
            "The week of 14 September works for us. We can start with the planning session on Monday and review the first delivery together on Friday.",
            "For the planning session, please bring the current requirements and a list of reviewers. We will bring the delivery plan and a first estimate for each phase.",
            "Before we confirm the second phase, we should agree on the review dates and who can approve any changes to the scope.",
            "Could you confirm whether Monday morning suits your team?",
          ].join("\n\n"),
          to: ["ada@example.test"],
          ai_generated: true,
          ai_disclosure: "Drafted with AI assistance. Review before sending.",
          voice_profile_version: null,
          draft_ref: null,
        }),
    });
    return <SelectedReplyComposer />;
  },
  play: async () => {
    // browser: layout, the body keeps its height and no control leaves the window beside the AI band
    const frame = await screen.findByRole("dialog");
    const dialog = within(frame);
    await userEvent.click(
      await dialog.findByRole("button", { name: "Draft reply" }),
    );
    await dialog.findByText(englishCopy["compose.aiDisclosureTitle"]);
    const editor = dialog.getByRole("textbox", { name: "Body" });
    editor.scrollIntoView({ block: "nearest" });
    const body = editor.getBoundingClientRect();
    const send = dialog
      .getByRole("button", { name: "Send" })
      .getBoundingClientRect();
    // The AI band carries its verbs on a row of their own below the notice.
    await expect(body.height).toBeGreaterThanOrEqual(
      window.innerHeight <= 512
        ? 60
        : Number.parseFloat(getComputedStyle(editor).lineHeight) * 8,
    );
    await expect(body.top).toBeGreaterThanOrEqual(0);
    const toolbar = dialog
      .getByRole("toolbar", { name: "Body" })
      .getBoundingClientRect();
    await expect(body.bottom).toBeLessThanOrEqual(toolbar.top);
    // The window clips what passes its edge, so a page scroll check cannot see
    // a foot control pushed out of it.
    const edge = frame.getBoundingClientRect();
    const marks = [
      toolbar,
      dialog.getByRole("button", { name: "Attach" }).getBoundingClientRect(),
    ];
    const sending = [
      send,
      dialog
        .getByRole("button", { name: englishCopy["compose.sendOptions"] })
        .getBoundingClientRect(),
    ];
    for (const control of [...marks, ...sending]) {
      await expect(control.right).toBeLessThanOrEqual(edge.right);
      await expect(control.bottom).toBeLessThanOrEqual(window.innerHeight);
    }
    for (const mark of marks) {
      for (const sendControl of sending) {
        const apart =
          mark.right <= sendControl.left ||
          sendControl.right <= mark.left ||
          mark.bottom <= sendControl.top ||
          sendControl.bottom <= mark.top;
        await expect(apart).toBe(true);
      }
    }
    await expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(
      window.innerWidth,
    );
  },
};

export const DraftedBesideThreadDark: StoryObj = {
  ...DraftedBesideThread,
  globals: { theme: "dark" },
};

export const DraftedOnPhone: StoryObj = {
  ...DraftedBesideThread,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const DraftedOnLandscapePhone: StoryObj = {
  ...DraftedBesideThread,
  globals: { viewport: { value: "phoneOnItsSide" } },
  tags: ["uat-phone-on-its-side"],
};
