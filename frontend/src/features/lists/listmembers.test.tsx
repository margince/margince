// @vitest-environment happy-dom
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { en } from "../../i18n/en";
import {
  LIVE_ID,
  listsMe,
  liveList,
  MEMBER_ID,
  members,
  SHORTLIST_ID,
  shortlist,
} from "../../testing/lists.fixtures";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ListScreen } from "./listpage";

// A list's members are acted on as explicit records: the reader ticks them, or
// selects every member the list shows them, and the bulk dialog previews the
// change for exactly those ids.

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  Reflect.deleteProperty(URL, "createObjectURL");
  Reflect.deleteProperty(URL, "revokeObjectURL");
});

const emptyPreview = {
  record_type: "company",
  verb: "remove_from_list",
  count: 0,
  affected: [],
  excluded: [],
  sample: [],
  requires_confirmation: false,
};

type Routes = Parameters<typeof installFetchStub>[0];

function openList(listID: string, routes: Routes) {
  installFetchStub({
    // The bar's verbs ask the grants their server admission asks.
    "GET /me": listsMe(true, [], {
      allow: {
        list: ["read", "create", "update", "delete"],
        company: ["read", "update", "delete"],
        activity: ["read", "create"],
      },
    }),
    [`GET /lists/${LIVE_ID}`]: () => jsonResponse(liveList),
    [`GET /lists/${SHORTLIST_ID}`]: () => jsonResponse(shortlist),
    [`GET /lists/${LIVE_ID}/history`]: () =>
      jsonResponse({ data: [], page: { has_more: false } }),
    [`GET /lists/${SHORTLIST_ID}/history`]: () =>
      jsonResponse({ data: [], page: { has_more: false } }),
    "GET /companies": () =>
      jsonResponse({ data: members, page: { has_more: false } }),
    ...routes,
  });
  return render(
    <StoryProviders>
      <ListScreen listID={listID} />
    </StoryProviders>,
  );
}

const selectMiTek = en["bulk.selectRow"].replace("{name}", "MiTek");

