// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient } from "@tanstack/react-query";
import { expect, it } from "vitest";
import { invalidateHealthAffecting } from "./healthwrites";
import { homeDealsKeyFor } from "./homedeals";

it("stales the write's own read, Home's read and system health together", async () => {
  const client = new QueryClient();
  const keys = [
    ["automations"],
    homeDealsKeyFor("seat"),
    ["system-health", "report"],
    ["deals"],
  ] as const;
  for (const key of keys) client.setQueryData(key, { ok: true });
  await invalidateHealthAffecting(client, ["automations"]);
  const stale = (key: readonly unknown[]) =>
    client.getQueryState(key)?.isInvalidated;
  expect(stale(["automations"])).toBe(true);
  expect(stale(homeDealsKeyFor("seat"))).toBe(true);
  expect(stale(["system-health", "report"])).toBe(true);
  expect(stale(["deals"])).toBe(false);
});
