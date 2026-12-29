/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactNode, StrictMode, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { DataTable } from "./datatable";
import { Disclosure } from "./disclosure";
import { FileChip } from "./filechip";
import { Panel, PanelBody, PanelRow } from "./panel";
import { PipelineBoard } from "./pipelineboard";
import { LoadMoreButton } from "./querystates";
import { SettingList, SettingRow } from "./settingrow";

type Rows = readonly string[];
type Draw = (rows: Rows) => ReactNode;

/** A list of `pages`, one more on each press, with `draw` for what is loaded. */
function PagedList({
  pages,
  draw,
  band = false,
}: Readonly<{ pages: readonly Rows[]; draw: Draw; band?: boolean }>) {
  const [loaded, setLoaded] = useState(1);
  const hasNextPage = loaded < pages.length;
  const more = (
    <LoadMoreButton
      query={{
        hasNextPage,
        isFetchingNextPage: false,
        fetchNextPage: () => setLoaded(loaded + 1),
      }}
    />
  );
  return (
    <Panel title="Changes">
      {draw(pages.slice(0, loaded).flat())}
      {band ? hasNextPage && <PanelBody>{more}</PanelBody> : more}
    </Panel>
  );
}

const plain: Draw = (rows) => (
  <ul>
    {rows.map((row) => (
      <li key={row}>{row}</li>
    ))}
  </ul>
);

const show = (list: ReactNode) =>
  render(
    <StrictMode>
      <LocaleProvider initial="en">{list}</LocaleProvider>
    </StrictMode>,
  );

const more = () => screen.getByRole("button", { name: en["list.loadMore"] });

async function pressByKey(user: ReturnType<typeof userEvent.setup>) {
  more().focus();
  await user.keyboard("{Enter}");
}

const PAGES = [
  ["Anna", "Ben"],
  ["Cleo", "Dara"],
];

afterEach(cleanup);

describe("focus after a list's last page loads by keyboard", () => {
  it.each([
    ["the button itself leaves", false],
    ["the caller takes away the band around it", true],
  ])("lands on the first new row when %s", async (_, band) => {
    const user = userEvent.setup();
    show(<PagedList pages={PAGES} draw={plain} band={band} />);

    await pressByKey(user);

    await waitFor(() => expect(screen.getByText("Cleo")).toHaveFocus());
    expect(
      screen.queryByRole("button", { name: en["list.loadMore"] }),
    ).toBeNull();
  });

  it("does not scroll", async () => {
    const user = userEvent.setup();
    show(<PagedList pages={PAGES} draw={plain} />);
    more().focus();
    const focused = vi.spyOn(HTMLElement.prototype, "focus");

    await user.keyboard("{Enter}");

    await waitFor(() => expect(screen.getByText("Cleo")).toHaveFocus());
    expect(focused.mock.calls).toEqual([[{ preventScroll: true }]]);
    focused.mockRestore();
  });

  it("stays on the button while another page remains", async () => {
    const user = userEvent.setup();
    show(<PagedList pages={[...PAGES, ["Emre"]]} draw={plain} />);

    await pressByKey(user);
    expect(screen.getByText("Cleo")).toBeInTheDocument();
    expect(more()).toHaveFocus();

    await user.keyboard("{Enter}");
    await waitFor(() => expect(screen.getByText("Emre")).toHaveFocus());
  });

  it("lands on the last row when the last page brought none", async () => {
    const user = userEvent.setup();
    show(<PagedList pages={[["Anna", "Ben"], []]} draw={plain} />);

    await pressByKey(user);

    await waitFor(() => expect(screen.getByText("Ben")).toHaveFocus());
  });

  it("lands on the last record, not on a row inside it", async () => {
    const user = userEvent.setup();
    const withFields: Draw = (rows) => (
      <ul>
        {rows.map((row) => (
          <li key={row} tabIndex={-1} data-testid={row}>
            <ul>
              <li>Phone of {row}</li>
            </ul>
          </li>
        ))}
      </ul>
    );
    show(<PagedList pages={[["Anna", "Ben"], []]} draw={withFields} />);

    await pressByKey(user);

    await waitFor(() => expect(screen.getByTestId("Ben")).toHaveFocus());
  });

  it("lands on the list when it holds no row at all", async () => {
    const user = userEvent.setup();
    show(<PagedList pages={[[], []]} draw={() => <p>No match so far</p>} />);

    await pressByKey(user);

    await waitFor(() =>
      expect(screen.getByText("No match so far").parentElement).toHaveFocus(),
    );
  });

  it("leaves a row that took focus only for this as it was", async () => {
    const user = userEvent.setup();
    show(<PagedList pages={PAGES} draw={plain} />);
    await pressByKey(user);
    const row = screen.getByText("Cleo");
    await waitFor(() => expect(row).toHaveFocus());

    row.blur();

    expect(row.getAttributeNames()).toEqual([]);
  });

  it("keeps the row focusable while the reader is in another window", async () => {
    const user = userEvent.setup();
    show(<PagedList pages={PAGES} draw={plain} />);
    await pressByKey(user);
    const row = screen.getByText("Cleo");
    await waitFor(() => expect(row).toHaveFocus());

    fireEvent.blur(row);

    expect(row).toHaveAttribute("tabindex", "-1");
  });

  it("lands on the row in a new group, where the list focuses rows", async () => {
    const user = userEvent.setup();
    const byWeek: Draw = (rows) => (
      <ol>
        {[rows.slice(0, 2), rows.slice(2)]
          .filter((week) => week.length > 0)
          .map((week) => (
            <li key={week[0]}>
              <p>Week of {week[0]}</p>
              <ul>
                {week.map((row) => (
                  <li key={row} tabIndex={-1}>
                    {row}
                  </li>
                ))}
              </ul>
            </li>
          ))}
      </ol>
    );
    show(<PagedList pages={PAGES} draw={byWeek} />);

    await pressByKey(user);

    await waitFor(() => expect(screen.getByText("Cleo")).toHaveFocus());
    expect(screen.getByText("Cleo")).toHaveAttribute("tabindex", "-1");
  });

  it("lands in the last group that grew when the page adds to two", async () => {
    const user = userEvent.setup();
    const byLetter: Draw = (rows) =>
      ["A", "B"].map((letter) => (
        <section key={letter} aria-label={letter}>
          {plain(rows.filter((row) => row.startsWith(letter)))}
        </section>
      ));
    show(
      <PagedList
        pages={[
          ["Anna", "Ben"],
          ["Ada", "Bao", "Bea"],
        ]}
        draw={byLetter}
      />,
    );

    await pressByKey(user);

    await waitFor(() => expect(screen.getByText("Bao")).toHaveFocus());
  });

  it("passes over new rows in a closed section", async () => {
    const user = userEvent.setup();
    const aged: Draw = (rows) => (
      <>
        {plain(rows.filter((row) => row !== "Dara"))}
        <Disclosure summary="Long overdue">
          {plain(rows.filter((row) => row === "Dara"))}
        </Disclosure>
      </>
    );
    show(<PagedList pages={PAGES} draw={aged} />);

    await pressByKey(user);

    await waitFor(() => expect(screen.getByText("Cleo")).toHaveFocus());
  });
});

