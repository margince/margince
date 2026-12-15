// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { lazyWhenAsked } from "./lazywhenasked";

// A panel that fetches its code the first time it is asked for. Closed, it
// draws nothing.

type PanelProps = Readonly<{ open: boolean }>;

const Panel = lazyWhenAsked<PanelProps>(
  async () => ({ default: () => <p>The panel, loaded when first opened.</p> }),
  (props) => props.open,
);

const meta: Meta<typeof Panel> = {
  title: "Components/Loading/Lazy when asked",
  component: Panel,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof Panel>;

export const Opened: Story = {
  render: () => (
    <StoryProviders>
      <Panel open />
    </StoryProviders>
  ),
};
export const Closed: Story = {
  render: () => (
    <StoryProviders>
      <Panel open={false} />
    </StoryProviders>
  ),
};
