// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import type { Plugin } from "vite";
import { MCP_APP_PREFIXES } from "../src/mcp-apps/copy-prefixes.ts";
import { catalogKeys, cutCatalog, mcpAppKeys } from "./lib/mcp-app-copy.ts";

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const CATALOGS = ["en", "de", "vi"].map((locale) =>
  resolve(ROOT, "src/i18n", `${locale}.ts`),
);

/**
 * mcpAppCopy cuts the three message catalogs down to the key families in
 * `MCP_APP_PREFIXES`, so a standalone document carries its own copy and not
 * the whole app's.
 */
export function mcpAppCopy(): Plugin {
  let keep: ReadonlySet<string> | undefined;
  return {
    name: "mcp-app-copy",
    enforce: "pre",
    transform(code, id) {
      const file = id.split("?")[0] ?? id;
      if (!CATALOGS.includes(file)) return null;
      keep ??= mcpAppKeys(
        catalogKeys(readFileSync(CATALOGS[0] ?? "", "utf8")),
        MCP_APP_PREFIXES,
      );
      return { code: cutCatalog(code, keep), map: null };
    },
  };
}
