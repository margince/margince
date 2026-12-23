// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import type { ExtensionDescriptor } from "@composition/extensions";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { en } from "../../i18n/en";
import { StoryProviders } from "../../testing/story-utils";
import { UnitHomeChanges } from "./extension-home";

afterEach(cleanup);

const BASE: ExtensionDescriptor = {
  name: "quotes",
  title: "",
  summary: "",
  verbs: [],
  entries: [],
  panels: [],
  secretScope: "",
};

// Fills a catalogue string the way the translator does.
const fill = (
  key: keyof typeof en,
  params: Record<string, string> = {},
): string =>
  Object.entries(params).reduce<string>(
    (text, [name, value]) => text.replace(`{${name}}`, value),
    en[key],
  );

function drawn(unit: ExtensionDescriptor) {
  return render(
    <StoryProviders>
      <UnitHomeChanges unit={unit} />
    </StoryProviders>,
  );
}

describe("a unit's changes to Home in Extensions and access", () => {
  it("says each change in words, with the reason its author gave", () => {
    drawn({
      ...BASE,
      home: {
        changes: [
          { action: "hide", section: "leads", reason: "Accounts only" },
          {
            action: "move",
            section: "other_work",
            after: "meetings",
            reason: "Work comes first",
          },
          { action: "move", section: "pipeline", reason: "Pipeline first" },
          {
            action: "add",
            after: "work_queue",
            export: "Quotes",
            object: "ext_quotes_quote",
            reason: "Quotes belong here",
          },
          {
            action: "add",
            export: "More",
            object: "ext_quotes_quote",
            reason: "More belong here",
          },
        ],
      },
    });
    const cases: [string, string][] = [
      [
        fill("extAccess.home.hide", {
          section: en["extAccess.home.section.leads"],
        }),
        "Accounts only",
      ],
      [
        fill("extAccess.home.moveAfter", {
          section: en["extAccess.home.section.other_work"],
          after: en["extAccess.home.section.meetings"],
        }),
        "Work comes first",
      ],
      [
        fill("extAccess.home.moveFirst", {
          section: en["extAccess.home.section.pipeline"],
        }),
        "Pipeline first",
      ],
      [
        fill("extAccess.home.addAfter", {
          after: en["extAccess.home.section.work_queue"],
        }),
        "Quotes belong here",
      ],
      [en["extAccess.home.addFirst"], "More belong here"],
    ];
    for (const [text, reason] of cases) {
      expect(screen.getByText(text)).toBeTruthy();
      expect(screen.getByText(new RegExp(reason))).toBeTruthy();
    }
  });

  it("says that a unit replaces the whole of Home", () => {
    drawn({
      ...BASE,
      home: {
        replace: {
          export: "QuotesHome",
          object: "ext_quotes_quote",
          reason: "Quotes first",
        },
      },
    });
    expect(screen.getByText(en["extAccess.home.replace"])).toBeTruthy();
    expect(screen.getByText(/Quotes first/)).toBeTruthy();
  });
});
