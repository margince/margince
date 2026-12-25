// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { FactList } from "../../design-system/factlist";
import { useT } from "../../i18n";
import { StoryProviders } from "../../testing/story-utils";
import { borrowedFacts } from "./extension-needs";

// The AI sites a unit rewrites, as the "What this unit adds" list shows them.
// Each site comes with how the unit's text meets the core text, and the reason.
function Facts() {
  const t = useT();
  const ai_task_overrides = [
    {
      task: "capture_deal_topic",
      site: "mail",
      mode: "append" as const,
      changes_text: true,
      reason: "Names the vendor's order numbers as the deal topic.",
      hash: "3f1c",
    },
    {
      task: "summarize_thread",
      site: "chat",
      mode: "append" as const,
      changes_text: false,
      reason: "Adds a field for the vendor code to the answer.",
      hash: "9a2e",
    },
  ];
  return (
    <StoryProviders>
      <FactList facts={borrowedFacts({ ai_task_overrides }, t)} />
    </StoryProviders>
  );
}

const meta: Meta<typeof Facts> = {
  title: "Settings/System/Extensions/AI site overrides",
  component: Facts,
};
export default meta;
type Story = StoryObj<typeof Facts>;

export const TwoOverrides: Story = {};
