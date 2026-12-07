// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import "./relationshipmap.css";
import { routeFor } from "./relationshipmap.layout";
import { FULL, LABELS } from "./relationshipmap.stories";
import { Panel } from "./relationshipmappanel";

const FOCUS = "p-1";

// The panel beside the map, for the contact whose node carries actions.
function FocusedPanel({ waiting }: Readonly<{ waiting: boolean }>) {
  const model = {
    ...FULL,
    nodes: FULL.nodes.map((node) => ({
      ...node,
      actions: node.actions?.map((action) => ({ ...action, waiting })),
    })),
  };
  return (
    <div className="rmap-panel" style={{ maxInlineSize: "22rem" }}>
      <Panel
        model={model}
        focusId={FOCUS}
        node={model.nodes.find((node) => node.id === FOCUS)}
        route={routeFor(model, FOCUS).route}
        labels={LABELS}
        onAction={() => {}}
      />
    </div>
  );
}

const meta = {
  title: "Components/Text and data display/Relationship map panel",
  component: FocusedPanel,
  parameters: { layout: "padded" },
  args: { waiting: false },
} satisfies Meta<typeof FocusedPanel>;

export default meta;
type Story = StoryObj<typeof meta>;

/** A selected contact's route, with the actions a reader can take now. */
export const LiveActions: Story = {};

/** The data the actions read is still loading: focusable, refused, no mark. */
export const WaitingActions: Story = { args: { waiting: true } };

export const WaitingActionsDark: Story = {
  ...WaitingActions,
  globals: { theme: "dark" },
};
