// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { LinkedInChip, LinkedInLink } from "./linkedinchip";

// A record's LinkedIn page as a chip, and as the Reach row's path. An address
// on another host stays plain text, without LinkedIn's logo.

const PROFILE = "https://www.linkedin.com/in/anna-weber-brandt/";

const meta = {
  title: "Records/Record 360/LinkedIn chip",
  component: LinkedInChip,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
  args: { href: PROFILE },
} satisfies Meta<typeof LinkedInChip>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Named: Story = { args: { name: "Anna Weber" } };

export const Unnamed: Story = {};

export const OtherHost: Story = {
  args: { href: "https://linkedin.example.net/in/anna", name: "Anna Weber" },
};

export const ReachRowPath: Story = {
  render: () => <LinkedInLink href={PROFILE} />,
};
