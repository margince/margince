// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { Panel, PanelBody } from "../../design-system/panel";
import { company360 } from "../../testing/company.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { useSuggestionsBody } from "./company360.suggestions";

type Suggestion = components["schemas"]["Company360Suggestion"];

// The advice rows of a company: each leads with the reason its rule fired. When
// the server capped the list, the footer counts what is left out.
const noNextStep: Suggestion = {
  kind: "no_next_step",
  fingerprint: "f-1",
  title: 'Agree the next step on "Depot rollout"',
  reason: '"Depot rollout" is open and no task says what happens next.',
  evidence: [{ entity_type: "deal", entity_id: "d-1" }],
  action: {
    kind: "add_task",
    deal_id: "d-1",
    task: {
      subject: 'Agree the next step on "Depot rollout"',
      source: "manual",
      links: [{ entity_type: "deal", entity_id: "d-1" }],
    },
  },
};

const stalled: Suggestion = {
  kind: "stalled_deal",
  fingerprint: "f-2",
  title: "Revive the fleet retrofit",
  reason: "Fleet retrofit has had no activity in 18 days.",
  evidence: [{ entity_type: "deal", entity_id: "d-2" }],
};

function Advice({
  suggestions,
  dropped,
}: Readonly<{ suggestions: Suggestion[]; dropped: number }>) {
  const body = useSuggestionsBody({
    companyId: company360.company.id,
    view: { ...company360, suggestions, suggestions_dropped: dropped },
    onOpenReceipt: () => undefined,
  });
  return (
    <Panel title="Advice">
      {body.rows}
      {body.footer && <PanelBody>{body.footer}</PanelBody>}
    </Panel>
  );
}

const meta: Meta = {
  title: "Records/Company 360/Advice rows",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <div style={{ maxWidth: 720 }}>
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj;

export const Listed: Story = {
  render: () => <Advice suggestions={[noNextStep, stalled]} dropped={0} />,
};

export const ListCapped: Story = {
  render: () => <Advice suggestions={[noNextStep, stalled]} dropped={3} />,
};

export const ListedDark: Story = { ...Listed, globals: { theme: "dark" } };
