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

// `focusable` draws each rung as a button, as the ladder does for a reader
// who may move the record.
function NarrowRun({ focusable = false }: Readonly<{ focusable?: boolean }>) {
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
              {focusable ? (
                <button type="button" className="stage-ladder-label">
                  {step.label}
                </button>
              ) : (
                <span className="stage-ladder-label">{step.label}</span>
              )}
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

// The Tab starts outside the run, on the later button. Only the focus landing
// on the last stage tells the run a reader came.
async function focusLastStage(canvasElement: HTMLElement) {
  const { canvas, run, earlier } = await restingRun(canvasElement);
  canvas
    .getByRole("button", { name: englishCopy["stageLadder.later"] })
    .focus();
  await userEvent.tab({ shift: true });
  const last = canvas.getByRole("button", { name: "Signature" });
  await expect(last).toHaveFocus();
  const inView = () => {
    const box = last.getBoundingClientRect();
    const runBox = run.getBoundingClientRect();
    return box.left >= runBox.left - 1 && box.right <= runBox.right + 1;
  };
  await waitFor(() => expect(inView()).toBe(true));
  return { earlier, inView, run };
}

/**
 * A reader who Shift+Tabs back onto the last stage keeps it in view while an
 * earlier stage grows.
 */
export const FocusedStageStaysInViewWhenAStageGrows: Story = {
  render: () => <NarrowRun focusable />,
  play: async ({ canvasElement }) => {
    // browser: keys, Shift+Tab scrolls the last rung in and a resize keeps it there
    const { earlier, inView } = await focusLastStage(canvasElement);
    earlier.style.paddingInlineEnd = "80px";
    await frames();
    await expect(inView()).toBe(true);
  },
};

/**
 * A reader who focused a stage and then scrolled the page past the ladder
 * stays where they scrolled while a stage grows.
 */
export const FocusedStageLeavesThePageWhereItWas: Story = {
  render: () => (
    <div style={{ blockSize: "300vh" }}>
      <NarrowRun focusable />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, keeping a focused rung in view never scrolls the page
    const { earlier, inView } = await focusLastStage(canvasElement);
    globalThis.scrollTo(0, 600);
    await waitFor(() => expect(globalThis.scrollY).toBe(600));
    earlier.style.paddingInlineEnd = "80px";
    await frames();
    await expect(globalThis.scrollY).toBe(600);
    await expect(inView()).toBe(true);
    globalThis.scrollTo(0, 0);
  },
};

/**
 * A reader who scrolls the run away from the stage that holds focus sees it
 * again once a stage grows: keys still act on it.
 */
export const FocusOutranksAScrollWhenAStageGrows: Story = {
  render: () => <NarrowRun focusable />,
  play: async ({ canvasElement }) => {
    // browser: keys, a resize brings the focused rung back after a scroll away
    const { earlier, inView, run } = await focusLastStage(canvasElement);
    // A web font landing now would be a resize of its own, before the one below.
    await document.fonts.ready;
    const scrolled = new Promise((resolve) =>
      run.addEventListener("scroll", resolve, { once: true }),
    );
    run.scrollLeft = 0;
    await scrolled;
    await expect(inView()).toBe(false);
    earlier.style.paddingInlineEnd = "80px";
    await frames();
    await expect(inView()).toBe(true);
  },
};

/** A reader who tabs through the run without scrolling it leaves its rest to the run. */
export const FocusThatMovedNothingHandsTheRestBack: Story = {
  render: () => <NarrowRun />,
  play: async ({ canvasElement }) => {
    // browser: keys, Tab onto the run and off again keeps it settling
    const { run, earlier, offRest } = await restingRun(canvasElement);
    run.focus();
    await userEvent.tab();
    await expect(run).not.toHaveFocus();
    earlier.style.paddingInlineEnd = "80px";
    await expect(offRest()).toBeGreaterThan(40);
    await waitFor(() => expect(offRest()).toBeLessThanOrEqual(1));
  },
};

/**
 * An earlier stage that shrinks while the run rests near its end. The browser
 * clamps the run first; it then settles again on the current stage.
 */
export const SettlesAgainWhenAnEarlierStageShrinks: Story = {
  render: () => <NarrowRun />,
  play: async ({ canvasElement }) => {
    // browser: layout, the run returns to its rest after its scroll range shrinks
    const { earlier, offRest } = await restingRun(canvasElement);
    earlier.style.paddingInlineEnd = "400px";
    await waitFor(() => expect(offRest()).toBeLessThanOrEqual(1));
    earlier.style.paddingInlineEnd = "";
    await expect(offRest()).toBeGreaterThan(40);
    await waitFor(() => expect(offRest()).toBeLessThanOrEqual(1));
  },
};

/**
 * A wheel or swipe down the page over the run scrolls the page, never the run,
 * and leaves its rest to the run.
 */
export const PageScrollOverTheRunKeepsItsRest: Story = {
  render: () => (
    <div style={{ blockSize: "300vh" }}>
      <NarrowRun />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the run settles again after the page scrolls over it
    const { run, earlier, offRest } = await restingRun(canvasElement);
    const rest = run.scrollLeft;
    run.dispatchEvent(new WheelEvent("wheel", { deltaY: 120, bubbles: true }));
    run.dispatchEvent(new TouchEvent("touchstart", { bubbles: true }));
    globalThis.scrollTo(0, 120);
    await waitFor(() => expect(globalThis.scrollY).toBe(120));
    await expect(run.scrollLeft).toBe(rest);
    earlier.style.paddingInlineEnd = "80px";
    await expect(offRest()).toBeGreaterThan(40);
    await waitFor(() => expect(offRest()).toBeLessThanOrEqual(1));
    await expect(globalThis.scrollY).toBe(120);
    globalThis.scrollTo(0, 0);
  },
};

/**
 * An earlier stage grows as a later one shrinks by as much, so the list keeps
 * its width. The run still settles again on the current stage.
 */
export const SettlesAgainWhenTwoStagesTradeWidth: Story = {
  render: () => <NarrowRun />,
  play: async ({ canvasElement }) => {
    // browser: layout, the run returns to its rest when two rungs trade width
    const { canvas, earlier, offRest } = await restingRun(canvasElement);
    const later = canvas.getByText("Negotiation").closest("li");
    if (!later) {
      throw new Error("The run drew no later rung.");
    }
    later.style.paddingInlineEnd = "80px";
    await frames();
    await expect(offRest()).toBeLessThanOrEqual(1);
    earlier.style.paddingInlineEnd = "80px";
    later.style.paddingInlineEnd = "";
    await expect(offRest()).toBeGreaterThan(40);
    await waitFor(() => expect(offRest()).toBeLessThanOrEqual(1));
  },
};

/** A run the reader scrolled sideways stays where they left it. */
export const SidewaysScrollHoldsWhenAStageGrows: Story = {
  render: () => <NarrowRun />,
  play: async ({ canvasElement }) => {
    // browser: layout, a scroll the run did not make holds after a rung widens
    const { run, earlier } = await restingRun(canvasElement);
    const scrolled = new Promise((resolve) =>
      run.addEventListener("scroll", resolve, { once: true }),
    );
    run.scrollLeft = 0;
    await scrolled;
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
