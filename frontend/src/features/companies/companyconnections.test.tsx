// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import { emptyRollup } from "../../testing/company.fixtures";
import {
  emptyPage,
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ConnectionsChapter } from "./companyconnections";

type Company = components["schemas"]["Company"];

afterEach(cleanup);

const company: Company = {
  id: "o-1",
  writable: true,
  display_name: "Brandt Automotive GmbH",
  captured_by: "human:u1",
  source: "manual",
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

function show(parent: string | undefined, canEdit: boolean) {
  installFetchStub({
    "GET /me": meRoute({ company: ["read", "update"] }),
    "GET /relationships": () => jsonResponse(emptyPage),
    "GET /companies/o-1/hierarchy-rollup": () => jsonResponse(emptyRollup),
    "GET /records/references": () =>
      jsonResponse({
        data: [{ id: "o-7", name: "Brandt Holding SE", archived: false }],
      }),
  });
  render(
    <StoryProviders>
      <ConnectionsChapter
        company={{ ...company, parent_company_id: parent }}
        canEdit={canEdit}
      />
    </StoryProviders>,
  );
}

const changeParent = {
  name: `Change ${en["history.field.parent_company_id"]}`,
};

it("links to the parent company and lets an editor change it", async () => {
  const user = userEvent.setup();
  show("o-7", true);
  expect(
    await screen.findByRole("link", { name: "Brandt Holding SE" }),
  ).toHaveAttribute("href", expect.stringContaining("/companies/o-7"));
  await user.click(screen.getByRole("button", changeParent));
  expect(await screen.findByRole("dialog")).toBeVisible();
});

it("offers to add a parent when there is none", async () => {
  show(undefined, true);
  expect(await screen.findByText(en["co.connections.addParent"])).toBeVisible();
});

it("tells a reader who may not edit that there is no parent, with no verb", async () => {
  show(undefined, false);
  expect(await screen.findByText(en["co.connections.noParent"])).toBeVisible();
  expect(screen.queryByRole("button", changeParent)).toBeNull();
});

it("says an empty relationship list in a line, and draws no totals for one company", async () => {
  show(undefined, true);
  expect(
    await screen.findByText(en["rel.empty"], { exact: false }),
  ).toBeVisible();
  expect(screen.queryByText(en["co.groupTotals.title"])).toBeNull();
});
