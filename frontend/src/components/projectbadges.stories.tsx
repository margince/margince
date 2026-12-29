// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { PROJECT_PHASES } from "../format/projectphase";
import { StoryProviders } from "../testing/story-utils";
import { PhaseBadge, ProjectKeyTag } from "./projectbadges";

function Badges() {
  return (
    <>
      {PROJECT_PHASES.map((phase) => (
        <PhaseBadge key={phase} phase={phase} />
      ))}
      <ProjectKeyTag projectKey="ACME-CRM" />
    </>
  );
}

/** Every phase of a project, and the key people write in a subject line. */
const meta: Meta<typeof Badges> = {
  title: "Records/Project badges",
  component: Badges,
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
type Story = StoryObj<typeof Badges>;

export const AllPhases: Story = {};
