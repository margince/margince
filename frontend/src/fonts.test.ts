// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { get } from "node:http";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { brotliDecompressSync } from "node:zlib";
import { createServer } from "vite";
import { expect, it } from "vitest";
import spaConfig from "../vite.config";
import { stable } from "./format/collate";

const frontendRoot = join(dirname(fileURLToPath(import.meta.url)), "..");
const resolvePackaged = createRequire(
  join(frontendRoot, "package.json"),
).resolve;

type Face = {
  family: string;
  style: string;
  weight: string;
  file: string;
  range: string;
};

function descriptor(block: string, name: string, absent?: string): string {
  const value = new RegExp(`${name}:\\s*([^;]+);`).exec(block)?.[1] ?? absent;
  if (value === undefined) throw new Error(`a @font-face has no ${name}`);
  return value.replace(/\s+/g, " ").trim();
}

function faces(css: string, source: (src: string) => string): Face[] {
  return [...css.matchAll(/@font-face\s*\{([^}]*)\}/g)].map(([, block]) => ({
    family: descriptor(block, "font-family").replace(/^["']|["']$/g, ""),
    style: descriptor(block, "font-style"),
    weight: descriptor(block, "font-weight"),
    file: source(descriptor(block, "src")),
    range: descriptor(block, "unicode-range", "").replace(/\s/g, ""),
  }));
}

const PACKAGED_FILE = /^@fontsource\/([\w-]+)\/files\/([\w-]+\.woff2)$/;
const declared = readFileSync(join(frontendRoot, "src/fonts.css"), "utf8");
const own = faces(declared, (src) => {
  const url = /^url\("([^"]+)"\) format\("woff2"\)$/.exec(src)?.[1];
  if (url === undefined || !PACKAGED_FILE.test(url))
    throw new Error(`${src} is not one packaged woff2 file`);
  return url;
});

// Geist Serif draws one weight, and its bold face is that same file. Newsreader
// fills only the Latin Extended letters Geist Serif has no glyph for.
const DRAWN_WEIGHT: Readonly<Record<string, string>> = {
  "Geist Serif": "400",
};
const FALLBACK_SUBSETS: Readonly<Record<string, readonly string[]>> = {
  newsreader: ["latin-ext"],
};

it("declares every subset of each face it loads, as its @fontsource package does", () => {
  const drawn = [
    ...new Map(
      own.map((face) => {
        const weight = DRAWN_WEIGHT[face.family] ?? face.weight;
        return [`${face.file} ${weight}`, { ...face, weight }];
      }),
    ).values(),
  ];
  const loaded = new Set(
    drawn.map(
      (face) => `${PACKAGED_FILE.exec(face.file)?.[1]}/${face.weight}`,
    ),
  );
  const packaged = [...loaded].flatMap((sheet) => {
    const family = sheet.split("/")[0];
    return faces(
      readFileSync(resolvePackaged(`@fontsource/${sheet}.css`), "utf8"),
      (src) => {
        const file = /url\(\.\/files\/([\w-]+\.woff2)\)/.exec(src)?.[1];
        if (file === undefined) throw new Error(`${sheet} names no woff2`);
        return `@fontsource/${family}/files/${file}`;
      },
    ).filter(
      (face) =>
        FALLBACK_SUBSETS[family]?.some((subset) =>
          face.file.includes(`-${subset}-`),
        ) ?? true,
    );
  });
  const byFile = (a: Face, b: Face) => stable(a.file, b.file);
  expect(drawn.sort(byFile)).toEqual(packaged.sort(byFile));
});

// A heading in Vietnamese must find every Vietnamese letter in its own face.
it("sets Vietnamese headings in a face that loads the Vietnamese subset", () => {
  const tokens = readFileSync(
    join(frontendRoot, "src/design-system/tokens.css"),
    "utf8",
  );
  const rule = /:root:lang\(vi\)\s*\{([^}]*)\}/.exec(tokens)?.[1] ?? "";
  const family = /--fontFamilyHeading:\s*"([^"]+)"/.exec(rule)?.[1];
  const vietnameseWeights = own
    .filter(
      (face) => face.family === family && face.file.includes("-vietnamese-"),
    )
    .map((face) => face.weight);
  expect(vietnameseWeights.sort(stable)).toEqual(["400", "500", "700"]);
});