describe("a Live List's field columns", () => {
  it("head a retired custom field with the label its catalog still holds", async () => {
    openList(LIVE_ID, {
      "GET /filters/vocabulary": () =>
        jsonResponse({ resource: "company", fields: [] }),
      "GET /custom-fields": () =>
        jsonResponse({
          data: [
            {
              column_name: "cf_last_touch",
              label: "Last Touch",
              label_translations: {},
              object: "company",
              type: "date",
              status: "retired",
            },
          ],
          page: { has_more: false },
        }),
    });

    expect(
      await screen.findByRole("columnheader", { name: "Last Touch (retired)" }),
    ).toBeInTheDocument();
  });

  it("head a custom field with its catalog label", async () => {
    openList(LIVE_ID, {
      "GET /filters/vocabulary": () =>
        jsonResponse({
          resource: "company",
          fields: [
            {
              name: "cf_last_touch",
              type: "date",
              operators: ["lt"],
              custom: true,
            },
          ],
        }),
      "GET /custom-fields": () =>
        jsonResponse({
          data: [
            {
              column_name: "cf_last_touch",
              label: "Last Touch",
              label_translations: {},
              object: "company",
              type: "date",
            },
          ],
          page: { has_more: false },
        }),
    });

    expect(
      await screen.findByRole("columnheader", { name: "Last Touch" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("columnheader", { name: "last touch" }),
    ).toBeNull();
  });
});

describe("acting on a list's members", () => {
  it("draws the members table as the Members panel's own content", async () => {
    openList(LIVE_ID, {});
    await screen.findByText("MiTek");
    const region = screen.getByRole("region", {
      name: en["lists.members.title"],
    });
    expect(region.querySelector(":scope > .lt")).not.toBeNull();
    expect(region.querySelector(".panel-body .lt")).toBeNull();
  });

  it("offers the bulk verbs over a ticked member, and no Shortlist removal on a Live List", async () => {
    const user = userEvent.setup();
    openList(LIVE_ID, {});
    await user.click(
      await screen.findByRole("checkbox", { name: selectMiTek }),
    );
    expect(
      screen.getByRole("button", { name: en["bulk.assign"] }),
    ).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: en["bulk.moreVerbs"] }),
    );
    expect(
      await screen.findByRole("button", { name: en["bulk.createTask"] }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: en["bulk.archive"] }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", {
        name: en["bulk.removeFromThisShortlist"],
      }),
    ).not.toBeInTheDocument();
  });

  it("takes a ticked member off this Shortlist through remove_from_list", async () => {
    const previews: unknown[] = [];
    const user = userEvent.setup();
    openList(SHORTLIST_ID, {
      "POST /bulk/preview": (body) => {
        previews.push(body);
        return jsonResponse(emptyPreview);
      },
    });
    await user.click(
      await screen.findByRole("checkbox", { name: selectMiTek }),
    );
    await user.click(
      screen.getByRole("button", { name: en["bulk.moreVerbs"] }),
    );
    await user.click(
      await screen.findByRole("button", {
        name: en["bulk.removeFromThisShortlist"],
      }),
    );
    await waitFor(() => expect(previews).toHaveLength(1));
    expect(previews[0]).toMatchObject({
      record_type: "company",
      verb: "remove_from_list",
      list_id: SHORTLIST_ID,
      items: [{ id: MEMBER_ID, version: 4 }],
    });
  });

  it("files a task under the ticked members once the reader says what it is", async () => {
    const previews: unknown[] = [];
    const user = userEvent.setup();
    openList(LIVE_ID, {
      "POST /bulk/preview": (body) => {
        previews.push(body);
        return jsonResponse({ ...emptyPreview, verb: "create_task" });
      },
    });
    await user.click(
      await screen.findByRole("checkbox", { name: selectMiTek }),
    );
    await user.click(
      screen.getByRole("button", { name: en["bulk.moreVerbs"] }),
    );
    await user.click(
      await screen.findByRole("button", { name: en["bulk.createTask"] }),
    );
    await user.type(
      await screen.findByRole("textbox", { name: en["bulk.taskSubject"] }),
      "Send the renewal quote",
    );
    await user.click(screen.getByRole("button", { name: en["bulk.taskNext"] }));
    await waitFor(() => expect(previews).toHaveLength(1));
    expect(previews[0]).toMatchObject({
      verb: "create_task",
      task: { subject: "Send the renewal quote" },
      items: [{ id: MEMBER_ID }],
    });
  });

  it("selects every member up to the bulk cap and says when more remain", async () => {
    let walked = 0;
    const page = (from: number) =>
      Array.from({ length: 200 }, (_, i) => ({
        id: `01a0f000-0000-7000-8000-${String(from + i).padStart(12, "0")}`,
        display_name: `Company ${from + i}`,
        version: 1,
      }));
    const user = userEvent.setup();
    openList(LIVE_ID, {
      "GET /companies": () => {
        walked += 1;
        return jsonResponse({
          data: walked === 1 ? members : page(walked * 1000),
          page: { has_more: true, next_cursor: `c${walked}` },
        });
      },
    });
    await user.click(
      await screen.findByRole("checkbox", { name: selectMiTek }),
    );
    await user.click(
      screen.getByRole("button", { name: en["bulk.selectAll"] }),
    );
    expect(
      await screen.findByText(
        en["bulk.selected_other"].replace("{count}", "500"),
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        en["bulk.selectionLimit_other"].replaceAll("{count}", "500"),
      ),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("checkbox", { name: selectMiTek }));
    expect(
      await screen.findByText(
        en["bulk.selected_other"].replace("{count}", "499"),
      ),
    ).toBeInTheDocument();
  });

  it("exports the list's members through the list's own export", async () => {
    const exports: unknown[] = [];
    const user = userEvent.setup();
    openList(SHORTLIST_ID, {
      "POST /exports": (body) => {
        exports.push(body);
        return new Response("id,display_name\n", {
          status: 200,
          headers: { "Content-Type": "text/csv" },
        });
      },
    });
    await screen.findByText("MiTek");
    const createObjectURL = vi.fn(() => "blob:test");
    Object.defineProperties(URL, {
      createObjectURL: { configurable: true, value: createObjectURL },
      revokeObjectURL: { configurable: true, value: vi.fn() },
    });
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(
      () => undefined,
    );
    await user.click(
      screen.getByRole("button", { name: en["filters.exportCsv"] }),
    );
    await waitFor(() => expect(exports).toHaveLength(1));
    expect(exports[0]).toEqual({ list_id: SHORTLIST_ID, format: "csv" });
    await waitFor(() => expect(createObjectURL).toHaveBeenCalledOnce());
  });
});
