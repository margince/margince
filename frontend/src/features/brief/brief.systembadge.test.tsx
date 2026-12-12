/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { en } from "../../i18n/en";
import {
  readingsDay,
  taskRow,
  wholeMeetings,
} from "../../testing/brief.fixtures";
import { render } from "../../testing/brief.testkit";
import { BriefCoverage } from "./briefcoverage";

afterEach(cleanup);

const rows = [taskRow("task-0", "Call Weber")];

it("says what stopped in the coverage note and opens the System view", () => {
  const day = readingsDay({}, rows, [
    wholeMeetings(0),
    {
      category: "system",
      considered: 3,
      total: 3,
      shown: 0,
      more_available: false,
    },
  ]);
  const { container } = render(<BriefCoverage day={day} />);
  expect(container.textContent).toContain(
    en["brief.coverage.system_other"].replace("{count}", "3"),
  );
  const link = screen.getByRole("link", {
    name: en["brief.coverage.systemOpen"],
  });
  expect(link.getAttribute("href")).toContain(
    "#/home?queue=1&queue_view=system",
  );
});

it("names no system issue on a day without any", () => {
  const { container } = render(<BriefCoverage day={readingsDay({}, rows)} />);
  expect(container.textContent).toBe("");
});
