// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { RecordDetails } from "../design-system/recorddetails";
import { en as englishCopy } from "../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { useTagsFlow, useTagsRow } from "./tagsflow";

afterEach(cleanup);

const tagged = {
  data: [
    {
      tag_id: "t-1",
      name: "Fleet",
      archived: false,
      assigned_at: "2026-01-02T00:00:00Z",
    },
  ],
  withheld: false,
};

function Registration() {
  const record = { id: "d-1", writable: true };
  const rows = useTagsRow("deal", record);
  const tags = useTagsFlow("deal", record);
  return (
    <>
      <RecordDetails
        sections={[
          {
            key: "registration",
            label: "Registration",
            rows,
            edit: tags.flow && { onEdit: tags.flow.open },
          },
        ]}
      />
      {tags.element}
    </>
  );
}

function page(grant: ("read" | "update")[], tags: unknown = tagged) {
  installFetchStub({
    "GET /me": meRoute({ deal: grant, tag: ["read"] }, { seat: "full" }),
    "GET /records/deal/d-1/tags": () => jsonResponse(tags),
  });
  render(
    <StoryProviders>
      <Registration />
    </StoryProviders>,
  );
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
