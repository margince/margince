/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { afterEach, describe, expect, it } from "vitest";
import { spokenLabel } from "./spokenlabel";

afterEach(() => document.body.replaceChildren());

function boxIn(markup: string): HTMLInputElement {
  document.body.innerHTML = markup;
  const box = document.querySelector("input");
  if (box === null) {
    throw new Error("the markup holds no input");
  }
  return box;
}

describe("spokenLabel", () => {
  it("leaves out aria-hidden text at any depth", () => {
    const box = boxIn(
      '<label for="due"><span>Due <b>date<i aria-hidden="true"> *</i></b></span><em aria-hidden="true">!</em></label><input id="due">',
    );
    expect(spokenLabel(box)).toBe("Due date");
  });

  it("is empty for a box with no label", () => {
    expect(spokenLabel(boxIn("<input>"))).toBe("");
  });
});
