/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { RedirectUriGroup } from "./oauth-redirects";

afterEach(cleanup);

const URIS = [
  {
    purpose: "sign_in",
    url: "https://api.brandt.example/v1/auth/oidc/google/callback",
  },
];

function fold(open: boolean) {
  render(
    <LocaleProvider initial="en">
      <RedirectUriGroup
        uris={URIS}
        sub="Register every URI below."
        open={open}
      />
    </LocaleProvider>,
  );
  return screen
    .getByText(englishCopy["oauthApp.redirectTitle"])
    .closest("summary");
}

it("opens its fold while the vendor has no app", () => {
  expect(fold(true)).toHaveAttribute("aria-expanded", "true");
  expect(screen.getByRole("table")).toBeVisible();
});

it("stays folded once the vendor has an app", () => {
  expect(fold(false)).toHaveAttribute("aria-expanded", "false");
});
