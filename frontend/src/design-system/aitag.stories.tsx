// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { LocaleProvider } from "../i18n";
import { AiTag } from "./aitag";
import { Panel, PanelBody } from "./panel";

const meta: Meta<typeof AiTag> = {
  title: "Components/AI and provenance/AI tag",
  component: AiTag,
  render: () => (
    <LocaleProvider initial="en">
      <Panel title="Ask Margince" tone="ai" titleAction={<AiTag />}>
        <PanelBody>Pick a question about this account.</PanelBody>
      </Panel>
    </LocaleProvider>
  ),
};
export default meta;
type Story = StoryObj<typeof AiTag>;

/** In the head of a panel that offers an AI verb. */
export const InAPanelHead: Story = {};

export const InAPanelHeadDark: Story = { globals: { theme: "dark" } };
