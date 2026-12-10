// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { StoryProviders } from "../../testing/story-utils";
import { ProjectStageChip } from "./projectstagechip";
import { deliveringProject360 } from "./projectstanding.fixtures";

afterEach(cleanup);

function chip(onMove?: (to: string) => void) {
  render(
    <StoryProviders>
      <ProjectStageChip view={deliveringProject360()} onMove={onMove} />
    </StoryProviders>,
  );
  fireEvent.click(screen.getByRole("button", { name: /Phase: Delivering/ }));
  return within(screen.getByRole("group", { name: "Phase" }));
}

it("writes each phase's days and a dash for a phase never reached", () => {
  const ladder = chip();
  expect(ladder.getByText("31 days")).toBeTruthy();
  expect(ladder.getByText("134 days · now")).toBeTruthy();
  // Pursuing was skipped; Closed is a way out and carries no line.
  expect(ladder.getAllByText("—")).toHaveLength(1);
});

it("puts the panel away before the move opens its dialog", () => {
  const onMove = vi.fn();
  const ladder = chip(onMove);
  fireEvent.click(ladder.getByTestId("project-step-closed"));
  expect(onMove).toHaveBeenCalledWith("closed");
  expect(screen.queryByRole("dialog")).toBeNull();
});
