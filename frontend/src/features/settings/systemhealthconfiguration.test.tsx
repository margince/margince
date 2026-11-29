/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { jsonResponse, render } from "../../testing/settings.testkit";
import Configuration from "./systemhealthconfiguration";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("tells a seat without installation_settings:read that the schedules are withheld", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => jsonResponse(meFixture({ roles: [], allow: {} }))),
  );
  render(<Configuration />);
  expect(
    await screen.findByText(en["health.configurationWithheld"]),
  ).toBeVisible();
});
