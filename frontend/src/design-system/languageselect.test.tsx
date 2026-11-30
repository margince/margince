/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { LOCALES } from "../i18n/locale";
import { LanguageSelect } from "./languageselect";

afterEach(cleanup);

it("marks each option's name with its own language", async () => {
  render(
    <LocaleProvider initial="en">
      <LanguageSelect
        aria-label="Language"
        languages={LOCALES}
        value="de"
        onChange={vi.fn()}
        openOnMount
      />
    </LocaleProvider>,
  );
  const option = await screen.findByRole("option", { name: "Tiếng Việt" });
  expect(within(option).getByText("Tiếng Việt").getAttribute("lang")).toBe(
    "vi",
  );
});
