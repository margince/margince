// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { afterEach, expect, it, vi } from "vitest";
import { jsonResponse } from "../testing/story-utils";
import { searchProjects } from "./projectsearch";

afterEach(() => {
  vi.unstubAllGlobals();
});

it("asks for the typed text and tells two projects of one name apart by their key", async () => {
  const asked: URL[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      asked.push(new URL(request.url));
      return jsonResponse({
        data: [
          { id: "pr-1", name: "Rollout", key: "BRA" },
          { id: "pr-2", name: "Rollout", key: null },
        ],
        page: { has_more: false },
      });
    }),
  );

  expect(await searchProjects("roll")).toEqual([
    { id: "pr-1", name: "Rollout · BRA" },
    { id: "pr-2", name: "Rollout" },
  ]);
  expect(asked.map((url) => url.searchParams.get("q"))).toEqual(["roll"]);
});
