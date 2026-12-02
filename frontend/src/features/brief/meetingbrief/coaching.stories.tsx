// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../../api/schema";
import { installFetchStub, StoryProviders } from "../../../testing/story-utils";
import { CoachPanel } from "./coaching";
import { briefManager } from "./fixtures";
import "./meetingbrief.css";

// The coaching layer, out of the drawer: what a LEAD reads over a teammate's
// meeting. Its presence is the server's answer and never a client's question,
// so there is no "off" frame to draw — a rep simply receives no layer.
//
// The panel's tint follows its writer: indigo when a model wrote the coaching,
// the accent when it was composed over the records.

type MeetingBrief = components["schemas"]["MeetingBrief"];
type Coaching = NonNullable<
  NonNullable<MeetingBrief["plan"]>["manager_coaching"]
>;

// Read through a function rather than a cast: a fixture that stops carrying the
// layer fails here instead of quietly rendering nothing.
function coachingOf(brief: MeetingBrief): Coaching {
  const layer = brief.plan?.manager_coaching;
  if (!layer) {
    throw new Error("this fixture carries no coaching layer");
  }
  return layer;
}

const coaching = coachingOf(briefManager);

const meta: Meta<typeof CoachPanel> = {
  title: "Records/Record 360/Meeting brief/Coaching",
  component: CoachPanel,
};
export default meta;
type Story = StoryObj<typeof CoachPanel>;

function layer(writtenByModel: boolean) {
  return () => {
    // The panel takes the layer as a prop and fetches nothing; the stub keeps a
    // stray read from leaving the iframe.
    installFetchStub({});
    return (
      <StoryProviders>
        <div className="mb-stack" style={{ maxWidth: 665 }}>
          <CoachPanel coaching={coaching} writtenByModel={writtenByModel} />
        </div>
      </StoryProviders>
    );
  };
}

/** The model's coaching: the panel is indigo, and the head still says which
 *  view a lead is in rather than who wrote it. */
export const ModelWritten: Story = { render: layer(true) };

/** The same layer composed over the records: the panel takes the accent. */
export const Composed: Story = { render: layer(false) };

/** The model's coaching in the dark theme, where the indigo band and the
 *  panel's own ground sit closest together. */
export const ModelWrittenDark: Story = {
  globals: { theme: "dark" },
  render: layer(true),
};
