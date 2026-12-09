// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { BusinessAccountsPanel } from "./connectors.business";

const meta: Meta<typeof BusinessAccountsPanel> = {
  title: "Settings/Data/Integrations/Zalo account row",
  component: BusinessAccountsPanel,
};
export default meta;
type Story = StoryObj<typeof BusinessAccountsPanel>;

const team = { id: "018f3a1b-0000-7000-8000-0000000000e1", name: "Sales desk" };
const hours = (count: number) =>
  new Date(Date.now() + count * 3_600_000).toISOString();

// Times are relative to now, so "renews in" keeps reading as hours ahead.
const connected = {
  id: "oa-live",
  oaId: "9990001",
  appId: "1",
  displayName: "Customer desk",
  status: "connected",
  captureEnabled: true,
  readerTeamId: team.id,
  mailVisibility: "held",
  lastReceivedAt: hours(-1),
  lastProcessedAt: hours(-1),
  tokenExpiresAt: hours(18),
  tokenRenewsAt: hours(12),
  lastRenewedAt: hours(-7),
};

function zaloCard(accounts: readonly object[]) {
  stubWithSession(
    {
      "GET /teams": () => jsonResponse({ data: [team], page: {} }),
      "GET /channel-connections/zalo-oa": () =>
        jsonResponse({ data: accounts }),
    },
    { channel_connection: ["read", "create", "update", "delete"] },
  );
  return (
    <StoryProviders>
      <BusinessAccountsPanel provider="zalo-oa" />
    </StoryProviders>
  );
}

// A connected OA says when its token renews and when it was last renewed.
export const RenewsIn: Story = { render: () => zaloCard([connected]) };

export const RenewsInDark: Story = {
  ...RenewsIn,
  globals: { theme: "dark" },
};

// Zalo refused the refresh token on one OA, which now needs new credentials.
// On the others Zalo did not answer the last renewal, or asked to wait.
export const RenewalRefused: Story = {
  render: () =>
    zaloCard([
      {
        ...connected,
        status: "reauth_required",
        tokenRenewalRefusal: "grant_refused",
        tokenRenewsAt: hours(-1),
      },
      {
        ...connected,
        id: "oa-quiet",
        displayName: "Branch desk",
        tokenRenewalRefusal: "unreachable",
        tokenRenewsAt: hours(-1),
      },
      {
        ...connected,
        id: "oa-busy",
        displayName: "Online shop",
        tokenRenewalRefusal: "rate_limited",
        tokenRenewsAt: hours(-1),
      },
    ]),
};

export const RenewalRefusedDark: Story = {
  ...RenewalRefused,
  globals: { theme: "dark" },
};

// Two batches of colleague forwards wait for an answer, and one was never
// asked about before Zalo's reply window closed.
export const ColleagueBatches: Story = {
  render: () =>
    zaloCard([
      { ...connected, heldColleagueBatches: 2, expiredColleagueBatches: 1 },
    ]),
};

export const ColleagueBatchesDark: Story = {
  ...ColleagueBatches,
  globals: { theme: "dark" },
};
