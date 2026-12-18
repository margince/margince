// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import { StoryProviders, stubWithSession } from "../../testing/story-utils";
import { PipelineDealNameSetting } from "./settings.pipelinedealname";

const meta = {
  title: "Settings/Sales/Deals/Deal name template",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;
type Story = StoryObj;
const pipeline: components["schemas"]["Pipeline"] = {
  id: "pipeline",
  name: "Sales",
  version: 1,
  is_default: true,
  position: 0,
  stages: [],
};
function Setting({
  template,
  canEdit = true,
}: Readonly<{ template?: string; canEdit?: boolean }>) {
  stubWithSession({}, { pipeline: ["read", "update"] });
  return (
    <StoryProviders>
      <SavePageProvider>
        <PipelineDealNameSetting
          pipeline={{ ...pipeline, deal_name_template: template }}
          canEdit={canEdit}
        />
        <PageSaveBar />
      </SavePageProvider>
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
