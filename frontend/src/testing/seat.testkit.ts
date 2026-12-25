// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryClient } from "@tanstack/react-query";
import { waitFor } from "@testing-library/react";
import { expect, vi } from "vitest";
import { meFixture } from "./mefixture";

// Who is signed in, for an Undo that asks the server before it writes.

export const READER = meFixture({
  allow: { activity: ["read", "create", "update"] },
});

/** What the server answers once another member signed in on this browser. */
export const NEXT_READER = {
  ...READER,
  user: { ...READER.user, id: "01a05500-0000-7000-8000-0000000000ff" },
};

/** Puts the reader in the cache, where the app has them before any screen. */
export function signIn(client: QueryClient): QueryClient {
  client.setQueryData(["me"], READER);
  return client;
}

/** Answers `/me` over the fetch a test already stubbed; `reader` is asked each time. */
export function answerSession(reader: () => unknown) {
  const rest = globalThis.fetch;
  vi.stubGlobal(
    "fetch",
    vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input instanceof Request ? input.url : input);
      return url.endsWith("/v1/me")
        ? Promise.resolve(Response.json(reader()))
        : rest(input, init);
    }),
  );
}

/** Waits until an Undo learned that its reader is gone, so silence is an answer. */
export async function undoRefusedForSeat(client: QueryClient) {
  await waitFor(() =>
    expect(client.getQueryState(["me"])?.isInvalidated).toBe(true),
  );
}

/** The same, for a mounted screen: it reads the session again and gets the other. */
export async function nextReaderSeen(client: QueryClient) {
  await waitFor(() =>
    expect(client.getQueryData(["me"])).toMatchObject({
      user: { id: NEXT_READER.user.id },
    }),
  );
}