/** The code points a woff2 file maps to a glyph, read off its cmap table. */
function mappedCodePoints(file: string): Set<number> {
  const font = readFileSync(file);
  let at = 48;
  const base128 = () => {
    let value = 0;
    for (;;) {
      const byte = font[at++];
      value = value * 128 + (byte & 0x7f);
      if (byte < 0x80) return value;
    }
  };
  let offset = 0;
  let cmapAt = -1;
  for (let left = font.readUInt16BE(12); left > 0; left--) {
    const flags = font[at++];
    const tag = flags & 0x3f;
    if (tag === 0x3f) at += 4;
    const length = base128();
    const version = flags >> 6;
    // glyf (10) and loca (11) are transformed unless version 3, others unless 0.
    const transformed =
      tag === 10 || tag === 11 ? version !== 3 : version !== 0;
    if (tag === 0) cmapAt = offset;
    offset += transformed ? base128() : length;
  }
  const cmap = brotliDecompressSync(
    font.subarray(at, at + font.readUInt32BE(20)),
  ).subarray(cmapAt);
  const points = new Set<number>();
  for (let table = 0; table < cmap.readUInt16BE(2); table++) {
    const sub = cmap.subarray(cmap.readUInt32BE(8 + table * 8));
    if (sub.readUInt16BE(0) === 12) {
      for (let group = 0; group < sub.readUInt32BE(12); group++) {
        const [first, last, glyph] = [16, 20, 24].map((field) =>
          sub.readUInt32BE(field + group * 12),
        );
        for (let code = first; code <= last; code++)
          if (glyph + code - first) points.add(code);
      }
    }
    if (sub.readUInt16BE(0) === 4) {
      const segments = sub.readUInt16BE(6) / 2;
      for (let s = 0; s < segments; s++) {
        const end = sub.readUInt16BE(14 + 2 * s);
        const start = sub.readUInt16BE(16 + 2 * segments + 2 * s);
        const delta = sub.readInt16BE(16 + 4 * segments + 2 * s);
        const rangeAt = 16 + 6 * segments + 2 * s;
        const rangeOffset = sub.readUInt16BE(rangeAt);
        for (let code = start; code <= end && code < 0xffff; code++) {
          const raw = rangeOffset
            ? sub.readUInt16BE(rangeAt + rangeOffset + 2 * (code - start))
            : code;
          if (raw && (raw + delta) & 0xffff) points.add(code);
        }
      }
    }
  }
  return points;
}

// The serif sets Margince's own sentences in every shipped locale, so
// Vietnamese keeps the serif and Home needs no per-language switch the way the
// heading face does.
it("sets the serif in a face that has every letter of every shipped locale", async () => {
  const serif = own.filter((face) => face.family === "Geist Serif");
  expect(serif.map((face) => face.weight).sort(stable)).toEqual(["400", "700"]);
  const glyphs = mappedCodePoints(resolvePackaged(serif[0].file));
  const letters = /[\p{L}\p{M}]/u;
  const uncovered = new Set<string>();
  for (const [name, load] of [
    ["en", () => import("./i18n/en").then((m) => m.en)],
    ["de", () => import("./i18n/de").then((m) => m.de)],
    ["vi", () => import("./i18n/vi").then((m) => m.vi)],
  ] as const) {
    for (const value of Object.values(await load())) {
      for (const char of value) {
        const code = char.codePointAt(0) ?? 0;
        if (letters.test(char) && !glyphs.has(code))
          uncovered.add(`${name} ${char}`);
      }
    }
  }
  expect([...uncovered].sort(stable)).toEqual([]);
  const tokens = readFileSync(
    join(frontendRoot, "src/design-system/tokens.css"),
    "utf8",
  );
  const viRule = /:root:lang\(vi\)\s*\{([^}]*)\}/.exec(tokens)?.[1] ?? "";
  expect(viRule).not.toContain("--fontFamilySerif");
});

it("swaps every face in when it arrives", () => {
  const displays = [...declared.matchAll(/@font-face\s*\{([^}]*)\}/g)].map(
    ([, block]) => descriptor(block, "font-display"),
  );
  expect(displays).not.toHaveLength(0);
  expect(new Set(displays)).toEqual(new Set(["swap"]));
});

// The suite refuses `fetch`, so the dev server is asked over node:http.
function served(url: string): Promise<{ status: number; body: string }> {
  return new Promise((resolve, reject) => {
    get(url, (response) => {
      let body = "";
      response.setEncoding("latin1");
      response.on("data", (part: string) => {
        body += part;
      });
      response.on("end", () =>
        resolve({ status: response.statusCode ?? 0, body }),
      );
    }).on("error", reject);
  });
}

// Vite names a packaged face by its real path in the pnpm store, which the dev
// server refuses unless fs.allow lists it.
it("serves every face to the dev server", async () => {
  const server = await createServer({
    ...spaConfig,
    cacheDir: ".tmp/vite-fonts-test",
    configFile: false,
    root: frontendRoot,
    logLevel: "silent",
    optimizeDeps: { noDiscovery: true },
    // One address for the bind and the fetch: "localhost" can name two.
    server: {
      ...spaConfig.server,
      host: "127.0.0.1",
      port: 0,
      proxy: undefined,
    },
  });
  try {
    await server.listen();
    const origin = server.resolvedUrls?.local[0];
    if (!origin) throw new Error("the dev server reported no address");
    const sheet = await served(`${origin}src/fonts.css?direct`);
    expect(sheet.status).toBe(200);
    const urls = [...sheet.body.matchAll(/url\("?([^")]+)"?\)/g)].map(
      (match) => new URL(match[1], origin).href,
    );
    expect(urls).toHaveLength(own.length);
    const refused = [];
    for (const url of urls) {
      const { status } = await served(url);
      if (status !== 200) refused.push(`${status} ${url}`);
    }
    expect(refused).toEqual([]);
  } finally {
    await server.close();
  }
}, 60_000);
