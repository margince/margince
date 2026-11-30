// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { en as englishCopy } from "../i18n/en";
import { meFixture } from "../testing/mefixture";
import { storyQueryClient } from "../testing/story-utils";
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
