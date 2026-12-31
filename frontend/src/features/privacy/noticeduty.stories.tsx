// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import type { WorklistItem } from "../../lib/worklisttypes";
import { mailPreview } from "../../testing/controllermail.fixtures";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { NoticeDuty } from "./noticeduty";

// The privacy-notice duty on the worklist's pane: what the duty is, what its
// deadline rests on, and the three ways to discharge it.

const CONTACT = "01a05500-0000-7000-8000-0000000000aa";

const IMPORTED: WorklistItem = {
  occurred_precision: "instant",
  id: "01a05500-0000-7000-8000-0000000000cc",
  source: "notice_case",
  category: "system",
  level: 2,
  consequence: "legal_deadline_missed",
  because: [],
  actions: ["open"],
  kind: "art14",
  due_at: "2026-02-03T09:00:00Z",
  owner: { kind: "user", id: "u-1", label: "Anna Weber" },
  acquisition: {
    kind: "purchased_or_imported",
    occurred_at: "2026-01-03T09:00:00Z",
    captured_at: "2026-01-04T09:00:00Z",
    captured_by: "human:u-1",
    captured_by_name: "Anna Weber",
  },
  subject: { type: "contact", id: CONTACT, label: "Steve Leichsenring" },
};

// The door recorded no date, and a connector rather than a colleague wrote it.
const UNDATED: WorklistItem = {
  ...IMPORTED,
  owner: { kind: "unassigned" },
  acquisition: {
    kind: "mailbox_history",
    occurred_at: null,
    captured_at: "2026-01-04T09:00:00Z",
    captured_by: "connector:gmail",
    captured_by_name: null,
  },
};

const UNEVIDENCED: WorklistItem = { ...IMPORTED, acquisition: null };

function duty(item: WorklistItem) {
  return () => {
    stubWithSession(
      {
        [`GET /privacy/notice-case-reviews/${item.id}`]: () =>
          jsonResponse({
            id: item.id,
            contact_id: CONTACT,
            contact_name: "Steve Leichsenring",
            rule: item.kind,
            due_at: item.due_at,
            state: "open",
            attempts: 0,
            created_at: "2026-01-04T09:00:00Z",
            acquisition: item.acquisition,
          }),
        [`GET /contacts/${CONTACT}/consent/mail-preview`]: () =>
          jsonResponse(
            mailPreview("privacy_notice", "de", {
              to_address: "steve@kps.test",
            }),
          ),
      },
      { contact: ["read", "update"], privacy_request: ["read", "update"] },
    );
    return (
      <StoryProviders>
        <NoticeDuty item={item} contactId={CONTACT} />
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof NoticeDuty> = {
  title: "Records/Worklist/Privacy notice duty",
  component: NoticeDuty,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof NoticeDuty>;

export const Imported: Story = { render: duty(IMPORTED) };

export const DateUnknown: Story = { render: duty(UNDATED) };

/** No evidence row: the pane says so instead of presenting a bare deadline. */
export const NoEvidence: Story = { render: duty(UNEVIDENCED) };

export const ImportedPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: duty(IMPORTED),
};

export const ImportedDark: Story = {
  globals: { theme: "dark" },
  render: duty(IMPORTED),
};

/** Send privacy notice opens the mail first; nothing is sent until its confirm. */
export const NoticePreview: Story = {
  render: duty(IMPORTED),
  play: async ({ canvasElement }) => {
    // state: the preview opens only on a press of Send notice.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: englishCopy["noticeDuty.sendNotice"],
      }),
    );
    await within(canvasElement.ownerDocument.body).findByText("steve@kps.test");
  },
};

export const NoticePreviewPhone: Story = {
  ...NoticePreview,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const DirectCase: Story = {
  render: () => {
    stubWithSession(
      {
        [`GET /privacy/notice-case-reviews/${IMPORTED.id}`]: () =>
          jsonResponse({
            id: IMPORTED.id,
            contact_id: CONTACT,
            contact_name: "Steve Leichsenring",
            rule: "art14",
            due_at: IMPORTED.due_at,
            state: "open",
            attempts: 0,
            created_at: "2026-01-04T09:00:00Z",
            acquisition: IMPORTED.acquisition,
          }),
      },
      { privacy_request: ["read", "update"], contact: ["read", "update"] },
    );
    return (
      <StoryProviders>
        <NoticeDuty caseId={IMPORTED.id} />
      </StoryProviders>
    );
  },
};
