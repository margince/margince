// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { cleanup, render } from "@testing-library/react";
import { createRef } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { rulesIn, withoutComments } from "../../testing/css";
import { Mail } from ".";
import { KEY_REACHED } from "./keymoves";

afterEach(cleanup);

const drawn = (icon: React.ReactElement) => {
  const svg = render(icon).container.querySelector("svg");
  if (!svg) throw new Error("no svg was drawn");
  return svg;
};

describe("a line icon", () => {
  it("draws at 24px and stroke 2 in the ink around it, hidden from a screen reader", () => {
    const svg = drawn(<Mail />);
    expect(svg).toHaveAttribute("width", "24");
    expect(svg).toHaveAttribute("stroke-width", "2");
    expect(svg).toHaveAttribute("stroke", "currentColor");
    expect(svg).toHaveAttribute("aria-hidden", "true");
    expect(svg).toHaveAttribute("data-icon", "mail");
  });

  it("takes the size, stroke, class and ref a call site sets", () => {
    const ref = createRef<SVGSVGElement>();
    const svg = drawn(
      <Mail size={16} strokeWidth={1.5} className="co-mark" ref={ref} />,
    );
    expect(svg).toHaveAttribute("height", "16");
    expect(svg).toHaveAttribute("stroke-width", "1.5");
    expect(svg).toHaveClass("line-icon", "co-mark");
    expect(ref.current).toBe(svg);
  });

  it("is read out once a prop names it", () => {
    const svg = drawn(<Mail aria-label="Email" />);
    expect(svg).not.toHaveAttribute("aria-hidden");
    expect(svg).toHaveAttribute("aria-label", "Email");
  });
});

describe("the rule that starts an icon", () => {
  const sheet = withoutComments(
    readFileSync(join(__dirname, "motion.css"), "utf8"),
  );
  // The formatter breaks a long selector where it likes.
  const rules = rulesIn(sheet).map((rule) => ({
    ...rule,
    selector: rule.selector
      .replace(/\s+/g, " ")
      .replace(/\( /g, "(")
      .replace(/ \)/g, ")"),
  }));
  const plays = rules.filter((rule) => /--icon-on:\s*;/.test(rule.body));

  it("is one rule, and only where motion is welcome", () => {
    const starts = rules.filter((rule) =>
      /(?:^|[;\s])animation:/.test(rule.body),
    );
    expect(starts.map((rule) => rule.selector.trim())).toEqual([
      ".line-icon *",
    ]);
    for (const rule of [...starts, ...plays])
      expect(rule.conditions.join(" ")).toContain(
        "prefers-reduced-motion: no-preference",
      );
  });

  it("plays where the reader's keys are, and on hover only with a real pointer", () => {
    expect(plays).toHaveLength(2);
    const [focus, hover] = plays;
    expect(focus.selector).toContain(
      `:is(:focus-visible, label:has(:focus-visible), [${KEY_REACHED}])`,
    );
    expect(hover.selector).toContain(":hover");
    expect(hover.conditions.join(" ")).toContain("hover: hover");
  });

  it("passes over a refused control and one that opted out", () => {
    for (const { selector } of plays) {
      expect(selector).toContain(':not(:disabled, [aria-disabled="true"])');
      expect(selector).toContain(
        ':not(label:has(:disabled, [aria-disabled="true"]))',
      );
      expect(selector).toContain(":not([data-icons-still])");
    }
  });

  it("names the same controls each time", () => {
    const lists = rules
      .map(({ selector }) =>
        /^:where\(button.*?\[role="switch"\]\)/.exec(selector),
      )
      .filter((found) => found !== null)
      .map(([list]) => list);
    expect(lists).toHaveLength(3);
    expect(new Set(lists).size).toBe(1);
    expect(lists[0]).toContain('[role="menuitem"]');
  });
});
