// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { settleEach } from "./scheduledsends.bulkmove";

const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

it("keeps at most four writes open and hands outcomes back in input order", async () => {
  const open = new Map<number, (written: string) => void>();
  let most = 0;
  const items = Array.from({ length: 10 }, (_, index) => index);
  const settled = settleEach(
    items,
    (item) =>
      new Promise<string>((resolve) => {
        open.set(item, resolve);
        most = Math.max(most, open.size);
      }),
  );
  // The newest open write answers first, so answers arrive out of order.
  while (open.size > 0) {
    const [item, answer] = [...open].at(-1) ?? [];
    if (item === undefined || !answer) break;
    open.delete(item);
    answer(`send-${item}`);
    await settle();
  }

  expect(await settled).toEqual(items.map((item) => `send-${item}`));
  expect(most).toBe(4);
});
