// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { ToastProvider, ToastRegion } from "../design-system/toast";
import { en as englishCopy } from "../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { ContactsTagOffer } from "./tagfollow";

afterEach(cleanup);

const COMPANY = "01a06151-0000-7000-8000-0000000000a1";

it("lists the company's contacts and locks one that already has the tag", async () => {
  installFetchStub({
    "GET /me": meRoute({ company: ["update"], contact: ["update"] }),
    "GET /contacts": () =>
      jsonResponse({
        data: [
          { id: "c-1", full_name: "Anna Weber", version: 3, tags: [] },
          {
            id: "c-2",
            full_name: "Clara Ruiz",
            version: 2,
            tags: [{ tag_id: "t-1", name: "Product X" }],
          },
        ],
        page: { has_more: false, next_cursor: null },
      }),
  });
  render(
    <StoryProviders>
      <ToastProvider>
        <ContactsTagOffer
          companyID={COMPANY}
          tag={{ id: "t-1", name: "Product X" }}
          onClose={() => {}}
        />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>,
  );

  await userEvent.click(
    await screen.findByRole("button", {
      name: englishCopy["tags.offerContactsAccept"],
    }),
  );

  expect(
    await screen.findByRole("checkbox", {
      name: "Clara Ruiz (already tagged)",
    }),
  ).toBeDisabled();
  expect(screen.getByRole("checkbox", { name: "Anna Weber" })).toBeEnabled();
});
