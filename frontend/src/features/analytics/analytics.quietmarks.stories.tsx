// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { PartialMark } from "../../components/partialmark";
import { reportingStoryEvaluation } from "../../testing/reporting.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { PartialFootnote, withPartial } from "./analytics.moneygap";
import { OverviewActions } from "./analytics.overviewactions";
import "./analytics.css";

// The quiet marks of a calm Analytics page: a star on a short figure with
// one note under its table, and the outlook's doors as one row of links.
const meta: Meta = {
  title: "Records/Reports/Analytics/Quiet marks",
  parameters: { layout: "padded" },
};
export default meta;

const short = {
  partial: true,
  noValue: 7,
  noRate: 1,
  rateCurrencies: ["NOK"],
} as const;

export const StarredFiguresAndFootnote: StoryObj = {
  render: () => (
    <StoryProviders>
      <p>{withPartial("€371,000", short)}</p>
      <p>
        €346,000
        <PartialMark coverage={short} star />
      </p>
      <PartialFootnote coverages={[short, null]} />
    </StoryProviders>
  ),
};

export const OutlookDoorsAlone: StoryObj = {
  render: () => (
    <StoryProviders>
      <OverviewActions
        framed
        onEvidence={() => undefined}
        evaluation={{
          ...reportingStoryEvaluation,
          overview_actions: [
            {
              id: "open_pipeline",
              label: "Open pipeline: review records",
              count: 15,
              evidence: { metric: "open_pipeline", context_id: "state" },
            },
          ],
        }}
      />
    </StoryProviders>
  ),
};
