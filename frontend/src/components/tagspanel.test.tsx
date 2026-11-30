// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { ToastProvider, ToastRegion } from "../design-system/toast";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { TagsPanel } from "./tagspanel";

afterEach(cleanup);

const COMPANY = "01a06151-0000-7000-8000-000000000001";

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

const KEY_ACCOUNT = {
  tag_id: "t-1",
  name: "Key Account",
  color: "amber",
  archived: false,
  assigned_at: "2026-03-03T10:00:00Z",
  assigned_by: { display_name: "Lena Fischer", kind: "human" },
};
const CHURN_RISK = {
  tag_id: "t-2",
  name: "Churn Risk",
  color: "rose",
  archived: false,
  assigned_at: "2026-02-01T10:00:00Z",
  assigned_by: { display_name: "Lars Becker", kind: "human" },
};

function serve({
  restore,
  retired = false,
}: Readonly<{ restore?: () => Response; retired?: boolean }> = {}) {
  const removable = { ...KEY_ACCOUNT, archived: retired };
  let carried = [removable, CHURN_RISK];
  installFetchStub({
    "GET /me": meRoute({ tag: ["read"] }),
    [`GET /records/company/${COMPANY}/tags`]: () =>
      jsonResponse({ data: carried, withheld: false }),
    "DELETE /tags/t-1/apply": () => {
      carried = [CHURN_RISK];
      return jsonResponse({ audit_id: "0199a000-0000-7000-8000-0000000000a1" });
    },
    "POST /tags/t-1/apply/restore": () => {
      if (restore) {
        return restore();
      }
      carried = [removable, CHURN_RISK];
      return jsonResponse({});
    },
  });
  render(
    <StoryProviders>
      <ToastProvider>
        <TagsPanel entityType="company" entityID={COMPANY} canEdit />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>,
  );
}

async function pressRemove() {
  await userEvent.click(
    await screen.findByRole("button", { name: "Remove Key Account" }),
  );
}

it("takes a tag off at once and offers Undo, asking nothing first", async () => {
  serve();
  await pressRemove();

  expect(await screen.findByRole("button", { name: "Undo" })).toBeVisible();
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
});

it("offers no Undo for a retired tag, which cannot be put back", async () => {
  serve({ retired: true });
  await pressRemove();

  expect(
    await screen.findByText("Key Account removed from this record"),
  ).toBeVisible();
  expect(
    screen.queryByRole("button", { name: "Undo" }),
  ).not.toBeInTheDocument();
});

it("keeps an Undo the server refuses on screen with the server's reason", async () => {
  serve({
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
  serve();

  (await screen.findByRole("link", { name: /Key Account/ })).focus();

  expect(await screen.findByRole("tooltip")).toHaveTextContent(
    /Added by Lena Fischer/,
  );
});
