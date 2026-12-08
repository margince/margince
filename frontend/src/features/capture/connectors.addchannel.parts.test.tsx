/** @vitest-environment happy-dom */
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useNamedGone } from "./connectors.addchannel.parts";

afterEach(cleanup);

/** A list whose reads the test finishes by hand. */
function list() {
  const reads: Array<() => void> = [];
  return {
    isSuccess: true,
    isFetching: false,
    refetch: vi.fn(
      () => new Promise<unknown>((done) => reads.push(() => done(undefined))),
    ),
    finishRead: () => act(async () => reads.shift()?.()),
  };
}

describe("whether what the address names is gone", () => {
  it("reads a cached list that lacks it again before calling it gone", async () => {
    const cached = list();
    const { result } = renderHook(() => useNamedGone(cached, "oa-2", false));
    expect(result.current).toBe(false);
    expect(cached.refetch).toHaveBeenCalledTimes(1);
    await cached.finishRead();
    expect(result.current).toBe(true);
  });

  it("is not gone once the fresh read names it", async () => {
    const cached = list();
    let found = false;
    const { result, rerender } = renderHook(() =>
      useNamedGone(cached, "oa-2", found),
    );
    found = true;
    await cached.finishRead();
    rerender();
    expect(result.current).toBe(false);
  });

  it("asks again for each name the address switches to", async () => {
    const cached = list();
    let named = "oa-1";
    const { result, rerender } = renderHook(() =>
      useNamedGone(cached, named, false),
    );
    await cached.finishRead();
    expect(result.current).toBe(true);
    named = "oa-2";
    rerender();
    expect(result.current).toBe(false);
    expect(cached.refetch).toHaveBeenCalledTimes(2);
    await cached.finishRead();
    expect(result.current).toBe(true);
  });

  it("asks again for a name it called gone once another name was found between", async () => {
    const cached = list();
    let named = "oa-1";
    let found = false;
    const { result, rerender } = renderHook(() =>
      useNamedGone(cached, named, found),
    );
    await cached.finishRead();
    expect(result.current).toBe(true);
    named = "oa-2";
    found = true;
    rerender();
    named = "oa-1";
    found = false;
    rerender();
    expect(result.current).toBe(false);
    expect(cached.refetch).toHaveBeenCalledTimes(2);
  });

  it("asks again for a name it called gone once another missing name was asked between", async () => {
    const cached = list();
    let named = "oa-1";
    const { result, rerender } = renderHook(() =>
      useNamedGone(cached, named, false),
    );
    await cached.finishRead();
    expect(result.current).toBe(true);
    named = "oa-2";
    rerender();
    named = "oa-1";
    rerender();
    await cached.finishRead();
    expect(result.current).toBe(false);
    expect(cached.refetch).toHaveBeenCalledTimes(3);
    await cached.finishRead();
    expect(result.current).toBe(true);
  });
});
