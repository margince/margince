import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { stable } from "../format/collate";
import {
  AVATAR_KINDS,
  AVATAR_TONES,
  avatarKindOf,
  avatarShapeOf,
  hashOf,
  monogramOf,
  toneOf,
} from "./avatarfallback";
import { contrastOf, linearOf, linearToOklab, themes } from "./tokens-testing";

const here = dirname(fileURLToPath(import.meta.url));
const sheet = readFileSync(join(here, "avatar.css"), "utf8").replace(
  /\/\*[\s\S]*?\*\//g,
  "",
);

const tokenOf = (tone: string, part: "Ground" | "Ink") =>
  `--avatar${tone.charAt(0).toUpperCase()}${tone.slice(1)}${part}`;

function hueOf(value: string): { hue: number; chroma: number } {
  const [, a, b] = linearToOklab(linearOf(value));
  const hue = (Math.atan2(b, a) * 180) / Math.PI;
  return { hue: (hue + 360) % 360, chroma: Math.hypot(a, b) };
}

describe("the key", () => {
  it("is FNV-1a over the code points", () => {
    expect(hashOf("")).toBe(0x811c9dc5);
    expect(hashOf("a")).toBe(0xe40c292c);
    expect(hashOf("foobar")).toBe(0xbf9cf968);
  });

  it("reads a composed and a decomposed letter as one key", () => {
    expect(toneOf("M\u00fcller")).toBe(toneOf("Mu\u0308ller"));
  });

  // Keys that differ by one character must not crowd onto a few tones.
  it("spreads sequential ids evenly over every tone", () => {
    const counts = new Map(AVATAR_TONES.map((tone) => [tone, 0]));
    for (let n = 0; n < 8000; n += 1) {
      const tone = toneOf(`contact_${n}`);
      counts.set(tone, (counts.get(tone) ?? 0) + 1);
    }
    const spread = [...counts.values()];
    expect(Math.min(...spread)).toBeGreaterThan(0);
    expect(Math.max(...spread) / Math.min(...spread)).toBeLessThan(1.3);
  });
});

describe("the kind", () => {
  it("reads a record type the API names, and a human for any other", () => {
    expect(avatarKindOf("company")).toBe("company");
    expect(avatarKindOf("project")).toBe("project");
    expect(avatarKindOf("contact")).toBe("human");
    expect(avatarKindOf("constructor")).toBe("human");
  });

  it("draws a human round, a company square, a deal a plus and a project a hexagon", () => {
    expect(avatarShapeOf("human")).toBe("circle");
    expect(avatarShapeOf("lead")).toBe("circle");
    expect(avatarShapeOf("company")).toBe("square");
    expect(avatarShapeOf("deal")).toBe("plus");
    expect(avatarShapeOf("project")).toBe("hexagon");
  });

  // The base rule is the circle; every other outline a kind takes needs its own.
  it.each(AVATAR_KINDS)("takes an outline the sheet draws, as a %s", (kind) => {
    const shape = avatarShapeOf(kind);
    const drawn =
      shape === "circle" ||
      new RegExp(
        `\\[data-shape="${shape}"\\][^{]*\\{[^}]*(border-radius|--avatarOutline)`,
      ).test(sheet);
    expect(drawn, `avatar.css draws no ${shape}`).toBe(true);
  });

  // An app view inlines this sheet, and its admission check refuses a URL.
  it("cuts every outline from the chip's own percentages, loading nothing", () => {
    expect(sheet).not.toMatch(/url\(/i);
    const outlines = [
      ...sheet.matchAll(/--avatarOutline:\s*polygon\(([^)]*)\)/g),
    ];
    expect(outlines).toHaveLength(2);
    for (const [, points] of outlines) {
      for (const coordinate of points?.match(/-?[\d.]+%/g) ?? []) {
        const value = Number.parseFloat(coordinate);
        expect(value >= 0 && value <= 100, coordinate).toBe(true);
      }
    }
  });
});

