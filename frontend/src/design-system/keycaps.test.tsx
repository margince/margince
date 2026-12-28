// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { de } from "../i18n/de";
import { en } from "../i18n/en";
import { vi as vietnamese } from "../i18n/vi";
import { KeyCaps } from "./keycaps";

afterEach(cleanup);

const words = [
  ["en", en["shell.shortcuts.then"]],
  ["de", de["shell.shortcuts.then"]],
  ["vi", vietnamese["shell.shortcuts.then"]],
] as const;

function draw(caps: readonly string[], sequence: boolean, then: string) {
  const { container } = render(
    <KeyCaps caps={caps} sequence={sequence} then={then} />,
  );
  return {
    caps: Array.from(
      container.querySelectorAll("kbd"),
      (cap) => cap.textContent,
    ),
    text: container.textContent,
  };
}

describe("a binding's key caps", () => {
  it("draws a single key as one cap", () => {
    expect(draw(["/"], false, "x")).toEqual({ caps: ["/"], text: "/" });
  });

  it("draws a chord as two caps with no word between them", () => {
    expect(draw(["Ctrl", "B"], false, "x")).toEqual({
      caps: ["Ctrl", "B"],
      text: "Ctrl B",
    });
  });

  it.each(words)("puts the %s word between a sequence's caps", (_, then) => {
    expect(then).not.toBe("");
    expect(draw(["G", "C"], true, then)).toEqual({
      caps: ["G", "C"],
      text: `G ${then} C`,
    });
  });

  it.each(words)("keeps both caps of a repeated key in %s", (_, then) => {
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    expect(draw(["G", "G"], true, then).caps).toEqual(["G", "G"]);
    expect(logged).not.toHaveBeenCalled();
    logged.mockRestore();
  });
});
