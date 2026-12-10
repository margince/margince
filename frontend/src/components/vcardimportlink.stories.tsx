// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { VCardImportAction } from "./vcardimportlink";

const meta: Meta<typeof VCardImportAction> = {
  title: "Patterns/vCard import link",
  component: VCardImportAction,
  parameters: { layout: "padded" },
  render: (args) => (
    <StoryProviders>
      <VCardImportAction {...args} />
      {args.refusalId && (
        <span className="t-caption" id={args.refusalId}>
          Your role can only read. Ask an administrator for another role.
        </span>
      )}
    </StoryProviders>
  ),
};
export default meta;

type Story = StoryObj<typeof VCardImportAction>;

// The Contacts list's verb: a link to the list with the import drawer open.
export const OnTheContactsList: Story = {};

// A seat that may not write contacts sees the verb refused, with its reason.
export const Refused: Story = { args: { refusalId: "why" } };
