// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { contactRole } from "./companyrailshared";

// A contact's role: plain when a person typed it, with a receipt when a data
// provider sold it.

const meta: Meta = {
  title: "Records/Company 360/Rail/Contact role",
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj;

export const Typed: Story = {
  render: () => <p>{contactRole({ title: "Head of Fleet" })}</p>,
};

export const Purchased: Story = {
  render: () => (
    <p>
      {contactRole({
        provider_title: "Head of Procurement",
        title_source: "provider",
      })}
    </p>
  ),
};
