// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../../api/schema";
import { installFetchStub, StoryProviders } from "../../../testing/story-utils";
import {
  briefModelPlan,
  briefPrepared,
  briefWithPlan,
  briefWithRequest,
  preparedFor,
} from "./fixtures";
import { About, CompanyArc, Headline, LikelyAsks, PlanRun } from "./plan";
import "./meetingbrief.css";

// The preparation plan's parts, out of the drawer, in the drawer's order.
//
// A plan the model wrote carries the ✦ and indigo ink on its labels and step
// numbers. A composed plan keeps them neutral, its watch-out in warning ink.

type MeetingBrief = components["schemas"]["MeetingBrief"];
type MeetingPlan = NonNullable<MeetingBrief["plan"]>;

// Read through a function rather than a cast: a fixture that stops carrying a
// plan fails here instead of quietly rendering an empty frame.
function planOf(brief: MeetingBrief): MeetingPlan {
  const { plan } = brief;
  if (!plan) {
    throw new Error("this fixture carries no preparation plan");
  }
  return plan;
}

const meta: Meta<typeof Headline> = {
  title: "Records/Record 360/Meeting brief/Plan",
  component: Headline,
};
export default meta;
type Story = StoryObj<typeof Headline>;

function plan(brief: MeetingBrief) {
  return () => {
    // The parts take their plan as a prop and fetch nothing; the stub keeps a
    // stray read from leaving the iframe.
    installFetchStub({});
    const it = planOf(brief);
    return (
      <StoryProviders>
        <div className="mb-sheet" style={{ maxWidth: 800 }}>
          <Headline brief={brief} onOpenRecord={() => {}} />
          <About brief={brief} />
          <PlanRun plan={it} onOpenRecord={() => {}} />
          <LikelyAsks
            plan={it}
            name={preparedFor.name}
            onOpenRecord={() => {}}
          />
          <CompanyArc
            plan={it}
            company={preparedFor.companyName}
            onOpenRecord={() => {}}
            // A fixed day, never a formatted clock: `make fe-clock-drift` runs
            // the suite at +200 days and requires the same verdict.
            formatDay={(iso) => iso.slice(0, 10)}
          />
        </div>
      </StoryProviders>
    );
  };
}

/** The deterministic plan: neutral labels, the objective as the headline, the
 *  opening as the run's one step, and the history ending at this meeting. */
export const Composed: Story = { render: plan(briefWithPlan) };

/** The model's own plan: ✦ labels and indigo step numbers, nothing tinted. */
export const ModelWritten: Story = { render: plan(briefModelPlan) };

/** The model's plan in the dark theme, where `--aiText` and `--aiMed` on the
 *  page ground are the pair the dark accent lift moves first. */
export const ModelWrittenDark: Story = {
  globals: { theme: "dark" },
  render: plan(briefModelPlan),
};

/** A booking the buyer asked for: what they want leads, then the outcome and
 *  the ranked questions with what to listen for. */
export const BuyerRequest: Story = { render: plan(briefWithRequest) };

/** The same request in the dark theme. */
export const BuyerRequestDark: Story = {
  globals: { theme: "dark" },
  render: plan(briefWithRequest),
};

/** Every part a model plan can carry: the request, the questions, the watch-out
 *  with say, show and avoid, what they may ask, and a four-stop history. */
export const Full: Story = { render: plan(briefPrepared) };

/** The full plan in the dark theme: the avoid column's danger ink and the
 *  timeline's accent stop on the dark ground. */
export const FullDark: Story = {
  globals: { theme: "dark" },
  render: plan(briefPrepared),
};
