// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { meFixture } from "../../testing/mefixture";
import { jsonResponse, render } from "./ai-routing.testkit";
import { TiersTable } from "./ai-routing-lane";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("TiersTable", () => {
  it("names each tier in words, never by its key", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const req =
          input instanceof Request ? input : new Request(String(input), init);
        if (req.url.endsWith("/v1/me")) return jsonResponse(meFixture());
        return jsonResponse({ window: "7d", group: "tier", rows: [] });
      }),
    );
    render(
      <TiersTable
        lanes={[
          {
            name: "cheap_cloud",
            lane: "chat",
            binding: { provider: "gemini", model: "gemini-2.5-flash" },
          },
          {
            name: "premium",
            lane: "chat",
            binding: { provider: "anthropic", model: "claude-opus-4-8" },
          },
          {
            name: "embeddings",
            lane: "embeddings",
            binding: { provider: "gemini", model: "gemini-embedding-001" },
          },
        ]}
        health={undefined}
        features={undefined}
        catalogue={undefined}
        canManage={false}
      />,
    );

    for (const name of ["Everyday cloud", "Premium", "Embedding model"]) {
      expect(await screen.findByText(name)).toBeInTheDocument();
    }
    for (const key of ["cheap_cloud", "premium", "embeddings"]) {
      expect(screen.queryByText(key)).toBeNull();
    }
  });
});
