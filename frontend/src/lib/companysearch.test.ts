/** @vitest-environment happy-dom */
import { afterEach, expect, it, vi } from "vitest";
import { searchCompanies } from "./companysearch";

afterEach(() => vi.unstubAllGlobals());

it("offers the companies that match the typed name", async () => {
  const asked: URL[] = [];
  vi.stubGlobal("fetch", async (request: Request) => {
    asked.push(new URL(request.url));
    return Response.json({
      data: [{ id: "o-1", display_name: "Acme GmbH", writable: false }],
      page: { next_cursor: null, has_more: false },
    });
  });

  expect(await searchCompanies("acme")).toEqual([
    { id: "o-1", name: "Acme GmbH" },
  ]);
  expect(asked).toHaveLength(1);
  expect(asked[0].pathname).toMatch(/\/companies$/);
  expect(Object.fromEntries(asked[0].searchParams)).toEqual({
    q: "acme",
    limit: "10",
  });
});
