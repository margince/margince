/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { ToastProvider } from "../../design-system/toast";
import { taskRow } from "../../testing/brief.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { QuietDismissAll } from "./worklist.dismissall";

afterEach(cleanup);

const quiet = (id: string) => ({
  ...taskRow(id, `Contact ${id}`),
  source: "relationship_decay" as const,
  actions: ["open" as const, "dismiss" as const],
});

function show(rows: ReturnType<typeof quiet>[]) {
  render(
    <StoryProviders>
      <ToastProvider>
        <QuietDismissAll rows={rows} />
      </ToastProvider>
    </StoryProviders>,
  );
}

it("draws one button when two quiet relationships are listed", () => {
  show([quiet("a"), quiet("b")]);
  expect(screen.getByRole("button")).toBeVisible();
});

it("draws no button when a single row has its own verb", () => {
  show([quiet("a")]);
  expect(screen.queryByRole("button")).toBeNull();
});
