/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { FactLine } from "./factline";

afterEach(cleanup);

it("reads as its facts with a dot between two of them", () => {
  const { container } = render(
    <FactLine facts={["Assigned to Ana", "Task created 2 Dec"]} />,
  );
  expect(container.textContent).toBe("Assigned to Ana · Task created 2 Dec");
});

it("draws nothing without a fact", () => {
  expect(render(<FactLine facts={[]} />).container.innerHTML).toBe("");
});
