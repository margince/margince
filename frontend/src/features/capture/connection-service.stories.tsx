// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { StoryProviders } from "../../testing/story-utils";
import { AccountServices } from "./connection-service";

const meta: Meta = { title: "Settings/You/Connections/Sync evidence" };
export default meta;
type Story = StoryObj;
type Connection = components["schemas"]["CaptureConnection"];

const mail: Connection = {
  id: "demo-mailbox",
  provider: "imap",
  status: "connected",
  scopes: [],
  can_backfill: false,
  last_synced_at: "2026-08-24T12:00:00Z",
  last_success_at: "2026-08-23T12:00:00Z",
  last_sync_error_class: "unreachable",
};

function services(connection: Connection) {
  return () => (
    <StoryProviders>
      <AccountServices
        account={{
          key: "imap",
          id: connection.id,
          mail: connection,
          calendar: null,
          notes: null,
        }}
        vendor={null}
        label="Mailbox services"
        heldWindow={null}
        connectPendingFor={undefined}
        onConnect={() => undefined}
        onImport={() => undefined}
        onStopNotes={() => undefined}
      />
    </StoryProviders>
  );
}

export const FailedAttemptAfterSuccess: Story = { render: services(mail) };
export const AttemptWithoutSuccess: Story = {
  render: services({ ...mail, last_success_at: null }),
};

export const SuccessTimeNotSupplied: Story = {
  render: services({ ...mail, last_success_at: undefined }),
};

// A sync succeeded and the import is done, yet a lost cursor left mail unread.
export const ImportDoneWithMailUnread: Story = {
  render: services({
    ...mail,
    provider: "gmail",
    can_backfill: true,
    last_success_at: "2026-08-24T12:00:00Z",
    last_sync_error_class: null,
    backfill: { state: "done", window: "3m" },
    unread_period: {
      from: "2026-08-01T09:00:00Z",
      to: "2026-08-14T09:06:00Z",
      recovering: false,
    },
  }),
};

// The sync that left the mail unread queued a recovery over those dates.
export const RecoveringUnreadMail: Story = {
  render: services({
    ...mail,
    provider: "gmail",
    can_backfill: true,
    last_success_at: "2026-08-24T12:00:00Z",
    last_sync_error_class: null,
    backfill: { state: "done", window: "3m" },
    unread_period: {
      from: "2026-08-01T09:00:00Z",
      to: "2026-08-14T09:06:00Z",
      recovering: true,
    },
  }),
};
