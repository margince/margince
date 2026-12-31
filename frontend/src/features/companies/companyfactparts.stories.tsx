// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { factChecks } from "../../lib/factview";
import { readFact } from "../../testing/company.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { FactKindIcon, FactReason, FactVerbs } from "./companyfactparts";
import { IDLE_ACTS, SAMPLE_FACTS } from "./companyfacts.fixtures";

const CHECKS = factChecks(SAMPLE_FACTS, "en");
const FACT = readFact({ field: "product", value: "Clamping systems" });

const meta: Meta<typeof FactVerbs> = {
  title: "Records/Company 360/Fact parts",
  component: FactVerbs,
  args: { fact: FACT, acts: IDLE_ACTS, flagged: false },
  render: (args) => (
    <StoryProviders>
      <FactVerbs {...args} />
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof FactVerbs>;

export const Verbs: Story = {};
export const VerbsWhileConfirming: Story = {
  args: { acts: { ...IDLE_ACTS, busy: new Map([[FACT.id, "confirm"]]) } },
};
export const Reasons: Story = {
  render: () => (
    <StoryProviders>
      {CHECKS.map((check) => (
        <FactReason key={check.fact.id} check={check} />
      ))}
    </StoryProviders>
  ),
};
export const KindIcons: Story = {
  render: () => (
    <StoryProviders>
      {[...new Set(SAMPLE_FACTS.map((fact) => fact.field))].map((field) => (
        <FactKindIcon key={field} field={field} />
      ))}
    </StoryProviders>
  ),
};
