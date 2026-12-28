// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { en } from "../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { TagsPanel } from "./tagspanel";
import { COMPANY, Served } from "./tagspanel.testkit";

afterEach(cleanup);

it("says when a tag was added when nobody is recorded as having added it", async () => {
  installFetchStub({
    "GET /me": meRoute({ tag: ["read"] }),
    [`GET /records/company/${COMPANY}/tags`]: () =>
      jsonResponse({
        data: [
          {
            tag_id: "t-4",
            name: "Imported",
            color: "slate",
            archived: false,
            assigned_at: "2025-01-01T10:00:00Z",
          },
        ],
        withheld: false,
      }),
  });
  render(
    <StoryProviders>
      <TagsPanel entityType="company" entityID={COMPANY} canEdit />
    </StoryProviders>,
  );

  (await screen.findByRole("link", { name: /Imported/ })).focus();

  expect(await screen.findByRole("tooltip")).toHaveTextContent(/^Added /);
});

function view(props: Parameters<typeof Served>[0] = {}) {
  render(<Served {...props} />);
}

async function pressRemove() {
  await userEvent.click(
    await screen.findByRole("button", { name: "Remove Key Account" }),
  );
}

it("takes a tag off at once and offers Undo, asking nothing first", async () => {
  view();
  await pressRemove();

  expect(await screen.findByRole("button", { name: "Undo" })).toBeVisible();
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
});

it("offers no Undo for a retired tag, which cannot be put back", async () => {
  view({ retired: true });
  await pressRemove();

  expect(
    await screen.findByText("Key Account removed from this record"),
  ).toBeVisible();
  expect(
    screen.queryByRole("button", { name: "Undo" }),
  ).not.toBeInTheDocument();
});

it("keeps an Undo the server refuses on screen with the server's reason", async () => {
  view({
    restore: () =>
      jsonResponse(
        { detail: "Key Account was applied to this record again since." },
        409,
      ),
  });
  await pressRemove();
  await userEvent.click(await screen.findByRole("button", { name: "Undo" }));

  expect(await screen.findByRole("button", { name: "Close" })).toBeVisible();
  await waitFor(() =>
    expect(
      screen.getByText("Key Account was applied to this record again since."),
    ).toBeVisible(),
  );
});

it("names who added a tag, on the tag itself, raised by focus", async () => {
  view();

  (await screen.findByRole("link", { name: /Key Account/ })).focus();

  expect(await screen.findByRole("tooltip")).toHaveTextContent(
    /Added by Lena Fischer/,
  );
});

it("puts a tag back when Undo is pressed", async () => {
  view();
  await pressRemove();
  await userEvent.click(await screen.findByRole("button", { name: "Undo" }));

  expect(
    await screen.findByRole("button", { name: "Remove Key Account" }),
  ).toBeVisible();
});

const addTag = () => screen.findByRole("button", { name: en["tags.add"] });

it("keeps Add tag on the tags' own line, after the last of them", async () => {
  view();
  const add = await addTag();

  const line = add.closest(".tagspanel-set");
  expect(line).toContainElement(
    screen.getByRole("link", { name: /Churn Risk/ }),
  );
  expect(line?.lastElementChild).toContainElement(add);
});

it("keeps the same Add tag control, focused, through the first add", async () => {
  const user = userEvent.setup();
  let carried: unknown[] = [];
  installFetchStub({
    "GET /me": meRoute({ tag: ["read"] }),
    "GET /tags": () =>
      jsonResponse({
        data: [{ id: "t-9", name: "Trade fair" }],
        page: { has_more: false, next_cursor: null },
      }),
    [`GET /records/company/${COMPANY}/tags`]: () =>
      jsonResponse({ data: carried, withheld: false }),
    "POST /tags/t-9/apply": () => {
      carried = [
        {
          tag_id: "t-9",
          name: "Trade fair",
          archived: false,
          assigned_at: "2026-03-03T10:00:00Z",
        },
      ];
      return new Response(null, { status: 204 });
    },
  });
  render(
    <StoryProviders>
      <TagsPanel entityType="company" entityID={COMPANY} canEdit />
    </StoryProviders>,
  );
  const add = await addTag();
  await user.click(add);
  await user.click(await screen.findByRole("option", { name: "Trade fair" }));

  await screen.findByRole("link", { name: /Trade fair/ });
  expect(await addTag()).toBe(add);
  await waitFor(() => expect(add).toHaveFocus());
});
