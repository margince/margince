// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import type { StageStep } from "./stageladder";
import { LadderRun } from "./stageladder.run";
import "./stageladder.css";
import { en as englishCopy } from "../i18n/en";

// The scrolling run both ladder shapes draw, alone: where it comes to rest.
const meta: Meta<typeof LadderRun> = {
  title: "Components/Forms and input/Stage ladder run",
  component: LadderRun,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof LadderRun>;

const noop = () => undefined;

// Stage names have no length limit, so a current one can outgrow the run.
const LONG_NAME =
  "Commercial and technical due diligence with the buying committee";

const steps: StageStep[] = [
  "Qualified",
  "Discovery",
  "Proposal",
  LONG_NAME,
  "Negotiation",
  "Signature",
].map((label, index) => ({
  key: label,
  label,
  done: index < 3,
  current: index === 3,
  onPick: noop,
}));

function NarrowRun() {
  return (
    <div style={{ inlineSize: 360 }}>
      <LadderRun label="Stage" steps={steps}>
        <ol className="stage-ladder-steps">
          {steps.map((step) => (
            <li
              key={step.key}
              className="stage-ladder-step"
              aria-current={step.current ? "step" : undefined}
            >
              <span className="stage-ladder-label">{step.label}</span>
            </li>
          ))}
        </ol>
      </LadderRun>
    </div>
  );
}

/**
 * A current stage wider than the run. Centred, its name would start and end
 * under the two fades; the run rests on its start, just past the start fade.
 */
export const CurrentStageWiderThanTheRun: Story = {
  render: () => <NarrowRun />,
  play: async ({ canvasElement }) => {
    // browser: layout, the run scrolls the current rung to its start
    const canvas = within(canvasElement);
    const run = await canvas.findByRole("region", { name: "Stage" });
    await canvas.findByRole("button", {
      name: englishCopy["stageLadder.earlier"],
    });
    const here = canvas.getByText(LONG_NAME).closest("li");
    if (!here) {
      throw new Error("The current stage drew no rung.");
    }
    const room = Number.parseFloat(
      getComputedStyle(run).scrollPaddingInlineStart,
    );
    await expect(here.getBoundingClientRect().width).toBeGreaterThan(
      run.clientWidth,
    );
    await waitFor(() =>
      expect(
        Math.abs(
          here.getBoundingClientRect().left -
            (run.getBoundingClientRect().left + room),
        ),
      ).toBeLessThanOrEqual(1),
    );
  },
};

// Waits for the run to rest. `offRest` reads how far the current rung's start
// then sits from that rest, just past the start fade.
async function restingRun(canvasElement: HTMLElement) {
  const canvas = within(canvasElement);
  const run = await canvas.findByRole("region", { name: "Stage" });
  const here = canvas.getByText(LONG_NAME).closest("li");
  const earlier = canvas.getByText("Discovery").closest("li");
  if (!here || !earlier) {
    throw new Error("The run drew no current or earlier rung.");
  }
  const style = getComputedStyle(run);
  const offRest = () => {
    const room = Number.parseFloat(style.scrollPaddingInlineStart);
    const box = here.getBoundingClientRect();
    const runBox = run.getBoundingClientRect();
    return style.direction === "rtl"
      ? Math.abs(runBox.right - room - box.right)
      : Math.abs(box.left - (runBox.left + room));
  };
  await waitFor(() => expect(offRest()).toBeLessThanOrEqual(1));
  return { canvas, run, earlier, offRest };
}

// Two layout frames: long enough for a resize observer to have answered.
function frames() {
  return new Promise((resolve) =>
    requestAnimationFrame(() => requestAnimationFrame(resolve)),
  );
}

/**
 * An earlier stage that grows after the run came to rest, as one does when
 * its font arrives late. The run settles again on the current stage.
 */
export const SettlesAgainWhenAnEarlierStageGrows: Story = {
  render: () => <NarrowRun />,
  play: async ({ canvasElement }) => {
    // browser: layout, the run returns to its rest after a rung widens
    const { earlier, offRest } = await restingRun(canvasElement);
    earlier.style.paddingInlineEnd = "80px";
    await expect(offRest()).toBeGreaterThan(40);
    await waitFor(() => expect(offRest()).toBeLessThanOrEqual(1));
  },
};

/**
 * Once the reader pages the run, a stage that grows leaves the run where the
 * reader put it.
 */
export const ReaderPlaceHoldsWhenAStageGrows: Story = {
  render: () => <NarrowRun />,
  play: async ({ canvasElement }) => {
    // browser: layout, a paged run keeps its scroll after a rung widens
    const { canvas, run, earlier } = await restingRun(canvasElement);
    await userEvent.click(
      canvas.getByRole("button", { name: englishCopy["stageLadder.earlier"] }),
    );
    await waitFor(() => expect(run.scrollLeft).toBe(0));
    earlier.style.paddingInlineEnd = "80px";
    await frames();
    await expect(run.scrollLeft).toBe(0);
  },
};

/** A right-to-left run rests the wide current stage just past its start fade. */
export const RightToLeftRun: Story = {
  render: () => (
    <div dir="rtl">
      <NarrowRun />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the run rests the current rung at its right-hand start
    const { offRest } = await restingRun(canvasElement);
    await expect(offRest()).toBeLessThanOrEqual(1);
  },
};
