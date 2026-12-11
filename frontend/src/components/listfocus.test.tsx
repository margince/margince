/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Panel } from "../design-system/panel";
import { translate } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { ProblemError } from "../lib/problem";
import {
  emptyPage,
  ListTableHarness,
  render,
} from "../testing/listquery.testkit";
import type { ListQuery } from "./listquery";
import { mineEmptyLine } from "./recordlist";
import { RefusedFiltersNote } from "./refusedfiltersnote";

// Each press below takes its own button away. Focus goes to the list's title,
// its panel's title or its search box, never to the page.

beforeEach(() => {
  window.location.hash = "#/contacts?status=new&owner_id=u-1";
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  window.location.hash = "";
});

const fetchPage = async () => emptyPage();

async function pressAndExpectFocused(name: string, heading = "Contacts") {
  const user = userEvent.setup();
  await user.click(await screen.findByRole("button", { name }));
  expect(screen.getByRole("heading", { name: heading })).toHaveFocus();
}

describe("a press that takes its own button away", () => {
  it("hands focus to the list's title from Clear filters", async () => {
    render(<ListTableHarness title="Contacts" fetchPage={fetchPage} />);
    await pressAndExpectFocused("Clear filters");
  });

  it("hands focus to the panel's title when the list has none", async () => {
    render(
      <Panel title="Products">
        <ListTableHarness fetchPage={fetchPage} />
      </Panel>,
    );
    await pressAndExpectFocused("Clear filters", "Products");
  });

  it("hands focus to the panel's title when clearing leaves an empty catalogue", async () => {
    render(
      <Panel title="Products">
        <ListTableHarness fetchPage={fetchPage} hideShortChrome />
      </Panel>,
    );
    await pressAndExpectFocused("Clear filters", "Products");
  });

  it("hands focus to the list's own title before its panel's", async () => {
    render(
      <Panel title="Products">
        <ListTableHarness title="Contacts" fetchPage={fetchPage} />
      </Panel>,
    );
    await pressAndExpectFocused("Clear filters", "Contacts");
  });

  it("hands focus to the search box of a list with no title and no panel", async () => {
    window.location.hash = "#/contacts?q=zzz";
    // The rows overflow, so their scroll box is a named region the search box
    // must still win over.
    vi.spyOn(HTMLDivElement.prototype, "scrollWidth", "get").mockReturnValue(
      900,
    );
    vi.spyOn(HTMLDivElement.prototype, "clientWidth", "get").mockReturnValue(
      300,
    );
    const user = userEvent.setup();
    render(<ListTableHarness fetchPage={fetchPage} />);
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["table.clearSearch"],
      }),
    );
    expect(screen.getByRole("region")).toBeInTheDocument();
    expect(screen.getByRole("searchbox", { name: "Search" })).toHaveFocus();
  });

  it("hands focus to the list's title from Show all", async () => {
    window.location.hash = "#/contacts?owner_id=u-1";
    render(
      <ListTableHarness
        title="Contacts"
        fetchPage={fetchPage}
        emptyNote={(state) =>
          mineEmptyLine({
            t: (key, params) => translate("en", key, params),
            state,
            viewerId: "u-1",
            unit: "unit.leads",
          })
        }
      />,
    );
    await pressAndExpectFocused("Show all");
  });

  it("hands focus to the list's title from a refused filter's Remove", async () => {
    render(
      <ListTableHarness
        title="Contacts"
        fetchPage={fetchPage}
        emptyNote={() => (
          <RefusedFiltersNote
            message="Your role cannot narrow this list by Status."
            dials={["status"]}
            names="Status"
          />
        )}
      />,
    );
    await pressAndExpectFocused("Remove Status");
  });

  it("lands in the search box from Clear search, even under a title", async () => {
    window.location.hash = "#/contacts?q=zzz";
    const user = userEvent.setup();
    render(<ListTableHarness title="Contacts" fetchPage={fetchPage} />);
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["table.clearSearch"],
      }),
    );
    expect(screen.getByRole("searchbox", { name: "Search" })).toHaveFocus();
  });

  it("hands focus to the list's title from a failed read's Retry", async () => {
    window.location.hash = "#/contacts";
    const failing = new ProblemError({ status: 500, code: "internal" });
    const flaky = vi
      .fn<typeof fetchPage>()
      .mockRejectedValueOnce(failing)
      .mockRejectedValueOnce(failing)
      .mockResolvedValue(emptyPage());
    render(<ListTableHarness title="Contacts" fetchPage={flaky} />);
    await pressAndExpectFocused("Retry");
  });

  it("hands focus to the list's title from a refused read's Clear filters", async () => {
    const refusing = vi.fn(async (query: ListQuery) => {
      if (query.filters.status) {
        throw new ProblemError({ status: 422, code: "validation_error" });
      }
      return emptyPage();
    });
    render(<ListTableHarness title="Contacts" fetchPage={refusing} />);
    await screen.findByText(englishCopy["table.dialsRefused"]);
    await pressAndExpectFocused("Clear filters");
  });
});
