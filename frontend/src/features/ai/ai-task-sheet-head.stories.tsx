// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useId } from "react";
import type { components } from "../../api/schema";
import { Modal } from "../../design-system/atoms";
import { feature } from "../../testing/ai-admin.testkit";
import { StoryProviders } from "../../testing/story-utils";
import { TaskSheetHead } from "./ai-task-sheet-head";

// The task sheet's head, with and without the decision badge.
const meta: Meta = {
  title: "Settings/AI/AI models/Task sheet head",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

function InDrawer({
  route,
}: Readonly<{ route: components["schemas"]["AiFeatureRoute"] }>) {
  const titleId = useId();
  return (
    <Modal
      open
      onClose={() => undefined}
      labelledBy={titleId}
      intent="drawer-reading"
    >
      <TaskSheetHead route={route} titleId={titleId} />
    </Modal>
  );
}

export const Decides: Story = {
  render: () => (
    <StoryProviders>
      <InDrawer route={{ ...feature, decides: true, decision_first: true }} />
    </StoryProviders>
  ),
};

export const DoesNotDecide: Story = {
  render: () => (
    <StoryProviders>
      <InDrawer route={feature} />
    </StoryProviders>
  ),
};

export const DecidesDark: Story = { ...Decides, globals: { theme: "dark" } };
