// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { WAITING } from "../../testing/scheduledsends.testkit";
import type { ScheduledSend } from "./scheduledqueue";
import { settleEach } from "./scheduledsends.bulkmove";

const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

it("keeps at most four writes open and hands outcomes back in input order", async () => {
  const open = new Map<number, (send: ScheduledSend | null) => void>();
  let most = 0;
  const items = Array.from({ length: 10 }, (_, index) => index);
  const settled = settleEach(
    items,
    (item) =>
      new Promise<ScheduledSend>((resolve, reject) => {
        open.set(item, (send) =>
          send ? resolve(send) : reject(new Error(`refused ${item}`)),
        );
        most = Math.max(most, open.size);
      }),
  );
  // The newest open write answers first, so answers arrive out of order.
  while (open.size > 0) {
    const [item, answer] = [...open].at(-1) ?? [];
    if (item === undefined || !answer) break;
    open.delete(item);
    answer(item === 5 ? null : { ...WAITING, id: `send-${item}` });
    await settle();
  }

  const outcomes = await settled;
  expect(most).toBe(4);
  expect(
    outcomes.map((outcome) => (outcome.ok ? outcome.send.id : "refused")),
  ).toEqual(items.map((item) => (item === 5 ? "refused" : `send-${item}`)));
});
