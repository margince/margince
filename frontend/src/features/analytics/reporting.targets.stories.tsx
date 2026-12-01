import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import {
  answerGoalRosters,
  goalRoster,
  nextGoalRoster,
} from "./progress.fixtures";
import { reportingTargets } from "./reporting.scenarios";
import { reportingStoryRoutes } from "./reporting.story-fixtures";
import { ReportingTargets } from "./reporting.targets";

const meta: Meta = { title: "Records/Reports/Analytics/Targets" };
export default meta;
type Story = StoryObj;
export const Default: Story = {
  render: () => {
    installFetchStub({
      ...reportingStoryRoutes(),
      "GET /analytics/targets": () => jsonResponse({ data: reportingTargets }),
    });
    return (
      <StoryProviders>
        <ReportingTargets />
      </StoryProviders>
    );
  },
};

// A team member's published sales goals read as one row a year that opens the plan.
export const WithSalesGoals: Story = {
  render: () => {
    installFetchStub({
      ...reportingStoryRoutes(),
      "GET /analytics/targets": () => jsonResponse({ data: reportingTargets }),
    });
    answerGoalRosters(goalRoster, nextGoalRoster);
    return (
      <StoryProviders>
        <ReportingTargets />
      </StoryProviders>
    );
  },
};

export const Empty: Story = {
  render: () => {
    installFetchStub(reportingStoryRoutes());
    return (
      <StoryProviders>
        <ReportingTargets />
      </StoryProviders>
    );
  },
};

// A seat that reads targets but cannot set them, and holds none yet: who sets
// them, and no verb to add one.
export const ReaderEmpty: Story = {
  render: () => {
    installFetchStub(reportingStoryRoutes(undefined, true));
    return (
      <StoryProviders>
        <ReportingTargets />
      </StoryProviders>
    );
  },
};

export const RetiredAllocation: Story = {
  play: async () => {
    // state: the retired list shows only once its segment is pressed
    const segment = await screen.findByRole("button", {
      name: englishCopy["reporting.retiredTargets"],
    });
    await userEvent.click(segment);
    await waitFor(() =>
      expect(segment).toHaveAttribute("aria-pressed", "true"),
    );
  },
  render: () => {
    installFetchStub({
      ...reportingStoryRoutes(),
      "GET /analytics/targets": () =>
        jsonResponse({
          data: reportingTargets.map((target) => ({
            ...target,
            definition: {
              ...target.definition,
              retired: true,
              reason: "Incorrect allocation retired",
            },
          })),
        }),
    });
    return (
      <StoryProviders>
        <ReportingTargets />
      </StoryProviders>
    );
  },
};

export const SetColleagueTarget: Story = {
  render: () => {
    installFetchStub({
      ...reportingStoryRoutes(),
      "GET /analytics/targets": () => jsonResponse({ data: [] }),
    });
    answerGoalRosters(goalRoster, nextGoalRoster);
    return (
      <StoryProviders>
        <ReportingTargets />
      </StoryProviders>
    );
  },
  play: async () => {
    // state: the target dialog opens only on a press of Set target
    await userEvent.click(
      await screen.findByRole("button", { name: "Set target" }),
    );
    await screen.findByRole("dialog");
  },
};
