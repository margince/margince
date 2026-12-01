import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { reportingTargets } from "./reporting.scenarios";
import { reportingStoryRoutes } from "./reporting.story-fixtures";
import { TargetHistory } from "./reporting.targethistory";

export default {
  title: "Records/Reports/Analytics/Target history",
} satisfies Meta;
export const Retired: StoryObj = {
  play: async ({ canvasElement }) => {
    // state: the history opens only on a press of its disclosure
    const label = within(canvasElement).getByText(
      englishCopy["reporting.targetHistory"],
      { selector: ".disclosure-label" },
    );
    await userEvent.click(label);
    await waitFor(() =>
      expect(label.closest("details")).toHaveAttribute("open"),
    );
  },
  render: () => {
    const [target] = reportingTargets;
    if (!target) {
      throw new Error("the reporting scenarios hold no target to draw");
    }
    installFetchStub({
      ...reportingStoryRoutes(),
      [`GET /analytics/targets/${target.id}`]: () =>
        jsonResponse({
          ...target,
          history: [
            target.definition,
            {
              ...target.definition,
              retired: true,
              reason: "Incorrect allocation retired",
            },
          ],
        }),
    });
    return (
      <StoryProviders>
        <TargetHistory target={target} />
      </StoryProviders>
    );
  },
};
