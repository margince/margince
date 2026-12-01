import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import { ReportingDefinitions } from "./reporting.definitions";
import { reportingStoryRoutes } from "./reporting.story-fixtures";

const meta: Meta = { title: "Records/Reports/Analytics/Definitions" };
export default meta;
type Story = StoryObj;
export const Default: Story = {
  render: () => {
    installFetchStub(reportingStoryRoutes());
    return (
      <StoryProviders>
        <ReportingDefinitions />
      </StoryProviders>
    );
  },
};

export const Setup: Story = {
  ...Default,
  play: async () => {
    // state: the framework panel opens on a press of its segment
    const segment = await screen.findByRole("button", {
      name: englishCopy["reporting.framework"],
    });
    await userEvent.click(segment);
    await waitFor(() =>
      expect(segment).toHaveAttribute("aria-pressed", "true"),
    );
  },
};
