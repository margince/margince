// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import "../../components/company360.css";
import { Panel } from "../../design-system/panel";
import { factChecks } from "../../lib/factview";
import { ProblemError } from "../../lib/problem";
import { StoryProviders } from "../../testing/story-utils";
import { FactCheckList } from "./companyfactcheck";
import { IDLE_ACTS, SAMPLE_FACTS } from "./companyfacts.fixtures";

const CHECKS = factChecks(SAMPLE_FACTS, "en");
const FIRST = CHECKS[0]?.fact.id ?? "";

const meta: Meta<typeof FactCheckList> = {
  title: "Records/Company 360/Facts to check",
  component: FactCheckList,
  args: { checks: CHECKS, canEdit: true, acts: IDLE_ACTS },
  render: (args) => (
    <StoryProviders>
      <div className="co-overview-stack">
        <Panel>
          <FactCheckList {...args} />
        </Panel>
      </div>
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof FactCheckList>;

export const Default: Story = {};
export const Confirming: Story = {
  args: { acts: { ...IDLE_ACTS, busy: new Map([[FIRST, "confirm"]]) } },
};
/** A refused write is said under its own row, never between the verbs. */
export const OneRefused: Story = {
  args: {
    acts: {
      ...IDLE_ACTS,
      refused: new Map([
        [
          FIRST,
          new ProblemError({
            title: "Conflict",
            status: 409,
            code: "version_skew",
          }),
        ],
      ]),
    },
  },
};
export const ReadOnly: Story = { args: { canEdit: false } };
export const Phone: Story = {
  globals: { viewport: { value: "phone" } },
};
