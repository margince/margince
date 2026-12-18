/** @vitest-environment happy-dom */
import { renderHook } from "@testing-library/react";
import { expect, it } from "vitest";
import { useKnownContacts } from "./contactmeetings.names";

it("names the contact once, and not at all while the read has no name", () => {
  const named = renderHook(() => useKnownContacts("p-1", "Dana Buyer"));
  expect([...named.result.current]).toEqual([["p-1", "Dana Buyer"]]);
  expect(
    renderHook(() => useKnownContacts("p-1", undefined)).result.current.size,
  ).toBe(0);
  expect(
    renderHook(() => useKnownContacts(undefined, "Dana")).result.current.size,
  ).toBe(0);
});

it("keeps the same map while the name is unchanged", () => {
  const { result, rerender } = renderHook(() =>
    useKnownContacts("p-1", "Dana"),
  );
  const first = result.current;
  rerender();
  expect(result.current).toBe(first);
});
