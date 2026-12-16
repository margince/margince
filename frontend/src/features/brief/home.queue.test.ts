// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import { buildQueue } from "./home.queue";

it("moves the reviewed task ahead without losing a second task on the same day", () => {
  const home = homeDeals(
    [dealRow("a", "act_now")],
    [taskRow("b", "Send scope"), taskRow("c", "Call buyer")],
    {
      review: {
        coverage: "complete",
        first: "activity:c",
        decisions: [
          { obligation: "activity:c", action: "act", why: "The call is due." },
        ],
      },
    },
  );
  const ids = buildQueue(home, 0, "en", "UTC").map((entry) => entry.key);
  expect(ids[0]).toBe("task:c");
  expect(ids.sort()).toEqual(["deal:a", "task:b", "task:c"]);
});