describe("the row shapes a paged list draws", () => {
  const shapes: readonly [string, Draw, string][] = [
    [
      "DataTable",
      (rows) => (
        <DataTable
          label="Changes"
          columns={[
            { key: "name", header: "Name", render: (row: string) => row },
          ]}
          rows={[...rows]}
          rowKey={(row) => row}
        />
      ),
      "tr",
    ],
    [
      "PanelRow",
      (rows) => rows.map((row) => <PanelRow key={row}>{row}</PanelRow>),
      ".panel-row",
    ],
    [
      "SettingRow",
      (rows) => (
        <SettingList>
          {rows.map((row) => (
            <SettingRow key={row} label={row} control={null} />
          ))}
        </SettingList>
      ),
      ".settingrow",
    ],
    [
      "FileChip",
      (rows) => (
        <div>
          {rows.map((row) => (
            <FileChip key={row} filename={row} link="https://example.com" />
          ))}
        </div>
      ),
      ".file-chip",
    ],
    [
      "PipelineBoard",
      (rows) => (
        <PipelineBoard
          variant="plain"
          columns={[
            {
              stage: "new",
              label: "New",
              deals: rows.map((row) => ({ id: row, name: row })),
            },
          ]}
          renderCard={(card) => card.name}
        />
      ),
      ".board-card",
    ],
  ];

  it.each(shapes)("lands on the first new %s", async (_, draw, row) => {
    const user = userEvent.setup();
    show(<PagedList pages={PAGES} draw={draw} />);

    await pressByKey(user);

    await waitFor(() =>
      expect(screen.getByText("Cleo").closest(row)).toHaveFocus(),
    );
  });
});

describe("focus the reader did not leave on the button by key", () => {
  it("moves none after a pointer press", async () => {
    const user = userEvent.setup();
    show(<PagedList pages={PAGES} draw={plain} />);

    await user.click(more());

    const row = await screen.findByText("Cleo");
    expect(document.body).toHaveFocus();
    expect(row.getAttributeNames()).toEqual([]);
  });

  it("stays where the reader took it while the page loaded", async () => {
    const user = userEvent.setup();
    const query = {
      hasNextPage: true,
      isFetchingNextPage: false,
      fetchNextPage: () => undefined,
    };
    const list = (rows: Rows, hasNextPage: boolean) => (
      <LocaleProvider initial="en">
        <input aria-label="Search" />
        {plain(rows)}
        <LoadMoreButton query={{ ...query, hasNextPage }} />
      </LocaleProvider>
    );
    const { rerender } = render(list(PAGES[0], true));
    await pressByKey(user);
    const search = screen.getByRole("textbox", { name: "Search" });
    await user.click(search);

    rerender(list(PAGES.flat(), false));

    expect(await screen.findByText("Cleo")).toBeInTheDocument();
    expect(search).toHaveFocus();
  });
});
