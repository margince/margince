/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { FactList } from "../../design-system/factlist";
import { LocaleProvider, useT } from "../../i18n";
import { en } from "../../i18n/en";
import { borrowedFacts, bringsCount } from "./extension-needs";

const overrides = [
  {
    task: "capture_deal_topic",
    site: "mail",
    mode: "prepend" as const,
    changes_text: true,
    reason: "Names the order numbers.",
    hash: "3f1c",
  },
  {
    task: "summarize_thread",
    site: "chat",
    mode: "replace" as const,
    changes_text: false,
    reason: "Uses the formal register.",
    hash: "9a2e",
  },
];

function Facts({ withOverrides }: Readonly<{ withOverrides: boolean }>) {
  const t = useT();
  const unit = withOverrides ? { ai_task_overrides: overrides } : {};
  return <FactList facts={borrowedFacts(unit, t)} />;
}

afterEach(cleanup);

describe("a unit's AI site overrides", () => {
  it("lists each site with its mode and the author's reason", () => {
    render(
      <LocaleProvider>
        <Facts withOverrides />
      </LocaleProvider>,
    );
    expect(screen.getByText(en["extAccess.brings.aiOverrides"])).toBeTruthy();
    const items = screen.getAllByRole("listitem").map((li) => li.textContent);
    expect(items).toContain(
      `capture_deal_topic / mail (${en["extAccess.override.prepend"]}) — Names the order numbers.`,
    );
    expect(items).toContain(
      `summarize_thread / chat (${en["extAccess.override.schemaOnly"]}) — Uses the formal register.`,
    );
  });

  it("shows no row for a unit with none, and counts each override", () => {
    render(
      <LocaleProvider>
        <Facts withOverrides={false} />
      </LocaleProvider>,
    );
    expect(screen.queryByText(en["extAccess.brings.aiOverrides"])).toBeNull();
    const base = { rbac_objects: [], routes: [], jobs: [] };
    expect(bringsCount({ ...base, ai_task_overrides: overrides })).toBe(2);
    expect(bringsCount(base)).toBe(0);
  });
});
