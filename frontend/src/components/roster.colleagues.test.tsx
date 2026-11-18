// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import { useColleagueNameOf } from "./roster";

// A history drawer renders again for each row that streams in; the name lookup
// it holds stays the same one until the roster itself answers anew.
describe("useColleagueNameOf", () => {
  it("names a colleague and keeps one lookup across renders", () => {
    const client = new QueryClient();
    client.setQueryData(["users"], {
      entries: [{ id: "u-1", display_name: "Ada Weber" }],
      partial: false,
    });
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    );
    const { result, rerender } = renderHook(() => useColleagueNameOf(), {
      wrapper,
    });
    const first = result.current;
    expect(first("u-1")).toBe("Ada Weber");
    expect(first("u-2")).toBeUndefined();
    rerender();
    expect(result.current).toBe(first);
  });
});
