// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// One judgement as a button: a task's is Done, and a company question's Done
// defers the row, so its button says Not now.

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { useT } from "../../i18n";
import { renderWithQueryClient } from "../../testing/queryrender";
import { DispositionButton } from "./worklist.verbbutton";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function Pair() {
  const t = useT();
  return (
    <div className="worklist-row-acts">
      <DispositionButton
        disposition="handled"
        source="task"
        writing={undefined}
        onPress={() => {}}
        t={t}
      />
      <DispositionButton
        disposition="handled"
        source="domain_question"
        writing={undefined}
        onPress={() => {}}
        t={t}
      />
    </div>
  );
}

it("names a task's judgement Done and a company question's Not now", () => {
  renderWithQueryClient(<Pair />);
  expect(screen.getByRole("button", { name: "Done" })).toBeVisible();
  expect(screen.getByRole("button", { name: "Not now" })).toBeVisible();
});
