// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { plantedFindings, srcDir } from "../tree";
import { rule } from "./stillrows.census";

const find = (text: string, name = "probe.tsx") =>
  plantedFindings(rule, [
    { path: join(srcDir, "features", name), area: "src", text },
  ]);

describe("a row that is one control", () => {
  it.each([
    ["a plain class", '<button className="tagresult-row">x</button>'],
    ["one class of two", '<AppLink className="row file-chip">x</AppLink>'],
    ["a class in a template", "<a className={`$" + "{shape} chip-link`}>x</a>"],
  ])("is found without the attribute: %s", (_shape, jsx) => {
    expect(find(`const a = ${jsx};`)).toEqual([
      expect.stringMatching(/probe\.tsx:1: \.[\w-]+ has no data-icons-still$/),
    ]);
  });

  it("passes with it, and so does any other button or a row nobody presses", () => {
    expect(
      find(
        'const a = <button className="tagresult-row" data-icons-still>x</button>;' +
          'const b = <button className="tagresult-rows">x</button>;' +
          'const c = <div className="tagresult-row">x</div>;',
      ),
    ).toEqual([]);
  });

  it("has to be on the list, so no still control goes unwatched", () => {
    expect(
      find(
        'const a = <button className="new-row" data-icons-still>x</button>;',
      ),
    ).toEqual([
      "src/features/probe.tsx:1: data-icons-still on a class not listed",
    ]);
  });

  it("is not looked for in a story", () => {
    expect(
      find('const a = <a className="file-chip">x</a>;', "probe.stories.tsx"),
    ).toEqual([]);
  });
});
