// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../testing/story-utils";
import { ChannelPanel } from "./channelpanel";

const meta: Meta<typeof ChannelPanel> = {
  title: "Records/Deal 360/Team chat",
  component: ChannelPanel,
};
export default meta;
type Story = StoryObj<typeof ChannelPanel>;

const DEAL_ID = "018f3a1b-0000-7000-8000-00000000c001";

const link = {
  id: "018f3a1b-0000-7000-8000-00000000c101",
  provider: "dispact",
  channel_slug: "deal-acme-renewal",
  channel_name: "Acme renewal",
  channel_url: "https://chat.example.com/acme/channels/deal-acme-renewal",
  verbosity: "important",
  status: "active",
  native_identity: true,
  deal_id: DEAL_ID,
  created_at: "2026-11-02T09:00:00Z",
};

// One story per state the read can answer, each for a reader who may edit.
function stateStory(answer: unknown, canEdit = true) {
  return () => {
    installFetchStub({
      [`GET /channel-links/deal/${DEAL_ID}`]: () => jsonResponse(answer),
      // The unlinked card names the service a new channel would be made in.
      "GET /messenger/service": () => jsonResponse({ providers: ["dispact"] }),
    });
    return (
      <StoryProviders>
        <ChannelPanel recordType="deal" recordId={DEAL_ID} canEdit={canEdit} />
      </StoryProviders>
    );
  };
}

export const NoBotConnected: Story = { render: stateStory({ state: "off" }) };

export const NoBotConnectedDark: Story = {
  globals: { theme: "dark" },
  render: stateStory({ state: "off" }),
};

export const NoChannelYet: Story = { render: stateStory({ state: "none" }) };

export const Linked: Story = {
  render: stateStory({ state: "linked", link }),
};

export const LinkedReadOnly: Story = {
  render: stateStory({ state: "linked", link }, false),
};

export const Paused: Story = {
  render: stateStory({
    state: "paused",
    link: { ...link, status: "channel_gone" },
  }),
};

export const NeedsConfirmation: Story = {
  render: stateStory({
    state: "linked",
    link: { ...link, native_identity: false },
  }),
};

export const LinkedDark: Story = {
  globals: { theme: "dark" },
  render: stateStory({ state: "linked", link }),
};

const endedSync = {
  provider: "slack",
  ended_at: "2026-06-02T10:00:00Z",
  read_through: "2026-06-02T09:40:00Z",
  last_posted_at: "2026-06-02T09:30:00Z",
  retained_messages: 2,
  confirmed_redactions: 1,
  unverified_withdrawals: 1,
  unconfirmed_deliveries: 0,
};

export const SyncEnded: Story = {
  render: stateStory({
    state: "off",
    last_sync: endedSync,
  }),
};

export const SyncEndedDark: Story = {
  ...SyncEnded,
  globals: { theme: "dark" },
};

export const Relinked: Story = {
  render: stateStory({
    state: "linked",
    link: { ...link, send_crm_updates: false },
    last_sync: { ...endedSync, unverified_withdrawals: 0 },
  }),
};

export const RelinkedWithEarlierPostsToCheck: Story = {
  render: stateStory({ state: "linked", link, last_sync: endedSync }),
};

export const RelinkedDark: Story = {
  ...Relinked,
  globals: { theme: "dark" },
};

// A new link with posts off keeps the shortcut to its posting review.
export const LinkedPostsOff: Story = {
  render: stateStory({
    state: "linked",
    link: { ...link, send_crm_updates: false },
  }),
};

// Linking answers a link with posts off, which opens its posting review.
export const LinkEndsInPostingReview: Story = {
  render: () => {
    let answer: unknown = { state: "none" };
    const linked = { ...link, send_crm_updates: false };
    installFetchStub({
      [`GET /channel-links/deal/${DEAL_ID}`]: () => jsonResponse(answer),
      [`POST /channel-links/deal/${DEAL_ID}`]: () => {
        answer = { state: "linked", link: linked };
        return jsonResponse(answer);
      },
      [`GET /channel-links/deal/${DEAL_ID}/channels`]: () =>
        jsonResponse({
          channels: [{ slug: "deal-acme-renewal", name: "deal-acme-renewal" }],
        }),
      [`GET /channel-links/deal/${DEAL_ID}/delivery-preview`]: () =>
        jsonResponse({
          link_id: linked.id,
          version: 1,
          provider: "dispact",
          workspace: "Example",
          channel_name: linked.channel_name,
          audience: [
            { id: "member-1", name: "Deal owner" },
            { id: "member-2", name: "Sales engineer" },
          ],
          overview_text: "*Acme renewal* · Proposal · Close in March",
          update_text: "",
          pending_updates: 0,
          excluded_updates: 0,
          verbosity: linked.verbosity,
        }),
      "GET /messenger/service": () =>
        jsonResponse({ active_provider: "dispact", providers: ["dispact"] }),
    });
    return (
      <StoryProviders>
        <ChannelPanel recordType="deal" recordId={DEAL_ID} canEdit />
      </StoryProviders>
    );
  },
};
