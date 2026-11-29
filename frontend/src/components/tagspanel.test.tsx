// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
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
