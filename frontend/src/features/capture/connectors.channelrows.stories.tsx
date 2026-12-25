// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { fn } from "storybook/test";
import { Briefcase, Send } from "../../design-system/icons";
import { Panel, PanelBody } from "../../design-system/panel";
import { ProviderList } from "../../design-system/providerrow";
import { en as englishCopy } from "../../i18n/en";
import { StoryProviders, stubWithSession } from "../../testing/story-utils";
import {
  ChannelSetUpRow,
  ChannelUnavailableRow,
  ChannelWithheldPanel,
} from "./connectors.channelrows";

const meta: Meta<typeof ChannelSetUpRow> = {
  title: "Settings/Data/Integrations/Channel rows",
  component: ChannelSetUpRow,
  args: {
    mark: <Send />,
    name: englishCopy["connectors.telegramTitle"],
    facts: englishCopy["connectors.channel.botFact"],
  },
};
export default meta;
type Story = StoryObj<typeof ChannelSetUpRow>;

// The rows sit in a channel card's list, as the Telegram card draws them.
function InCard({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <StoryProviders>
      <Panel title={englishCopy["connectors.channel.telegram"]}>
        <PanelBody>
          <ProviderList headingLevel="h4">{children}</ProviderList>
        </PanelBody>
      </Panel>
    </StoryProviders>
  );
}

const setUpRow = (args: Parameters<typeof ChannelSetUpRow>[0]) => (
  <InCard>
    <ChannelSetUpRow {...args} />
  </InCard>
);

// A channel nobody has set up, for a reader who may add it.
export const SetUp: Story = { args: { onSetUp: fn() }, render: setUpRow };

// A channel that waits on another: the verb shows, locked, with the reason.
export const Locked: Story = {
  args: {
    mark: <Briefcase />,
    name: englishCopy["connectors.tgbiz.title"],
    facts: englishCopy["connectors.channel.businessFact"],
    lockedBy: englishCopy["connectors.channel.businessLocked"],
  },
  render: setUpRow,
};

// A reader who may look but not add: the row with no verb.
export const NoVerb: Story = { render: setUpRow };

// An installation that does not serve the channel: the row says why, no verb.
export const Unavailable: Story = {
  render: (args) => (
    <InCard>
      <ChannelUnavailableRow mark={args.mark} name={args.name} />
    </InCard>
  ),
};

// A card whose accounts this reader may not see: who sees them instead.
export const WithheldPanel: Story = {
  render: () => {
    stubWithSession({}, { channel_connection: ["read"] }, { roles: ["rep"] });
    return (
      <StoryProviders>
        <ChannelWithheldPanel
          title={englishCopy["connectors.business.whatsapp"]}
          intro={englishCopy["connectors.channel.whatsappIntro"]}
        />
      </StoryProviders>
    );
  },
};

export const WithheldPanelDark: Story = {
  globals: { theme: "dark" },
  render: WithheldPanel.render,
};
