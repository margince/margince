// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, it } from "vitest";

// happy-dom lays nothing out, so the rule is read off the sheets that hold it.
const here = dirname(fileURLToPath(import.meta.url));
const sheet = (name: string) => readFileSync(join(here, name), "utf8");

/** The value a rule of the sheet gives a property. */
const valueIn = (css: string, selector: string, property: string) => {
  const rule = css.split("}").find((part) => part.includes(`${selector} {`));
  return new RegExp(`${property}:\\s*([^;]+);`).exec(rule ?? "")?.[1];
};

it("stops a row the keyboard reaches under the sticky head, wherever the head sticks", () => {
  expect(
    valueIn(
      sheet("../../design-system/workrow.css"),
      ".work-row-plain :is(a, button, input, summary, span)",
      "scroll-margin-block-start",
    ),
  ).toBe("var(--workHeadClear, var(--space-10))");
  // In the drawer the head sticks below the drawer's own head, which reports its height.
  expect(
    valueIn(
      sheet("worklist.embedded.css"),
      ".worklist-embedded .worklist-day",
      "--workHeadClear",
    ),
  ).toBe("calc(var(--worklist-head, 0px) + var(--space-10))");
});
