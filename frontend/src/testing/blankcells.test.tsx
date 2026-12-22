/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ListTable } from "../design-system/listtable";
import { render } from "../design-system/listtable.testkit";
import { blankCellGate } from "./blankcells";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

type Row = { id: string; name: string };

/** What the list logs while it draws, kept from the console of the run. */
function loggedBy(cell: (row: Row) => ReactNode): unknown[][] {
  const logged = vi.spyOn(console, "error").mockImplementation(() => {});
  render(
    <ListTable
      rows={[{ id: "r1", name: "Row 1" }]}
      columns={[
        { key: "name", header: "Name", fixed: true, cell: (row) => row.name },
        { key: "value", header: "Value", cell },
      ]}
      rowKey={(row) => row.id}
      unit="rows"
    />,
  );
  return logged.mock.calls;
}

describe("the blank cell gate", () => {
  it("fails a case whose list drew a blank cell, naming the column", () => {
    const gate = blankCellGate();
    for (const args of loggedBy(() => <span title="nothing">{null}</span>)) {
      gate.hear(args);
    }
    expect(() => gate.settle()).toThrow(/"value" drew a blank cell/);
    expect(() => gate.settle()).not.toThrow();
  });

  it("passes a case whose cells all hold a value or a mark", () => {
    const gate = blankCellGate();
    for (const args of loggedBy(() => null)) {
      gate.hear(args);
    }
    expect(() => gate.settle()).not.toThrow();
  });

  it("hears a log of any shape without throwing", () => {
    const gate = blankCellGate();
    expect(() => gate.hear([Object.create(null), Symbol("log")])).not.toThrow();
    expect(() => gate.settle()).not.toThrow();
  });
});
