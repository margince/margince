// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { generatedIcons, ICONS, readIcon } from "./gen-icons";
import { rulesOfText } from "./lib/css-rules";
import { stable } from "./lib/stable.mjs";

const read = (path: string) => readFileSync(join(ICONS, path), "utf8");
const files = generatedIcons();
const motion = files.get("motion.gen.css") ?? "";
const svg = (style: string, body: string) =>
  `<svg viewBox="0 0 24 24">${style && `<style>${style}</style>`}${body}</svg>`;

/** Each icon's classes in motion.gen.css, with the end of every animation as a share of the whole. */
function endsByIcon(): Map<string, number[]> {
  const ends = new Map<string, number[]>();
  for (const { selector, body } of rulesOfText("motion.gen.css", motion)) {
    const icon = /^\.icon-([\w-]+)-\d+$/.exec(selector.trim())?.[1];
    if (!icon) continue;
    const moves = /--icon-move:([^;]+);/.exec(body)?.[1] ?? "";
    for (const one of moves.split(/,\s*(?=icon-)/)) {
      const times = [
        ...one.matchAll(
          /calc\(var\(--dur-icon\) \* ([\d.]+)\)|var\(--dur-icon\)/g,
        ),
      ].map(([, share]) => Number(share ?? 1));
      const repeats = Number(/\s(\d+)(?=\s|$)/.exec(one)?.[1] ?? 1);
      const [duration = 0, delay = 0] = times;
      ends.set(icon, [...(ends.get(icon) ?? []), delay + duration * repeats]);
    }
  }
  return ends;
}

