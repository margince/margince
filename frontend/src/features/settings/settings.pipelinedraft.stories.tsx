// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import { StoryProviders, stubWithSession } from "../../testing/story-utils";
import { PipelineDealSettings } from "./settings.pipelinedraft";

const meta = {
  title: "Settings/Sales/Deals/Pipeline deal settings",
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
  stages: [
    {
      id: "proposal",
      pipeline_id: "pipeline",
      name: "Proposal",
      semantic: "open",
      position: 1,
      win_probability: 50,
    },
  ],
};
function Settings({
  saved = {},
  canEdit = true,
}: Readonly<{
  saved?: Partial<components["schemas"]["Pipeline"]>;
  canEdit?: boolean;
}>) {
  stubWithSession({}, { pipeline: ["read", "update"] });
  return (
    <StoryProviders>
      <SavePageProvider>
        <PipelineDealSettings
          pipeline={{ ...pipeline, ...saved }}
          canEdit={canEdit}
        />
        <PageSaveBar />
      </SavePageProvider>
    </StoryProviders>
  );
}
export const Unset: Story = { render: () => <Settings /> };
export const Chosen: Story = {
  render: () => (
    <Settings
      saved={{
        billing_asked_from_stage_id: "proposal",
        deal_name_template: "{company} - {pipeline}",
      }}
    />
  ),
};
export const ReadOnly: Story = {
  render: () => (
    <Settings
      saved={{ deal_name_template: "Partner {company}" }}
      canEdit={false}
    />
  ),
};
