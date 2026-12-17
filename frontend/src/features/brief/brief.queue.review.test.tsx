// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Review on a folded group lands on the surface that lists its members.

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { routeHash } from "../../lib/router";
import { hashWithParams } from "../../lib/urlstate";
import { worklistViewTarget } from "../../lib/worklistrouting";
import type { WorklistView } from "../../lib/worklistviews";
import { readingsDay, taskRow } from "../../testing/brief.fixtures";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { BriefQueue } from "./brief.queue";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

it.each<[WorklistView, string]>([
  ["system", "Cron failed"],
  ["decisions", "Pair one"],
])(
  "opens the %s view's own members from a group's Review",
  async (view, title) => {
    const target = worklistViewTarget(view);
    window.location.hash = hashWithParams(
      routeHash(target.route),
      target.params,
    );
    const requests: URLSearchParams[] = [];
    stubApi({
      "GET /worklist": (_body, query) => {
        requests.push(query);
        return jsonResponse(
          readingsDay({}, [{ ...taskRow("member", title), category: view }]),
        );
      },
    });
    render(<BriefQueue />);
    await screen.findByRole("dialog", { name: en["brief.queue.title"] });
    await waitFor(
      () =>
        expect(
          requests.some(
            (query) =>
              query.get("view") === view && query.get("scope") === "mine",
          ),
        ).toBe(true),
      { timeout: 5000 },
    );
    expect(await screen.findByText(title)).toBeVisible();
    expect(
      screen.queryByRole("tablist", { name: en["worklist.view.label"] }),
    ).toBeNull();
  },
);
