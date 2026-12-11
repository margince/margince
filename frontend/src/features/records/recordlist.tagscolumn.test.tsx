// @vitest-environment happy-dom
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import { tagsColumn } from "../../components/recordlist";
import { ABSENT } from "../../format/absent";
import { LocaleProvider, useT } from "../../i18n";
import { type GrantSpec, meFixture } from "../../testing/mefixture";

// The column three lists share. It lives in recordlist.tsx rather than in each
// screen for the reason that file was written: three lists once carried three
// copies of the Owner column, and the fix reached two of them.

type Row = { tags?: readonly { tag_id: string; name: string }[] };

function Harness({
  onColumn,
}: Readonly<{ onColumn: (sort?: string) => void }>) {
  const t = useT();
  const column = tagsColumn<Row>(t);
  onColumn(column.sort);
  return (
    <div>
      <span>{column.header}</span>
      <span>
        {column.cell({ tags: [{ tag_id: "t-1", name: "Key Account" }] })}
      </span>
    </div>
  );
}

describe("the shared Tags column", () => {
  it("draws the row's words in the cell, and does not offer a sort", () => {
    // Sorting a multi-value cell has to pick one of its values to sort by, and
    // whichever it picks the resulting order is a claim the row does not make.
    let sort: string | undefined = "unset";
    renderFor(
      {},
      <Harness
        onColumn={(value) => {
          sort = value;
        }}
      />,
    );
    expect(screen.getByText("Key Account")).toBeInTheDocument();
    expect(sort).toBeUndefined();
  });

  it("dashes a row with no tags only for a reader who may read tags", () => {
    expect(emptyCellFor({ tag: ["read"] })).toBe(ABSENT);
    expect(emptyCellFor({})).toBe("");
  });
});

// Renders `node` for a reader holding `allow`.
function renderFor(allow: GrantSpec, node: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: Infinity } },
  });
  client.setQueryData(["me"], meFixture({ allow }));
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{node}</LocaleProvider>
    </QueryClientProvider>,
  );
}

function EmptyCell() {
  const column = tagsColumn<Row>(useT());
  return <span data-testid="cell">{column.cell({})}</span>;
}

// The text of a tagless row's cell, for a reader holding `allow`.
function emptyCellFor(allow: GrantSpec): string {
  const { unmount } = renderFor(allow, <EmptyCell />);
  const text = screen.getByTestId("cell").textContent ?? "";
  unmount();
  return text;
}
