// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { expect, waitFor } from "storybook/test";
import { Mark, useMarker } from "./marker";

/** A sentence that is its own root, as a masthead's sub-line is. */
function Marked({ children }: Readonly<{ children: ReactNode }>) {
  const marks = useMarker();
  return (
    <p ref={marks.ref} className="marker">
      {children}
      {marks.layers}
    </p>
  );
}

// Home's drawn marks: a highlight behind the figure the reader acts on, and a
// pen's underline, circle or box round each link, drawn once in reading order.
const meta: Meta<typeof Marked> = {
  title: "Components/Text and data display/Marker",
  component: Marked,
};
export default meta;

type Story = StoryObj<typeof Marked>;

const allMarks = (
  <>
    <Mark>8 deals</Mark>, 19 leads and 7 other things need you. Margince{" "}
    <Mark type="underline">suggests</Mark> three{" "}
    <Mark type="circle">follow-ups</Mark> before your{" "}
    <Mark type="box">11:00</Mark>.
  </>
);

/** Strokes drawn: one per marked line, and the hairline gone once each lands. */
async function drawn(canvasElement: HTMLElement, count: number) {
  await waitFor(() =>
    expect(canvasElement.querySelectorAll(".marker-ink")).toHaveLength(count),
  );
}

export const AllMarks: Story = {
  args: { children: allMarks },
  play: async ({ canvasElement }) => {
    await drawn(canvasElement, 4);
  },
};

export const Links: Story = {
  args: {
    children: (
      <>
        Julia Börs asked for the revised offer.{" "}
        <button type="button" className="quiet-link">
          Open task ▸
        </button>{" "}
        or{" "}
        <button type="button" className="quiet-link">
          Show
        </button>
        , and read{" "}
        <button type="button" className="quiet-link">
          everything the buying committee said this week ▸
        </button>
        .
      </>
    ),
  },
  play: async ({ canvasElement }) => {
    const links = [...canvasElement.querySelectorAll<HTMLElement>(".quiet-link")];
    await waitFor(() =>
      expect(links.every((link) => link.dataset.mark !== undefined)).toBe(true),
    );
    // A link too long for one line takes the underline, which follows a wrap.
    await expect(links.at(-1)?.dataset.mark).toBe("underline");
  },
};

export const DarkMode: Story = {
  args: { children: allMarks },
  globals: { theme: "dark" },
};

export const ReducedMotion: Story = {
  args: { children: allMarks },
  beforeEach: () => {
    const real = window.matchMedia;
    window.matchMedia = (query: string) =>
      real.call(window, query.includes("prefers-reduced-motion: reduce") ? "all" : query);
    return () => {
      window.matchMedia = real;
    };
  },
  play: async ({ canvasElement }) => {
    // browser: resolved-value, under reduced motion every pen stands at its end with no transition
    await drawn(canvasElement, 4);
    await waitFor(() => {
      const pens = [...canvasElement.querySelectorAll<SVGPathElement>("mask path")];
      expect(pens.every((pen) => pen.getAttribute("stroke-dashoffset") === "0")).toBe(true);
      expect(pens.every((pen) => pen.style.transition === "none")).toBe(true);
    });
  },
};
