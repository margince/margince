// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, type QueryKey } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";
import {
  companyContactsListKey,
  refreshCompanyContacts,
} from "./companycontacts.keys";

const ACME_READS: QueryKey[] = [
  ["company", "co-acme"],
  ["company360", "co-acme"],
  [companyContactsListKey("co-acme"), { q: "" }],
  ["company-coverage", "co-acme", null],
];

function cached(keys: readonly QueryKey[]): QueryClient {
  const client = new QueryClient();
  for (const key of keys) client.setQueryData(key, {});
  return client;
}

function stale(client: QueryClient, key: QueryKey): boolean | undefined {
  return client.getQueryState(key)?.isInvalidated;
}

describe("refreshCompanyContacts", () => {
  it("marks every read of the company's counts, roster and coverage stale", async () => {
    const client = cached([...ACME_READS, ["companies", "all"]]);

    await refreshCompanyContacts(client, "co-acme");

    for (const key of [...ACME_READS, ["companies", "all"]]) {
      expect(stale(client, key), JSON.stringify(key)).toBe(true);
    }
  });

  it("leaves another company's page as it was", async () => {
    const client = cached([
      ["company360", "co-other"],
      ["company-coverage", "co-other", null],
    ]);

    await refreshCompanyContacts(client, "co-acme");

    expect(stale(client, ["company360", "co-other"])).toBe(false);
    expect(stale(client, ["company-coverage", "co-other", null])).toBe(false);
  });

  it("refreshes only the companies list when no company is named", async () => {
    const client = cached([...ACME_READS, ["companies", "all"]]);

    await refreshCompanyContacts(client, undefined);

    expect(stale(client, ["companies", "all"])).toBe(true);
    for (const key of ACME_READS) expect(stale(client, key)).toBe(false);
  });
});
