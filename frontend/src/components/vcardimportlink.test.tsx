// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { en } from "../i18n/en";
import { StoryProviders } from "../testing/story-utils";
import { VCardImportAction } from "./vcardimportlink";

afterEach(cleanup);

describe("the vCard import verb on the Contacts list", () => {
  // A link, so it opens in a new tab and folds into the narrow header menu as one.
  it("opens the list's import drawer by its address", () => {
    render(
      <StoryProviders>
        <VCardImportAction />
      </StoryProviders>,
    );
    expect(
      screen.getByRole("link", { name: en["vcardImport.action"] }),
    ).toHaveAttribute("href", "/#/contacts/import");
  });

  it("is a refused button when the list names why", () => {
    render(
      <StoryProviders>
        <VCardImportAction refusalId="why" />
      </StoryProviders>,
    );
    expect(screen.getByTestId("vcard-import").tagName).toBe("BUTTON");
  });
});
