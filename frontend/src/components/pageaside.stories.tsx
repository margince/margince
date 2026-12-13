// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { PageAsideProvider, usePageAside } from "./pageaside";

// The details pane's open state, as a screen that claims the pane reads it.
function Claimant() {
  const { open } = usePageAside();
  return <p>{open ? "The pane is open" : "The pane is folded"}</p>;
}

const meta: Meta = { title: "Components/Layout and structure/Page aside" };
export default meta;

type Story = StoryObj;

export const Open: Story = {
  render: () => (
    <PageAsideProvider open>
      <Claimant />
    </PageAsideProvider>
  ),
};

export const Folded: Story = {
  render: () => (
    <PageAsideProvider open={false}>
      <Claimant />
    </PageAsideProvider>
  ),
};
