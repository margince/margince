// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { useEmploymentActions } from "./contactemployers";

type Employment = components["schemas"]["Contact360Employment"];

const brandt: Employment = {
  relationship_id: "rel-1",
  company_id: "o-1",
  company_name: "Brandt Automotive GmbH",
  is_current_primary: true,
};

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

// The server's answer to a new job at Nordlicht and to a removed one.
function stubApi() {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      if (request.method === "POST") {
        return json(
          {
            id: "rel-2",
            kind: "employment",
            contact_id: "p-1",
            company_id: "o-2",
            is_current_primary: false,
          },
          201,
        );
      }
      if (request.method === "DELETE")
        return new Response(null, { status: 204 });
      return json({ data: [], page: { has_more: false } });
    }),
  );
}

function mountActions() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  for (const id of ["o-1", "o-2"]) client.setQueryData(["company360", id], {});
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{children}</LocaleProvider>
    </QueryClientProvider>
  );
  const { result } = renderHook(() => useEmploymentActions("p-1"), {
    wrapper,
  });
  const stale = (id: string) =>
    client.getQueryState(["company360", id])?.isInvalidated;
  return { result, stale };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("a job written on a contact refreshes its company's page", () => {
  it("refreshes the company a new job is at", async () => {
    stubApi();
    const { result, stale } = mountActions();

    await act(() =>
      result.current.create.mutateAsync({
        kind: "employment",
        contact_id: "p-1",
        company_id: "o-2",
        source: "manual",
      }),
    );

    expect(stale("o-2")).toBe(true);
    expect(stale("o-1")).toBe(false);
  });

  it("refreshes the company a removed job was at", async () => {
    stubApi();
    const { result, stale } = mountActions();

    await act(() => result.current.remove.mutateAsync(brandt));

    expect(stale("o-1")).toBe(true);
    expect(stale("o-2")).toBe(false);
  });
});
