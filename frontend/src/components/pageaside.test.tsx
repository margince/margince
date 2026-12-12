// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { PageAsideProvider, usePageAside } from "./pageaside";

const KEY = "margince.pageAside.collapsed";

afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.restoreAllMocks();
});

// A record screen's shape: it claims the pane and draws its content only while
// the pane is open.
function Record() {
  const details = usePageAside();
  return details.open ? <aside>Nine fields and the tags.</aside> : null;
}

function record(screen: ReactNode = <Record />) {
  const view = render(
    <LocaleProvider initial="en">
      <PageAsideProvider>{screen}</PageAsideProvider>
    </LocaleProvider>,
  );
  return {
    ...view,
    pane: () => view.container.querySelector("aside"),
  };
}

// The pane holds the record's own facts, so it starts open until the reader
// folds it, and the fold is remembered.
describe("the details pane is open until folded", () => {
  it("starts open when nothing is remembered", () => {
    const { pane } = record();
    expect(pane()).not.toBeNull();
  });

  it("starts folded when the reader last folded it", () => {
    localStorage.setItem(KEY, "1");
    const { pane } = record();
    expect(pane()).toBeNull();
  });

  it("starts open when storage refuses to answer", () => {
    const refused = vi
      .spyOn(Storage.prototype, "getItem")
      .mockImplementation(() => {
        throw new Error("storage refused");
      });
    // Restored here: the afterEach restoreAllMocks left this prototype spy in
    // place, and the next case then read a refusing storage.
    try {
      const { pane } = record();
      expect(pane()).not.toBeNull();
    } finally {
      refused.mockRestore();
    }
  });

  it("starts open on a surface with no reader to remember", () => {
    const view = render(
      <LocaleProvider initial="en">
        <PageAsideProvider open>
          <Record />
        </PageAsideProvider>
      </LocaleProvider>,
    );
    expect(view.container.querySelector("aside")).not.toBeNull();
  });
});
