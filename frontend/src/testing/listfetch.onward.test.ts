// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { afterEach, describe, expect, it, vi } from "vitest";
import type { ListFetchPage } from "../components/listquery.options";
import { listOpening } from "../components/listquery.options";
import { fetchPartnersPage } from "../features/companies/partners";
import { fetchTemplatesPage } from "../features/deals/offertemplates";
import { fetchProductsPage } from "../features/deals/products";

afterEach(() => {
  vi.restoreAllMocks();
});

/** The `limit` each read sent, in the order sent. */
function sentLimits(): string[] {
  const limits: string[] = [];
  vi.spyOn(globalThis, "fetch").mockImplementation((input, init) => {
    limits.push(
      new URL(new Request(input, init).url).searchParams.get("limit") ?? "",
    );
    return Promise.resolve(
      Response.json({ data: [], page: { has_more: false, next_cursor: null } }),
    );
  });
  return limits;
}

describe.each([
  ["products", fetchProductsPage],
  ["offer templates", fetchTemplatesPage],
  ["partners", fetchPartnersPage],
] as const)("the %s list", (_name, fetchPage: ListFetchPage<unknown>) => {
  it("asks for the widest read on a cursor read after the first", async () => {
    const limits = sentLimits();
    const query = listOpening(undefined, undefined);
    const signal = new AbortController().signal;
    await fetchPage(query, null, signal);
    await fetchPage(query, "next", signal, { onward: true });
    expect(limits).toEqual(["50", "200"]);
  });
});
