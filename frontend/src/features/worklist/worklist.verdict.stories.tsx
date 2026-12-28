// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { StoryProviders } from "../../testing/story-utils";
import { VerdictLine } from "./worklist.verdict";
// The line stands open under a row, on the row's stylesheet.
import "./worklist.row.css";

// An earlier assessment, once the reader opened it from the row's menu. A deal's
// assessment carries one of four standings; the night's finding carries none.

type WorklistDealVerdict = components["schemas"]["WorklistDealVerdict"];

function Lines({
  verdicts,
}: Readonly<{ verdicts: readonly WorklistDealVerdict[] }>) {
  return (
    <StoryProviders>
      <div style={{ maxWidth: 560 }}>
        {verdicts.map((verdict) => (
          <VerdictLine key={verdict.line} verdict={verdict} />
        ))}
      </div>
    </StoryProviders>
  );
}

const meta: Meta = {
  title: "Records/Worklist/Verdict line",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

export const FourStandings: Story = {
  render: () => (
    <Lines
      verdicts={[
        {
          standing: "live",
          line: "Both sides have the retrofit walkthrough on Thursday.",
          source: "deal_status",
          as_of: "2026-09-01T06:12:00Z",
        },
        {
          standing: "drifting",
          line: "Nothing has moved since the quote went out three weeks ago.",
          source: "deal_status",
          as_of: "2026-09-01T06:12:00Z",
        },
        {
          standing: "blocked",
          line: "Procurement is waiting on the security questionnaire.",
          source: "deal_status",
          as_of: "2026-08-28T06:12:00Z",
        },
        {
          standing: "cold",
          line: "No later reply was recorded after the March site visit.",
          source: "deal_status",
          as_of: "2026-08-12T06:12:00Z",
        },
      ]}
    />
  ),
};

export const BriefFinding: Story = {
  render: () => (
    <Lines
      verdicts={[
        {
          line: "Their new plant manager was announced on Monday; the retrofit scope is likely to be re-drawn.",
          source: "brief_finding",
        },
      ]}
    />
  ),
};

export const FourStandingsDark: Story = {
  ...FourStandings,
  globals: { theme: "dark" },
};
