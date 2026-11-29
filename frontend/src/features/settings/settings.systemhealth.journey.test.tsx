/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { render } from "../../testing/settings.testkit";
import { installFetchStub } from "../../testing/story-utils";
import { healthResolutionRoutes } from "../../testing/systemhealth.session-fixtures";
import { HealthSessionPage } from "../../testing/systemhealth-session";

const fetchBefore = globalThis.fetch;
const decision = "Add Alex Buyer to Contacts";

afterEach(() => {
  cleanup();
  window.location.hash = "";
  globalThis.fetch = fetchBefore;
});

it("takes an owner from the sender review finding to their decisions and clears one decided", async () => {
  const user = userEvent.setup();
  installFetchStub(healthResolutionRoutes());
  render(<HealthSessionPage />);

  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["health.code.capture_owner_review"],
    }),
  );
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["health.openMyReviews"],
    }),
  );
  expect(await screen.findByText(decision)).toBeVisible();

  await user.click(await screen.findByRole("button", { name: "Decide" }));
  await user.click(await screen.findByRole("button", { name: "Approve" }));
  await waitFor(() => expect(screen.queryByText(decision)).toBeNull());
});
