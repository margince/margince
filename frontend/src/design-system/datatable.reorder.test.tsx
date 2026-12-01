/** @vitest-environment happy-dom */

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, expect, it } from "vitest";
import { DataTable } from "./datatable";

afterEach(cleanup);

type Stage = Readonly<{ id: string; name: string; closing?: boolean }>;
const STAGES: readonly Stage[] = [
  { id: "q", name: "Qualified" },
  { id: "d", name: "Discovery" },
  { id: "p", name: "Proposal" },
  { id: "w", name: "Won", closing: true },
  { id: "l", name: "Lost", closing: true },
];

function Ladder() {
  const [stages, setStages] = useState(STAGES);
  return (
    <DataTable
      label="Stages"
      columns={[{ key: "name", header: "Name", render: (s) => s.name }]}
      rows={[...stages]}
      rowKey={(stage) => stage.id}
      rowTestId={(stage) => `stage-${stage.id}`}
      reorder={{
        header: "Order",
        can: (stage) => !stage.closing,
        labels: {
          handle: (stage, position, count) =>
            `Move ${stage.name}, ${position} of ${count}`,
          moved: (stage, position, count) =>
            `${stage.name} is ${position} of ${count}`,
        },
        onReorder: (keys) =>
          setStages(keys.flatMap((key) => STAGES.filter((s) => s.id === key))),
      }}
    />
  );
}

it("walks a row down one place per press and stops above the closing rows", async () => {
  const user = userEvent.setup();
  render(<Ladder />);
  screen.getByRole("button", { name: "Move Qualified, 1 of 3" }).focus();

  await user.keyboard("{ArrowDown}");
  expect(screen.getByRole("button", { name: "Move Qualified, 2 of 3" })).toBe(
    document.activeElement,
  );

  await user.keyboard("{ArrowDown}{ArrowDown}");
  expect(screen.getByRole("button", { name: "Move Qualified, 3 of 3" })).toBe(
    document.activeElement,
  );
  expect(
    screen.getAllByRole("row").map((row) => row.dataset.testid ?? "head"),
  ).toEqual(["head", "stage-d", "stage-p", "stage-q", "stage-w", "stage-l"]);
});
