// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { MCP_APP_PREFIXES } from "../../src/mcp-apps/copy-prefixes.ts";
import { catalogKeys, cutCatalog, mcpAppKeys } from "./mcp-app-copy.ts";

const ROOT = resolve(import.meta.dirname, "../..");
const SMALL = `import type { MessageKey } from "./en";
export const de: Readonly<Record<MessageKey, string>> = {
  "mcpApps.a": "eins",
  "other.b": "zwei",
  "mcpApps.c": "drei",
};
export const unrelated = 1;
`;

describe("cutting a catalog", () => {
  it("keeps the named entries and drops the rest", () => {
    const cut = cutCatalog(SMALL, new Set(["mcpApps.a", "mcpApps.c"]));
    expect(catalogKeys(cut)).toEqual(["mcpApps.a", "mcpApps.c"]);
    expect(cut).not.toContain("zwei");
    expect(cut).toContain("export const unrelated = 1;");
  });

  it("refuses a kept key the catalog lacks", () => {
    expect(() =>
      cutCatalog(SMALL, new Set(["mcpApps.a", "mcpApps.z"])),
    ).toThrow(/lacks mcpApps\.z/);
  });

  it("refuses to keep nothing", () => {
    expect(() => cutCatalog(SMALL, new Set())).toThrow(/no key was kept/);
  });

  it("refuses a module with no message object", () => {
    expect(() => cutCatalog("export const x = 1;", new Set(["a"]))).toThrow(
      /no object of messages/,
    );
  });
});

describe("the keys a view carries", () => {
  it("are the keys in the shared prefix families", () => {
    const catalog = ["mcpApps.a", "review.x", "nav.leads", "mcpAppsNot"];
    expect([...mcpAppKeys(catalog, ["mcpApps.", "review."])]).toEqual([
      "mcpApps.a",
      "review.x",
    ]);
  });
});

describe("the real catalogs", () => {
  const read = (locale: string) =>
    readFileSync(resolve(ROOT, "src/i18n", `${locale}.ts`), "utf8");
  const keys = mcpAppKeys(catalogKeys(read("en")), MCP_APP_PREFIXES);

  it.each(["en", "de", "vi"])(
    "cut %s to the shared families alone",
    (locale) => {
      const cut = cutCatalog(read(locale), keys);
      expect(catalogKeys(cut)).toHaveLength(keys.size);
      expect(keys.has("mcpApps.nothingToShow")).toBe(true);
      expect(keys.has("reporting.movement.won")).toBe(true);
      expect(cut).not.toContain('"tools.name.archive_record"');
      expect(cut).not.toContain('"nav.leads"');
    },
  );
});
