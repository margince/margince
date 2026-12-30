/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { openTasksQuery, useOpenTasks } from "../lib/opentasks";
import { createQueryClient } from "../lib/queryclient";
import { jsonResponse } from "../testing/story-utils";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("reads the open tasks again on mount, even over an answer still fresh", async () => {
  const fetch = vi.fn(async () =>
    jsonResponse({
      data: [{ id: "t", kind: "task", subject: "Send contract" }],
      page: { has_more: false },
    }),
  );
  vi.stubGlobal("fetch", fetch);
  const client = createQueryClient();
  client.setQueryData(openTasksQuery("deal", "d").queryKey, []);
  const { result } = renderHook(() => useOpenTasks("deal", "d"), {
    wrapper: ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    ),
  });
  await waitFor(() => expect(result.current.data).toHaveLength(1));
  expect(fetch).toHaveBeenCalledTimes(1);
  client.clear();
});
