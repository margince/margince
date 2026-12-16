// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { stable } from "../../format/collate";
import { browserZone } from "../../format/timezone";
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
  const ids = buildQueue(home, 0, "en", browserZone()).map(
    (entry) => entry.key,
  );
  expect(ids[0]).toBe("task:c");
  expect(ids.sort(stable)).toEqual(["deal:a", "task:b", "task:c"]);
});

it("uses the reviewed message's identity even when a task shares its ID", () => {
  const item = taskRow("m", "Confirm dates");
  const home = homeDeals([], [item, { ...item, source: "customer_waiting" }], {
    review: {
      coverage: "complete",
      first: "mail:m",
      decisions: [
        { obligation: "mail:m", action: "act", why: "Reply by noon." },
      ],
    },
  });
  expect(
    buildQueue(home, 0, "en", browserZone()).map((entry) => entry.key),
  ).toEqual(["customer_waiting:m", "task:m"]);
});
