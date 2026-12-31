// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import "../../components/company360.css";
import { Panel } from "../../design-system/panel";
import { factChecks } from "../../lib/factview";
import { readFact } from "../../testing/company.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { FactGroups } from "./companyfactchips";
import { IDLE_ACTS, SAMPLE_FACTS } from "./companyfacts.fixtures";

const meta: Meta<typeof FactGroups> = {
  title: "Records/Company 360/Fact chips",
  component: FactGroups,
  args: {
    facts: SAMPLE_FACTS,
    checks: new Map(
      factChecks(SAMPLE_FACTS, "en").map((check) => [check.fact.id, check]),
    ),
    capped: true,
    expanded: new Set(),
    onExpand: () => {},
    canEdit: true,
    acts: IDLE_ACTS,
  },
  render: (args) => (
    <StoryProviders>
      <div className="co-overview-stack">
        <Panel>
          <FactGroups {...args} />
        </Panel>
      </div>
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof FactGroups>;

export const Folded: Story = {};
export const OneKindUnfolded: Story = {
  args: { expanded: new Set(["product"]) },
};
/** Outcomes are sentences, so they stand as lines and not as chips. */
export const Sentences: Story = {
  args: {
    facts: [
      "Changeover time down from 47 to 18 minutes on a line of six presses",
      "Scrap rate cut by a third in the first year",
      "Spare parts on site within 24 hours for 98% of orders",
      "Energy use per part down 12%",
    ].map((value) =>
      readFact({ category: "signal", field: "quantified_outcome", value }),
    ),
  },
};
export const Phone: Story = {
  globals: { viewport: { value: "phone" } },
};
