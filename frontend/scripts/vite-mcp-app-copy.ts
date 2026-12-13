// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { dirname, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";
import type { Plugin } from "vite";
import { catalogKeys, cutCatalog, mcpAppKeys } from "./lib/mcp-app-copy.ts";
import {
  moduleSpecifiers,
  parseSource,
  resolveRelative,
} from "./lib/source-tree.ts";

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const VIEWS = resolve(ROOT, "src/mcp-apps") + sep;
const CATALOGS = ["en", "de", "vi"].map((locale) =>
  resolve(ROOT, "src/i18n", `${locale}.ts`),
);

/**
 * mcpAppCopy cuts the three message catalogs down to what one view names, so
 * its standalone document carries its own copy and not the whole app's.
 * view's own modules, those under `src/mcp-apps`, are found by following its imports from `src/mcp-apps/<view>/main.ts`.
 */
export function mcpAppCopy(view: string): Plugin {
  let keep: ReadonlySet<string> | undefined;
  return {
    name: "mcp-app-copy",
    enforce: "pre",
    buildStart() {
      const seen = new Map<string, string>();
      const queue = [resolve(ROOT, "src/mcp-apps", view, "main.ts")];
      for (let path = queue.pop(); path !== undefined; path = queue.pop()) {
        if (seen.has(path) || !path.startsWith(VIEWS)) continue;
        const code = readFileSync(path, "utf8");
        seen.set(path, code);
        for (const specifier of moduleSpecifiers(
          parseSource(path, code),
          "all",
        )) {
          const next = resolveRelative(path, specifier);
          if (next !== null) queue.push(next);
        }
      }
      keep = mcpAppKeys(
        [...seen].map(([path, code]) => ({ path, code })),
        catalogKeys(readFileSync(CATALOGS[0] ?? "", "utf8")),
      );
    },
    transform(code, id) {
      const file = id.split("?")[0] ?? id;
      if (!CATALOGS.includes(file)) return null;
      if (keep === undefined)
        throw new Error("mcp-apps copy: no key set was built");
      return { code: cutCatalog(code, keep), map: null };
    },
  };
}
