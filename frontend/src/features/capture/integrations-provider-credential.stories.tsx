// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import { StoryProviders } from "../../testing/story-utils";
import { CredentialRow } from "./integrations-provider-credential";

// A connected provider's key row. Its two destructive decisions sit behind one
// menu; the whole card is in integrations-provider.stories.tsx.
const meta: Meta = {
  title: "Settings/Data/Integrations/Contact data provider key",
  parameters: { layout: "padded" },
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

type ProviderConnection = components["schemas"]["ProviderConnection"];

const connected: ProviderConnection = {
  provider: "surfe",
  status: "connected",
  credential_present: true,
  configuration: {
    mode: "on_demand",
    preset: "full",
    automatic_individual_create: false,
    automatic_import: false,
    categories: { professional: true },
  },
  credits: { pools: { email: 1840 } },
  version: 4,
  created_at: "2026-01-05T09:00:00Z",
  updated_at: "2026-08-05T09:04:00Z",
};

export const DestructiveMenu: Story = {
  render: () => <CredentialRow connection={connected} canConnect canDestroy />,
  play: async ({ canvasElement }) => {
    // state: the menu opens on a press
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: en["record.moreActions"],
      }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("button", {
      name: en["provider.deleteData"],
    });
  },
};
