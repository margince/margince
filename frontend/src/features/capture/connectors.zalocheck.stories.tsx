// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import type { BusinessAccount } from "./connectors.businessapi";
import { ZaloCheckDialog } from "./connectors.zalocheck";

const meta: Meta<typeof ZaloCheckDialog> = {
  title: "Settings/Data/Integrations/Zalo check setup",
  component: ZaloCheckDialog,
};
export default meta;
type Story = StoryObj<typeof ZaloCheckDialog>;

const account: BusinessAccount = {
  id: "oa-live",
  name: "Customer desk",
  status: "connected",
  captureEnabled: true,
};

function check(answer: () => Response) {
  stubWithSession(
    {
      "POST /channel-connections/zalo-oa/oa-live/setup": answer,
      "GET /channel-connections/zalo-oa": () => jsonResponse({ data: [] }),
    },
    { channel_connection: ["read", "update"] },
  );
  return (
    <StoryProviders>
      <ZaloCheckDialog account={account} onClose={() => undefined} />
    </StoryProviders>
  );
}

// Zalo renewed the tokens and they open this Official Account.
export const Confirmed: Story = {
  render: () =>
    check(() =>
      jsonResponse({
        oaId: "9990001",
        oaName: "Customer desk",
        tokenExpiresAt: "2026-11-02T10:00:00Z",
        renewed: true,
      }),
    ),
};

export const ConfirmedDark: Story = {
  ...Confirmed,
  globals: { theme: "dark" },
};

// The pair was renewed minutes ago, so the check read the OA with it.
export const Fresh: Story = {
  render: () =>
    check(() =>
      jsonResponse({
        oaId: "9990001",
        oaName: "Customer desk",
        tokenExpiresAt: "2026-11-02T10:00:00Z",
        renewed: false,
      }),
    ),
};

export const FreshDark: Story = {
  ...Fresh,
  globals: { theme: "dark" },
};

// Zalo refused the refresh token, and the account now needs new credentials.
export const Refused: Story = {
  render: () =>
    check(() =>
      jsonResponse(
        {
          status: 422,
          code: "zalo_check_needs_credentials",
          title: "Unprocessable Entity",
          detail: "Zalo no longer renews this account's tokens.",
        },
        422,
      ),
    ),
};

export const RefusedDark: Story = {
  ...Refused,
  globals: { theme: "dark" },
};
