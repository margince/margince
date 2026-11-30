/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { installFetchStub, jsonResponse } from "../testing/story-utils";
import { EntityRef } from "./entityref";
import { companyReferenceQuery } from "./entityref.queries";

const originalFetch = globalThis.fetch;
afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
});

function show(
  kind: "company" | "contact" | "lead",
  id: string,
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } }),
) {
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <EntityRef kind={kind} id={id} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

it.each([
  ["company", "o-1", { name: "Brandt Automotive GmbH", archived: false }],
  ["contact", "ct-1", { name: "Anna Weber", archived: true }],
  ["lead", "l-email", { name: "lead@example.com", archived: false }],
] as const)(
  "names a %s reference by the record it points at",
  async (kind, id, reference) => {
    installFetchStub({
      "GET /records/references": () =>
        jsonResponse({ data: [{ id, logo: null, ...reference }] }),
    });
    show(kind, id);

    expect(
      await screen.findByRole("link", { name: reference.name }),
    ).toBeVisible();
  },
);

it("names a company already in the cache without reading it again", async () => {
  const references = vi.fn(() =>
    jsonResponse({ title: "Unexpected read" }, 500),
  );
  installFetchStub({ "GET /records/references": references });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(companyReferenceQuery("o-cached").queryKey, {
    name: "Cached Company",
    archived: false,
    logo: null,
  });
  show("company", "o-cached", client);

  expect(
    await screen.findByRole("link", { name: "Cached Company" }),
  ).toBeVisible();
  expect(references).not.toHaveBeenCalled();
});
