// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { DealStageChip } from "./dealstagechip";
import { drifting, stageHistory } from "./dealstanding.fixtures";

afterEach(cleanup);

it("opens the pipeline from the stage chip, and puts it away on a move", async () => {
  installFetchStub({
    "GET /me": meRoute({ deal: ["read", "update"] }),
    "GET /field-history": stageHistory,
  });
  const onAdvance = vi.fn();
  render(
    <StoryProviders>
      <DealStageChip
        inputs={{ ...drifting, ladder: { ...drifting.ladder, onAdvance } }}
      />
    </StoryProviders>,
  );
  const stage = drifting.stages.find(
    (each) => each.id === drifting.deal.stage_id,
  );
  fireEvent.click(
    screen.getByRole("button", { name: `Stage: ${stage?.name}` }),
  );
  const wonStage = drifting.stages.find((each) => each.semantic === "won");
  fireEvent.click(
    await screen.findByRole("button", { name: wonStage?.name ?? "" }),
  );
  expect(onAdvance).toHaveBeenCalledWith(
    expect.objectContaining({ semantic: "won" }),
  );
  expect(screen.queryByRole("dialog")).toBeNull();
});