describe("the generated icons", () => {
  it("are what the SVG files and names.json give", () => {
    const stale = [...files]
      .filter(([path, text]) => read(path) !== text)
      .map(([path]) => path);
    expect(stale, "run pnpm gen:icons").toEqual([]);
    expect(readdirSync(join(ICONS, "glyphs"))).toHaveLength(files.size - 2);
  });

  it("take the whole of --dur-icon and no more, every one that moves", () => {
    const ends = endsByIcon();
    const moving = [...files]
      .filter(([, text]) => text.includes('"move":'))
      .map(([path]) => /glyphs\/(.+)\.gen\.ts/.exec(path)?.[1] ?? path);
    expect(moving.length).toBeGreaterThan(150);
    expect([...ends.keys()].toSorted(stable)).toEqual(moving.toSorted(stable));
    for (const [icon, all] of ends)
      expect(Math.max(...all), icon).toBeCloseTo(1, 3);
  });

  it("write no time of their own, so the token alone sets the pace", () => {
    expect(motion).not.toMatch(/(?<![\w-])[\d.]+m?s\b/);
    expect(motion).not.toContain("infinite");
    expect(readFileSync(join(ICONS, "../tokens.css"), "utf8")).toMatch(
      /--dur-icon: 400ms;/,
    );
  });

  it("start nothing by themselves", () => {
    const started = rulesOfText("motion.gen.css", motion).filter(({ body }) =>
      /(?:^|[;{\s])(?:animation|transition)\s*:/.test(body),
    );
    expect(started).toEqual([]);
  });
});

describe("the loupe", () => {
  it("tilts about the end of its handle, without scale or drift", () => {
    expect(motion).toMatch(
      /\.icon-search-1 \{\s*transform-box: view-box;\s*transform-origin: 20\.75px 20\.75px;/,
    );
    const frames = /@keyframes icon-search-tilt \{([\s\S]*?)\n\}/.exec(motion)?.[1];
    expect(frames?.match(/transform: [^;]+/g)).toEqual([
      "transform: rotate(-8deg)",
    ]);
  });
});

describe("the licence of what is made from a copied file", () => {
  const recorded = readFileSync(
    join(ICONS, "../../../../third-party-files.txt"),
    "utf8",
  );

  it("is named in the file and in the list the app's notice reads", () => {
    const copied = readdirSync(join(ICONS, "pixilui"))
      .filter((file) => file.endsWith(".svg"))
      .map((file) => `glyphs/${file.slice(0, -4)}.gen.ts`);
    expect(copied.length).toBeGreaterThan(150);
    for (const path of [...copied, "motion.gen.css"]) {
      expect(files.get(path), path).toContain(
        "SPDX-License-Identifier: BUSL-1.1 AND MIT",
      );
      expect(files.get(path), path).toMatch(/Copyright.*2026 PixilUI/);
      expect(recorded).toContain(`src/design-system/icons/${path} | `);
    }
  });

  it("is ours alone where we drew the icon", () => {
    const drawn = files.get("glyphs/share-sheet.gen.ts");
    expect(drawn).toContain("SPDX-License-Identifier: BUSL-1.1\n");
    expect(drawn).not.toContain("PixilUI");
  });
});

describe("reading one SVG", () => {
  const line = '<path class="a" d="M4 12H20"/>';
  const move =
    ":hover .a{animation:pxi-go .5s .5s}@keyframes pxi-go{from{opacity:.5}}";

  it("keeps the drawing at rest and drops what only a state shows", () => {
    const icon = readIcon(
      "probe",
      "drawn",
      svg(
        `${move}.do{opacity:0}svg.x .do{opacity:var(--pxi-do,0)}[data-state=done] .a{animation:pxi-go 9s}`,
        `${line}<path class="do" d="M1 1"/>`,
      ),
    );
    expect(icon.module).toContain("M4 12H20");
    expect(icon.module).not.toContain("M1 1");
    expect(icon.rules.join("")).toContain(
      "calc(var(--dur-icon) * 0.5) var(--ease-in-out) calc(var(--dur-icon) * 0.5)",
    );
  });

  it("names a step of a motion once where the file repeats it", () => {
    const { frames } = readIcon(
      "probe",
      "drawn",
      svg(
        ":hover .a{animation:pxi-go .5s}@keyframes pxi-go{0%,0%{opacity:.5}40%,60%{opacity:1}}",
        line,
      ),
    );
    expect(frames.get("icon-go")).toMatch(/^ {2}0% \{[^}]+\}\n {2}40%,60% \{/);
  });

  it.each([
    ["a script", svg("", "<script>alert(1)</script>")],
    ["an event handler", svg("", '<path onclick="x()" d="M1 1"/>')],
    ["a foreign object", svg("", "<foreignObject></foreignObject>")],
    ["a link", svg("", '<path href="https://example.com" d="M1 1"/>')],
    ["an address in a style", svg("", '<path style="fill:url(#a)" d="M1 1"/>')],
    [
      "an address in a keyframe",
      svg(
        ":hover .a{animation:go 1s}@keyframes go{from{background:url(//x)}}",
        line,
      ),
    ],
    ["a filled root", '<svg viewBox="0 0 24 24" fill="currentColor"></svg>'],
    ["a thinner root", '<svg viewBox="0 0 24 24" stroke-width="1.5"></svg>'],
    [
      "a style that is no custom property",
      svg("", '<path style="position:fixed" d="M1 1"/>'),
    ],
    ["a part turned at rest", svg(`${move}.a{transform:rotate(45deg)}`, line)],
    ["a part faint at rest", svg(`${move}.a{opacity:.4}`, line)],
    ["a part hidden in other words", svg(`${move}.a{opacity:0.0}`, line)],
    ["a part dashed at rest", svg(`${move}.a{stroke-dasharray:1 3}`, line)],
    ["every path filled", svg(`${move}path{fill:red}`, line)],
    [
      "a path measured in other units",
      svg("", '<path pathLength="100" d="M1 1"/>'),
    ],
    ["a path that draws nothing", svg(move, `${line}<path/>`)],
    ["a group with a drawing of its own", svg("", '<g d="M1 1"></g>')],
    [
      "a dash on a path nobody measured",
      svg(`${move}.a{stroke-dasharray:1}`, line),
    ],
    ["another grid", '<svg viewBox="0 0 48 48"><path d="M1 1"/></svg>'],
  ])("refuses %s", (_what, text) => {
    expect(() => readIcon("probe", "drawn", text)).toThrow(/^probe: /);
  });
});
