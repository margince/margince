// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { SignedFileField } from "./contractform.signedfile";

/** The signed file of a contract, before and after one is chosen. */
const meta: Meta<typeof SignedFileField> = {
  title: "Records/Company 360/Contract signed file",
  component: SignedFileField,
  parameters: { layout: "padded" },
  args: { companyId: "co-1", onPick: () => {} },
  beforeEach: () => {
    installFetchStub({ "GET /me": meRoute({}) });
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof SignedFileField>;

export const NothingChosen: Story = {};
export const FileChosen: Story = {
  args: { file: new File(["%PDF"], "signed.pdf", { type: "application/pdf" }) },
};
