// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { backendFor, ROUTING_READER, render } from "./ai-routing.testkit";
import { TiersTable } from "./ai-routing-lane";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("TiersTable", () => {
  it("names each tier in words, never by its key", async () => {
    const { fetchMock } = backendFor(ROUTING_READER);
    vi.stubGlobal("fetch", fetchMock);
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
    // No lane opens, so no empty column of verbs.
    expect(
      screen.queryByRole("columnheader", { name: en["table.actions"] }),
    ).toBeNull();
  });

  it.each([
    [true, en["aiRouting.editNamed"]],
    [false, en["aiRouting.openNamed"]],
  ])(
    "names a lane's verb by what it does, canManage %s",
    async (canManage, verb) => {
      const { fetchMock } = backendFor(ROUTING_READER);
      vi.stubGlobal("fetch", fetchMock);
      render(
        <TiersTable
          lanes={[
            {
              name: "premium",
              lane: "chat",
              binding: { provider: "anthropic", model: "claude-opus-4-8" },
              onEdit: () => undefined,
            },
          ]}
          health={undefined}
          features={undefined}
          catalogue={undefined}
          canManage={canManage}
        />,
      );

      expect(
        await screen.findByRole("button", {
          name: verb.replace("{name}", en["aiTier.premium"]),
        }),
      ).toBeInTheDocument();
    },
  );
});
