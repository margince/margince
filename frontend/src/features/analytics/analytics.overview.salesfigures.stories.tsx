import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { AnalyticsScreen } from "./analytics";
import { SalesHeader } from "./analytics.overview.salesheader";
import {
  isSetup,
  OVERVIEW_SCENARIOS,
  overviewAddress,
} from "./analytics.overview.scenarios.fixtures";
import { installOverviewServer } from "./analytics.overview.server.fixtures";

const meta: Meta = {
  title: "Records/Reports/Analytics/Sales figures",
  subcomponents: { SalesHeader },
  parameters: { layout: "padded" },
  beforeEach: () => {
    const previous = location.hash;
    location.hash = overviewAddress("sales");
    const pair = OVERVIEW_SCENARIOS.populated.views.sales;
    if (!isSetup(pair)) throw new Error("Populated sales fixture is missing");
    installOverviewServer(pair);
    return () => {
      location.hash = previous;
    };
  },
};
export default meta;
type Story = StoryObj;

export const Loaded: Story = {
  render: () => (
    <StoryProviders>
      <AnalyticsScreen />
    </StoryProviders>
  ),
};
export const LoadedDark: Story = { ...Loaded, globals: { theme: "dark" } };
