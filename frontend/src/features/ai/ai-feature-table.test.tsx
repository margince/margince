// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../../i18n";
import { feature } from "../../testing/ai-admin.testkit";
import { AiFeatureTable } from "./ai-feature-table";

afterEach(cleanup);

describe("AiFeatureTable", () => {
  it("groups the tasks one table per tier, the smallest tier first", () => {
    render(
      <LocaleProvider initial="en">
        <AiFeatureTable
          canManage
          onEdit={() => undefined}
          rows={[
            { ...feature, task: "draft_reply", leading_tier: "premium" },
            feature,
            { ...feature, task: "triage", leading_tier: "local_small" },
          ]}
        />
      </LocaleProvider>,
    );

    const names = screen
      .getAllByRole("table")
      .map((table) => table.getAttribute("aria-label"));
    expect(names[0]).toBe("Small local");
    expect(names).toContain("Premium");
  });
});
