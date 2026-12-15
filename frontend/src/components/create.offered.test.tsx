// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SEARCH_DEBOUNCE_MS } from "../design-system/debouncedsearch";
import type { CreateField, FormRows } from "./create.fields";
import { type NameOffer, usePrefilledPick } from "./create.offered";

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

type Answer = (offers: readonly NameOffer[]) => void;

describe("a pick prefilled from another answer", () => {
  it("is not kept for an answer that has since changed", async () => {
    const waiting = new Map<string, Answer>();
    const find = (key: string) =>
      new Promise<readonly NameOffer[]>((resolve) => waiting.set(key, resolve));
    const fields: CreateField[] = [
      {
        key: "company",
        labelText: "Company",
        type: "text",
        offers: {
          search: async () => [],
          pickedKey: "company_id",
          pickedHint: "create.companyPicked",
          prefill: {
            from: (rows) => rows.emails?.[0]?.email,
            find,
            hint: "create.companyPicked",
          },
        },
      },
    ];
    const rowsOf = (email: string): FormRows => ({ emails: [{ email }] });
    const { result, rerender } = renderHook(
      ({ email }) => usePrefilledPick(fields, {}, rowsOf(email)),
      { initialProps: { email: "a@alpha.test" } },
    );
    await act(() => vi.advanceTimersByTimeAsync(SEARCH_DEBOUNCE_MS));
    await act(async () =>
      waiting.get("a@alpha.test")?.([{ value: "alpha", label: "Alpha" }]),
    );
    expect(result.current).toEqual({ company: "Alpha", company_id: "alpha" });

    rerender({ email: "b@beta.test" });
    expect(result.current).toEqual({});
    await act(() => vi.advanceTimersByTimeAsync(SEARCH_DEBOUNCE_MS));
    expect(result.current).toEqual({});

    await act(async () =>
      waiting.get("b@beta.test")?.([{ value: "beta", label: "Beta" }]),
    );
    expect(result.current).toEqual({ company: "Beta", company_id: "beta" });
  });
});
