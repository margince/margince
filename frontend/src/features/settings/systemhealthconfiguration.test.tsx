/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor } from "@testing-library/react";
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
  const { client } = render(<Configuration />);
  // Withheld is also what shows while /me is pending, so only the settled
  // answer proves the grant decided it.
  await waitFor(() =>
    expect(client.getQueryState(["me"])?.status).toBe("success"),
  );
  expect(screen.getByText(en["health.configurationWithheld"])).toBeVisible();
  expect(screen.queryByText(en["operations.schedules.title"])).toBeNull();
  expect(screen.queryByText(en["operations.pacing.title"])).toBeNull();
});
