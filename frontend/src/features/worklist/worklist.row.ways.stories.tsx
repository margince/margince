// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { row } from "./worklist.fixtures";
import type { WorklistItem } from "./worklist.queries";
import { useRecordWays, WayLink } from "./worklist.row.ways";

function Ways({ item }: Readonly<{ item: WorklistItem }>) {
  return useRecordWays(item).map((way) => <WayLink key={way.href} {...way} />);
}

const meta: Meta<typeof Ways> = {
  title: "Records/Worklist/Ways to a record",
  component: Ways,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof Ways>;

const contact: WorklistItem["contact"] = {
  id: "c1",
  label: "Ana Kessler",
  employer: { company_id: "co1", company_name: "Kessler Maschinenbau" },
};

/** Who it is with, their company, and the deal it is about. */
export const EveryRecord: Story = {
  args: {
    item: row({
      contact,
      subject: { type: "deal", id: "d1", label: "Pilot rollout" },
    }),
  },
};

/** A row about the contact itself names them once. */
export const EachRecordOnce: Story = {
  args: {
    item: row({
      contact,
      subject: { type: "contact", id: "c1", label: "Ana Kessler" },
    }),
  },
};
