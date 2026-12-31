// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Chapter, Chapters } from "../../design-system/chapter";
import { Package } from "../../design-system/icons";
import { StoryProviders } from "../../testing/story-utils";
import {
  companyFacts,
  profiledCompany,
} from "./companyprofilechapter.fixtures";
import { IconTile, KeyFigures } from "./companyprofilefigures";

const meta: Meta<typeof KeyFigures> = {
  title: "Records/Company 360/Key figures",
  component: KeyFigures,
  args: { company: profiledCompany, facts: companyFacts },
  parameters: { layout: "padded" },
  render: (args) => (
    <StoryProviders>
      <Chapters>
        <Chapter id="co-profile" title="Profile">
          <KeyFigures {...args} />
        </Chapter>
      </Chapters>
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof KeyFigures>;

export const Four: Story = {};
export const FourDark: Story = { globals: { theme: "dark" } };
export const FourPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
export const Two: Story = { args: { facts: companyFacts.slice(0, 1) } };

// One figure is no strip.
export const TooFew: Story = { args: { facts: [] } };

export const Tile: Story = { render: () => <IconTile icon={<Package />} /> };
