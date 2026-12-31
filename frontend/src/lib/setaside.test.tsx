// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, it } from "vitest";
import { ToastProvider } from "../design-system/toast";
import { LocaleProvider } from "../i18n";
import { useSetAside } from "./setaside";

afterEach(cleanup);

function wrapper({ children }: { children: ReactNode }) {
  return (
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <ToastProvider>{children}</ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>
  );
}

/** The hook over writes that each wait for the test to answer them. */
function held() {
  const answers = new Map<string, PromiseWithResolvers<void>>();
  const { result } = renderHook(
    () =>
      useSetAside<string>({
        setAside: (item) => {
          const answer = Promise.withResolvers<void>();
          answers.set(item, answer);
          return answer.promise;
        },
        restore: async () => undefined,
        refresh: async () => undefined,
        idOf: (item) => item,
      }),
    { wrapper },
  );
  const of = (item: string) => result.current.deferOf(item);
  const press = async (item: string) => {
    act(() => of(item).onDefer());
    await waitFor(() => expect(answers.has(item)).toBe(true));
  };
  return { of, press, answers };
}

it("holds each item until its own write is answered", async () => {
  const { of, press, answers } = held();
  await press("a");
  await press("b");
  expect([of("a").pending, of("b").pending]).toEqual([true, true]);

  answers.get("b")?.resolve();

  await waitFor(() => expect(of("b").pending).toBe(false));
  expect(of("a").pending).toBe(true);
});

it("keeps the refusal of the item that was refused, whatever was pressed since", async () => {
  const { of, press, answers } = held();
  const refusal = new Error("refused");
  await press("a");
  await press("b");

  answers.get("a")?.reject(refusal);
  await waitFor(() => expect(of("a").failure).toBe(refusal));
  answers.get("b")?.resolve();
  await waitFor(() => expect(of("b").pending).toBe(false));

  expect(of("a")).toMatchObject({ failure: refusal, pending: false });
  expect(of("b").failure).toBeNull();
});

it("forgets a refusal once the item is pressed again", async () => {
  const { of, press, answers } = held();
  await press("a");
  answers.get("a")?.reject(new Error("refused"));
  await waitFor(() => expect(of("a").failure).not.toBeNull());

  await press("a");

  expect(of("a")).toMatchObject({ failure: null, pending: true });
});