describe("the tones", () => {
  it("are each painted by the sheet, and the sheet paints no other", () => {
    const painted = [...sheet.matchAll(/\[data-tone="(\w+)"\]/g)].map(
      (m) => m[1] ?? "",
    );
    expect([...new Set(painted)].sort(stable)).toEqual(
      [...AVATAR_TONES].sort(stable),
    );
  });

  // Violet claims an agent wrote something and red claims danger, so a tone
  // keeps clear of both families' hues as tokens.css declares them.
  it.each([
    { family: "ai", margin: 30 },
    { family: "danger", margin: 20 },
  ])("keeps clear of the $family hues", ({ family, margin }) => {
    const hues = (["light", "dark"] as const).flatMap((theme) =>
      Object.entries(themes[theme])
        .filter(([name]) => name.startsWith(`--${family}`))
        .map(([, value]) => hueOf(value))
        .filter(({ chroma }) => chroma >= 0.05)
        .map(({ hue }) => hue),
    );
    expect(hues.length).toBeGreaterThan(1);
    const [from, to] = [Math.min(...hues) - margin, Math.max(...hues) + margin];
    const inside = (hue: number) =>
      (hue > from && hue < to) || (hue + 360 > from && hue + 360 < to);
    for (const theme of ["light", "dark"] as const) {
      for (const tone of AVATAR_TONES) {
        const { hue, chroma } = hueOf(themes[theme][tokenOf(tone, "Ground")]);
        expect(chroma >= 0.02 && inside(hue), `${tone} at ${hue}`).toBe(false);
      }
    }
  });
});

describe.each(["light", "dark"] as const)("the %s tones", (theme) => {
  it.each(AVATAR_TONES)("carry %s's initials at 4.5:1", (tone) => {
    const ink = themes[theme][tokenOf(tone, "Ink")];
    const ground = themes[theme][tokenOf(tone, "Ground")];
    expect(ground, `${tokenOf(tone, "Ground")} in ${theme}`).toBeTruthy();
    expect(contrastOf(ink, ground)).toBeGreaterThanOrEqual(4.5);
  });
});

describe("the initials", () => {
  it("split a name, an address and a hyphenated name into two letters", () => {
    expect(monogramOf("Anna Schulz", "human")).toBe("AS");
    expect(monogramOf("jane.doe@example.com", "human")).toBe("JD");
    expect(monogramOf("Ana-Sofía Ruiz", "human")).toBe("AS");
  });

  it("keep a human's name whole, even where a part spells a legal form", () => {
    expect(monogramOf("Se Jin Park", "human")).toBe("SJ");
    expect(monogramOf("Se-ri Pak", "human")).toBe("SR");
    expect(monogramOf("Ag Ahmed", "human")).toBe("AA");
  });

  it.each([
    ["Dr. Sofia Meier", "SM"],
    ["Prof. Dr. Jan Weber", "JW"],
    ["Dr. med. Anna Schmidt", "AS"],
    ["Dipl.-Ing. Max Bauer", "MB"],
    ["TS. Nguyễn Thu Hà", "NT"],
    ["Dr. Weiss", "W"],
    ["Mag Olsen", "MO"],
    ["Dr.", "D"],
  ])(
    "skip the title before a contact's or a lead's name %s",
    (name, initials) => {
      expect(monogramOf(name, "human")).toBe(initials);
      expect(monogramOf(name, "lead")).toBe(initials);
    },
  );

  it.each(["company", "deal", "project"] as const)(
    "keep a title in the name of a %s, where it belongs to the name",
    (kind) => {
      expect(monogramOf("Dr. Oetker", kind)).toBe("DO");
    },
  );

  it("skip digits", () => {
    expect(monogramOf("3M", "company")).toBe("M");
    expect(monogramOf("Graustein 18 GmbH", "company")).toBe("G");
  });

  it.each([
    ["N6 GmbH", "N"],
    ["Brandt Automotive GmbH & Co. KG", "BA"],
    ["Acme Robotics AG", "AR"],
    ["Initech LLC", "I"],
    ["Globex Corp.", "G"],
    ["Hoang Long JSC", "HL"],
  ])("drop the legal form %s ends in", (name, initials) => {
    expect(monogramOf(name, "company")).toBe(initials);
  });

  it("never drop a company's first part, which names the brand", () => {
    expect(monogramOf("AG Insurance", "company")).toBe("AI");
    expect(monogramOf("Co-operative Group", "company")).toBe("CO");
    expect(monogramOf("GmbH", "company")).toBe("G");
  });

  it.each([
    ["Công ty TNHH Gradion", "G"],
    ["Công ty Cổ phần Sao Mai", "SM"],
    ["Công ty Gradion", "G"],
    ["Công ty", "CT"],
    ["Công ty TNHH 123", "1"],
  ])("drop the Vietnamese form %s starts with", (name, initials) => {
    expect(monogramOf(name, "company")).toBe(initials);
  });

  it("keep a first character for a name with no letter in it", () => {
    expect(monogramOf("42", "human")).toBe("4");
    expect(monogramOf("", "human")).toBe("");
  });

  it("skip an invisible character before a name's first visible one", () => {
    expect(monogramOf("Công ty TNHH \u200B123", "company")).toBe("1");
    expect(monogramOf("\u200B\u2060", "human")).toBe("");
  });
});
