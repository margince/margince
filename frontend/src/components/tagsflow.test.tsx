// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { holdExits } from "../design-system/presence-testing";
import { translate } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { meFixture } from "../testing/mefixture";
import {
  jsonResponse,
  type RouteMap,
  storyQueryClient,
} from "../testing/story-utils";
import { Page } from "./tagsflow.testkit";

afterEach(cleanup);

function page(grant: ("read" | "update")[], tags?: unknown) {
  const client = storyQueryClient();
  client.setQueryData(
    ["me"],
    meFixture({ allow: { deal: grant, tag: ["read"] }, seat: "full" }),
  );
  render(<Page grant={grant} tags={tags} client={client} />);
}

describe("a record's Tags row", () => {
  it("opens the tag editor from its section's Edit, not from the row", async () => {
    page(["read", "update"]);
    await screen.findByText("Fleet");
    expect(screen.queryByRole("button", { name: "Add tag" })).toBeNull();

    await userEvent.click(
      await screen.findByRole("button", { name: "Edit Registration" }),
    );

    const editor = await screen.findByRole("dialog", { name: "Tags" });
    expect(
      within(editor).getByRole("button", { name: "Add tag" }),
    ).toBeInTheDocument();
  });

  it("gives a reader who may not change the record the tags and no Edit", async () => {
    page(["read"]);
    await screen.findByText("Fleet");
    expect(screen.queryByRole("button", { name: /^Edit / })).toBeNull();
  });

  it("says the tags are withheld when the server withholds them", async () => {
    page(["read"], { data: [], withheld: true });
    expect(
      await screen.findByText(englishCopy["tags.withheld"]),
    ).toBeInTheDocument();
  });
});

const COINED = "Spring campaign";
const locked = () =>
  jsonResponse({ title: "Forbidden", detail: "This record is locked." }, 403);

function deferred() {
  let answer: (response: Response) => void = () => {};
  const response = new Promise<Response>((resolve) => {
    answer = resolve;
  });
  return { response, answer };
}

/** A deal's page for an admin, over a vocabulary that holds only Key Account. */
function adminPage(routes: RouteMap) {
  const client = storyQueryClient();
  const allow = {
    deal: ["read", "update"],
    tag: ["read", "create"],
  } as const;
  client.setQueryData(["me"], meFixture({ allow, seat: "full" }));
  render(
    <Page
      grant={["read", "update"]}
      client={client}
      routes={{
        "GET /me": () => jsonResponse(meFixture({ allow, seat: "full" })),
        "GET /tags": () =>
          jsonResponse({
            data: [{ id: "t-key", workspace_id: "w", name: "Key Account" }],
            page: { has_more: false, next_cursor: null },
          }),
        ...routes,
      }}
    />,
  );
}

async function openPicker(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    await screen.findByRole("button", { name: "Edit Registration" }),
  );
  const drawer = await screen.findByRole("dialog", { name: "Tags" });
  await user.click(
    await within(drawer).findByRole("button", { name: "Add tag" }),
  );
  await screen.findByRole("option", { name: "Key Account" });
  return drawer;
}

async function create(user: ReturnType<typeof userEvent.setup>) {
  await user.type(
    screen.getByRole("combobox", { name: englishCopy["tags.pickerLabel"] }),
    COINED,
  );
  await user.click(
    screen.getByRole("button", {
      name: translate("en", "tags.createNamed", { name: COINED }),
    }),
  );
}

async function closeDrawer(
  user: ReturnType<typeof userEvent.setup>,
  drawer: HTMLElement,
) {
  await user.click(
    within(drawer).getByRole("button", { name: englishCopy["common.close"] }),
  );
}

const drawerOnScreen = () => screen.queryByRole("dialog", { name: "Tags" });

const coined = () =>
  jsonResponse({ id: "t-new", workspace_id: "w", name: COINED }, 201);

const createdNotApplied = translate("en", "tags.createdNotApplied", {
  name: COINED,
  reason: "This record is locked.",
});

describe("a tags drawer closed while a tag write is out", () => {
  it("still puts a tag created in it on the record", async () => {
    const user = userEvent.setup();
    const creating = deferred();
    const applied: unknown[] = [];
    adminPage({
      "POST /tags": () => creating.response,
      "POST /tags/t-new/apply": (body) => {
        applied.push(body);
        return new Response(null, { status: 204 });
      },
    });
    const drawer = await openPicker(user);
    await create(user);
    await closeDrawer(user, drawer);
    await waitFor(() => expect(drawerOnScreen()).toBeNull());
    expect(applied).toEqual([]);

    creating.answer(coined());

    await waitFor(() =>
      expect(applied).toEqual([{ entity_type: "deal", entity_id: "d-1" }]),
    );
  });

  it("says in a toast that the tag was created but not added", async () => {
    const user = userEvent.setup();
    const creating = deferred();
    adminPage({
      "POST /tags": () => creating.response,
      "POST /tags/t-new/apply": locked,
    });
    const drawer = await openPicker(user);
    await create(user);
    await closeDrawer(user, drawer);
    await waitFor(() => expect(drawerOnScreen()).toBeNull());

    creating.answer(coined());

    expect(await screen.findByRole("status")).toHaveTextContent(
      createdNotApplied,
    );
  });

  it("says so in a toast while the drawer is still sliding out", async () => {
    const user = userEvent.setup();
    const creating = deferred();
    adminPage({
      "POST /tags": () => creating.response,
      "POST /tags/t-new/apply": locked,
    });
    const drawer = await openPicker(user);
    await create(user);
    const exits = holdExits();
    try {
      await closeDrawer(user, drawer);
      expect(drawer).toBeInTheDocument();

      creating.answer(coined());

      expect(await screen.findByRole("status")).toHaveTextContent(
        createdNotApplied,
      );
    } finally {
      exits.mockRestore();
    }
  });

  it("says in a toast why a picked tag was refused", async () => {
    const user = userEvent.setup();
    const applying = deferred();
    adminPage({ "POST /tags/t-key/apply": () => applying.response });
    const drawer = await openPicker(user);
    await user.click(screen.getByRole("option", { name: "Key Account" }));
    await closeDrawer(user, drawer);
    await waitFor(() => expect(drawerOnScreen()).toBeNull());

    applying.answer(locked());

    expect(await screen.findByRole("status")).toHaveTextContent(
      "This record is locked.",
    );
  });
});
