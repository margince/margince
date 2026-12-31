// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useRef } from "react";
import { userEvent, within } from "storybook/test";
import { Button } from "../../design-system/atoms";
import { company } from "../../testing/company.fixtures";
import { StoryProviders, stubWithSession } from "../../testing/story-utils";
import { useFactActs } from "./companyfactacts";
import { FactDialogs } from "./companyfactdialogs";
import { SAMPLE_FACTS } from "./companyfacts.fixtures";

function Asking({ count }: Readonly<{ count: number }>) {
  const anchor = useRef<HTMLDivElement>(null);
  const { acts, asks } = useFactActs({ company, anchor });
  return (
    <div ref={anchor}>
      <Button onClick={() => acts.remove(SAMPLE_FACTS.slice(0, count))}>
        Open
      </Button>
      <FactDialogs company={company} acts={acts} asks={asks} />
    </div>
  );
}

const meta: Meta<typeof Asking> = {
  title: "Records/Company 360/Remove facts",
  component: Asking,
  render: (args) => {
    stubWithSession({}, {});
    return (
      <StoryProviders>
        <Asking {...args} />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the question follows a press, and no prop asks it.
    await userEvent.click(await within(canvasElement).findByRole("button"));
  },
};
export default meta;
type Story = StoryObj<typeof Asking>;

export const One: Story = { args: { count: 1 } };
export const Several: Story = { args: { count: 3 } };
