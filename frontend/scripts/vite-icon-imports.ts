// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import type { Plugin } from "vite";

const IMPORT = /import\s*\{([^{}]*)\}\s*from\s*"(\.{1,2}\/[^"]*icons)";/g;

/** The import statements that reach what `list` names without the index. */
function directImports(
  list: string,
  from: string,
  names: Readonly<Record<string, string>>,
): string[] {
  const all = list
    .replace(/\/\/[^\n]*|\/\*[\s\S]*?\*\//g, "")
    .split(",")
    .map((one) => one.trim())
    .filter(Boolean);
  const fileOf = (one: string) => {
    const name = one.split(/\s/)[0];
    return Object.hasOwn(names, name) ? names[name] : undefined;
  };
  const icons = all.filter(fileOf).map((one) => {
    const local = one.split(/\s+as\s+/).at(-1);
    return `import { icon as ${local} } from "${from}/glyphs/${fileOf(one)}.gen";`;
  });
  // Inline `type` names leave an empty import behind, and that import would
  // still pull in the whole index.
  const types = all
    .filter((one) => one.startsWith("type "))
    .map((one) => one.slice(5));
  const values = all.filter((one) => !fileOf(one) && !one.startsWith("type "));
  return [
    ...icons,
    ...(types.length > 0
      ? [`import type { ${types.join(", ")} } from "${from}";`]
      : []),
    ...(values.length > 0
      ? [`import { ${values.join(", ")} } from "${from}";`]
      : []),
  ];
}

/**
 * Points an import from design-system/icons at the file of each icon it names.
 *
 * The app's chunk groups follow the import graph. One import of the index would
 * put every icon in the start-up chunk, whatever the page draws.
 */
export function directIconImports(
  code: string,
  importer: string,
  icons: string,
  names: Readonly<Record<string, string>>,
): string {
  return code.replace(IMPORT, (whole, list: string, from: string) =>
    resolve(dirname(importer), from) === icons
      ? // The same number of lines, so no source map has to move.
        directImports(list, from, names).join(" ") +
        "\n".repeat(whole.split("\n").length - 1)
      : whole,
  );
}

export function iconImports(root: string): Plugin {
  const icons = join(root, "src/design-system/icons");
  const namesFile = join(icons, "names.json");
  let names: Record<string, string> = {};
  return {
    name: "icon-imports",
    enforce: "pre",
    // Read here and not above: a restart may keep this very plugin object.
    configResolved: () => {
      names = JSON.parse(readFileSync(namesFile, "utf8"));
    },
    // A served module already points at the files the old names gave.
    configureServer: (server) => {
      server.watcher.on("change", (file) => {
        if (resolve(file) === namesFile) void server.restart();
      });
    },
    transform: {
      filter: { id: /\.tsx?$/, code: /icons";/ },
      handler: (code, id) => ({
        code: directIconImports(code, id.split("?")[0], icons, names),
        map: null,
      }),
    },
  };
}
