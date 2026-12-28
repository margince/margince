// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { StoryProviders } from "../../testing/story-utils";
import { PipelineDealNameSetting } from "./settings.pipelinedealname";

const meta = {
  title: "Settings/Sales/Deals/Deal name template",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;
type Story = StoryObj;
function Setting({
  template = "",
  canEdit = true,
}: Readonly<{ template?: string; canEdit?: boolean }>) {
  const [typed, setTyped] = useState(template);
  return (
    <StoryProviders>
      <PipelineDealNameSetting
        pipelineName="Sales"
        template={typed}
        onChange={setTyped}
        disabled={!canEdit}
      />
    </StoryProviders>
  );
}
export const Empty: Story = { render: () => <Setting /> };
export const WithTemplate: Story = {
  render: () => <Setting template="{company} - {pipeline}" />,
};
export const ReadOnly: Story = {
  render: () => (
    <Setting template="Partner acquisition {company}" canEdit={false} />
  ),
};
