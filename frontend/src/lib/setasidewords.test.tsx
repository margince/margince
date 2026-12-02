// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { meFixture } from "../testing/mefixture";
import { useMe } from "./session";
import { useSetAsideWords } from "./setasidewords";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function stubSeat(seat: "full" | "read") {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(
          JSON.stringify(meFixture({ seat, allow: { contact: ["update"] } })),
          { headers: { "Content-Type": "application/json" } },
        ),
    ),
  );
}

function wrapper({ children }: { children: ReactNode }) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{children}</LocaleProvider>
    </QueryClientProvider>
  );
}

async function wordsFor(viewOnly: boolean) {
  const { result } = renderHook(
    () => ({ me: useMe(), words: useSetAsideWords(viewOnly) }),
    { wrapper },
  );
  await waitFor(() => expect(result.current.me.isSuccess).toBe(true));
  return result.current.words;
}

it("offers a read seat no set-aside, since the server refuses its POST", async () => {
  stubSeat("read");
  expect(await wordsFor(true)).toBeUndefined();
});

it("tells a full seat that may not change the record the card hides for them alone", async () => {
  stubSeat("full");
  expect(await wordsFor(true)).toEqual({
    label: en["record.setAside.forMe"],
    hint: en["record.setAside.forMeHint"],
  });
});

it("offers the record's writer the plain set-aside", async () => {
  stubSeat("full");
  expect(await wordsFor(false)).toEqual({
    label: en["record.setAside.verb"],
  });
});
