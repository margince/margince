// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { en } from "../../i18n/en";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { BusinessAccountsPanel } from "./connectors.business";

const meta: Meta<typeof BusinessAccountsPanel> = {
  title: "Settings/Data/Integrations/Business account row",
  component: BusinessAccountsPanel,
};
export default meta;
type Story = StoryObj<typeof BusinessAccountsPanel>;

const team = "018f3a1b-0000-7000-8000-0000000000e1";
const received = {
  status: "connected",
  captureEnabled: true,
  readerTeamId: team,
  mailVisibility: "held",
  lastReceivedAt: "2026-03-04T09:00:00Z",
  lastProcessedAt: "2026-03-04T09:00:05Z",
};

// Two numbers need new credentials and one works. Each broken row leads with
// Replace credentials; only the first draws it as the panel's primary fix.
export const CredentialsFirst: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /teams": () =>
          jsonResponse({ data: [{ id: team, name: "Sales desk" }], page: {} }),
        "GET /channel-connections/whatsapp": () =>
          jsonResponse({
            data: [
              {
                ...received,
                id: "wa-refused",
                displayPhoneNumber: "+49 170 1234567",
                status: "reauth_required",
              },
              {
                ...received,
                id: "wa-auth",
                displayPhoneNumber: "+49 170 2345678",
                lastErrorClass: "auth",
              },
              {
                ...received,
                id: "wa-working",
                displayPhoneNumber: "+49 170 3456789",
              },
            ],
          }),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the rows show only once the mocked numbers load
    const fixes = await within(canvasElement).findAllByRole("button", {
      name: en["connectors.business.replaceCredentials"],
    });
    await expect(fixes).toHaveLength(2);
  },
};

export const CredentialsFirstDark: Story = {
  ...CredentialsFirst,
  globals: { theme: "dark" },
};
