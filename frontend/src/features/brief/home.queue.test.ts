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

it.each([
  ["customer_waiting", "mail"],
  ["awaiting_reply", "sent"],
] as const)("uses %s when a task shares the message ID", (source, kind) => {
  const item = taskRow("m", "Confirm dates");
  const home = homeDeals([], [item, { ...item, source }], {
    review: {
      coverage: "complete",
      first: `${kind}:m`,
      decisions: [
        { obligation: `${kind}:m`, action: "act", why: "Reply by noon." },
      ],
    },
  });
  expect(
    buildQueue(home, 0, "en", browserZone()).map((entry) => entry.key),
  ).toEqual([`${source}:m`, "task:m"]);
});
