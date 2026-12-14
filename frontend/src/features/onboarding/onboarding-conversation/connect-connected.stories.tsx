// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../../api/schema";
import type { ConnectionAccount } from "../../../format/connectorprovider";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { ConnectedStep } from "./connect-connected";
import "./conversation.css";

// The connect step once a mailbox is live: the account, who may read its mail,
// how far back to import, and the way on. Only a Google or Microsoft mailbox
// can be read backward, so an IMAP mailbox has no import panel.

type CaptureConnection = components["schemas"]["CaptureConnection"];

const GMAIL: CaptureConnection = {
  id: "gmail",
  provider: "gmail",
  can_backfill: true,
  status: "connected",
  scopes: ["read", "https://www.googleapis.com/auth/gmail.send"],
  account_label: "anna@example.org",
  backfill: { state: "none" },
};

const GCAL: CaptureConnection = {
  id: "gcal",
  provider: "gcal",
  can_backfill: false,
  status: "connected",
  scopes: ["https://www.googleapis.com/auth/calendar.events"],
  account_label: "anna@example.org",
};

const IMAP: CaptureConnection = {
  id: "imap",
  provider: "imap",
  can_backfill: false,
  status: "connected",
  scopes: ["read"],
  account_label: "anna@mail.example.org",
};

const GOOGLE: ConnectionAccount = {
  key: "google",
  id: "anna@example.org",
  mail: GMAIL,
  calendar: GCAL,
  notes: null,
};

function step(
  account: ConnectionAccount,
  mailbox: CaptureConnection,
  finishFailed = false,
) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ channel_connection: ["read", "create"] }),
      "GET /connectors": () =>
        jsonResponse({
          data: [account.mail, account.calendar].filter(Boolean),
          providers: [],
        }),
      "POST /connectors/gmail/backfill/preview": () =>
        jsonResponse({
          window: "6m",
          estimated_messages: 900,
          computed_at: "2026-07-31T10:00:00Z",
        }),
    });
    return (
      <StoryProviders>
        <ConnectedStep
          account={account}
          mailbox={mailbox}
          also={null}
          finishing={false}
          finishFailed={finishFailed}
          onFinish={() => {}}
        />
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof ConnectedStep> = {
  title: "Onboarding/Conversation/Connected step",
  component: ConnectedStep,
};
export default meta;
type Story = StoryObj<typeof ConnectedStep>;

export const GoogleMailbox: Story = { render: step(GOOGLE, GMAIL) };

export const GoogleMailboxDark: Story = {
  ...GoogleMailbox,
  globals: { theme: "dark" },
};

// Mail without its calendar: the caption says the checklist will ask for it.
export const MailOnly: Story = {
  render: step({ ...GOOGLE, calendar: null }, GMAIL),
};

export const ImapMailbox: Story = {
  render: step(
    {
      key: "imap",
      id: "anna@mail.example.org",
      mail: IMAP,
      calendar: null,
      notes: null,
    },
    IMAP,
  ),
};

// The finish could not be saved; the step says so where the caption stands.
export const FinishFailed: Story = { render: step(GOOGLE, GMAIL, true) };
