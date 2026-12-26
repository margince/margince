// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { History } from "../../design-system/icons";
import { ServiceList, ServiceRow } from "../../design-system/servicerow";
import { StoryProviders } from "../../testing/story-utils";
import { usePastEmail } from "./connection-past-email";
import "./connectors.css";

const meta: Meta = { title: "Settings/You/Connections/Past email" };
export default meta;
type Story = StoryObj;
type Connection = components["schemas"]["CaptureConnection"];

const mail: Connection = {
  id: "demo-mailbox",
  provider: "gmail",
  status: "connected",
  scopes: [],
  can_backfill: true,
  last_synced_at: "2026-08-24T12:00:00Z",
  last_success_at: "2026-08-24T12:00:00Z",
  last_sync_error_class: null,
  backfill: { state: "done", window: "3m" },
};

function PastEmailRow({ connection }: Readonly<{ connection: Connection }>) {
  const { name, status, action, body } = usePastEmail({
    mail: connection,
    heldWindow: null,
    onImport: () => undefined,
  });
  return (
    <ServiceList label="Mailbox services">
      <ServiceRow
        icon={History}
        name={name}
        caption="Mail from before you connected"
        status={status}
        action={action}
      >
        {body}
      </ServiceRow>
    </ServiceList>
  );
}

function row(connection: Connection) {
  return () => (
    <StoryProviders>
      <PastEmailRow connection={connection} />
    </StoryProviders>
  );
}

// No sync and no recovery read these dates.
export const MailMissing: Story = {
  render: row({
    ...mail,
    unread_period: {
      from: "2026-08-01T09:00:00Z",
      to: "2026-08-14T09:06:00Z",
      recovering: false,
    },
  }),
};

// The sync that left the mail unread queued a recovery over those dates.
export const RecoveringMail: Story = {
  render: row({
    ...mail,
    unread_period: {
      from: "2026-08-01T09:00:00Z",
      to: "2026-08-14T09:06:00Z",
      recovering: true,
    },
  }),
};
