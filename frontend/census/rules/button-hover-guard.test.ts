// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { plantedFindings, srcDir, treeOf } from "../tree";
import {
  buttonClasses,
  hoverFloors,
  hoversAButton,
  rule,
} from "./button-hover-guard.census";

const sheet = (folder: string, text: string) => ({
  path: join(srcDir, folder, "planted.css"),
  area: "src" as const,
  text,
});

const FACE = ".btn-ghost { --btnFill: transparent; }\n";

describe("a hover on a button", () => {
  const buttons = new Set(["btn", "iconbtn"]);

  it("is a compound that hovers a button class outside any :not()", () => {
    expect(hoversAButton(".btn:hover", buttons)).toBe(true);
    expect(hoversAButton(".iconbtn:is(:hover, :active)", buttons)).toBe(true);
    expect(hoversAButton(".row:hover", buttons)).toBe(false);
    expect(hoversAButton(".row:not(.btn):hover", buttons)).toBe(false);
    expect(hoversAButton(".btn:not(:hover)", buttons)).toBe(false);
    expect(hoversAButton(".row:has(.btn:hover)", buttons)).toBe(false);
  });

  it("is a hover on the button element, which a disabled one matches too", () => {
    expect(hoversAButton("button:hover", buttons)).toBe(true);
    expect(hoversAButton(":is(a, button):hover", buttons)).toBe(true);
    expect(hoversAButton('[type="button"]:hover', buttons)).toBe(false);
    expect(hoversAButton(".buttonish:hover", buttons)).toBe(false);
  });

  it("rides on a face a sheet paints and a class a screen hands a button", () => {
    const { files } = treeOf([
      sheet("design-system", FACE),
      {
        path: join(srcDir, "features", "planted.tsx"),
        area: "src",
        text:
          'export const F = () => <Button className="row-go">Go</Button>;\n' +
          'export const G = () => <button type="button" className="row-drop" />;\n',
      },
    ]);
    const found = buttonClasses(files);
    expect(found.has("btn-ghost")).toBe(true);
    expect(found.has("row-go")).toBe(true);
    expect(found.has("row-drop")).toBe(true);
    expect(found.has("iconbtn")).toBe(true);
  });
});

describe("the button-hover-guard rule", () => {
  it("passes a hover that skips both refusals, in :where() or across lines", () => {
    const findings = plantedFindings(rule, [
      sheet(
        "design-system",
        `${FACE}.btn-ghost:hover:not(:disabled, [aria-disabled="true"]) { color: red; }\n` +
          '.x .iconbtn:hover:where(\n  :not(:disabled, [aria-disabled="true"])\n) { color: red; }\n',
      ),
    ]);
    expect(findings).toEqual([]);
  });

  it("fails a hover that skips only one refusal, or none", () => {
    const findings = plantedFindings(rule, [
      sheet(
        "features",
        ".iconbtn:hover:not(:disabled) { color: red; }\n.x .iconbtn:hover { color: red; }\n" +
          ".y button:hover { color: red; }\n",
      ),
    ]);
    expect(findings).toEqual([
      "src/features/planted.css: .iconbtn:hover:not(:disabled)",
      "src/features/planted.css: .iconbtn:hover",
      "src/features/planted.css: button:hover",
    ]);
  });

  it("fails a hover whose only guard sits inside :has(), on another element", () => {
    const findings = plantedFindings(rule, [
      sheet(
        "features",
        '.iconbtn:hover:has(:not(:disabled, [aria-disabled="true"])) { color: red; }\n',
      ),
    ]);
    expect(findings).toEqual([
      'src/features/planted.css: .iconbtn:hover:has(:not(:disabled, [aria-disabled="true"]))',
    ]);
  });

  it("fails a short census, a folder with no floor and a floor with no folder", () => {
    const { files } = treeOf([
      sheet("design-system", ".iconbtn:hover { color: red; }\n"),
      sheet("features", ".row { color: red; }\n"),
    ]);
    expect(hoverFloors(files, { "design-system": 2, app: 0 })).toEqual([
      "src/features holds sheets and has no hover floor",
      "src/app has a hover floor and no sheet",
      "src/design-system holds 1 hovers on a button; the floor is 2",
    ]);
  });
});
