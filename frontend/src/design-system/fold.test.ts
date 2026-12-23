// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { afterEach, describe, expect, it } from "vitest";
import { focusableStandIn } from "./fold";

afterEach(() => {
  document.body.replaceChildren();
});

function landing(html: string): string {
  document.body.innerHTML = html;
  const opener = document.getElementById("opener");
  if (!opener) throw new Error("the page drew no opener");
  return focusableStandIn(opener).id;
}

const OPENER = '<button id="opener">Edit</button>';
const control = (id: string, names: string, expanded = false) =>
  `<button id="${id}" aria-expanded="${expanded}" aria-controls="${names}">All</button>`;

describe("where focus meant for a control in a closed part lands", () => {
  it("stays on a control whose part is open", () => {
    expect(
      landing(`${control("all", "part", true)}<div id="part">${OPENER}</div>`),
    ).toBe("opener");
  });

  for (const [how, closed] of [
    ["hidden", `<div id="part" hidden>${OPENER}</div>`],
    ["inert", `<div id="part" inert>${OPENER}</div>`],
    [
      "closed around the box that is named",
      `<div hidden><div id="part">${OPENER}</div></div>`,
    ],
    [
      "closed inside the box that is named",
      `<div id="part"><div inert>${OPENER}</div></div>`,
    ],
    [
      "a shut details",
      `<details><summary>S</summary><div id="part">${OPENER}</div></details>`,
    ],
  ] as const) {
    it(`goes to the control that names the part, when it is ${how}`, () => {
      expect(landing(control("all", "other part") + closed)).toBe("all");
    });
  }

  it("goes to the outer part's control when the inner one's is closed away with it", () => {
    expect(
      landing(
        `${control("outer", "whole")}<div id="whole" hidden>${control("inner", "part")}<div id="part" hidden>${OPENER}</div></div>`,
      ),
    ).toBe("outer");
  });

  it("passes over a control the page does not draw, for one it does", () => {
    expect(
      landing(
        `<div style="display: none">${control("gone", "part")}</div>${control("all", "part")}<div id="part" hidden>${OPENER}</div>`,
      ),
    ).toBe("all");
  });

  it("stays on the element when nothing on screen opens its part", () => {
    expect(
      landing(
        `<div hidden>${control("gone", "part")}</div><div id="part" hidden>${OPENER}</div>`,
      ),
    ).toBe("opener");
  });

  it("does not take an expanded control for the one that opens the part", () => {
    expect(
      landing(
        `${control("all", "part", true)}<div id="part"><div inert>${OPENER}</div></div>`,
      ),
    ).toBe("opener");
  });
});
