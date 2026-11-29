/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { vi as vietnameseCopy } from "../../i18n/vi";
import { jsonResponse, render } from "../../testing/settings.testkit";
import { AgentToolsCard } from "./settings-agenttools";

// The tool console in Vietnamese: a catalog title replaces the source title.
// An opened row still shows the source title beside the key.

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.localStorage.clear();
});

const KEYS = [
  "annotate_brief",
  "archive_record",
  "bulk_update_records",
  "change_access",
  "change_activities",
  "change_attention",
  "change_capture",
  "change_compliance",
  "change_lists",
  "change_my_settings",
] as const;

function served(tools: readonly { name: string; title: string }[]) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      if (url.includes("/agent-tools")) {
        return jsonResponse({
          data: tools.map((tool) => ({
            ...tool,
            description: "Source description supplied to the AI client.",
            required_scope: "read",
            tier: "auto_execute",
            egress: false,
          })),
        });
      }
      return jsonResponse({
        data: [],
        page: { next_cursor: null, has_more: false },
      });
    }),
  );
  render(
    <LocaleProvider initial="vi">
      <AgentToolsCard />
    </LocaleProvider>,
  );
}

it("names every tool by its Vietnamese catalog title once its group is open", async () => {
  const user = userEvent.setup();
  served(KEYS.map((name) => ({ name, title: `Source title of ${name}` })));
  const group = await screen.findByText(vietnameseCopy["passport.scope.read"]);
  await user.click(group);
  expect(group.closest("summary")).toHaveAttribute("aria-expanded", "true");
  for (const key of KEYS) {
    expect(
      screen.getByText(vietnameseCopy[`tools.name.${key}`]),
    ).toBeInTheDocument();
  }
  expect(screen.queryByText(/Source title of/)).toBeNull();
});

it("shows the source title beside the key on an opened row, and finds the tool by that key", async () => {
  const user = userEvent.setup();
  served([{ name: "find_records", title: "Find records" }]);
  await user.type(await screen.findByRole("searchbox"), "find_records");
  await user.click(
    await screen.findByRole("button", {
      name: vietnameseCopy["tools.descriptionToggle"].replace(
        "{tool}",
        vietnameseCopy["tools.name.find_records"],
      ),
    }),
  );
  expect(
    screen.getByText(`${vietnameseCopy["tools.sourceTitle"]}: Find records`, {
      exact: true,
    }),
  ).toBeInTheDocument();
});
