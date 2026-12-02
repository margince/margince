// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../../api/schema";
import { installFetchStub, StoryProviders } from "../../../testing/story-utils";
import { briefModelPlan, briefWithPlan, briefWithRequest } from "./fixtures";
import {
  AboutPanel,
  CompanyArc,
  LikelyAsks,
  ObjectivePanel,
  Questions,
  TopRisk,
} from "./plan";
import "./meetingbrief.css";

// The preparation plan's panels, out of the drawer, in the drawer's order.
//
// A plan the model wrote is indigo on every panel, with the disclosure said
// once on the lead. The deterministic plan keeps the accent on the lead alone.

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

const meta: Meta<typeof ObjectivePanel> = {
  title: "Records/Record 360/Meeting brief/Plan",
  component: ObjectivePanel,
};
export default meta;
type Story = StoryObj<typeof ObjectivePanel>;

function plan(brief: MeetingBrief) {
  return () => {
    // The panels take their plan as a prop and fetch nothing; the stub keeps a
    // stray read from leaving the iframe.
    installFetchStub({});
    const it = planOf(brief);
    return (
      <StoryProviders>
        <div className="mb-stack" style={{ maxWidth: 665 }}>
          <AboutPanel brief={brief} onOpenRecord={() => {}} />
          <ObjectivePanel plan={it} onOpenRecord={() => {}} />
          <TopRisk plan={it} onOpenRecord={() => {}} />
          <Questions plan={it} onOpenRecord={() => {}} />
          <LikelyAsks plan={it} onOpenRecord={() => {}} />
          <CompanyArc
            plan={it}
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

/** The deterministic plan: the objective and the close in the accent, the arc,
 *  the asks, the branches and the gaps plain. */
export const Composed: Story = { render: plan(briefWithPlan) };

/** The model's own plan: indigo throughout, disclosed once on the objective. */
export const ModelWritten: Story = { render: plan(briefModelPlan) };

/** The model's plan in the dark theme — the indigo head band and the opener's
 *  recessed quotation are two elevations a darker palette compresses. */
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
