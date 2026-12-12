// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import { StoryProviders, stubWithSession } from "../../testing/story-utils";
import { PipelineBillingSetting } from "./settings.pipelinebilling";

const meta = {
  title: "Settings/Sales/Deals/Billing questions",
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
      id: "qualified",
      pipeline_id: "pipeline",
      name: "Qualified",
      semantic: "open",
      position: 1,
      win_probability: 20,
    },
    {
      id: "proposal",
      pipeline_id: "pipeline",
      name: "Proposal",
      semantic: "open",
      position: 2,
      win_probability: 50,
    },
  ],
};
function Setting({
  chosen,
  canEdit = true,
}: Readonly<{ chosen?: string; canEdit?: boolean }>) {
  stubWithSession({}, { pipeline: ["read", "update"] });
  return (
    <StoryProviders>
      <SavePageProvider>
        <PipelineBillingSetting
          pipeline={{ ...pipeline, billing_asked_from_stage_id: chosen }}
          canEdit={canEdit}
        />
        <PageSaveBar />
      </SavePageProvider>
    </StoryProviders>
  );
}
export const AtWin: Story = { render: () => <Setting /> };
export const FromProposal: Story = {
  render: () => <Setting chosen="proposal" />,
};
export const ReadOnly: Story = {
  render: () => <Setting chosen="proposal" canEdit={false} />,
};
