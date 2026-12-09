import type { Meta, StoryObj } from "@storybook/react-vite";
import { LocaleProvider } from "../i18n";
import { EstimateLines } from "./estimate-lines";

const meta: Meta<typeof EstimateLines> = {
  title: "Settings/You/Connections/Import estimate",
  component: EstimateLines,
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof EstimateLines>;

export const CountAndCost: Story = {
  args: {
    preview: {
      window: "6m",
      after_date: "2026-06-07",
      computed_at: "2026-12-07T09:00:00Z",
      estimated_messages: 3400,
      estimated_cost_minor: 420,
      currency: "USD",
    },
  },
};

export const CountOnly: Story = {
  args: {
    preview: {
      window: "6m",
      computed_at: "2026-12-07T09:00:00Z",
      estimated_messages: 3400,
    },
  },
};

export const FloorCountAndCost: Story = {
  args: {
    preview: {
      window: "120m",
      after_date: "2016-12-07",
      computed_at: "2026-12-07T09:00:00Z",
      estimated_messages: 50000,
      estimate_is_floor: true,
      estimated_cost_minor: 6100,
      currency: "USD",
    },
  },
};

export const CountedFolders: Story = {
  args: {
    preview: {
      window: "6m",
      computed_at: "2026-12-07T09:00:00Z",
      estimated_messages: 3400,
      folders: [
        { name: "Inbox", count: 2900 },
        { name: "Archive/Projects", count: 500 },
      ],
    },
  },
};

export const CountAndCostDark: Story = {
  ...CountAndCost,
  globals: { theme: "dark" },
};
