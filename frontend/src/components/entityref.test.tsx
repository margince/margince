/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { useQueryClient } from "@tanstack/react-query";
import { cleanup, screen } from "@testing-library/react";
import { type ReactNode, useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../i18n/en";
import { renderWithQueryClient } from "../testing/queryrender";
import { installFetchStub, jsonResponse } from "../testing/story-utils";
import { EntityRef } from "./entityref";
import { companyReferenceQuery } from "./entityref.queries";

const originalFetch = globalThis.fetch;
afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
});

// Fills the query cache before the reference first renders, as a page that
// already read the company would have.
function Seeded({ children }: Readonly<{ children: ReactNode }>) {
  const client = useQueryClient();
  useState(() =>
    client.setQueryData(companyReferenceQuery("o-cached").queryKey, {
      name: "Cached Company",
      archived: false,
      logo: null,
    }),
  );
  return children;
}

function show(kind: "company" | "contact" | "lead", id: string) {
  renderWithQueryClient(<EntityRef kind={kind} id={id} />);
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
    expect(screen.queryByText(en["record.archived"]) !== null).toBe(
      reference.archived,
    );
  },
);

it("names a company already in the cache without reading it again", async () => {
  const references = vi.fn(() =>
    jsonResponse({ title: "Unexpected read" }, 500),
  );
  installFetchStub({ "GET /records/references": references });
  renderWithQueryClient(
    <Seeded>
      <EntityRef kind="company" id="o-cached" />
    </Seeded>,
  );

  expect(
    await screen.findByRole("link", { name: "Cached Company" }),
  ).toBeVisible();
  expect(references).not.toHaveBeenCalled();
});
