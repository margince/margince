// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// The way out of a record, pressed twice. The address store and the history
// are the real ones; each case gets them as a fresh page load has them.
let router: typeof import("./router");
let leaveRecord: typeof import("./listreturn").leaveRecord;
let leftRecord: typeof import("./listreturn").leftRecord;
let unwatch: () => void;

const DEAL = { screen: "deals", id: "d-1", id2: "activity" } as const;

beforeEach(async () => {
  vi.resetModules();
  router = await import("./router");
  ({ leaveRecord, leftRecord } = await import("./listreturn"));
  globalThis.history.replaceState(null, "", "#/home");
  unwatch = router.watchAddress(() => undefined);
  await arrive("#/deals");
  await arrive("#/deals/d-1");
  await arrive("#/deals/d-1/activity");
});

afterEach(() => {
  unwatch();
  vi.restoreAllMocks();
});

async function arrive(hash: string) {
  const moved = new Promise((resolve) =>
    globalThis.addEventListener("hashchange", resolve, { once: true }),
  );
  globalThis.location.hash = hash;
  await moved;
}

describe("leaveRecord pressed twice", () => {
  it("starts one traversal while the browser has not landed yet", () => {
    const go = vi
      .spyOn(globalThis.history, "go")
      .mockImplementation(() => undefined);

    leaveRecord(DEAL);
    leaveRecord(DEAL);

    expect(go.mock.calls).toEqual([[-2]]);
    expect(globalThis.location.hash).toBe("#/deals/d-1/activity");
    go.mockRestore();
    globalThis.history.go(-2);
    expect(globalThis.location.hash).toBe("#/deals");
  });

  it("stays on the list when the second press comes after the landing", () => {
    leaveRecord(DEAL);
    expect(globalThis.location.hash).toBe("#/deals");

    leaveRecord(DEAL);

    expect(globalThis.location.hash).toBe("#/deals");
  });
});

describe("leftRecord", () => {
  it("holds once leaving has landed on the list", () => {
    leaveRecord(DEAL);

    expect(leftRecord(DEAL, globalThis.location.hash)).toBe(true);
  });

  it("does not hold for a bar still on the record, another tab ahead", () => {
    globalThis.history.back();
    expect(globalThis.location.hash).toBe("#/deals/d-1");

    expect(leftRecord(DEAL, globalThis.location.hash)).toBe(false);
  });
});

describe("a record's neighbours in the list it was opened from", () => {
  let walk: typeof import("./listreturn");
  const DEALS = Array.from({ length: 25 }, (_, at) => `#/deals/d${at + 1}`);
  const deal = (id: string) => ({ screen: "deals", id }) as const;
  const stand = (hash: string) => walk.rememberListAddress(hash);
  const openFromList = (list: string, record: string) => {
    stand(list);
    walk.rememberListOrder(list, DEALS);
    stand(record);
  };

  beforeEach(async () => {
    walk = await import("./listreturn");
    walk.forgetListAddresses();
  });

  it("are the rows drawn on either side of it", () => {
    openFromList("#/deals", "#/deals/d7");

    expect(walk.neighbourRecord(deal("d7"), 1)).toEqual(deal("d8"));
    expect(walk.neighbourRecord(deal("d7"), -1)).toEqual(deal("d6"));
  });

  it("are none past either end", () => {
    openFromList("#/deals", "#/deals/d1");
    expect(walk.neighbourRecord(deal("d1"), -1)).toBeUndefined();

    stand("#/deals");
    stand("#/deals/d25");
    expect(walk.neighbourRecord(deal("d25"), 1)).toBeUndefined();
  });

  it("are none for a record opened from Home, though a list drew it before", () => {
    stand("#/deals");
    walk.rememberListOrder("#/deals", DEALS);
    stand("#/home");
    stand("#/deals/d7");

    expect(walk.neighbourRecord(deal("d7"), 1)).toBeUndefined();
  });

  it("are none for a record loaded cold, or reached by a link from another", () => {
    walk.rememberListOrder("#/deals", DEALS);
    stand("#/deals/d7");
    expect(walk.neighbourRecord(deal("d7"), 1)).toBeUndefined();

    openFromList("#/deals", "#/deals/d7");
    stand("#/deals/d12");
    expect(walk.neighbourRecord(deal("d12"), 1)).toBeUndefined();
  });

  it("are none for a record opened from a board, which drew no rows", () => {
    stand("#/deals?view=table");
    walk.rememberListOrder("#/deals?view=table", DEALS);
    stand("#/deals");
    stand("#/deals/d7");

    expect(walk.neighbourRecord(deal("d7"), 1)).toBeUndefined();
  });

  it("are none once the list narrowed to no rows", () => {
    stand("#/deals");
    walk.rememberListOrder("#/deals", DEALS);
    walk.rememberListOrder("#/deals?q=none", []);
    stand("#/deals?q=none");
    stand("#/deals/d7");

    expect(walk.neighbourRecord(deal("d7"), 1)).toBeUndefined();
  });

  it("last through a step and another tab of the same record", () => {
    openFromList("#/deals", "#/deals/d7");

    walk.stepToRecord(deal("d8"));
    stand(globalThis.location.hash);
    expect(globalThis.location.hash).toBe("#/deals/d8");
    stand("#/deals/d8/activity");

    expect(walk.neighbourRecord(deal("d8"), 1)).toEqual(deal("d9"));
  });

  it("start no walk from a list drawn on a record page", () => {
    stand("#/companies/c1");
    walk.rememberListOrder("#/companies/c1", [
      "#/contacts/p1",
      "#/contacts/p2",
    ]);
    stand("#/contacts/p1");

    expect(walk.neighbourRecord({ screen: "contacts", id: "p1" }, 1)).toBe(
      undefined,
    );
  });

  it("reach a reader that watches them once the record is opened", () => {
    const view = renderHook(() => walk.useNeighbourRecord(deal("d7"), 1));
    expect(view.result.current).toBeUndefined();

    act(() => openFromList("#/deals", "#/deals/d7"));

    expect(view.result.current).toEqual(deal("d8"));
  });
});
