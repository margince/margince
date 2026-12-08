// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { installFetchStub, StoryProviders } from "../../../testing/story-utils";
import { briefModel, briefReady } from "./fixtures";
import { Background, ContextRows, GlanceLine } from "./sections";
import "./meetingbrief.css";

// The brief's nine sections, out of the drawer.
//
// The connected drawer's frames (meetingbrief.stories.tsx) show these inside a
// portalled Modal, where every capture is the whole sheet. These render the
// same components inline, which is the story coverage the render gate asks for.
//
// The sections carry no tint in either frame. The head's writer badge says who
// wrote them, and the rows read as one sheet under the plan.

const meta: Meta<typeof ContextRows> = {
  title: "Records/Record 360/Meeting brief/Sections",
  component: ContextRows,
};
export default meta;
type Story = StoryObj<typeof ContextRows>;

function sections(brief: typeof briefReady) {
  return () => {
    // Nothing here fetches — the sections take their brief as a prop. The stub
    // is installed so a stray read cannot leave the iframe and resolve to
    // something that looks like an answer.
    installFetchStub({});
    return (
      <StoryProviders>
        <div className="mb-sheet" style={{ maxWidth: 800 }}>
          <GlanceLine brief={brief} />
          <ContextRows brief={brief} onOpenRecord={() => {}} />
          <Background brief={brief} onOpenRecord={() => {}} />
        </div>
      </StoryProviders>
    );
  };
}

/** Assembled without a model: five label and prose rows, then the background
 *  behind its disclosure. */
export const Composed: Story = { render: sections(briefReady) };

/** The model's own brief: the same rows, since the writer is named in the head. */
export const ModelWritten: Story = { render: sections(briefModel) };

/** The model's brief in the dark theme: the hairlines and secondary labels on
 *  the dark ground. */
export const ModelWrittenDark: Story = {
  globals: { theme: "dark" },
  render: sections(briefModel),
};
